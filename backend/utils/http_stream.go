package utils

import (
	"io"
	"net/http"
	"time"
)

// StreamingDeadlineWriter wraps an http.ResponseWriter and refreshes the underlying
// connection's write deadline on each write via http.NewResponseController.
// Prevents http.Server.WriteTimeout from truncating long-lived streaming ZIP/CSV responses.
type StreamingDeadlineWriter struct {
	w        http.ResponseWriter
	rc       *http.ResponseController
	step     time.Duration
	lastBump time.Time
}

func NewStreamingDeadlineWriter(w http.ResponseWriter, step time.Duration) *StreamingDeadlineWriter {
	if step <= 0 {
		step = 2 * time.Minute
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(step))
	return &StreamingDeadlineWriter{
		w:        w,
		rc:       rc,
		step:     step,
		lastBump: time.Now(),
	}
}

func (sw *StreamingDeadlineWriter) Write(p []byte) (int, error) {
	now := time.Now()
	if now.Sub(sw.lastBump) >= 10*time.Second {
		_ = sw.rc.SetWriteDeadline(now.Add(sw.step))
		sw.lastBump = now
	}
	return sw.w.Write(p)
}

var _ io.Writer = (*StreamingDeadlineWriter)(nil)
