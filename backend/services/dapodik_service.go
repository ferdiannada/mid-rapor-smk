package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

const (
	maxDapodikResponseBytes = 25 * 1024 * 1024
	dapodikJobStatusTTL     = 1 * time.Hour
	dapodikLatestStatusKey  = "dapodik:sync:status:latest"
	dapodikJobStatusPrefix  = "dapodik:sync:job:"
	maxStoredDapodikJobs    = 20
)

var (
	syncInProgressFlag       int32
	ErrSyncAlreadyInProgress = errors.New("proses sinkronisasi Dapodik sedang berlangsung di server. Mohon tunggu beberapa saat...")

	dapodikJobMu      sync.RWMutex
	dapodikJobs       = make(map[string]DapodikSyncJobStatus)
	dapodikJobOrder   = make([]string, 0, maxStoredDapodikJobs)
	dapodikLatestJob  *DapodikSyncJobStatus
)

type DapodikSyncJobStatus struct {
	JobID       string       `json:"job_id"`
	Status      string       `json:"status"` // "idle", "running", "completed", "failed"
	Stage       string       `json:"stage,omitempty"`
	Message     string       `json:"message,omitempty"`
	StartedAt   *time.Time   `json:"started_at,omitempty"`
	FinishedAt  *time.Time   `json:"finished_at,omitempty"`
	UpdatedAt   time.Time    `json:"updated_at"`
	TriggeredBy string       `json:"triggered_by,omitempty"`
	DryRun      bool         `json:"dry_run"`
	Summary     *SyncSummary `json:"summary,omitempty"`
	Error       string       `json:"error,omitempty"`
}

type DapodikService struct {
	BaseURL          string
	Token            string
	NPSN             string
	Client           *http.Client
	mockDataDetected atomic.Bool
}

func newDapodikHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func NewDapodikService() *DapodikService {
	timeout := 30 * time.Second

	var cfg models.DapodikConfig
	if config.DB != nil && config.DB.Where("is_active = ?", true).Order("updated_at DESC").First(&cfg).Error == nil {
		if cfg.TimeoutSeconds > 0 {
			timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
		}
		host := cfg.DapodikHost
		host = strings.TrimPrefix(host, "http://")
		host = strings.TrimPrefix(host, "https://")
		if parts := strings.Split(host, ":"); len(parts) > 0 {
			host = parts[0]
		}
		baseURL := fmt.Sprintf("http://%s:%d", host, cfg.DapodikPort)
		return &DapodikService{
			BaseURL: baseURL,
			Token:   cfg.DapodikToken,
			NPSN:    cfg.Npsn,
			Client:  newDapodikHTTPClient(timeout),
		}
	}

	// Fallback to env
	envHost := os.Getenv("DAPODIK_URL")
	if envHost == "" {
		envHost = "http://localhost:5774"
	}
	if !strings.HasPrefix(envHost, "http://") && !strings.HasPrefix(envHost, "https://") {
		envHost = "http://" + envHost
	}

	return &DapodikService{
		BaseURL: envHost,
		Token:   os.Getenv("DAPODIK_TOKEN"),
		NPSN:    os.Getenv("NPSN"),
		Client:  newDapodikHTTPClient(timeout),
	}
}

func (s *DapodikService) fetch(endpoint string) ([]byte, error) {
	return s.fetchWithContext(context.Background(), endpoint)
}

func (s *DapodikService) fetchWithContext(ctx context.Context, endpoint string) ([]byte, error) {
	if s.BaseURL == "mock" || s.Token == "mock" {
		s.mockDataDetected.Store(true)
		return s.getMockData(endpoint)
	}

	if ctx == nil {
		ctx = context.Background()
	}

	targetURL := fmt.Sprintf("%s/WebService/%s?npsn=%s", s.BaseURL, endpoint, url.QueryEscape(s.NPSN))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat request ke Dapodik (%s): %w", endpoint, err)
	}

	req.Header.Set("Authorization", "Bearer "+s.Token)

	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("koneksi ke Dapodik gagal (%s): %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("dapodik API (%s) merespon status HTTP %d", endpoint, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDapodikResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca data dari Dapodik (%s): %w", endpoint, err)
	}
	if len(body) > maxDapodikResponseBytes {
		return nil, fmt.Errorf("respons Dapodik (%s) melebihi batas maksimum %d MB", endpoint, maxDapodikResponseBytes/(1024*1024))
	}

	trimmed := bytes.TrimSpace(body)
	// Dapodik PHP web service terkadang menyertakan header HTTP di awal body respons
	jsonStart := bytes.IndexAny(trimmed, "{[")
	if jsonStart == -1 {
		return nil, fmt.Errorf("respons Dapodik (%s) bukan format JSON yang valid", endpoint)
	}

	jsonPayload := trimmed[jsonStart:]

	// Cek cepat untuk payload error kecil dari Dapodik (misal: {"success": false, "message": "..."})
	if len(jsonPayload) > 0 && jsonPayload[0] == '{' && len(jsonPayload) <= 8192 {
		var errObj struct {
			Success *bool  `json:"success"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(jsonPayload, &errObj); err == nil && errObj.Success != nil && !*errObj.Success && errObj.Message != "" {
			return nil, fmt.Errorf("dapodik (%s): %s", endpoint, errObj.Message)
		}
	}

	return jsonPayload, nil
}

// parseDapodikArray parses either a direct JSON array ([...]) or a Dapodik envelope
// ({"rows": [...]}) in a single decode pass using json.RawMessage without re-marshaling.
func parseDapodikArray(jsonData []byte) ([]map[string]interface{}, error) {
	trimmed := bytes.TrimSpace(jsonData)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty JSON payload")
	}

	switch trimmed[0] {
	case '[':
		var directArray []map[string]interface{}
		if err := json.Unmarshal(trimmed, &directArray); err != nil {
			return nil, fmt.Errorf("failed to parse JSON array: %w", err)
		}
		return directArray, nil
	case '{':
		var wrapper struct {
			Success *bool           `json:"success"`
			Message string          `json:"message"`
			Rows    json.RawMessage `json:"rows"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, fmt.Errorf("failed to parse JSON object: %w", err)
		}
		if wrapper.Success != nil && !*wrapper.Success && wrapper.Message != "" {
			return nil, fmt.Errorf("dapodik: %s", wrapper.Message)
		}
		rowsTrimmed := bytes.TrimSpace(wrapper.Rows)
		if len(rowsTrimmed) == 0 || bytes.Equal(rowsTrimmed, []byte("null")) {
			return nil, fmt.Errorf("json is an object but 'rows' key not found")
		}
		var rowsArray []map[string]interface{}
		if err := json.Unmarshal(rowsTrimmed, &rowsArray); err != nil {
			return nil, fmt.Errorf("failed to parse rows array: %w", err)
		}
		return rowsArray, nil
	default:
		return nil, fmt.Errorf("invalid JSON payload: expected array or object")
	}
}

func computeDataHash(fields ...string) string {
	h := sha256.New()
	for _, f := range fields {
		h.Write([]byte(f))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func extractDapodikField(m map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		raw, exists := m[key]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				return trimmed
			}
		case float64:
			return strings.TrimSpace(strconv.FormatFloat(v, 'f', -1, 64))
		case int:
			return strconv.Itoa(v)
		case int64:
			return strconv.FormatInt(v, 10)
		}
	}
	return ""
}

type SyncOptions struct {
	SyncGtk                 bool `json:"sync_gtk"`
	SyncRombel              bool `json:"sync_rombel"`
	SyncSiswa               bool `json:"sync_siswa"`
	SyncPembelajaran        bool `json:"sync_pembelajaran"`
	DryRun                  bool `json:"dry_run"`
	PreserveManualOverrides bool `json:"preserve_manual_overrides"`
	// PurgeMock is explicitly opt-in (default false) so routine syncs never scan/delete 10 tables
	// or destroy manual records.
	PurgeMock bool `json:"purge_mock"`
}

type SyncCategoryStat struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

type SyncSummary struct {
	Status           string                      `json:"status"`
	DurationMs       int64                       `json:"duration_ms"`
	MockDataDetected bool                        `json:"mock_data_detected"`
	Summary          map[string]SyncCategoryStat `json:"summary"`
	Details          []string                    `json:"details"`
}

