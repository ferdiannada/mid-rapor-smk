package services

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/websocket"
	"rapor-smk-backend/utils"
)

// PDFPriority separates interactive single-student PDF downloads from batch ZIP jobs
// so heavy ZIP exports can never starve single-student PDF requests.
type PDFPriority int

const (
	PDFPrioritySingle PDFPriority = iota
	PDFPriorityBatch
)

const (
	defaultPDFTotalSlots     = 5
	defaultPDFSingleReserved = 2
	maxRendersPerBrowser     = 500
	cdpRenderTimeout         = 25 * time.Second
	cdpStartupTimeout        = 10 * time.Second
	cdpMaxPayloadBytes       = 32 << 20 // 32 MiB
)

var devToolsWSRegex = regexp.MustCompile(`DevTools listening on (ws://[^\s]+)`)

// -----------------------------------------------------------------------------
// Ephemeral Loopback Logo Server (eliminates 36x multi-MB base64 HTML cloning)
// -----------------------------------------------------------------------------

var (
	trustedLogoURLsMu sync.RWMutex
	trustedLogoURLs   = make(map[string]struct{})
)

func registerTrustedLogoURL(u string) {
	if u == "" {
		return
	}
	trustedLogoURLsMu.Lock()
	trustedLogoURLs[u] = struct{}{}
	trustedLogoURLsMu.Unlock()
}

func unregisterTrustedLogoURL(u string) {
	if u == "" {
		return
	}
	trustedLogoURLsMu.Lock()
	delete(trustedLogoURLs, u)
	trustedLogoURLsMu.Unlock()
}

// sanitizeTemplateLogoURL allows registered process-local ephemeral loopback logo URLs
// generated exclusively during batch ZIP rendering, and strictly applies utils.SanitizeLogoURL to all other inputs.
func sanitizeTemplateLogoURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	trustedLogoURLsMu.RLock()
	_, trusted := trustedLogoURLs[u]
	trustedLogoURLsMu.RUnlock()
	if trusted {
		return u
	}
	return utils.SanitizeLogoURL(u)
}

type decodedLogoAsset struct {
	contentType string
	data        []byte
}

func decodeBase64LogoDataURL(raw string) (*decodedLogoAsset, bool) {
	clean := utils.SanitizeLogoURL(raw)
	if clean == "" {
		return nil, false
	}
	prefixLen := len(clean)
	if prefixLen > 32 {
		prefixLen = 32
	}
	lowerPrefix := strings.ToLower(clean[:prefixLen])
	if !strings.HasPrefix(lowerPrefix, "data:image/") {
		return nil, false
	}
	commaIdx := strings.IndexByte(clean, ',')
	if commaIdx <= 0 || commaIdx >= len(clean)-1 {
		return nil, false
	}
	meta := strings.ToLower(clean[len("data:"):commaIdx])
	semiIdx := strings.IndexByte(meta, ';')
	if semiIdx <= 0 {
		return nil, false
	}
	mimeType := meta[:semiIdx]
	decoded, err := base64.StdEncoding.DecodeString(clean[commaIdx+1:])
	if err != nil || len(decoded) == 0 {
		return nil, false
	}
	return &decodedLogoAsset{
		contentType: mimeType,
		data:        decoded,
	}, true
}

type zipLogoServer struct {
	server    *http.Server
	listener  net.Listener
	kiriURL   string
	kananURL  string
	closeOnce sync.Once
}

