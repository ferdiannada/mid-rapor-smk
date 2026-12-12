package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseDapodikArray_SinglePass(t *testing.T) {
	t.Run("direct array", func(t *testing.T) {
		rows, err := parseDapodikArray([]byte(`[{"ptk_id":"1","nama":"Budi"},{"ptk_id":"2","nama":"Siti"}]`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(rows) != 2 || rows[0]["nama"] != "Budi" || rows[1]["ptk_id"] != "2" {
			t.Fatalf("unexpected parsed rows: %+v", rows)
		}
	})

	t.Run("rows envelope", func(t *testing.T) {
		rows, err := parseDapodikArray([]byte(`{"results":2,"rows":[{"id":"a"},{"id":"b"}]}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(rows) != 2 || rows[0]["id"] != "a" || rows[1]["id"] != "b" {
			t.Fatalf("unexpected parsed rows: %+v", rows)
		}
	})

	t.Run("dapodik error envelope", func(t *testing.T) {
		_, err := parseDapodikArray([]byte(`{"success":false,"message":"Token tidak valid"}`))
		if err == nil || !strings.Contains(err.Error(), "Token tidak valid") {
			t.Fatalf("expected Dapodik error message, got %v", err)
		}
	})

	t.Run("missing rows key", func(t *testing.T) {
		_, err := parseDapodikArray([]byte(`{"results":0}`))
		if err == nil {
			t.Fatal("expected error when rows key is absent")
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		_, err := parseDapodikArray([]byte(`not-json`))
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})
}

func TestFetchWithContext_HandlesPHPPrefixNon200AndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "getOk"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("X-Powered-By: PHP\r\n\r\n{\"rows\":[{\"id\":\"1\"}]}"))
		case strings.Contains(r.URL.Path, "getErr"):
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
		case strings.Contains(r.URL.Path, "getSlow"):
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("[]"))
		}
	}))
	defer srv.Close()

	svc := &DapodikService{
		BaseURL: srv.URL,
		Token:   "secret",
		NPSN:    "20500123",
		Client:  srv.Client(),
	}

	payload, err := svc.fetchWithContext(context.Background(), "getOk")
	if err != nil {
		t.Fatalf("getOk failed: %v", err)
	}
	rows, err := parseDapodikArray(payload)
	if err != nil || len(rows) != 1 || rows[0]["id"] != "1" {
		t.Fatalf("unexpected getOk parse result: rows=%+v err=%v", rows, err)
	}

	if _, err := svc.fetchWithContext(context.Background(), "getErr"); err == nil {
		t.Fatal("expected error on HTTP 401")
	}

	cancelCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := svc.fetchWithContext(cancelCtx, "getSlow"); err == nil {
		t.Fatal("expected error when fetch context expires")
	}
}

func TestStartAsyncSync_CompletesAndReleasesLock(t *testing.T) {
	svc := &DapodikService{
		BaseURL: "mock",
		Token:   "mock",
		NPSN:    "20500123",
		Client:  newDapodikHTTPClient(5 * time.Second),
	}

	// All sync categories disabled + DryRun exercises the full async runner, lock lifecycle,
	// status persistence, and completion state without requiring a live PostgreSQL instance.
	opts := SyncOptions{
		SyncGtk:          false,
		SyncRombel:       false,
		SyncSiswa:        false,
		SyncPembelajaran: false,
		DryRun:           true,
	}

	job, err := svc.StartAsyncSync(opts, "admin-test")
	if err != nil {
		t.Fatalf("StartAsyncSync failed: %v", err)
	}
	if job.JobID == "" || job.Status != "running" {
		t.Fatalf("unexpected initial job state: %+v", job)
	}

	deadline := time.Now().Add(3 * time.Second)
	var finalJob *DapodikSyncJobStatus
	for time.Now().Before(deadline) {
		st, found := GetDapodikSyncStatus(job.JobID)
		if found && st.Status != "running" {
			finalJob = st
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalJob == nil {
		t.Fatal("timed out waiting for async sync job to finish")
	}
	if finalJob.Status != "completed" || finalJob.Summary == nil {
		t.Fatalf("expected completed job with summary, got %+v", finalJob)
	}

	// Verify lock was released by immediately starting another async job
	job2, err := svc.StartAsyncSync(opts, "admin-test")
	if err != nil {
		t.Fatalf("second StartAsyncSync failed (lock may not have been released): %v", err)
	}
	deadline2 := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline2) {
		st, found := GetDapodikSyncStatus(job2.JobID)
		if found && st.Status != "running" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("second async sync job did not complete in time")
}
