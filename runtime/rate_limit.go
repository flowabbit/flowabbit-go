package runtime

import (
	"strconv"
	"strings"
)

// RateLimitInfo holds parsed rate-limit metadata. Any pointer field may be
// nil if the corresponding response header was absent.
//
// The server sends RFC 9333 RateLimit-* headers only when it has a quota
// decision for the request, so any subset may be present. Clients must
// accept partial fields.
//
// Legacy X-RateLimit-* headers are accepted as per-field fallbacks.
type RateLimitInfo struct {
	Limit     *int
	Remaining *int
	Reset     *int
	Policy    string // "" when absent
}

// Present reports whether at least one RateLimit-* field was parsed.
func (r RateLimitInfo) Present() bool {
	return r.Limit != nil || r.Remaining != nil || r.Reset != nil || r.Policy != ""
}

// RateLimitFromHeaders parses RFC 9333 RateLimit-* with per-field
// X-RateLimit-* fallback. The headers map is case-insensitive.
func RateLimitFromHeaders(headers map[string]string) RateLimitInfo {
	info := RateLimitInfo{}
	info.Limit = parseIntHeader(headers, "RateLimit-Limit", "X-RateLimit-Limit")
	info.Remaining = parseIntHeader(headers, "RateLimit-Remaining", "X-RateLimit-Remaining")
	info.Reset = parseIntHeader(headers, "RateLimit-Reset", "X-RateLimit-Reset")
	if v := ciGet(headers, "RateLimit-Policy"); v != "" {
		info.Policy = v
	} else if v := ciGet(headers, "X-RateLimit-Policy"); v != "" {
		info.Policy = v
	}
	return info
}

func parseIntHeader(headers map[string]string, primary, fallback string) *int {
	if v := parseInt(ciGet(headers, primary)); v != nil {
		return v
	}
	return parseInt(ciGet(headers, fallback))
}

func ciGet(headers map[string]string, name string) string {
	needle := strings.ToLower(name)
	for k, v := range headers {
		if strings.ToLower(k) == needle {
			return v
		}
	}
	return ""
}

func parseInt(s string) *int {
	if s == "" {
		return nil
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return nil
	}
	return &n
}
