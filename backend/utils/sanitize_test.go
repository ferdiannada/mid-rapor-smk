package utils

import (
	"strings"
	"testing"
)

func TestSanitizeLogoURL(t *testing.T) {
	allowed := []string{
		"data:image/png;base64,iVBORw0KGgo=",
		"DATA:IMAGE/PNG;BASE64,iVBORw0KGgo=",
		"data:image/jpeg;base64,/9j/4AAQ=",
		"data:image/webp;base64,UklGRh4=",
		"https://smkalazharsempu.sch.id/logo.png",
	}
	for _, u := range allowed {
		if got := SanitizeLogoURL(u); got != u {
			t.Errorf("expected allowed URL %q to be preserved, got %q", u, got)
		}
	}

	blocked := []string{
		"file:///etc/passwd",
		"javascript:alert(1)",
		"data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9YWxlcnQoMSk+PC9zdmc+",
		"data:text/html;base64,PHNjcmlwdD4=",
		"http://169.254.169.254/latest/meta-data/",
		`https://example.com/a.png" onerror="alert(1)`,
	}
	for _, u := range blocked {
		if got := SanitizeLogoURL(u); got != "" {
			t.Errorf("expected dangerous URL %q to be rejected, got %q", u, got)
		}
	}
}

func TestSanitizeLogoURL_LargeBase64DoesNotCopyWholeString(t *testing.T) {
	// 2 MB base64 payload; SanitizeLogoURL must only inspect leading 32 bytes instead of lowercasing the full 2MB string.
	large := "DATA:IMAGE/PNG;BASE64," + strings.Repeat("ABCD", 512*1024)
	if got := SanitizeLogoURL(large); got != large {
		t.Fatal("expected large valid base64 data URL to be accepted")
	}

	// Verify memory allocated per call stays tiny (< 4 KB instead of > 2 MB)
	res := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = SanitizeLogoURL(large)
		}
	})
	if res.AllocedBytesPerOp() > 4096 {
		t.Fatalf("SanitizeLogoURL allocated %d B/op on 2MB base64 payload; expected <= 4096 B/op", res.AllocedBytesPerOp())
	}
}

func TestSanitizeCSVCell(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+SUM(A1:A2)", "'+SUM(A1:A2)"},
		{"-2+3", "'-2+3"},
		{"@SUM(1,2)", "'@SUM(1,2)"},
		{"  =1+1", "'  =1+1"},
		{"Butik Citra Busana", "Butik Citra Busana"},
		{"4282/073.119", "4282/073.119"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := SanitizeCSVCell(tc.in); got != tc.want {
			t.Errorf("SanitizeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	if got := SanitizeFilename("ANA RODIYA\"\r\nSet-Cookie: x=1"); got != "ANA_RODIYA_Set-Cookie_x_1" {
		t.Errorf("unexpected sanitized filename: %q", got)
	}
	if got := SanitizeFilename("../../etc/passwd"); got != "etc_passwd" {
		t.Errorf("unexpected sanitized traversal filename: %q", got)
	}
	if got := SanitizeFilename("///"); got != "document" {
		t.Errorf("expected fallback filename 'document', got %q", got)
	}
}

func TestValidateDapodikHostPort(t *testing.T) {
	if h, err := ValidateDapodikHostPort("http://192.168.1.10:5774", 5774); err != nil || h != "192.168.1.10" {
		t.Errorf("expected valid IP, got (%q, %v)", h, err)
	}
	if _, err := ValidateDapodikHostPort("evil.com/path?x=1", 5774); err == nil {
		t.Error("expected host with path/query to be rejected")
	}
	if _, err := ValidateDapodikHostPort("user@192.168.1.10", 5774); err == nil {
		t.Error("expected host with @ userinfo to be rejected")
	}
	if _, err := ValidateDapodikHostPort("192.168.1.10", 70000); err == nil {
		t.Error("expected out-of-range port to be rejected")
	}
}
