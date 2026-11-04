package services

import (
	"testing"
)

func TestRecapService_NilSemester(t *testing.T) {
	svc := NewRecapService()
	_, err := svc.CalculateRombelRecap(nil, "rombel-1", nil)
	if err == nil {
		t.Fatal("expected error for nil semester, got nil")
	}
	if err.Error() != "semester tidak boleh kosong" {
		t.Errorf("expected 'semester tidak boleh kosong', got: %v", err)
	}
}