// newZipLogoServer decodes base64 school logos once and serves them over an ephemeral
// token-gated 127.0.0.1 HTTP server for the duration of a single batch ZIP export.
// Returns fallback strings unchanged when logos are empty or external HTTPS URLs.
func newZipLogoServer(rawKiri, rawKanan string) (*zipLogoServer, string, string) {
	kiriAsset, hasKiri := decodeBase64LogoDataURL(rawKiri)
	kananAsset, hasKanan := decodeBase64LogoDataURL(rawKanan)
	if !hasKiri && !hasKanan {
		return nil, rawKiri, rawKanan
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, rawKiri, rawKanan
	}

	tokenBytes := make([]byte, 16)
	_, _ = rand.Read(tokenBytes)
	secret := hex.EncodeToString(tokenBytes)

	mux := http.NewServeMux()
	srv := &zipLogoServer{
		listener: ln,
		server: &http.Server{
			Handler:           mux,
			ReadHeaderTimeout: 2 * time.Second,
		},
	}

	baseURL := "http://" + ln.Addr().String() + "/" + secret
	outKiri := rawKiri
	outKanan := rawKanan

	if hasKiri {
		kiriPath := "/" + secret + "/kiri"
		mux.HandleFunc(kiriPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", kiriAsset.contentType)
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(kiriAsset.data)
		})
		srv.kiriURL = baseURL + "/kiri"
		registerTrustedLogoURL(srv.kiriURL)
		outKiri = srv.kiriURL
	}

	if hasKanan {
		kananPath := "/" + secret + "/kanan"
		mux.HandleFunc(kananPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", kananAsset.contentType)
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(kananAsset.data)
		})
		srv.kananURL = baseURL + "/kanan"
		registerTrustedLogoURL(srv.kananURL)
		outKanan = srv.kananURL
	}

	go func() {
		_ = srv.server.Serve(ln)
	}()

	return srv, outKiri, outKanan
}

func (s *zipLogoServer) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		unregisterTrustedLogoURL(s.kiriURL)
		unregisterTrustedLogoURL(s.kananURL)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.server.Shutdown(ctx)
		_ = s.listener.Close()
	})
}

// -----------------------------------------------------------------------------
// Priority Slot Scheduler (reserves slots for single-student PDFs)
// -----------------------------------------------------------------------------

type pdfSlotScheduler struct {
	totalSlots     chan struct{}
	batchSlots     chan struct{}
	totalCapacity  int
	batchCapacity  int
}

func newPDFSlotScheduler(total, singleReserved int) *pdfSlotScheduler {
	if total < 2 {
		total = 2
	}
	if singleReserved < 1 {
		singleReserved = 1
	}
	if singleReserved >= total {
		singleReserved = total - 1
	}
	batchCap := total - singleReserved
	return &pdfSlotScheduler{
		totalSlots:    make(chan struct{}, total),
		batchSlots:    make(chan struct{}, batchCap),
		totalCapacity: total,
		batchCapacity: batchCap,
	}
}

func (s *pdfSlotScheduler) Acquire(ctx context.Context, priority PDFPriority) (func(), error) {
	if priority == PDFPriorityBatch {
		select {
		case s.batchSlots <- struct{}{}:
		case <-ctx.Done():
			return nil, fmt.Errorf("permintaan render PDF dibatalkan saat menunggu antrean batch: %w", ctx.Err())
		}

		select {
		case s.totalSlots <- struct{}{}:
			return func() {
				<-s.totalSlots
				<-s.batchSlots
			}, nil
		case <-ctx.Done():
			<-s.batchSlots
			return nil, fmt.Errorf("permintaan render PDF dibatalkan: %w", ctx.Err())
		}
	}

	// Single-student PDF acquires directly from totalSlots (including reserved fast-lane slots)
	select {
	case s.totalSlots <- struct{}{}:
		return func() {
			<-s.totalSlots
		}, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("permintaan render PDF dibatalkan: %w", ctx.Err())
	}
}

// -----------------------------------------------------------------------------
// Multiplexed Chrome DevTools Protocol (CDP) Client over WebSocket
// -----------------------------------------------------------------------------