// PurgeMockData menghapus data mock dan data uji coba dari database secara opt-in,
// dengan selalu menjaga akun admin dan seluruh data yang dikelola manual (is_manual_override = true).
func PurgeMockData(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 1. Rincian nilai terkait mock learning objective atau mock student/rombel non-manual
		if err := tx.Exec(`
			DELETE FROM grade_details
			WHERE learning_objective_id LIKE 'tp-%'
			   OR grade_id IN (
			       SELECT g.id FROM grades g
			       LEFT JOIN students s ON s.id = g.student_id
			       LEFT JOIN rombels r ON r.id = g.rombel_id
			       WHERE (g.student_id LIKE 'siswa-%' AND COALESCE(s.is_manual_override, false) = false)
			          OR (g.rombel_id LIKE 'rombel-%' AND COALESCE(r.is_manual_override, false) = false)
			   )
		`).Error; err != nil {
			return fmt.Errorf("purge grade_details: %w", err)
		}

		// 2. Nilai mock
		if err := tx.Exec(`
			DELETE FROM grades g
			WHERE (g.student_id LIKE 'siswa-%' AND NOT EXISTS (SELECT 1 FROM students s WHERE s.id = g.student_id AND s.is_manual_override = true))
			   OR (g.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = g.rombel_id AND r.is_manual_override = true))
		`).Error; err != nil {
			return fmt.Errorf("purge grades: %w", err)
		}

		// 3. Presensi mock
		if err := tx.Exec(`
			DELETE FROM attendances a
			WHERE (a.student_id LIKE 'siswa-%' AND NOT EXISTS (SELECT 1 FROM students s WHERE s.id = a.student_id AND s.is_manual_override = true))
			   OR (a.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = a.rombel_id AND r.is_manual_override = true))
		`).Error; err != nil {
			return fmt.Errorf("purge attendances: %w", err)
		}

		// 4. Ekstrakurikuler mock
		if err := tx.Exec(`
			DELETE FROM extracurriculars e
			WHERE (e.student_id LIKE 'siswa-%' AND NOT EXISTS (SELECT 1 FROM students s WHERE s.id = e.student_id AND s.is_manual_override = true))
			   OR (e.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = e.rombel_id AND r.is_manual_override = true))
		`).Error; err != nil {
			return fmt.Errorf("purge extracurriculars: %w", err)
		}

		// 5. Catatan wali kelas mock
		if err := tx.Exec(`
			DELETE FROM wali_kelas_notes w
			WHERE (w.student_id LIKE 'siswa-%' AND NOT EXISTS (SELECT 1 FROM students s WHERE s.id = w.student_id AND s.is_manual_override = true))
			   OR (w.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = w.rombel_id AND r.is_manual_override = true))
		`).Error; err != nil {
			return fmt.Errorf("purge wali_kelas_notes: %w", err)
		}

		// 6. Tujuan pembelajaran mock
		if err := tx.Exec(`
			DELETE FROM learning_objectives
			WHERE id LIKE 'tp-%'
		`).Error; err != nil {
			return fmt.Errorf("purge learning_objectives: %w", err)
		}

		// 7. Penugasan mengajar mock (kecuali is_manual_override = true)
		if err := tx.Exec(`
			DELETE FROM teaching_assignments ta
			WHERE COALESCE(ta.is_manual_override, false) = false
			  AND (
			      ta.id LIKE 'pemb-%'
			      OR ta.guru_id LIKE 'guru-%'
			      OR (ta.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = ta.rombel_id AND r.is_manual_override = true))
			  )
		`).Error; err != nil {
			return fmt.Errorf("purge teaching_assignments: %w", err)
		}

		// 8. Siswa mock dan dummy uji coba (kecuali is_manual_override = true)
		if err := tx.Exec(`
			DELETE FROM students s
			WHERE COALESCE(s.is_manual_override, false) = false
			  AND (
			      s.id LIKE 'siswa-%'
			      OR (s.rombel_id LIKE 'rombel-%' AND NOT EXISTS (SELECT 1 FROM rombels r WHERE r.id = s.rombel_id AND r.is_manual_override = true))
			  )
		`).Error; err != nil {
			return fmt.Errorf("purge students: %w", err)
		}

		// 9. Rombel mock (kecuali is_manual_override = true dan yang masih memiliki siswa manual)
		if err := tx.Exec(`
			DELETE FROM rombels r
			WHERE r.id LIKE 'rombel-%'
			  AND COALESCE(r.is_manual_override, false) = false
			  AND NOT EXISTS (SELECT 1 FROM students s WHERE s.rombel_id = r.id)
		`).Error; err != nil {
			return fmt.Errorf("purge rombels: %w", err)
		}

		// 10. Pengguna mock/dummy non-admin & non-manual (hapus hanya ID/email mock spesifik, bukan pola luas budi.*)
		if err := tx.Exec(`
			DELETE FROM users
			WHERE role != 'admin'
			  AND COALESCE(is_manual_override, false) = false
			  AND (
			      id LIKE 'guru-%'
			      OR email IN ('hendra.wijaya@smk.sch.id', 'budi.rahardjo@smk.sch.id', 'budi.santoso@smk.sch.id')
			  )
		`).Error; err != nil {
			return fmt.Errorf("purge users: %w", err)
		}

		return nil
	})
}

type prefetchedEndpoint struct {
	data []byte
	err  error
}

func acquireDapodikSyncLock() (*utils.RedisLock, error) {
	var redisLock *utils.RedisLock
	if config.RDB != nil {
		lock, acquired, err := utils.AcquireRedisLock(config.RedisCtx, config.RDB, "lock:dapodik_sync", 15*time.Minute)
		if err != nil {
			return nil, fmt.Errorf("gagal memperoleh kunci sinkronisasi terdistribusi (Redis): %w", err)
		}
		if !acquired {
			return nil, ErrSyncAlreadyInProgress
		}
		redisLock = lock
	}

	if !atomic.CompareAndSwapInt32(&syncInProgressFlag, 0, 1) {
		if redisLock != nil {
			_ = redisLock.Release(config.RedisCtx)
		}
		return nil, ErrSyncAlreadyInProgress
	}

	return redisLock, nil
}

func releaseDapodikSyncLock(redisLock *utils.RedisLock) {
	atomic.StoreInt32(&syncInProgressFlag, 0)
	if redisLock != nil {
		_ = redisLock.Release(config.RedisCtx)
	}
}

func cloneJobStatus(st DapodikSyncJobStatus) *DapodikSyncJobStatus {
	cp := st
	if st.StartedAt != nil {
		t := *st.StartedAt
		cp.StartedAt = &t
	}
	if st.FinishedAt != nil {
		t := *st.FinishedAt
		cp.FinishedAt = &t
	}
	if st.Summary != nil {
		sumCopy := *st.Summary
		if st.Summary.Summary != nil {
			sumCopy.Summary = make(map[string]SyncCategoryStat, len(st.Summary.Summary))
			for k, v := range st.Summary.Summary {
				sumCopy.Summary[k] = v
			}
		}
		if st.Summary.Details != nil {
			sumCopy.Details = append([]string(nil), st.Summary.Details...)
		}
		cp.Summary = &sumCopy
	}
	return &cp
}

func saveDapodikSyncJobStatus(st DapodikSyncJobStatus) {
	st.UpdatedAt = time.Now()

	dapodikJobMu.Lock()
	if _, exists := dapodikJobs[st.JobID]; !exists {
		if len(dapodikJobOrder) >= maxStoredDapodikJobs {
			oldest := dapodikJobOrder[0]
			dapodikJobOrder = dapodikJobOrder[1:]
			delete(dapodikJobs, oldest)
		}
		dapodikJobOrder = append(dapodikJobOrder, st.JobID)
	}
	dapodikJobs[st.JobID] = *cloneJobStatus(st)
	dapodikLatestJob = cloneJobStatus(st)
	dapodikJobMu.Unlock()

	if config.RDB != nil {
		if raw, err := json.Marshal(st); err == nil {
			ctx, cancel := context.WithTimeout(config.RedisCtx, 2*time.Second)
			defer cancel()
			_ = config.RDB.Set(ctx, dapodikJobStatusPrefix+st.JobID, raw, dapodikJobStatusTTL).Err()
			_ = config.RDB.Set(ctx, dapodikLatestStatusKey, raw, dapodikJobStatusTTL).Err()
		}
	}
}

