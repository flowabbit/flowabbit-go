package runtime

import (
	"errors"
	"math"
	"math/rand"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

// idempotentMethods is the set of methods that may be retried without the
// caller marking the request replay-safe.
var idempotentMethods = map[string]struct{}{
	"GET": {}, "HEAD": {}, "DELETE": {}, "OPTIONS": {},
}

// RetryPolicy decides whether and how long to back off between attempts.
//
// Semantics (shared by the Go, Python, PHP and Java SDKs):
//
//	MaxRetries is the **retry count**, NOT the total attempt count.
//	Total attempts = MaxRetries + 1.
//
//	  MaxRetries  retries  total attempts
//	  0           0        1
//	  1           1        2
//	  3 default   3        4
//	  N           N        N + 1
//
// Cross-language alignment: Python / PHP / Java keep this exact boundary.
// See TestMaxRetriesBoundaryTotalAttempts (retry_boundary_test.go in the
// module root) for the regression test that locks the contract.
type RetryPolicy struct {
	MaxRetries            int
	InitialBackoffSeconds float64
	MaxBackoffSeconds     float64
	RespectRetryAfter     bool
	RespectRateLimitReset bool
	Jitter                bool
	// rng is package-private; tests substitute it for determinism.
	rng *rand.Rand
}

// NewRetryPolicy returns a RetryPolicy with the default settings (max=3,
// initial=0.5s, max=30s, jitter on). Returns an error for invalid inputs
// rather than panicking — Go idiom.
func NewRetryPolicy(maxRetries int) (*RetryPolicy, error) {
	return NewRetryPolicyDetailed(maxRetries, 0.5, 30.0, true, true, true)
}

// NewRetryPolicyDetailed accepts the full parameter set.
func NewRetryPolicyDetailed(maxRetries int, initialBackoff, maxBackoff float64, respectRetryAfter, respectRateLimitReset, jitter bool) (*RetryPolicy, error) {
	if maxRetries < 0 {
		return nil, errors.New("RetryPolicy: maxRetries must be >= 0")
	}
	if initialBackoff <= 0 {
		return nil, errors.New("RetryPolicy: initialBackoffSeconds must be > 0")
	}
	if maxBackoff < initialBackoff {
		return nil, errors.New("RetryPolicy: maxBackoffSeconds must be >= initialBackoffSeconds")
	}
	return &RetryPolicy{
		MaxRetries:            maxRetries,
		InitialBackoffSeconds: initialBackoff,
		MaxBackoffSeconds:     maxBackoff,
		RespectRetryAfter:     respectRetryAfter,
		RespectRateLimitReset: respectRateLimitReset,
		Jitter:                jitter,
		rng:                   rand.New(rand.NewSource(time.Now().UnixNano())),
	}, nil
}

// ShouldRetry decides whether to retry after a failed attempt.
//
//	attempt           1-based index of the attempt that just failed
//	method            HTTP method
//	replaySafe        a replay cannot duplicate side effects, so a
//	                  non-idempotent method (POST) may be retried; POST
//	                  /tms/shipments sets it when every entry carries a
//	                  non-blank reference_no
//	statusCode        HTTP status, or 0 on network error
//	networkError      true when no HTTP response was received
func (p *RetryPolicy) ShouldRetry(attempt int, method string, replaySafe bool, statusCode int, networkError bool) bool {
	if attempt > p.MaxRetries {
		return false
	}
	methodUpper := strings.ToUpper(method)
	_, methodIsIdempotent := idempotentMethods[methodUpper]
	if !methodIsIdempotent && !replaySafe {
		return false
	}
	if networkError {
		return true
	}
	if statusCode == 0 {
		return false
	}
	if statusCode == 429 {
		return true
	}
	return statusCode >= 500 && statusCode < 600
}

// NextDelaySeconds computes the sleep before the next attempt.
//
// Priority: Retry-After > RateLimit-Reset > exponential backoff + optional
// jitter. The result is capped at MaxBackoffSeconds.
func (p *RetryPolicy) NextDelaySeconds(attempt int, headers map[string]string, now float64) float64 {
	if headers != nil && p.RespectRetryAfter {
		if v, ok := parseRetryAfter(ciGet(headers, "Retry-After"), now); ok {
			return p.clamp(v)
		}
	}
	if headers != nil && p.RespectRateLimitReset {
		v := parseInt(ciGet(headers, "RateLimit-Reset"))
		if v == nil {
			v = parseInt(ciGet(headers, "X-RateLimit-Reset"))
		}
		if v != nil && *v > 0 {
			return p.clamp(float64(*v))
		}
	}
	exp := attempt - 1
	if exp < 0 {
		exp = 0
	}
	base := p.InitialBackoffSeconds * math.Pow(2, float64(exp))
	if base > p.MaxBackoffSeconds {
		base = p.MaxBackoffSeconds
	}
	if p.Jitter {
		base = base * (0.5 + p.rng.Float64()*0.5)
	}
	return p.clamp(base)
}

func (p *RetryPolicy) clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > p.MaxBackoffSeconds {
		return p.MaxBackoffSeconds
	}
	return v
}

// parseRetryAfter interprets RFC 7231 Retry-After (either seconds or an
// HTTP-date). Returns (value, true) when parsing succeeds.
func parseRetryAfter(v string, now float64) (float64, bool) {
	if v == "" {
		return 0, false
	}
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(trimmed); err == nil {
		return float64(n), true
	}
	// Try RFC 1123 / RFC 5322 date form
	if t, err := mail.ParseDate(trimmed); err == nil {
		delta := float64(t.Unix()) - now
		if delta < 0 {
			delta = 0
		}
		return delta, true
	}
	return 0, false
}