type cdpRequest struct {
	ID        int64       `json:"id"`
	Method    string      `json:"method"`
	Params    interface{} `json:"params,omitempty"`
	SessionID string      `json:"sessionId,omitempty"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpResponse struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpError       `json:"error,omitempty"`
}

type cdpClient struct {
	ws        *websocket.Conn
	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[int64]chan cdpResponse
	nextID    atomic.Int64
	done      chan struct{}
	closeOnce sync.Once
	closedErr error
	errMu     sync.RWMutex
}

func dialCDP(ctx context.Context, wsURL string) (*cdpClient, error) {
	cfg, err := websocket.NewConfig(wsURL, "http://127.0.0.1/")
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if deadline, ok := ctx.Deadline(); ok {
		if rem := time.Until(deadline); rem > 0 && rem < dialer.Timeout {
			dialer.Timeout = rem
		}
	}
	cfg.Dialer = dialer

	ws, err := websocket.DialConfig(cfg)
	if err != nil {
		return nil, err
	}
	ws.MaxPayloadBytes = cdpMaxPayloadBytes

	c := &cdpClient{
		ws:      ws,
		pending: make(map[int64]chan cdpResponse),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (c *cdpClient) readLoop() {
	defer func() {
		c.closeWithErr(errors.New("cdp websocket disconnected"))
	}()

	for {
		var raw []byte
		if err := websocket.Message.Receive(c.ws, &raw); err != nil {
			c.closeWithErr(err)
			return
		}
		var resp cdpResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			continue
		}
		if resp.ID == 0 {
			// Asynchronous CDP event; ignored by request-response calls
			continue
		}
		c.pendingMu.Lock()
		ch, ok := c.pending[resp.ID]
		if ok {
			delete(c.pending, resp.ID)
		}
		c.pendingMu.Unlock()
		if ok {
			select {
			case ch <- resp:
			default:
			}
		}
	}
}

func (c *cdpClient) closeWithErr(err error) {
	c.closeOnce.Do(func() {
		c.errMu.Lock()
		c.closedErr = err
		c.errMu.Unlock()

		_ = c.ws.Close()
		close(c.done)

		c.pendingMu.Lock()
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.pendingMu.Unlock()
	})
}

func (c *cdpClient) Close() {
	c.closeWithErr(errors.New("cdp client closed"))
}

func (c *cdpClient) IsAlive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *cdpClient) Call(ctx context.Context, sessionID, method string, params interface{}, out interface{}) error {
	if !c.IsAlive() {
		return errors.New("cdp connection is closed")
	}

	id := c.nextID.Add(1)
	ch := make(chan cdpResponse, 1)

	c.pendingMu.Lock()
	select {
	case <-c.done:
		c.pendingMu.Unlock()
		return errors.New("cdp connection is closed")
	default:
		c.pending[id] = ch
	}
	c.pendingMu.Unlock()

	payload, err := json.Marshal(cdpRequest{
		ID:        id,
		Method:    method,
		Params:    params,
		SessionID: sessionID,
	})
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return err
	}

	c.writeMu.Lock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	writeErr := websocket.Message.Send(c.ws, string(payload))
	c.writeMu.Unlock()
	if writeErr != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		c.closeWithErr(writeErr)
		return fmt.Errorf("cdp send %s failed: %w", method, writeErr)
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			c.errMu.RLock()
			cerr := c.closedErr
			c.errMu.RUnlock()
			return fmt.Errorf("cdp %s aborted: %v", method, cerr)
		}
		if resp.Error != nil {
			return fmt.Errorf("cdp %s error (%d): %s", method, resp.Error.Code, resp.Error.Message)
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("cdp %s decode failed: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return ctx.Err()
	case <-c.done:
		c.errMu.RLock()
		cerr := c.closedErr
		c.errMu.RUnlock()
		return fmt.Errorf("cdp %s disconnected: %v", method, cerr)
	}
}

// RenderHTMLToPDF renders HTML inside an isolated CDP BrowserContext + Target tab, then disposes both.
func (c *cdpClient) RenderHTMLToPDF(ctx context.Context, htmlContent string) ([]byte, error) {
	renderCtx, cancel := context.WithTimeout(ctx, cdpRenderTimeout)
	defer cancel()

	// 1. Create isolated incognito browser context
	var bcRes struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := c.Call(renderCtx, "", "Target.createBrowserContext", map[string]interface{}{
		"disposeOnDetach": true,
	}, &bcRes); err != nil {
		return nil, err
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanCancel()
		_ = c.Call(cleanCtx, "", "Target.disposeBrowserContext", map[string]interface{}{
			"browserContextId": bcRes.BrowserContextID,
		}, nil)
	}()

	// 2. Create target tab inside that browser context
	var targetRes struct {
		TargetID string `json:"targetId"`
	}
	if err := c.Call(renderCtx, "", "Target.createTarget", map[string]interface{}{
		"url":              "about:blank",
		"browserContextId": bcRes.BrowserContextID,
	}, &targetRes); err != nil {
		return nil, err
	}
	defer func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanCancel()
		_ = c.Call(cleanCtx, "", "Target.closeTarget", map[string]interface{}{
			"targetId": targetRes.TargetID,
		}, nil)
	}()

	// 3. Attach flat session
	var attachRes struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.Call(renderCtx, "", "Target.attachToTarget", map[string]interface{}{
		"targetId": targetRes.TargetID,
		"flatten":  true,
	}, &attachRes); err != nil {
		return nil, err
	}
	sessionID := attachRes.SessionID

	// 4. Enable Page domain & retrieve main frame ID
	if err := c.Call(renderCtx, sessionID, "Page.enable", nil, nil); err != nil {
		return nil, err
	}

	var treeRes struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := c.Call(renderCtx, sessionID, "Page.getFrameTree", nil, &treeRes); err != nil {
		return nil, err
	}

	// 5. Inject HTML directly over CDP (zero disk I/O)
	if err := c.Call(renderCtx, sessionID, "Page.setDocumentContent", map[string]interface{}{
		"frameId": treeRes.FrameTree.Frame.ID,
		"html":    htmlContent,
	}, nil); err != nil {
		return nil, err
	}

	// 6. Wait for fonts & embedded/loopback images to finish decoding (max 3s)
	waitCtx, waitCancel := context.WithTimeout(renderCtx, 3*time.Second)
	_ = c.Call(waitCtx, sessionID, "Runtime.evaluate", map[string]interface{}{
		"expression": `(async () => {
			try { if (document.fonts && document.fonts.ready) await document.fonts.ready; } catch {}
			const imgs = Array.from(document.images || []);
			await Promise.all(imgs.map(img => img.complete ? Promise.resolve() : new Promise(res => {
				img.addEventListener('load', res, { once: true });
				img.addEventListener('error', res, { once: true });
			})));
			return true;
		})()`,
		"awaitPromise": true,
	}, nil)
	waitCancel()

	// 7. Print to PDF respecting @page CSS rules
	var pdfRes struct {
		Data string `json:"data"`
	}
	if err := c.Call(renderCtx, sessionID, "Page.printToPDF", map[string]interface{}{
		"printBackground":     true,
		"preferCSSPageSize":   true,
		"displayHeaderFooter": false,
	}, &pdfRes); err != nil {
		return nil, err
	}

	pdfBytes, err := base64.StdEncoding.DecodeString(pdfRes.Data)
	if err != nil {
		return nil, fmt.Errorf("gagal decode PDF dari CDP: %w", err)
	}
	if len(pdfBytes) == 0 {
		return nil, errors.New("hasil PDF kosong dari CDP")
	}
	return pdfBytes, nil
}

// -----------------------------------------------------------------------------
// Persistent Headless Chromium Manager + Hardened CLI Fallback
// -----------------------------------------------------------------------------

type chromeBrowserInstance struct {
	cmd         *exec.Cmd
	profileDir  string
	client      *cdpClient
	renderCount atomic.Int64
	dead        atomic.Bool
	closeOnce   sync.Once
}

func (b *chromeBrowserInstance) Close() {
	if b == nil {
		return
	}
	b.closeOnce.Do(func() {
		b.dead.Store(true)
		if b.client != nil {
			b.client.Close()
		}
		if b.cmd != nil && b.cmd.Process != nil {
			killProcessGroup(b.cmd.Process.Pid)
			_ = b.cmd.Wait()
		}
		if b.profileDir != "" {
			_ = os.RemoveAll(b.profileDir)
		}
	})
}

func killProcessGroup(pid int) {
	if pid <= 0 {
		return
	}
	// Negative PID targets the entire process group created via Setpgid: true
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

type ChromePool struct {
	scheduler *pdfSlotScheduler

	mu          sync.Mutex
	browser     *chromeBrowserInstance
	shuttingDown bool

	// Optional hook for unit tests to inject a custom CDP endpoint without launching OS Chrome
	customWSURL string
}

var (
	defaultChromePool     *ChromePool
	defaultChromePoolOnce sync.Once
)

func getDefaultChromePool() *ChromePool {
	defaultChromePoolOnce.Do(func() {
		totalSlots := defaultPDFTotalSlots
		if envStr := strings.TrimSpace(os.Getenv("PDF_MAX_CONCURRENCY")); envStr != "" {
			if n, err := strconv.Atoi(envStr); err == nil && n >= 2 && n <= 12 {
				totalSlots = n
			}
		}
		reserved := defaultPDFSingleReserved
		if totalSlots <= 2 {
			reserved = 1
		}
		defaultChromePool = NewChromePool(totalSlots, reserved)
	})
	return defaultChromePool
}

func NewChromePool(totalSlots, singleReserved int) *ChromePool {
	return &ChromePool{
		scheduler: newPDFSlotScheduler(totalSlots, singleReserved),
	}
}

// ShutdownChromePool cleanly terminates the persistent Chromium process group on server shutdown.
func ShutdownChromePool() {
	if defaultChromePool != nil {
		defaultChromePool.Close()
	}
}

func (p *ChromePool) Close() {
	p.mu.Lock()
	p.shuttingDown = true
	b := p.browser
	p.browser = nil
	p.mu.Unlock()
	if b != nil {
		b.Close()
	}
}

func (p *ChromePool) getOrStartBrowser(ctx context.Context) (*chromeBrowserInstance, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.shuttingDown {
		return nil, errors.New("chrome pool sedang dimatikan")
	}

	if p.browser != nil && !p.browser.dead.Load() && p.browser.client != nil && p.browser.client.IsAlive() {
		if p.browser.renderCount.Load() < maxRendersPerBrowser {
			return p.browser, nil
		}
		// Rotate browser proactively after maxRendersPerBrowser to bound renderer memory
		old := p.browser
		p.browser = nil
		go old.Close()
	} else if p.browser != nil {
		old := p.browser
		p.browser = nil
		go old.Close()
	}

	if p.customWSURL != "" {
		client, err := dialCDP(ctx, p.customWSURL)
		if err != nil {
			return nil, err
		}
		inst := &chromeBrowserInstance{client: client}
		p.browser = inst
		return inst, nil
	}

	inst, err := startPersistentChromeProcess(ctx)
	if err != nil {
		return nil, err
	}
	p.browser = inst
	return inst, nil
}

func (p *ChromePool) invalidateBrowser(inst *chromeBrowserInstance) {
	if inst == nil {
		return
	}
	p.mu.Lock()
	if p.browser == inst {
		p.browser = nil
	}
	p.mu.Unlock()
	go inst.Close()
}

func startPersistentChromeProcess(ctx context.Context) (*chromeBrowserInstance, error) {
	chromeBin := getChromeBinary()
	if _, err := exec.LookPath(chromeBin); err != nil {
		return nil, fmt.Errorf("binary chromium tidak ditemukan (%s): %w", chromeBin, err)
	}

	// Try --headless=new first, then fall back to legacy --headless if older Chrome rejects it
	var lastErr error
	for _, headlessFlag := range []string{"--headless=new", "--headless"} {
		inst, err := launchChromeCDP(ctx, chromeBin, headlessFlag)
		if err == nil {
			return inst, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func launchChromeCDP(ctx context.Context, chromeBin, headlessFlag string) (*chromeBrowserInstance, error) {
	profileDir, err := os.MkdirTemp(os.TempDir(), "rapor-chrome-pool-*")
	if err != nil {
		return nil, fmt.Errorf("gagal membuat profile dir chrome: %w", err)
	}

	args := []string{
		headlessFlag,
		"--disable-gpu",
		"--no-sandbox",
		"--disable-software-rasterizer",
		"--disable-dev-shm-usage",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-translate",
		"--metrics-recording-only",
		"--mute-audio",
		"--no-first-run",
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
		"--user-data-dir=" + profileDir,
		"about:blank",
	}

	cmd := exec.Command(chromeBin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = os.RemoveAll(profileDir)
		return nil, err
	}
	cmd.Stdout = io.Discard

	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(profileDir)
		return nil, err
	}

	wsCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stderrPipe)
		for scanner.Scan() {
			line := scanner.Text()
			if m := devToolsWSRegex.FindStringSubmatch(line); len(m) == 2 {
				select {
				case wsCh <- m[1]:
				default:
				}
				// Continue draining stderr so Chromium never blocks on a full pipe
				_, _ = io.Copy(io.Discard, stderrPipe)
				return
			}
		}
		errCh <- errors.New("chromium exited before emitting DevTools WebSocket URL")
	}()

	startTimer := time.NewTimer(cdpStartupTimeout)
	defer startTimer.Stop()

	var wsURL string
	select {
	case wsURL = <-wsCh:
	case e := <-errCh:
		killProcessGroup(cmd.Process.Pid)
		_ = cmd.Wait()
		_ = os.RemoveAll(profileDir)
		return nil, e
	case <-startTimer.C:
		killProcessGroup(cmd.Process.Pid)
		_ = cmd.Wait()
		_ = os.RemoveAll(profileDir)
		return nil, errors.New("timeout menunggu Chromium CDP startup")
	case <-ctx.Done():
		killProcessGroup(cmd.Process.Pid)
		_ = cmd.Wait()
		_ = os.RemoveAll(profileDir)
		return nil, ctx.Err()
	}

	client, err := dialCDP(ctx, wsURL)
	if err != nil {
		killProcessGroup(cmd.Process.Pid)
		_ = cmd.Wait()
		_ = os.RemoveAll(profileDir)
		return nil, fmt.Errorf("gagal terhubung ke Chromium CDP: %w", err)
	}

	inst := &chromeBrowserInstance{
		cmd:        cmd,
		profileDir: profileDir,
		client:     client,
	}

	// Monitor unexpected process death so subsequent renders immediately restart
	go func() {
		_ = cmd.Wait()
		inst.dead.Store(true)
		client.Close()
	}()

	return inst, nil
}

// RenderPDF acquires a priority slot, renders HTML via the persistent Chromium CDP pool
// (retrying once on unexpected browser crash), and falls back to hardened CLI Chrome if CDP is unavailable.
func (p *ChromePool) RenderPDF(ctx context.Context, htmlContent string, priority PDFPriority) ([]byte, error) {
	release, err := p.scheduler.Acquire(ctx, priority)
	if err != nil {
		return nil, err
	}
	defer release()

	// Attempt persistent CDP render (up to 2 attempts in case browser process crashed mid-flight)
	var cdpErr error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("permintaan render PDF dibatalkan: %w", ctx.Err())
		}

		browser, err := p.getOrStartBrowser(ctx)
		if err != nil {
			cdpErr = err
			break
		}

		pdfBytes, err := browser.client.RenderHTMLToPDF(ctx, htmlContent)
		if err == nil {
			browser.renderCount.Add(1)
			return pdfBytes, nil
		}

		cdpErr = err
		if ctx.Err() != nil {
			return nil, fmt.Errorf("permintaan render PDF dibatalkan: %w", ctx.Err())
		}

		// Browser died or CDP socket broke -> invalidate & retry once
		if browser.dead.Load() || !browser.client.IsAlive() {
			p.invalidateBrowser(browser)
			continue
		}
		break
	}

	if p.customWSURL != "" {
		return nil, cdpErr
	}

	// Graceful fallback to hardened one-shot CLI Chrome with isolated profile, --disable-dev-shm-usage, and PGID kill
	log.Printf("[ChromePool] CDP render fallback to hardened CLI Chrome: %v", cdpErr)
	return renderPDFHardenedCLI(ctx, htmlContent)
}

func renderPDFHardenedCLI(ctx context.Context, htmlContent string) ([]byte, error) {
	tempDir, err := os.MkdirTemp(os.TempDir(), "rapor-pdf-*")
	if err != nil {
		return nil, fmt.Errorf("gagal membuat direktori temporer: %w", err)
	}
	defer os.RemoveAll(tempDir)

	profileDir := filepath.Join(tempDir, "chrome-profile")
	htmlPath := filepath.Join(tempDir, "input.html")
	pdfPath := filepath.Join(tempDir, "output.pdf")

	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0600); err != nil {
		return nil, fmt.Errorf("gagal menulis file HTML temporer: %w", err)
	}

	chromeBin := getChromeBinary()
	execCtx, cancel := context.WithTimeout(ctx, cdpRenderTimeout)
	defer cancel()

	cmd := exec.Command(chromeBin,
		"--headless",
		"--disable-gpu",
		"--no-sandbox",
		"--disable-software-rasterizer",
		"--disable-dev-shm-usage",
		"--disable-extensions",
		"--no-first-run",
		"--user-data-dir="+profileDir,
		"--print-to-pdf="+pdfPath,
		"--print-to-pdf-no-header",
		htmlPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("gagal memulai headless chrome: %w", err)
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case err = <-waitDone:
		if err != nil {
			return nil, fmt.Errorf("gagal render PDF via headless chrome: %w (stderr: %s)", err, stderr.String())
		}
	case <-execCtx.Done():
		killProcessGroup(cmd.Process.Pid)
		<-waitDone
		return nil, fmt.Errorf("render PDF timeout atau dibatalkan: %w", execCtx.Err())
	}

	pdfBytes, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca output PDF: %w", err)
	}
	return pdfBytes, nil
}
