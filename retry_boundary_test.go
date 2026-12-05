package flowabbit

import (
	"context"
	"errors"
	"testing"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// TestMaxRetriesBoundaryTotalAttempts locks the cross-language contract: max_retries=N produces exactly N+1 total business calls
// (1 initial + N retries). PHP / Python / Java ports keep the same
// boundary.
func TestMaxRetriesBoundaryTotalAttempts(t *testing.T) {
	cases := []struct {
		maxRetries    int
		expectedTotal int
	}{
		{0, 1},
		{1, 2},
		{2, 3},
		{3, 4},
		{5, 6},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(testName(tc.maxRetries), func(t *testing.T) {
			http := newFakeHTTP()
			clock := runtime.NewFakeClock()
			http.addJSON("POST", "/oauth/token", 200, map[string]any{
				"access_token": "tk",
				"token_type":   "Bearer",
				"expires_in":   3600,
			}, nil)
			http.addJSON("POST", "/tms/shipments", 503, map[string]any{
				"error_code": "upstream_unavailable",
			}, map[string]string{"Retry-After": "0"})

			client, err := newTestClient(tc.maxRetries, http, clock)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-1"))
			if err == nil {
				t.Fatal("expected error after exhausting retries")
			}
			var apiErr *runtime.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("expected *runtime.APIError, got %T (%v)", err, err)
			}
			if !apiErr.IsServer() {
				t.Errorf("expected server-bucket error, got HTTP %d", apiErr.HTTPStatus)
			}

			bizCalls := len(filterCalls(http.calls, "/tms/shipments"))
			if bizCalls != tc.expectedTotal {
				t.Errorf("max_retries=%d expected %d total calls (1 initial + %d retries), got %d",
					tc.maxRetries, tc.expectedTotal, tc.maxRetries, bizCalls)
			}
		})
	}
}

func testName(maxRetries int) string {
	switch maxRetries {
	case 0:
		return "max_retries=0"
	case 1:
		return "max_retries=1"
	case 2:
		return "max_retries=2"
	case 3:
		return "max_retries=3"
	case 5:
		return "max_retries=5"
	}
	return "unknown"
}