// GetDapodikSyncStatus retrieves the status of a specific Dapodik sync job (or the latest job
// if jobID is empty) from Redis first, falling back to in-memory status tracking.
func GetDapodikSyncStatus(jobID string) (*DapodikSyncJobStatus, bool) {
	jobID = strings.TrimSpace(jobID)

	if config.RDB != nil {
		key := dapodikLatestStatusKey
		if jobID != "" {
			key = dapodikJobStatusPrefix + jobID
		}
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
		raw, err := config.RDB.Get(ctx, key).Bytes()
		cancel()
		if err == nil && len(raw) > 0 {
			var st DapodikSyncJobStatus
			if uErr := json.Unmarshal(raw, &st); uErr == nil {
				return &st, true
			}
		}
	}

	dapodikJobMu.RLock()
	defer dapodikJobMu.RUnlock()

	if jobID != "" {
		if st, ok := dapodikJobs[jobID]; ok {
			return cloneJobStatus(st), true
		}
		return nil, false
	}

	if dapodikLatestJob != nil {
		return cloneJobStatus(*dapodikLatestJob), true
	}

	return &DapodikSyncJobStatus{
		Status:    "idle",
		UpdatedAt: time.Now(),
	}, false
}

// StartAsyncSync validates lock ownership synchronously and runs the Dapodik sync in a detached
// background goroutine so HTTP requests return 202 Accepted immediately without proxy timeouts.
func (s *DapodikService) StartAsyncSync(opts SyncOptions, updatedBy string) (*DapodikSyncJobStatus, error) {
	redisLock, err := acquireDapodikSyncLock()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	jobID := uuid.NewString()
	initial := DapodikSyncJobStatus{
		JobID:       jobID,
		Status:      "running",
		Stage:       "fetching",
		Message:     "Menarik data dari Web Service Dapodik...",
		StartedAt:   &now,
		UpdatedAt:   now,
		TriggeredBy: updatedBy,
		DryRun:      opts.DryRun,
	}
	saveDapodikSyncJobStatus(initial)

	go func() {
		defer releaseDapodikSyncLock(redisLock)
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[DapodikAsyncSync] Panic pada job %s: %v", jobID, r)
				fin := time.Now()
				failed := initial
				failed.Status = "failed"
				failed.Stage = "failed"
				failed.FinishedAt = &fin
				failed.Error = fmt.Sprintf("terjadi kesalahan internal saat sinkronisasi: %v", r)
				failed.Message = "Sinkronisasi gagal akibat kesalahan internal server"
				saveDapodikSyncJobStatus(failed)
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		current := initial
		onStage := func(stage, msg string) {
			current.Stage = stage
			current.Message = msg
			saveDapodikSyncJobStatus(current)
		}

		summary, syncErr := s.runSyncLocked(ctx, opts, updatedBy, onStage)
		fin := time.Now()
		current.FinishedAt = &fin
		current.Summary = summary

		if syncErr != nil {
			current.Status = "failed"
			current.Stage = "failed"
			current.Error = syncErr.Error()
			current.Message = "Sinkronisasi gagal: " + syncErr.Error()
		} else if summary != nil && summary.Status == "error" {
			current.Status = "failed"
			current.Stage = "done"
			if len(summary.Details) > 0 {
				current.Error = summary.Details[0]
			} else {
				current.Error = "Seluruh tahap sinkronisasi gagal"
			}
			current.Message = "Sinkronisasi selesai dengan kegagalan pada seluruh kategori"
		} else {
			current.Status = "completed"
			current.Stage = "done"
			if opts.DryRun {
				current.Message = "Simulasi sinkronisasi Dapodik selesai"
			} else if summary != nil && summary.Status == "partial" {
				current.Message = "Sinkronisasi selesai sebagian (periksa detail log)"
			} else {
				current.Message = "Sinkronisasi Dapodik berhasil diselesaikan"
			}
		}

		saveDapodikSyncJobStatus(current)
	}()

	return cloneJobStatus(initial), nil
}

func (s *DapodikService) SyncDataWithOptions(opts SyncOptions, updatedBy string) (*SyncSummary, error) {
	redisLock, err := acquireDapodikSyncLock()
	if err != nil {
		return nil, err
	}
	defer releaseDapodikSyncLock(redisLock)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	return s.runSyncLocked(ctx, opts, updatedBy, nil)
}

func (s *DapodikService) prefetchEndpoints(ctx context.Context, opts SyncOptions) map[string]prefetchedEndpoint {
	endpoints := make([]string, 0, 4)
	if opts.SyncGtk {
		endpoints = append(endpoints, "getGtk")
	}
	if opts.SyncRombel {
		endpoints = append(endpoints, "getRombonganBelajar")
	}
	if opts.SyncSiswa {
		endpoints = append(endpoints, "getPesertaDidik")
	}
	if opts.SyncPembelajaran {
		endpoints = append(endpoints, "getPembelajaran")
	}

	results := make([]prefetchedEndpoint, len(endpoints))
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func(idx int, endpoint string) {
			defer wg.Done()
			data, err := s.fetchWithContext(ctx, endpoint)
			results[idx] = prefetchedEndpoint{data: data, err: err}
		}(i, ep)
	}
	wg.Wait()

	out := make(map[string]prefetchedEndpoint, len(endpoints))
	for i, ep := range endpoints {
		out[ep] = results[i]
	}
	return out
}

func (s *DapodikService) runSyncLocked(
	ctx context.Context,
	opts SyncOptions,
	updatedBy string,
	onStage func(stage, message string),
) (*SyncSummary, error) {
	reportStage := func(stage, msg string) {
		if onStage != nil {
			onStage(stage, msg)
		}
	}

	startTime := time.Now()
	summary := &SyncSummary{
		Status:  "success",
		Summary: make(map[string]SyncCategoryStat),
		Details: make([]string, 0),
	}

	summary.Summary["gtk"] = SyncCategoryStat{}
	summary.Summary["rombel"] = SyncCategoryStat{}
	summary.Summary["siswa"] = SyncCategoryStat{}
	summary.Summary["mapel"] = SyncCategoryStat{}
	summary.Summary["penugasan"] = SyncCategoryStat{}

	db := config.DB
	if db != nil {
		db = db.WithContext(ctx)
	}

	// Pre-fetch all enabled Dapodik Web Service endpoints in parallel before applying
	// sequential FK-ordered database writes (GTK -> Rombel -> Siswa -> Pembelajaran).
	reportStage("fetching", "Menarik data dari Web Service Dapodik secara paralel...")
	prefetched := s.prefetchEndpoints(ctx, opts)

	// Pembersihan data mockup hanya berjalan jika diminta secara eksplisit (opt-in purge_mock: true)
	if opts.PurgeMock {
		reportStage("purge_mock", "Membersihkan data mockup uji coba...")
		if !opts.DryRun {
			if err := PurgeMockData(db); err != nil {
				log.Printf("Warning: Gagal membersihkan mock data: %v", err)
				summary.Details = append(summary.Details, fmt.Sprintf("Peringatan pembersihan mock data: %v", err))
			} else {
				summary.Details = append(summary.Details, "Pembersihan data mockup dan dummy pengujian berhasil dilakukan (data admin & manual tetap dijaga)")
			}
		} else {
			summary.Details = append(summary.Details, "[Mode Simulasi] Data mockup akan dibersihkan karena opsi purge_mock aktif")
		}
	}

	var hasError bool
	var hasSuccess bool

	// 1. SYNC GTK (GURU)
	if opts.SyncGtk {
		reportStage("gtk", "Menyinkronkan data Guru & PTK (GTK)...")
		pf := prefetched["getGtk"]
		stat, details, err := s.syncGTK(ctx, db, pf.data, pf.err, opts.DryRun, opts.PreserveManualOverrides)
		if err != nil {
			hasError = true
			log.Printf("Error syncing GTK: %v", err)
			summary.Details = append(summary.Details, fmt.Sprintf("Gagal sinkronisasi Guru (GTK): %v", err))
		} else {
			hasSuccess = true
			summary.Summary["gtk"] = stat
			summary.Details = append(summary.Details, details...)
		}
	}

	// 2. SYNC ROMBEL & WALI KELAS
	if opts.SyncRombel {
		reportStage("rombel", "Menyinkronkan data Rombongan Belajar & Wali Kelas...")
		pf := prefetched["getRombonganBelajar"]
		stat, details, err := s.syncRombel(db, pf.data, pf.err, opts.DryRun, opts.PreserveManualOverrides)
		if err != nil {
			hasError = true
			log.Printf("Error syncing Rombel: %v", err)
			summary.Details = append(summary.Details, fmt.Sprintf("Gagal sinkronisasi Rombel: %v", err))
		} else {
			hasSuccess = true
			summary.Summary["rombel"] = stat
			summary.Details = append(summary.Details, details...)
		}
	}

	// 3. SYNC PESERTA DIDIK (SISWA)
	if opts.SyncSiswa {
		reportStage("siswa", "Menyinkronkan data Peserta Didik (Siswa)...")
		pf := prefetched["getPesertaDidik"]
		stat, details, err := s.syncSiswa(db, pf.data, pf.err, opts.DryRun, opts.PreserveManualOverrides)
		if err != nil {
			hasError = true
			log.Printf("Error syncing Siswa: %v", err)
			summary.Details = append(summary.Details, fmt.Sprintf("Gagal sinkronisasi Siswa: %v", err))
		} else {
			hasSuccess = true
			summary.Summary["siswa"] = stat
			summary.Details = append(summary.Details, details...)
		}
	}

	// 4. SYNC PEMBELAJARAN (MAPEL + PENUGASAN GURU)
	if opts.SyncPembelajaran {
		reportStage("pembelajaran", "Menyinkronkan Mata Pelajaran & Penugasan Mengajar...")
		pf := prefetched["getPembelajaran"]
		mapelStat, penugasanStat, details, err := s.syncPembelajaran(db, pf.data, pf.err, opts.DryRun, opts.PreserveManualOverrides)
		if err != nil {
			hasError = true
			log.Printf("Error syncing Pembelajaran: %v", err)
			summary.Details = append(summary.Details, fmt.Sprintf("Gagal sinkronisasi Pembelajaran: %v", err))
		} else {
			hasSuccess = true
			summary.Summary["mapel"] = mapelStat
			summary.Summary["penugasan"] = penugasanStat
			summary.Details = append(summary.Details, details...)
		}
	}

	if hasError && !hasSuccess {
		summary.Status = "error"
	} else if hasError && hasSuccess {
		summary.Status = "partial"
	}

	summary.MockDataDetected = s.mockDataDetected.Load()
	summary.DurationMs = time.Since(startTime).Milliseconds()

	// Invalidate all master, dashboard, grade-progress, and user-auth caches centrally
	if !opts.DryRun {
		reportStage("finalizing", "Menyegarkan cache data master...")
		utils.InvalidateAllMasterCaches()
	}

	return summary, nil
}

