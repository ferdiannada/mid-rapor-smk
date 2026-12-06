package utils

import "testing"

func TestExtractJurusanFromRombelName(t *testing.T) {
	cases := []struct {
		rombel   string
		expected string
	}{
		{"XII DPB", "DPB"},
		{"XII TKR 1", "TKR"},
		{"XII TKR 2", "TKR"},
		{"XI TKJ 1", "TKJ"},
		{"X RPL 3", "RPL"},
		{"12 AKL 1", "AKL"},
		{"XII-TBSM-2", "TBSM"},
		{"", ""},
	}

	for _, tc := range cases {
		if got := ExtractJurusanFromRombelName(tc.rombel); got != tc.expected {
			t.Errorf("ExtractJurusanFromRombelName(%q) = %q, want %q", tc.rombel, got, tc.expected)
		}
	}
}

func TestRombelMatchesJurusan(t *testing.T) {
	if !RombelMatchesJurusan("XII DPB", "dpb") {
		t.Error("expected XII DPB to match dpb")
	}
	if !RombelMatchesJurusan("XII TKR 2", "TKR") {
		t.Error("expected XII TKR 2 to match TKR")
	}
	if RombelMatchesJurusan("XII TKRO 1", "TKR") {
		t.Error("expected XII TKRO 1 NOT to falsely match TKR token")
	}
	if RombelMatchesJurusan("XII DPB", "TKR") {
		t.Error("expected XII DPB NOT to match TKR")
	}
	if !RombelMatchesAnyJurusan("XII TKJ 1", []string{"DPB", "TKJ"}) {
		t.Error("expected XII TKJ 1 to match [DPB, TKJ]")
	}
}
