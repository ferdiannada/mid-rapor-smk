package services

import "testing"

func TestExtractDapodikFieldNis(t *testing.T) {
	cases := []struct {
		name     string
		payload  map[string]interface{}
		expected string
	}{
		{
			name:     "Reads nipd from Dapodik WebService",
			payload:  map[string]interface{}{"nipd": "4282/073.119", "nisn": "3065877337"},
			expected: "4282/073.119",
		},
		{
			name:     "Prefers nipd over nis when both present",
			payload:  map[string]interface{}{"nipd": "  4282/073.119  ", "nis": "9999"},
			expected: "4282/073.119",
		},
		{
			name:     "Falls back to nis when nipd is empty",
			payload:  map[string]interface{}{"nipd": "   ", "nis": "2223101"},
			expected: "2223101",
		},
		{
			name:     "Falls back to nomor_induk",
			payload:  map[string]interface{}{"nomor_induk": "2026001"},
			expected: "2026001",
		},
		{
			name:     "Handles numeric float64 nipd",
			payload:  map[string]interface{}{"nipd": float64(2223105)},
			expected: "2223105",
		},
		{
			name:     "Returns empty when missing",
			payload:  map[string]interface{}{"nisn": "0106184601"},
			expected: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := extractDapodikField(tc.payload, "nipd", "nis", "nomor_induk")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestComputeDataHashDetectsNisChange(t *testing.T) {
	hashWithoutNis := computeDataHash("pd-1", "Qobin", "0106184601", "", "rombel-1", "L", "2010-01-01")
	hashWithNis := computeDataHash("pd-1", "Qobin", "0106184601", "4282/073.119", "rombel-1", "L", "2010-01-01")
	legacyHash := computeDataHash("pd-1", "Qobin", "0106184601", "rombel-1", "L", "2010-01-01")

	if hashWithoutNis == hashWithNis {
		t.Fatal("expected hash to change when NIS is filled")
	}
	if legacyHash == hashWithNis {
		t.Fatal("expected new hash with NIS to differ from legacy hash without NIS")
	}
}