func (s *DapodikService) syncGTK(ctx context.Context, db *gorm.DB, data []byte, fetchErr error, dryRun bool, preserveManual bool) (SyncCategoryStat, []string, error) {
	stat := SyncCategoryStat{}
	var details []string

	if fetchErr != nil {
		return stat, details, fetchErr
	}

	gtks, err := parseDapodikArray(data)
	if err != nil {
		return stat, details, err
	}

	// Pre-fetch existing users (check error to avoid corrupt diff on transient DB failure)
	var existingUsers []models.User
	if err := db.Find(&existingUsers).Error; err != nil {
		return stat, details, fmt.Errorf("gagal memuat data pengguna eksisting: %w", err)
	}
	userByDapodikID := make(map[string]*models.User, len(existingUsers))
	userByID := make(map[string]*models.User, len(existingUsers))
	userByEmail := make(map[string]*models.User, len(existingUsers))
	userByNip := make(map[string]*models.User, len(existingUsers))
	for i := range existingUsers {
		u := &existingUsers[i]
		userByID[u.ID] = u
		if u.DapodikID != "" {
			userByDapodikID[u.DapodikID] = u
		}
		if u.Email != "" {
			userByEmail[strings.ToLower(u.Email)] = u
		}
		if u.NipNik != "" {
			userByNip[u.NipNik] = u
		}
	}

	type newGtkJob struct {
		user models.User
		raw  string
	}
	var newUsers []newGtkJob
	var usersToUpdate []models.User
	updateIdxByID := make(map[string]int)

	now := time.Now()

	for _, g := range gtks {
		ptkID := strings.TrimSpace(extractDapodikField(g, "ptk_id"))
		nama := strings.TrimSpace(extractDapodikField(g, "nama"))
		nip := strings.TrimSpace(extractDapodikField(g, "nip"))
		nik := strings.TrimSpace(extractDapodikField(g, "nik"))
		email := strings.TrimSpace(extractDapodikField(g, "email"))
		hp := strings.TrimSpace(extractDapodikField(g, "no_hp"))

		if ptkID == "" || nama == "" {
			continue
		}

		nipNik := nip
		if nipNik == "" {
			nipNik = nik
		}

		hash := computeDataHash(ptkID, nama, email, hp, nipNik)

		// Check if user already exists (by dapodik_id, primary id, or non-empty nip_nik)
		existing, exists := userByDapodikID[ptkID]
		if !exists {
			existing, exists = userByID[ptkID]
		}
		if !exists && nipNik != "" {
			existing, exists = userByNip[nipNik]
		}

		if exists {
			if existing.IsManualOverride && preserveManual {
				stat.Skipped++
				details = append(details, fmt.Sprintf("Guru '%s' dilewati (data dikelola manual)", existing.Name))
				continue
			}
			if existing.DapodikDataHash == hash {
				stat.Skipped++
				continue
			}

			changes := []string{}
			if existing.Name != nama {
				changes = append(changes, fmt.Sprintf("Nama '%s' -> '%s'", existing.Name, nama))
				existing.Name = nama
			}
			if nipNik != "" && existing.NipNik != nipNik {
				if owner, taken := userByNip[nipNik]; !taken || owner.ID == existing.ID {
					changes = append(changes, fmt.Sprintf("NIP/NIK '%s' -> '%s'", existing.NipNik, nipNik))
					existing.NipNik = nipNik
					userByNip[nipNik] = existing
				}
			}
			if hp != "" && existing.Phone != hp {
				changes = append(changes, "No HP diperbarui")
				existing.Phone = hp
			}
			existing.DapodikDataHash = hash
			existing.DapodikLastSyncedAt = &now
			existing.UpdatedAt = now

			if idx, dup := updateIdxByID[existing.ID]; dup {
				usersToUpdate[idx] = *existing
			} else {
				updateIdxByID[existing.ID] = len(usersToUpdate)
				usersToUpdate = append(usersToUpdate, *existing)
				stat.Updated++
				details = append(details, fmt.Sprintf("Guru '%s' diperbarui (%s)", nama, strings.Join(changes, ", ")))
			}
		} else {
			// New user
			if email == "" || !strings.Contains(email, "@") {
				cleanName := strings.ToLower(strings.ReplaceAll(nama, " ", "."))
				email = fmt.Sprintf("%s@smk.sch.id", cleanName)
			}
			baseEmail := email
			counter := 1
			for {
				if _, ok := userByEmail[strings.ToLower(email)]; !ok {
					break
				}
				parts := strings.SplitN(baseEmail, "@", 2)
				if len(parts) == 2 && parts[1] != "" {
					email = fmt.Sprintf("%s%d@%s", parts[0], counter, parts[1])
				} else {
					email = fmt.Sprintf("%s%d@smk.sch.id", parts[0], counter)
				}
				counter++
			}

			rawPassword := nipNik
			if rawPassword == "" {
				rawPassword = "guru" + ptkID
			}

			newUser := models.User{
				ID:                  ptkID,
				Name:                nama,
				Email:               email,
				Role:                models.RoleGuru,
				NipNik:              nipNik,
				Phone:               hp,
				DapodikID:           ptkID,
				DapodikDataHash:     hash,
				DapodikLastSyncedAt: &now,
				IsInitialPassword:   true,
				IsActive:            true,
				CreatedAt:           now,
				UpdatedAt:           now,
			}

			userByEmail[strings.ToLower(email)] = &newUser
			if nipNik != "" {
				userByNip[nipNik] = &newUser
			}
			userByDapodikID[ptkID] = &newUser
			userByID[ptkID] = &newUser

			newUsers = append(newUsers, newGtkJob{user: newUser, raw: rawPassword})
			stat.Created++
			details = append(details, fmt.Sprintf("Guru '%s' ditambahkan", nama))
		}
	}

	if dryRun {
		return stat, details, nil
	}

	// Bounded parallel bcrypt hashing for new users (leave headroom for concurrent HTTP traffic)
	if len(newUsers) > 0 {
		numWorkers := runtime.NumCPU() / 2
		if numWorkers < 1 {
			numWorkers = 1
		}
		if numWorkers > 4 {
			numWorkers = 4
		}
		hashChan := make(chan int, len(newUsers))
		var wg sync.WaitGroup

		for i := 0; i < len(newUsers); i++ {
			hashChan <- i
		}
		close(hashChan)

		for w := 0; w < numWorkers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range hashChan {
					h, err := utils.BcryptHash(ctx, []byte(newUsers[idx].raw), bcrypt.DefaultCost)
					if err == nil {
						newUsers[idx].user.PasswordHash = string(h)
					} else {
						newUsers[idx].user.PasswordHash = "unusable_password_hash"
					}
				}
			}()
		}
		wg.Wait()
	}

	// Batch insert & update in transaction using map payloads so empty nip_nik persists as NULL
	err = db.Transaction(func(tx *gorm.DB) error {
		if len(newUsers) > 0 {
			rows := make([]map[string]interface{}, 0, len(newUsers))
			for i := range newUsers {
				u := newUsers[i].user
				rows = append(rows, map[string]interface{}{
					"id":                     u.ID,
					"name":                   u.Name,
					"email":                  u.Email,
					"password_hash":          u.PasswordHash,
					"role":                   u.Role,
					"nip_nik":                utils.NullableString(u.NipNik),
					"phone":                  u.Phone,
					"dapodik_id":             u.DapodikID,
					"dapodik_data_hash":      u.DapodikDataHash,
					"dapodik_last_synced_at": u.DapodikLastSyncedAt,
					"is_initial_password":    u.IsInitialPassword,
					"is_manual_override":     u.IsManualOverride,
					"is_active":              u.IsActive,
					"created_at":             u.CreatedAt,
					"updated_at":             u.UpdatedAt,
				})
			}
			if err := tx.Model(&models.User{}).
				Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}

		if len(usersToUpdate) > 0 {
			rows := make([]map[string]interface{}, 0, len(usersToUpdate))
			for _, u := range usersToUpdate {
				rows = append(rows, map[string]interface{}{
					"id":                     u.ID,
					"name":                   u.Name,
					"email":                  u.Email,
					"password_hash":          u.PasswordHash,
					"role":                   u.Role,
					"nip_nik":                utils.NullableString(u.NipNik),
					"phone":                  u.Phone,
					"dapodik_data_hash":      u.DapodikDataHash,
					"dapodik_last_synced_at": u.DapodikLastSyncedAt,
					"updated_at":             u.UpdatedAt,
				})
			}
			if err := tx.Model(&models.User{}).Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"name", "nip_nik", "phone", "dapodik_data_hash", "dapodik_last_synced_at", "updated_at",
				}),
			}).CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}

		return nil
	})

	return stat, details, err
}

