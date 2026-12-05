package runtime

import (
	"math/rand"
	"testing"
)

// newDeterministicRetryPolicy builds a RetryPolicy with jitter off and a
// fixed rng seed for stable backoff math in tests.
func newDeterministicRetryPolicy(t *testing.T, maxRetries int, initial, max float64, respectRA, respectRLR, jitter bool) *RetryPolicy {
	t.Helper()
	p, err := NewRetryPolicyDetailed(maxRetries, initial, max, respectRA, respectRLR, jitter)
	if err != nil {
		t.Fatalf("policy build failed: %v", err)
	}
	p.rng = rand.New(rand.NewSource(42))
	return p
}

func TestMaxRetriesZeroNeverRetries(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 0, 0.5, 30.0, true, true, false)
	if p.ShouldRetry(1, "GET", false, 503, false) {
		t.Fatal("max_retries=0 must not retry")
	}
}

func TestPostNotReplaySafeNotRetried(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	if p.ShouldRetry(1, "POST", false, 503, false) {
		t.Fatal("POST that is not replay-safe must not retry on 503")
	}
	if p.ShouldRetry(1, "POST", false, 0, true) {
		t.Fatal("POST that is not replay-safe must not retry on network error")
	}
}

func TestReplaySafePostRetries5xxAndNetworkError(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	if !p.ShouldRetry(1, "POST", true, 503, false) {
		t.Fatal("replay-safe POST + 503 must retry")
	}
	if !p.ShouldRetry(1, "POST", true, 0, true) {
		t.Fatal("replay-safe POST + network error must retry")
	}
}

func TestReplaySafePost4xxNotRetried(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	for _, code := range []int{400, 409, 422} {
		if p.ShouldRetry(1, "POST", true, code, false) {
			t.Errorf("replay-safe POST status %d must not retry", code)
		}
	}
}

func TestRateLimit429RetriesOnGet(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	if !p.ShouldRetry(1, "GET", false, 429, false) {
		t.Fatal("GET 429 must retry")
	}
}

func Test4xxOtherThan429NotRetried(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	for _, code := range []int{400, 401, 403, 404, 422} {
		if p.ShouldRetry(1, "GET", false, code, false) {
			t.Errorf("status %d must not retry", code)
		}
	}
}

func TestNetworkErrorRetriesIdempotent(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	if !p.ShouldRetry(1, "GET", false, 0, true) {
		t.Fatal("GET + network error must retry")
	}
}

func TestRetryAfterSecondsHonored(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	got := p.NextDelaySeconds(1, map[string]string{"Retry-After": "7"}, 0)
	if got != 7.0 {
		t.Fatalf("got %v want 7.0", got)
	}
}

func TestRateLimitResetUsedWhenNoRetryAfter(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	got := p.NextDelaySeconds(1, map[string]string{"RateLimit-Reset": "12"}, 0)
	if got != 12.0 {
		t.Fatalf("got %v want 12.0", got)
	}
}

func TestRetryAfterWinsOverRateLimitReset(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	got := p.NextDelaySeconds(1, map[string]string{"Retry-After": "3", "RateLimit-Reset": "30"}, 0)
	if got != 3.0 {
		t.Fatalf("got %v want 3.0", got)
	}
}

func TestExponentialBackoffWhenNoHints(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 30.0, true, true, false)
	cases := []struct {
		attempt int
		want    float64
	}{
		{1, 0.5},
		{2, 1.0},
		{3, 2.0},
	}
	for _, tc := range cases {
		if got := p.NextDelaySeconds(tc.attempt, map[string]string{}, 0); got != tc.want {
			t.Errorf("attempt=%d got %v want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestBackoffClampsToMax(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 20, 1.0, 5.0, true, true, false)
	if got := p.NextDelaySeconds(20, map[string]string{}, 0); got != 5.0 {
		t.Fatalf("got %v want 5.0", got)
	}
}

func TestRetryAfterClampedToMaxBackoff(t *testing.T) {
	p := newDeterministicRetryPolicy(t, 3, 0.5, 10.0, true, true, false)
	if got := p.NextDelaySeconds(1, map[string]string{"Retry-After": "999"}, 0); got != 10.0 {
		t.Fatalf("got %v want 10.0", got)
	}
}

func TestInvalidConstructorArgs(t *testing.T) {
	if _, err := NewRetryPolicyDetailed(-1, 0.5, 30.0, true, true, false); err == nil {
		t.Error("negative maxRetries must error")
	}
	if _, err := NewRetryPolicyDetailed(3, 0, 30.0, true, true, false); err == nil {
		t.Error("zero initial backoff must error")
	}
	if _, err := NewRetryPolicyDetailed(3, 5.0, 1.0, true, true, false); err == nil {
		t.Error("max < initial must error")
	}
}
