package runtime

import "testing"

func intPtr(v int) *int { return &v }

func TestRFC9333FullSet(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{
		"RateLimit-Limit":     "100",
		"RateLimit-Remaining": "57",
		"RateLimit-Reset":     "30",
		"RateLimit-Policy":    "100;w=60",
	})
	if info.Limit == nil || *info.Limit != 100 {
		t.Fatalf("Limit mismatch")
	}
	if info.Remaining == nil || *info.Remaining != 57 {
		t.Fatalf("Remaining mismatch")
	}
	if info.Reset == nil || *info.Reset != 30 {
		t.Fatalf("Reset mismatch")
	}
	if info.Policy != "100;w=60" {
		t.Fatalf("Policy=%q", info.Policy)
	}
	if !info.Present() {
		t.Fatalf("Present should be true")
	}
}

func TestLegacyXRateLimitFallbackPerField(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{
		"X-RateLimit-Limit":     "50",
		"X-RateLimit-Remaining": "10",
		"X-RateLimit-Reset":     "120",
	})
	if info.Limit == nil || *info.Limit != 50 {
		t.Fatal("Limit fallback failed")
	}
	if info.Remaining == nil || *info.Remaining != 10 {
		t.Fatal("Remaining fallback failed")
	}
	if info.Reset == nil || *info.Reset != 120 {
		t.Fatal("Reset fallback failed")
	}
	if info.Policy != "" {
		t.Fatalf("Policy should be empty, got %q", info.Policy)
	}
}

func TestRFC9333WinsOverLegacy(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{
		"RateLimit-Limit":   "100",
		"X-RateLimit-Limit": "50",
	})
	if info.Limit == nil || *info.Limit != 100 {
		t.Fatalf("RFC 9333 must win over legacy")
	}
}

func TestMissingHeadersReturnsAllNil(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{})
	if info.Limit != nil || info.Remaining != nil || info.Reset != nil || info.Policy != "" {
		t.Fatal("expected all-nil for empty headers")
	}
	if info.Present() {
		t.Fatal("Present should be false for empty info")
	}
}

func TestPartialHeadersOnlyPolicy(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{"RateLimit-Policy": "fail-open"})
	if info.Policy != "fail-open" {
		t.Fatalf("Policy mismatch")
	}
	if info.Limit != nil || info.Remaining != nil || info.Reset != nil {
		t.Fatal("only Policy should be set")
	}
}

func TestCaseInsensitiveParsing(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{
		"ratelimit-limit":     "200",
		"RateLimit-REMAINING": "150",
	})
	if info.Limit == nil || *info.Limit != 200 {
		t.Fatalf("Limit case-insensitive failed")
	}
	if info.Remaining == nil || *info.Remaining != 150 {
		t.Fatalf("Remaining case-insensitive failed")
	}
}

func TestNonIntegerValuesSilentlyDropped(t *testing.T) {
	info := RateLimitFromHeaders(map[string]string{
		"RateLimit-Limit": "abc",
		"RateLimit-Reset": "12",
	})
	if info.Limit != nil {
		t.Fatal("non-integer Limit must drop to nil")
	}
	if info.Reset == nil || *info.Reset != 12 {
		t.Fatal("Reset must still parse")
	}
}