func (s *DapodikService) syncRombel(db *gorm.DB, data []byte, fetchErr error, dryRun bool, preserveManual bool) (SyncCategoryStat, []string, error) {
	stat := SyncCategoryStat{}
	var details []string

	if fetchErr != nil {
		return stat, details, fetchErr
	}

	rombels, err := parseDapodikArray(data)
	if err != nil {
		return stat, details, err
	}

	var existingRombels []models.Rombel
	if err := db.Find(&existingRombels).Error; err != nil {
		return stat, details, fmt.Errorf("gagal memuat rombel eksisting: %w", err)
	}
	rombelByID := make(map[string]*models.Rombel, len(existingRombels))
	for i := range existingRombels {
		rombelByID[existingRombels[i].ID] = &existingRombels[i]
	}

	// Pre-load valid user IDs so missing/empty ptk_id stores NULL instead of violating FK
	var existingUserIDs []string
	if err := db.Model(&models.User{}).Pluck("id", &existingUserIDs).Error; err != nil {
		return stat, details, fmt.Errorf("gagal memuat referensi guru: %w", err)
	}
	validUserIDs := make(map[string]bool, len(existingUserIDs))
	for _, uid := range existingUserIDs {
		validUserIDs[uid] = true
	}

	var toCreate []models.Rombel
	var toUpdate []models.Rombel
	updateIdxByID := make(map[string]int)
	now := time.Now()

	for _, r := range rombels {
		rombelID := strings.TrimSpace(extractDapodikField(r, "rombongan_belajar_id"))
		nama := strings.TrimSpace(extractDapodikField(r, "nama"))
		ptkID := strings.TrimSpace(extractDapodikField(r, "ptk_id")) // wali kelas
		if ptkID != "" && !validUserIDs[ptkID] {
			ptkID = ""
		}

		var tingkat int
		if t, ok := r["tingkat_pendidikan_id"].(float64); ok {
			tingkat = int(t)
		} else if tStr, ok := r["tingkat_pendidikan_id"].(string); ok {
			tingkat, _ = strconv.Atoi(tStr)
		}
		if tingkat == 0 {
			tingkat = parseTingkatFromName(nama)
		}

		if rombelID == "" || nama == "" {
			continue
		}

		jenisRombelCode := strings.TrimSpace(extractDapodikField(r, "jenis_rombel"))
		jenisRombelStr := strings.ToLower(strings.TrimSpace(extractDapodikField(r, "jenis_rombel_str")))
		isEkskul := jenisRombelCode == "51" || strings.Contains(jenisRombelStr, "ekstra") || tingkat == 0
		jenisRombel := "reguler"
		if isEkskul {
			jenisRombel = "ekskul"
		} else if jenisRombelCode != "" {
			jenisRombel = jenisRombelCode
		}

		hash := computeDataHash(rombelID, nama, strconv.Itoa(tingkat), ptkID, jenisRombel, strconv.FormatBool(isEkskul))

		if existing, exists := rombelByID[rombelID]; exists {
			if existing.IsManualOverride && preserveManual {
				stat.Skipped++
				details = append(details, fmt.Sprintf("Rombel '%s' dilewati (Wali Kelas/Data dikelola manual)", existing.Name))
				continue
			}
			if existing.DapodikDataHash == hash {
				stat.Skipped++
				continue
			}

			changes := []string{}
			if existing.Name != nama {
				changes = append(changes, fmt.Sprintf("Nama '%s' -> '%s'", existing.Name, nama))
				existing.Name = nama
			}
			if existing.WaliKelasID != ptkID {
				changes = append(changes, "Wali Kelas diperbarui")
				existing.WaliKelasID = ptkID
			}
			if existing.Tingkat != tingkat {
				existing.Tingkat = tingkat
			}
			existing.JenisRombel = jenisRombel
			existing.IsEkskul = isEkskul
			existing.DapodikDataHash = hash
			existing.UpdatedAt = now

			if idx, dup := updateIdxByID[existing.ID]; dup {
				toUpdate[idx] = *existing
			} else {
				updateIdxByID[existing.ID] = len(toUpdate)
				toUpdate = append(toUpdate, *existing)
				stat.Updated++
				details = append(details, fmt.Sprintf("Rombel '%s' diperbarui (%s)", nama, strings.Join(changes, ", ")))
			}
		} else {
			newRombel := models.Rombel{
				ID:              rombelID,
				Name:            nama,
				Tingkat:         tingkat,
				JenisRombel:     jenisRombel,
				IsEkskul:        isEkskul,
				WaliKelasID:     ptkID,
				DapodikDataHash: hash,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			rombelByID[rombelID] = &newRombel
			toCreate = append(toCreate, newRombel)
			stat.Created++
			details = append(details, fmt.Sprintf("Rombel '%s' ditambahkan", nama))
		}
	}

	if dryRun {
		return stat, details, nil
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if len(toCreate) > 0 {
			rows := make([]map[string]interface{}, 0, len(toCreate))
			for _, rm := range toCreate {
				rows = append(rows, map[string]interface{}{
					"id":                 rm.ID,
					"name":               rm.Name,
					"tingkat":            rm.Tingkat,
					"jenis_rombel":       rm.JenisRombel,
					"is_ekskul":          rm.IsEkskul,
					"wali_kelas_id":      utils.NullableString(rm.WaliKelasID),
					"dapodik_data_hash":  rm.DapodikDataHash,
					"is_manual_override": rm.IsManualOverride,
					"created_at":         rm.CreatedAt,
					"updated_at":         rm.UpdatedAt,
				})
			}
			if err := tx.Model(&models.Rombel{}).
				Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}
		if len(toUpdate) > 0 {
			rows := make([]map[string]interface{}, 0, len(toUpdate))
			for _, rm := range toUpdate {
				rows = append(rows, map[string]interface{}{
					"id":                rm.ID,
					"name":              rm.Name,
					"tingkat":           rm.Tingkat,
					"jenis_rombel":      rm.JenisRombel,
					"is_ekskul":         rm.IsEkskul,
					"wali_kelas_id":     utils.NullableString(rm.WaliKelasID),
					"dapodik_data_hash": rm.DapodikDataHash,
					"updated_at":        rm.UpdatedAt,
				})
			}
			if err := tx.Model(&models.Rombel{}).Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"name", "tingkat", "jenis_rombel", "is_ekskul", "wali_kelas_id", "dapodik_data_hash", "updated_at",
				}),
			}).CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return stat, details, err
}

