package utils

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	unsafeFilenameRe  = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	multiUnderscoreRe = regexp.MustCompile(`_+`)
	validHostRe       = regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)
)

// SanitizeFilename removes characters that can cause HTTP header injection or path traversal in Content-Disposition.
func SanitizeFilename(name string) string {
	cleaned := strings.TrimSpace(name)
	cleaned = strings.ReplaceAll(cleaned, " ", "_")
	cleaned = unsafeFilenameRe.ReplaceAllString(cleaned, "_")
	cleaned = multiUnderscoreRe.ReplaceAllString(cleaned, "_")
	cleaned = strings.Trim(cleaned, "._-")
	if cleaned == "" {
		return "document"
	}
	if len(cleaned) > 120 {
		cleaned = cleaned[:120]
	}
	return cleaned
}

// SanitizeCSVCell neutralizes spreadsheet formula injection (CWE-1236) in exported CSV cells.
func SanitizeCSVCell(val string) string {
	if val == "" {
		return ""
	}
	trimmedLeft := strings.TrimLeft(val, " ")
	if trimmedLeft == "" {
		return val
	}
	switch trimmedLeft[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	}
	return val
}

// SanitizeLogoURL validates that a school logo URL is either a safe base64 raster data URL
// (PNG, JPEG, WEBP) or a clean HTTPS URL, blocking SVG XSS, javascript:, file://, and SSRF schemes.
func SanitizeLogoURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	// Reject any control characters or quotes that could break out of HTML attributes
	if strings.ContainsAny(u, "\r\n\"'<>`") {
		return ""
	}

	// Only lowercase the leading 32 bytes instead of allocating a full lowercase copy of a multi-MB base64 data URL.
	prefixLen := len(u)
	if prefixLen > 32 {
		prefixLen = 32
	}
	lowerPrefix := strings.ToLower(u[:prefixLen])
	allowedDataPrefixes := []string{
		"data:image/png;base64,",
		"data:image/jpeg;base64,",
		"data:image/jpg;base64,",
		"data:image/webp;base64,",
	}
	for _, prefix := range allowedDataPrefixes {
		if strings.HasPrefix(lowerPrefix, prefix) {
			return u
		}
	}

	if strings.HasPrefix(lowerPrefix, "https://") {
		parsed, err := url.Parse(u)
		if err == nil && parsed.Scheme == "https" && parsed.Host != "" {
			return u
		}
	}

	return ""
}

// ValidateDapodikHostPort cleans and validates a Dapodik hostname/IP and TCP port to prevent URL injection.
func ValidateDapodikHostPort(rawHost string, port int) (string, error) {
	host := strings.TrimSpace(rawHost)
	if host == "mock" {
		return "mock", nil
	}
	host = strings.TrimPrefix(host, "http://")
	host = strings.TrimPrefix(host, "https://")
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	host = strings.TrimSpace(host)

	if host == "" || !validHostRe.MatchString(host) || strings.Contains(host, "..") {
		return "", fmt.Errorf("format host Dapodik tidak valid")
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("port Dapodik harus berada di rentang 1 sampai 65535")
	}
	return host, nil
}
