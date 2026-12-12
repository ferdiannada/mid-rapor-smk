package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestChromePool_CDPConcurrentRenderAndCleanup(t *testing.T) {
	var createdContexts atomic.Int32
	var disposedContexts atomic.Int32
	var closedTargets atomic.Int32
	var printCalls atomic.Int32

	mockPDF := []byte("%PDF-1.4\n%mock-rapor-smk\n%%EOF")
	mockPDFBase64 := base64.StdEncoding.EncodeToString(mockPDF)

	srv := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		var mu sync.Mutex
		for {
			var raw string
			if err := websocket.Message.Receive(ws, &raw); err != nil {
				return
			}
			var req cdpRequest
			if err := json.Unmarshal([]byte(raw), &req); err != nil {
				continue
			}

			var result interface{}
			switch req.Method {
			case "Target.createBrowserContext":
				n := createdContexts.Add(1)
				result = map[string]interface{}{"browserContextId": "ctx-" + string(rune('a'+n%26))}
			case "Target.createTarget":
				result = map[string]interface{}{"targetId": "target-1"}
			case "Target.attachToTarget":
				result = map[string]interface{}{"sessionId": "session-1"}
			case "Page.enable", "Page.setDocumentContent", "Runtime.evaluate":
				result = map[string]interface{}{}
			case "Page.getFrameTree":
				result = map[string]interface{}{
					"frameTree": map[string]interface{}{
						"frame": map[string]interface{}{"id": "frame-root"},
					},
				}
			case "Page.printToPDF":
				printCalls.Add(1)
				result = map[string]interface{}{"data": mockPDFBase64}
			case "Target.closeTarget":
				closedTargets.Add(1)
				result = map[string]interface{}{"success": true}
			case "Target.disposeBrowserContext":
				disposedContexts.Add(1)
				result = map[string]interface{}{}
			default:
				result = map[string]interface{}{}
			}

			respBytes, _ := json.Marshal(map[string]interface{}{
				"id":        req.ID,
				"sessionId": req.SessionID,
				"result":    result,
			})
			mu.Lock()
			_ = websocket.Message.Send(ws, string(respBytes))
			mu.Unlock()
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	pool := NewChromePool(5, 2)
	pool.customWSURL = wsURL
	defer pool.Close()

	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		prio := PDFPriorityBatch
		if i%3 == 0 {
			prio = PDFPrioritySingle
		}
		go func(p PDFPriority) {
			defer wg.Done()
			pdf, err := pool.RenderPDF(context.Background(), "<html><body><h1>Rapor SMK</h1></body></html>", p)
			if err != nil {
				t.Errorf("RenderPDF failed: %v", err)
				return
			}
			if string(pdf) != string(mockPDF) {
				t.Errorf("unexpected PDF bytes: got %q, want %q", string(pdf), string(mockPDF))
			}
		}(prio)
	}
	wg.Wait()

	if got := printCalls.Load(); got != workers {
		t.Fatalf("expected %d printToPDF calls, got %d", workers, got)
	}
	if got := closedTargets.Load(); got != workers {
		t.Fatalf("expected %d closeTarget calls (no tab leaks), got %d", workers, got)
	}
	if got := disposedContexts.Load(); got != workers {
		t.Fatalf("expected %d disposeBrowserContext calls (no context leaks), got %d", workers, got)
	}
}

func TestPDFSlotScheduler_SinglePDFNeverStarvedByBatch(t *testing.T) {
	sched := newPDFSlotScheduler(5, 2) // 3 batch max, 2 reserved for single PDFs

	// Saturate all 3 batch slots
	releases := make([]func(), 0, 3)
	for i := 0; i < 3; i++ {
		rel, err := sched.Acquire(context.Background(), PDFPriorityBatch)
		if err != nil {
			t.Fatalf("batch acquire %d failed: %v", i, err)
		}
		releases = append(releases, rel)
	}
	defer func() {
		for _, r := range releases {
			r()
		}
	}()

	// 4th batch acquire must block/timeout
	batchCtx, batchCancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer batchCancel()
	if rel, err := sched.Acquire(batchCtx, PDFPriorityBatch); err == nil {
		rel()
		t.Fatal("expected 4th concurrent batch acquire to be throttled")
	}

	// Meanwhile, 2 single-student PDFs MUST acquire immediately using reserved slots
	for i := 0; i < 2; i++ {
		singleCtx, singleCancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		rel, err := sched.Acquire(singleCtx, PDFPrioritySingle)
		singleCancel()
		if err != nil {
			t.Fatalf("single-student PDF %d was starved by batch workers: %v", i, err)
		}
		defer rel()
	}
}

func TestZipLogoServer_DecodesServesAndPreventsSSRF(t *testing.T) {
	// 1x1 transparent PNG in base64
	pngDataURL := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII="
	logoSrv, kiriURL, kananURL := newZipLogoServer(pngDataURL, "")
	if logoSrv == nil {
		t.Fatal("expected zipLogoServer to start for base64 PNG")
	}

	if !strings.HasPrefix(kiriURL, "http://127.0.0.1:") {
		t.Fatalf("expected loopback kiriURL, got %q", kiriURL)
	}
	if kananURL != "" {
		t.Fatalf("expected empty kananURL, got %q", kananURL)
	}

	// Trusted internal URL passes template sanitization, while arbitrary loopback URLs remain blocked
	if got := sanitizeTemplateLogoURL(kiriURL); got != kiriURL {
		t.Fatalf("expected registered internal logo URL to pass, got %q", got)
	}
	if got := sanitizeTemplateLogoURL("http://127.0.0.1:8080/internal"); got != "" {
		t.Fatalf("arbitrary loopback URL must be blocked, got %q", got)
	}

	resp, err := http.Get(kiriURL)
	if err != nil {
		t.Fatalf("failed to fetch loopback logo: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || len(body) == 0 {
		t.Fatalf("unexpected logo response: status=%d ct=%q len=%d", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}

	logoSrv.Close()
	if got := sanitizeTemplateLogoURL(kiriURL); got != "" {
		t.Fatalf("expected closed logo URL to be unregistered immediately, got %q", got)
	}
}