func (s *DapodikService) syncSiswa(db *gorm.DB, data []byte, fetchErr error, dryRun bool, preserveManual bool) (SyncCategoryStat, []string, error) {
	stat := SyncCategoryStat{}
	var details []string

	if fetchErr != nil {
		return stat, details, fetchErr
	}

	pds, err := parseDapodikArray(data)
	if err != nil {
		return stat, details, err
	}

	var existingStudents []models.Student
	if err := db.Find(&existingStudents).Error; err != nil {
		return stat, details, fmt.Errorf("gagal memuat siswa eksisting: %w", err)
	}
	studentByID := make(map[string]*models.Student, len(existingStudents))
	for i := range existingStudents {
		studentByID[existingStudents[i].ID] = &existingStudents[i]
	}

	// Pre-load valid rombel IDs so missing/empty rombongan_belajar_id stores NULL instead of violating FK
	var existingRombelIDs []string
	if err := db.Model(&models.Rombel{}).Pluck("id", &existingRombelIDs).Error; err != nil {
		return stat, details, fmt.Errorf("gagal memuat referensi rombel: %w", err)
	}
	validRombelIDs := make(map[string]bool, len(existingRombelIDs))
	for _, rid := range existingRombelIDs {
		validRombelIDs[rid] = true
	}

	var toCreate []models.Student
	var toUpdate []models.Student
	updateIdxByID := make(map[string]int)
	now := time.Now()

	for _, p := range pds {
		pdID := extractDapodikField(p, "peserta_didik_id")
		nama := extractDapodikField(p, "nama")
		nisn := extractDapodikField(p, "nisn")
		// Dapodik WebService getPesertaDidik exposes NIS under "nipd" (fallback to "nis"/"nomor_induk")
		nis := extractDapodikField(p, "nipd", "nis", "nomor_induk")
		rombelID := extractDapodikField(p, "rombongan_belajar_id")
		if rombelID != "" && !validRombelIDs[rombelID] {
			rombelID = ""
		}
		jk := extractDapodikField(p, "jenis_kelamin")
		tempatLahir := extractDapodikField(p, "tempat_lahir")
		tglLahir := extractDapodikField(p, "tanggal_lahir", "tgl_lahir")

		if pdID == "" || nama == "" {
			continue
		}

		hash := computeDataHash(pdID, nama, nisn, nis, rombelID, jk, tglLahir)

		if existing, exists := studentByID[pdID]; exists {
			if existing.IsManualOverride && preserveManual {
				stat.Skipped++
				details = append(details, fmt.Sprintf("Siswa '%s' dilewati (identitas/kelas dikelola manual)", existing.Name))
				continue
			}
			if existing.DapodikDataHash == hash {
				stat.Skipped++
				continue
			}

			changes := []string{}
			if existing.Name != nama {
				changes = append(changes, fmt.Sprintf("Nama '%s' -> '%s'", existing.Name, nama))
				existing.Name = nama
			}
			if existing.RombelID != rombelID {
				changes = append(changes, "Pindah Rombel")
				existing.RombelID = rombelID
			}
			if existing.Nisn != nisn {
				changes = append(changes, fmt.Sprintf("NISN '%s' -> '%s'", existing.Nisn, nisn))
				existing.Nisn = nisn
			}
			if existing.Nis != nis {
				changes = append(changes, fmt.Sprintf("NIS '%s' -> '%s'", existing.Nis, nis))
				existing.Nis = nis
			}
			existing.JenisKelamin = jk
			existing.TanggalLahir = tglLahir
			existing.TempatLahir = tempatLahir
			existing.DapodikDataHash = hash
			existing.DapodikLastSyncedAt = &now
			existing.UpdatedAt = now

			if idx, dup := updateIdxByID[existing.ID]; dup {
				toUpdate[idx] = *existing
			} else {
				updateIdxByID[existing.ID] = len(toUpdate)
				toUpdate = append(toUpdate, *existing)
				stat.Updated++
				if len(changes) > 0 {
					details = append(details, fmt.Sprintf("Siswa '%s' diperbarui (%s)", nama, strings.Join(changes, ", ")))
				} else {
					details = append(details, fmt.Sprintf("Siswa '%s' diperbarui (sinkronisasi metadata)", nama))
				}
			}
		} else {
			newStudent := models.Student{
				ID:                  pdID,
				Name:                nama,
				Nisn:                nisn,
				Nis:                 nis,
				RombelID:            rombelID,
				JenisKelamin:        jk,
				TempatLahir:         tempatLahir,
				TanggalLahir:        tglLahir,
				DapodikID:           pdID,
				DapodikDataHash:     hash,
				DapodikLastSyncedAt: &now,
				IsActive:            true,
				CreatedAt:           now,
				UpdatedAt:           now,
			}
			studentByID[pdID] = &newStudent
			toCreate = append(toCreate, newStudent)
			stat.Created++
			details = append(details, fmt.Sprintf("Siswa '%s' ditambahkan ke rombel", nama))
		}
	}

	if dryRun {
		return stat, details, nil
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if len(toCreate) > 0 {
			rows := make([]map[string]interface{}, 0, len(toCreate))
			for _, st := range toCreate {
				rows = append(rows, map[string]interface{}{
					"id":                     st.ID,
					"name":                   st.Name,
					"nisn":                   st.Nisn,
					"nis":                    st.Nis,
					"rombel_id":              utils.NullableString(st.RombelID),
					"jenis_kelamin":          st.JenisKelamin,
					"tempat_lahir":           st.TempatLahir,
					"tanggal_lahir":          st.TanggalLahir,
					"dapodik_id":             st.DapodikID,
					"dapodik_data_hash":      st.DapodikDataHash,
					"dapodik_last_synced_at": st.DapodikLastSyncedAt,
					"is_manual_override":     st.IsManualOverride,
					"is_active":              st.IsActive,
					"created_at":             st.CreatedAt,
					"updated_at":             st.UpdatedAt,
				})
			}
			if err := tx.Model(&models.Student{}).
				Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}
		if len(toUpdate) > 0 {
			rows := make([]map[string]interface{}, 0, len(toUpdate))
			for _, st := range toUpdate {
				rows = append(rows, map[string]interface{}{
					"id":                     st.ID,
					"name":                   st.Name,
					"rombel_id":              utils.NullableString(st.RombelID),
					"nisn":                   st.Nisn,
					"nis":                    st.Nis,
					"jenis_kelamin":          st.JenisKelamin,
					"tanggal_lahir":          st.TanggalLahir,
					"tempat_lahir":           st.TempatLahir,
					"dapodik_data_hash":      st.DapodikDataHash,
					"dapodik_last_synced_at": st.DapodikLastSyncedAt,
					"updated_at":             st.UpdatedAt,
				})
			}
			if err := tx.Model(&models.Student{}).Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"name", "rombel_id", "nisn", "nis", "jenis_kelamin",
					"tanggal_lahir", "tempat_lahir", "dapodik_data_hash",
					"dapodik_last_synced_at", "updated_at",
				}),
			}).CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})

	return stat, details, err
}

