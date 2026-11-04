package services

import (
	"testing"
)

func TestResolveSemester_NilDB(t *testing.T) {
	_, err := ResolveSemester(nil, "")
	if err == nil {
		t.Errorf("expected error when DB is nil, got nil")
	}
}