func (s *DapodikService) syncPembelajaran(db *gorm.DB, data []byte, fetchErr error, dryRun bool, preserveManual bool) (SyncCategoryStat, SyncCategoryStat, []string, error) {
	mapelStat := SyncCategoryStat{}
	penugasanStat := SyncCategoryStat{}
	var details []string

	if fetchErr != nil {
		log.Printf("Info: Endpoint getPembelajaran dilewati: %v", fetchErr)
		details = append(details, "Endpoint getPembelajaran tidak tersedia pada server Dapodik (sinkronisasi mapel & penugasan dilewati)")
		return mapelStat, penugasanStat, details, nil
	}

	pembelajarans, err := parseDapodikArray(data)
	if err != nil {
		return mapelStat, penugasanStat, details, err
	}

	// 1. Process Unique Subjects
	var existingSubjects []models.Subject
	if err := db.Find(&existingSubjects).Error; err != nil {
		return mapelStat, penugasanStat, details, fmt.Errorf("gagal memuat mata pelajaran eksisting: %w", err)
	}
	subjectByMapelID := make(map[int]*models.Subject, len(existingSubjects))
	for i := range existingSubjects {
		if existingSubjects[i].DapodikMapelID > 0 {
			subjectByMapelID[existingSubjects[i].DapodikMapelID] = &existingSubjects[i]
		}
	}

	var subjectsToCreate []models.Subject
	var subjectsToUpdate []models.Subject
	updateSubIdxByID := make(map[string]int)
	now := time.Now()

	for _, p := range pembelajarans {
		var mapelID int
		if m, ok := p["mata_pelajaran_id"].(float64); ok {
			mapelID = int(m)
		} else if mStr, ok := p["mata_pelajaran_id"].(string); ok {
			mapelID, _ = strconv.Atoi(mStr)
		}

		namaMapel, _ := p["nama_mata_pelajaran"].(string)
		if namaMapel == "" {
			namaMapel, _ = p["nama"].(string)
		}
		if mapelID == 0 || namaMapel == "" {
			continue
		}

		kelompok, _ := p["status_di_kurikulum"].(string)
		hash := computeDataHash(strconv.Itoa(mapelID), namaMapel, kelompok)

		if existing, exists := subjectByMapelID[mapelID]; exists {
			// Smart Sync: Protect manual overrides
			if preserveManual && existing.IsManualOverride {
				mapelStat.Skipped++
				continue
			}
			if existing.DapodikDataHash == hash {
				mapelStat.Skipped++
				continue
			}
			existing.Nama = namaMapel
			existing.Kelompok = kelompok
			existing.DapodikDataHash = hash
			existing.UpdatedAt = now
			if idx, dup := updateSubIdxByID[existing.ID]; dup {
				subjectsToUpdate[idx] = *existing
			} else {
				updateSubIdxByID[existing.ID] = len(subjectsToUpdate)
				subjectsToUpdate = append(subjectsToUpdate, *existing)
				mapelStat.Updated++
				details = append(details, fmt.Sprintf("Mata Pelajaran '%s' diperbarui", namaMapel))
			}
		} else {
			newSub := models.Subject{
				ID:              uuid.NewString(),
				DapodikMapelID:  mapelID,
				Nama:            namaMapel,
				Kelompok:        kelompok,
				DapodikDataHash: hash,
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			subjectByMapelID[mapelID] = &newSub
			subjectsToCreate = append(subjectsToCreate, newSub)
			mapelStat.Created++
			details = append(details, fmt.Sprintf("Mata Pelajaran '%s' ditambahkan", namaMapel))
		}
	}

	if !dryRun {
		if err := db.Transaction(func(tx *gorm.DB) error {
			if len(subjectsToCreate) > 0 {
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(subjectsToCreate, 100).Error; err != nil {
					return err
				}
			}
			if len(subjectsToUpdate) > 0 {
				if err := tx.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: "id"}},
					DoUpdates: clause.AssignmentColumns([]string{
						"nama", "kelompok", "dapodik_data_hash", "updated_at",
					}),
				}).CreateInBatches(subjectsToUpdate, 100).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return mapelStat, penugasanStat, details, fmt.Errorf("gagal menyimpan sinkronisasi mata pelajaran: %w", err)
		}
	}

	// Reload subjects map to have valid IDs
	var allSubjects []models.Subject
	if err := db.Find(&allSubjects).Error; err != nil {
		return mapelStat, penugasanStat, details, fmt.Errorf("gagal memuat ulang daftar mata pelajaran: %w", err)
	}
	mapelIdToSubjectID := make(map[int]string, len(allSubjects))
	for _, s := range allSubjects {
		if s.DapodikMapelID > 0 {
			mapelIdToSubjectID[s.DapodikMapelID] = s.ID
		}
	}

	// Load valid guru and rombel IDs so missing FK references are skipped cleanly
	var validUserIDList, validRombelIDList []string
	if err := db.Model(&models.User{}).Pluck("id", &validUserIDList).Error; err != nil {
		return mapelStat, penugasanStat, details, fmt.Errorf("gagal memuat referensi guru penugasan: %w", err)
	}
	if err := db.Model(&models.Rombel{}).Pluck("id", &validRombelIDList).Error; err != nil {
		return mapelStat, penugasanStat, details, fmt.Errorf("gagal memuat referensi rombel penugasan: %w", err)
	}
	validUsers := make(map[string]bool, len(validUserIDList))
	for _, id := range validUserIDList {
		validUsers[id] = true
	}
	validRombels := make(map[string]bool, len(validRombelIDList))
	for _, id := range validRombelIDList {
		validRombels[id] = true
	}

	// 2. Process Teaching Assignments
	var existingAssignments []models.TeachingAssignment
	if err := db.Find(&existingAssignments).Error; err != nil {
		return mapelStat, penugasanStat, details, fmt.Errorf("gagal memuat penugasan eksisting: %w", err)
	}
	assignmentKey := func(guruID, subjectID, rombelID, semID string) string {
		semNorm := strings.TrimSpace(semID)
		if semNorm == "" {
			semNorm = "GENERAL"
		}
		return fmt.Sprintf("%s_%s_%s_%s", guruID, subjectID, rombelID, semNorm)
	}
	assignmentByKey := make(map[string]*models.TeachingAssignment, len(existingAssignments))
	for i := range existingAssignments {
		a := &existingAssignments[i]
		assignmentByKey[assignmentKey(a.GuruID, a.SubjectID, a.RombelID, a.SemesterID)] = a
	}

	var assignmentsToCreate []models.TeachingAssignment
	var assignmentsToUpdate []models.TeachingAssignment
	updateAssignIdxByID := make(map[string]int)

	for _, p := range pembelajarans {
		pembelajaranID := strings.TrimSpace(extractDapodikField(p, "pembelajaran_id"))
		ptkID := strings.TrimSpace(extractDapodikField(p, "ptk_id"))
		rombelID := strings.TrimSpace(extractDapodikField(p, "rombongan_belajar_id"))

		var mapelID int
		if m, ok := p["mata_pelajaran_id"].(float64); ok {
			mapelID = int(m)
		} else if mStr, ok := p["mata_pelajaran_id"].(string); ok {
			mapelID, _ = strconv.Atoi(mStr)
		}

		var jam int
		if j, ok := p["jam_mengajar_per_minggu"].(float64); ok {
			jam = int(j)
		}

		subjectID := mapelIdToSubjectID[mapelID]
		if ptkID == "" || rombelID == "" || subjectID == "" {
			continue
		}
		if !validUsers[ptkID] || !validRombels[rombelID] {
			continue
		}

		key := assignmentKey(ptkID, subjectID, rombelID, "")
		hash := computeDataHash(pembelajaranID, ptkID, subjectID, rombelID, strconv.Itoa(jam))

		if existing, exists := assignmentByKey[key]; exists {
			if existing.IsManualOverride && preserveManual {
				penugasanStat.Skipped++
				continue
			}
			if existing.DapodikDataHash == hash {
				penugasanStat.Skipped++
				continue
			}
			existing.JamPerMinggu = jam
			existing.DapodikPembelajaranID = pembelajaranID
			existing.DapodikDataHash = hash
			existing.UpdatedAt = now
			if idx, dup := updateAssignIdxByID[existing.ID]; dup {
				assignmentsToUpdate[idx] = *existing
			} else {
				updateAssignIdxByID[existing.ID] = len(assignmentsToUpdate)
				assignmentsToUpdate = append(assignmentsToUpdate, *existing)
				penugasanStat.Updated++
			}
		} else {
			newAssign := models.TeachingAssignment{
				ID:                    uuid.NewString(),
				GuruID:                ptkID,
				SubjectID:             subjectID,
				RombelID:              rombelID,
				DapodikPembelajaranID: pembelajaranID,
				JamPerMinggu:          jam,
				DapodikDataHash:       hash,
				CreatedAt:             now,
				UpdatedAt:             now,
			}
			assignmentByKey[key] = &newAssign
			assignmentsToCreate = append(assignmentsToCreate, newAssign)
			penugasanStat.Created++
		}
	}

	if dryRun {
		return mapelStat, penugasanStat, details, nil
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if len(assignmentsToCreate) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(assignmentsToCreate, 100).Error; err != nil {
				return err
			}
		}
		if len(assignmentsToUpdate) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"jam_per_minggu", "dapodik_pembelajaran_id", "dapodik_data_hash", "updated_at",
				}),
			}).CreateInBatches(assignmentsToUpdate, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})

	if len(assignmentsToCreate) > 0 {
		details = append(details, fmt.Sprintf("%d penugasan guru-mapel-rombel ditambahkan", len(assignmentsToCreate)))
	}

	return mapelStat, penugasanStat, details, err
}

func parseTingkatFromName(name string) int {
	clean := strings.ToUpper(strings.TrimSpace(name))
	if strings.HasPrefix(clean, "XII ") || strings.HasPrefix(clean, "12 ") || strings.Contains(clean, "XII-") || strings.Contains(clean, "XII ") {
		return 12
	}
	if strings.HasPrefix(clean, "XI ") || strings.HasPrefix(clean, "11 ") || strings.Contains(clean, "XI-") || strings.Contains(clean, "XI ") {
		return 11
	}
	if strings.HasPrefix(clean, "X ") || strings.HasPrefix(clean, "10 ") || strings.Contains(clean, "X-") || strings.Contains(clean, "X ") {
		return 10
	}
	return 10
}

func (s *DapodikService) getMockData(endpoint string) ([]byte, error) {
	switch endpoint {
	case "getSekolah":
		sekolah := map[string]interface{}{
			"sekolah_id": "sekolah-smk-alazhar",
			"nama":       "SMK Al-Azhar Sempu",
			"npsn":       s.NPSN,
		}
		return json.Marshal(sekolah)

	case "getGtk":
		gtks := []map[string]interface{}{
			{
				"ptk_id": "guru-1",
				"nama":   "Pak Ahmad Fauzi, S.Pd.",
				"nip":    "198001012005011001",
				"nik":    "3578010101800001",
				"no_hp":  "081234567890",
				"email":  "ahmad.fauzi@smk.sch.id",
			},
			{
				"ptk_id": "guru-2",
				"nama":   "Bu Siti Nurhaliza, M.Kom.",
				"nip":    "198205022008012002",
				"nik":    "3578010205820002",
				"no_hp":  "081234567891",
				"email":  "siti.nurhaliza@smk.sch.id",
			},
			{
				"ptk_id": "guru-3",
				"nama":   "Pak Budi Santoso, S.T.",
				"nip":    "197812122003011003",
				"nik":    "3578011212780003",
				"no_hp":  "081234567892",
				"email":  "budi.santoso@smk.sch.id",
			},
			{
				"ptk_id": "guru-4",
				"nama":   "Ferdian Nada, S.Kom.",
				"nip":    "199005152019011004",
				"nik":    "3578011505900004",
				"no_hp":  "081234567893",
				"email":  "ferdian.nada@smk.sch.id",
			},
		}
		return json.Marshal(gtks)

	case "getRombonganBelajar":
		rombels := []map[string]interface{}{
			{
				"rombongan_belajar_id":  "rombel-x-rpl-1",
				"nama":                  "X RPL 1",
				"ptk_id":                "guru-3",
				"tingkat_pendidikan_id": 10,
			},
			{
				"rombongan_belajar_id":  "rombel-xi-rpl-1",
				"nama":                  "XI RPL 1",
				"ptk_id":                "guru-1",
				"tingkat_pendidikan_id": 11,
			},
			{
				"rombongan_belajar_id":  "rombel-xii-rpl-1",
				"nama":                  "XII RPL 1",
				"ptk_id":                "guru-2",
				"tingkat_pendidikan_id": 12,
			},
		}
		return json.Marshal(rombels)

	case "getPesertaDidik":
		pds := []map[string]interface{}{
			{
				"peserta_didik_id":     "siswa-1",
				"nama":                 "Rina Sari",
				"nisn":                 "0051234561",
				"nis":                  "2223101",
				"jenis_kelamin":        "P",
				"tempat_lahir":         "Banyuwangi",
				"tanggal_lahir":        "2007-04-12",
				"rombongan_belajar_id": "rombel-xi-rpl-1",
			},
			{
				"peserta_didik_id":     "siswa-2",
				"nama":                 "Budi Pratama",
				"nisn":                 "0051234562",
				"nis":                  "2223102",
				"jenis_kelamin":        "L",
				"tempat_lahir":         "Jember",
				"tanggal_lahir":        "2007-06-20",
				"rombongan_belajar_id": "rombel-xi-rpl-1",
			},
			{
				"peserta_didik_id":     "siswa-3",
				"nama":                 "Dewi Anggraeni",
				"nisn":                 "0051234563",
				"nis":                  "2223103",
				"jenis_kelamin":        "P",
				"tempat_lahir":         "Banyuwangi",
				"tanggal_lahir":        "2007-08-15",
				"rombongan_belajar_id": "rombel-xi-rpl-1",
			},
			{
				"peserta_didik_id":     "siswa-4",
				"nama":                 "Andi Setiawan",
				"nisn":                 "0051234564",
				"nis":                  "2223104",
				"jenis_kelamin":        "L",
				"tempat_lahir":         "Banyuwangi",
				"tanggal_lahir":        "2006-11-05",
				"rombongan_belajar_id": "rombel-xii-rpl-1",
			},
			{
				"peserta_didik_id":     "siswa-5",
				"nama":                 "Fitri Handayani",
				"nisn":                 "0051234565",
				"nis":                  "2223105",
				"jenis_kelamin":        "P",
				"tempat_lahir":         "Surabaya",
				"tanggal_lahir":        "2006-03-25",
				"rombongan_belajar_id": "rombel-xii-rpl-1",
			},
			{
				"peserta_didik_id":     "siswa-6",
				"nama":                 "Dimas Arya",
				"nisn":                 "0051234566",
				"nis":                  "2324101",
				"jenis_kelamin":        "L",
				"tempat_lahir":         "Banyuwangi",
				"tanggal_lahir":        "2008-01-10",
				"rombongan_belajar_id": "rombel-x-rpl-1",
			},
		}
		return json.Marshal(pds)

	case "getPembelajaran":
		pemb := []map[string]interface{}{
			{
				"pembelajaran_id":         "pemb-1",
				"rombongan_belajar_id":    "rombel-xi-rpl-1",
				"ptk_id":                  "guru-1",
				"mata_pelajaran_id":       101,
				"nama_mata_pelajaran":     "Pendidikan Agama Islam",
				"status_di_kurikulum":     "A",
				"jam_mengajar_per_minggu": 3,
			},
			{
				"pembelajaran_id":         "pemb-2",
				"rombongan_belajar_id":    "rombel-xi-rpl-1",
				"ptk_id":                  "guru-2",
				"mata_pelajaran_id":       102,
				"nama_mata_pelajaran":     "Bahasa Indonesia",
				"status_di_kurikulum":     "A",
				"jam_mengajar_per_minggu": 3,
			},
			{
				"pembelajaran_id":         "pemb-3",
				"rombongan_belajar_id":    "rombel-xi-rpl-1",
				"ptk_id":                  "guru-4",
				"mata_pelajaran_id":       201,
				"nama_mata_pelajaran":     "Pemrograman Web dan Perangkat Bergerak",
				"status_di_kurikulum":     "B",
				"jam_mengajar_per_minggu": 6,
			},
			{
				"pembelajaran_id":         "pemb-4",
				"rombongan_belajar_id":    "rombel-xi-rpl-1",
				"ptk_id":                  "guru-3",
				"mata_pelajaran_id":       202,
				"nama_mata_pelajaran":     "Basis Data",
				"status_di_kurikulum":     "B",
				"jam_mengajar_per_minggu": 4,
			},
			{
				"pembelajaran_id":         "pemb-5",
				"rombongan_belajar_id":    "rombel-xii-rpl-1",
				"ptk_id":                  "guru-4",
				"mata_pelajaran_id":       201,
				"nama_mata_pelajaran":     "Pemrograman Web dan Perangkat Bergerak",
				"status_di_kurikulum":     "B",
				"jam_mengajar_per_minggu": 6,
			},
		}
		return json.Marshal(pemb)
	}

	return nil, fmt.Errorf("unknown endpoint %s", endpoint)
}
