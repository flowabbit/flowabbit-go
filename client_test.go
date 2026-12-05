package flowabbit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// shipmentsBody builds a create body with one entry per reference_no.
func shipmentsBody(refs ...string) map[string]any {
	entries := make([]any, 0, len(refs))
	for _, r := range refs {
		entries = append(entries, map[string]any{"reference_no": r, "product_code": "EXP"})
	}
	return map[string]any{"shipments": entries}
}

// Smoke 1: OAuth then create_shipment, full happy path.
func TestSmokeOAuthThenCreateShipment(t *testing.T) {
	http := newFakeHTTP()
	clock := runtime.NewFakeClock()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{
		"access_token": "tk_test_abc",
		"token_type":   "Bearer",
		"expires_in":   3600,
	}, nil)
	http.addJSON("POST", "/tms/shipments", 200, map[string]any{
		"shipment_id": "shp_xyz",
		"status":      "queued",
	}, map[string]string{
		"RateLimit-Limit":     "100",
		"RateLimit-Remaining": "97",
		"RateLimit-Reset":     "60",
		"RateLimit-Policy":    "100;w=60",
		"X-Request-Id":        "req_abc123",
	})

	client, err := newTestClient(3, http, clock)
	if err != nil {
		t.Fatal(err)
	}

	res, err := client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-1"))
	if err != nil {
		t.Fatal(err)
	}

	if res.HTTPStatus != 200 {
		t.Errorf("HTTPStatus=%d", res.HTTPStatus)
	}
	data, ok := res.Data.(map[string]any)
	if !ok {
		t.Fatalf("Data is not a map: %T", res.Data)
	}
	if data["shipment_id"] != "shp_xyz" {
		t.Errorf("shipment_id mismatch")
	}
	if res.RequestID != "req_abc123" {
		t.Errorf("RequestID=%q", res.RequestID)
	}
	rl := res.RateLimit
	if rl.Limit == nil || *rl.Limit != 100 {
		t.Errorf("Limit mismatch")
	}
	if rl.Remaining == nil || *rl.Remaining != 97 {
		t.Errorf("Remaining mismatch")
	}
	if rl.Reset == nil || *rl.Reset != 60 {
		t.Errorf("Reset mismatch")
	}
	if rl.Policy != "100;w=60" {
		t.Errorf("Policy mismatch")
	}

	tokenCalls := filterCalls(http.calls, "/oauth/token")
	bizCalls := filterCalls(http.calls, "/tms/shipments")
	if len(tokenCalls) != 1 {
		t.Errorf("expected 1 token call, got %d", len(tokenCalls))
	}
	if len(bizCalls) != 1 {
		t.Fatalf("expected 1 business call, got %d", len(bizCalls))
	}
	// BaseURL is the domain; every request path carries the /api/v1 prefix.
	if len(tokenCalls) == 1 && tokenCalls[0].URL != "https://api.example.test/api/v1/oauth/token" {
		t.Errorf("token URL=%q", tokenCalls[0].URL)
	}
	if bizCalls[0].URL != "https://api.example.test/api/v1/tms/shipments" {
		t.Errorf("business URL=%q", bizCalls[0].URL)
	}
	h := bizCalls[0].Headers
	if h["Authorization"] != "Bearer tk_test_abc" {
		t.Errorf("Authorization=%q", h["Authorization"])
	}
	if h["Content-Type"] != "application/json" {
		t.Errorf("Content-Type=%q", h["Content-Type"])
	}
	if _, ok := h["Idempotency-Key"]; ok {
		t.Error("Idempotency-Key header must not be sent")
	}
	var sent map[string]any
	if err := json.Unmarshal(bizCalls[0].Body, &sent); err != nil {
		t.Fatal(err)
	}
	if _, ok := sent["customer_id"]; ok {
		t.Error("customer_id must not be sent; the customer comes from the token")
	}
	entries, _ := sent["shipments"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["reference_no"] != "REF-1" {
		t.Errorf("unexpected body sent: %s", bizCalls[0].Body)
	}
}

// Smoke 2: token cached across two business calls.
func TestSmokeTokenCachedAcrossTwoCalls(t *testing.T) {
	http := newFakeHTTP()
	clock := runtime.NewFakeClock()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{
		"access_token": "tk_cached",
		"token_type":   "Bearer",
		"expires_in":   3600,
	}, nil)
	http.addJSON("POST", "/tms/shipments", 200, map[string]any{
		"shipment_id": "shp_1",
		"status":      "queued",
	}, nil)

	client, _ := newTestClient(3, http, clock)
	if _, err := client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-2")); err != nil {
		t.Fatal(err)
	}

	tokenCalls := filterCalls(http.calls, "/oauth/token")
	bizCalls := filterCalls(http.calls, "/tms/shipments")
	if len(tokenCalls) != 1 {
		t.Errorf("token cached: expected 1 token call, got %d", len(tokenCalls))
	}
	if len(bizCalls) != 2 {
		t.Fatalf("expected 2 business calls, got %d", len(bizCalls))
	}
}

// Smoke 3: 5xx is retried when every entry carries a reference_no.
func TestSmoke5xxRetriedWhenEveryEntryHasReferenceNo(t *testing.T) {
	http := newFakeHTTP()
	clock := runtime.NewFakeClock()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{
		"access_token": "tk",
		"token_type":   "Bearer",
		"expires_in":   3600,
	}, nil)
	http.addSequence("POST", "/tms/shipments", []*HTTPResponse{
		{Status: 503, Headers: map[string]string{"Retry-After": "0"}, Body: []byte(`{"error_code":"upstream_unavailable"}`)},
		{Status: 503, Headers: map[string]string{"Retry-After": "0"}, Body: []byte(`{"error_code":"upstream_unavailable"}`)},
		{Status: 200, Body: []byte(`{"shipment_id":"shp_retry_ok","status":"queued"}`)},
	})

	client, _ := newTestClient(3, http, clock)
	res, err := client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-retry-1", "REF-retry-2"))
	if err != nil {
		t.Fatal(err)
	}
	bizCalls := filterCalls(http.calls, "/tms/shipments")
	if len(bizCalls) != 3 {
		t.Fatalf("expected 3 business calls (2 retries + 1 success), got %d", len(bizCalls))
	}
	for _, c := range bizCalls[1:] {
		if string(c.Body) != string(bizCalls[0].Body) {
			t.Error("retries must replay the same body")
		}
	}
	data := res.Data.(map[string]any)
	if data["shipment_id"] != "shp_retry_ok" {
		t.Errorf("shipment_id mismatch")
	}
}

// Smoke 4: without a non-blank reference_no on every entry, POST is not
// replay-safe and a 5xx is not retried.
func TestSmoke5xxNotRetriedWithoutReferenceNoOnEveryEntry(t *testing.T) {
	cases := map[string]map[string]any{
		"missing": {"shipments": []any{
			map[string]any{"reference_no": "REF-1"},
			map[string]any{"product_code": "EXP"},
		}},
		"blank": {"shipments": []any{
			map[string]any{"reference_no": "REF-1"},
			map[string]any{"reference_no": "   "},
		}},
		"non_string": {"shipments": []any{
			map[string]any{"reference_no": 123},
		}},
		"empty_list":       {"shipments": []any{}},
		"no_shipments_key": {"reference_no": "REF-1"},
	}
	for name, body := range cases {
		body := body
		t.Run(name, func(t *testing.T) {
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

			client, _ := newTestClient(3, http, clock)
			_, err := client.Tms.Shipments.Create(context.Background(), body)
			var apiErr *runtime.APIError
			if !errors.As(err, &apiErr) || !apiErr.IsServer() {
				t.Fatalf("expected server APIError, got %T (%v)", err, err)
			}
			if n := len(filterCalls(http.calls, "/tms/shipments")); n != 1 {
				t.Errorf("expected 1 business call (no retry), got %d", n)
			}
		})
	}
}

func TestAllEntriesHaveReferenceNoAcceptsTypedSlice(t *testing.T) {
	body := map[string]any{"shipments": []map[string]any{{"reference_no": "REF-1"}}}
	if !AllEntriesHaveReferenceNo(body) {
		t.Error("[]map[string]any entries with reference_no must be replay-safe")
	}
}

func TestBaseURLIsRequired(t *testing.T) {
	_, err := New(Options{ClientID: "cid", ClientSecret: "secret"})
	if err == nil {
		t.Fatal("missing BaseURL must error")
	}
	if !strings.Contains(err.Error(), "BaseURL is required") {
		t.Errorf("error message should mention BaseURL: %v", err)
	}
}

func TestClientIDClientSecretRequired(t *testing.T) {
	if _, err := New(Options{ClientSecret: "x", BaseURL: "https://x.test"}); err == nil {
		t.Error("missing ClientID must error")
	}
	if _, err := New(Options{ClientID: "x", BaseURL: "https://x.test"}); err == nil {
		t.Error("missing ClientSecret must error")
	}
}

func TestModifyPostsToModifyPathAndIsNeverRetried(t *testing.T) {
	http := newFakeHTTP()
	clock := runtime.NewFakeClock()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{
		"access_token": "tk",
		"token_type":   "Bearer",
		"expires_in":   3600,
	}, nil)
	http.addJSON("POST", "/tms/shipments/modify", 503, map[string]any{
		"error_code": "upstream_unavailable",
	}, map[string]string{"Retry-After": "0"})

	client, _ := newTestClient(3, http, clock)
	_, err := client.Tms.Shipments.Modify(context.Background(), map[string]any{
		"reference_no": "REF-1", "selected_rate_id": "rate_x",
	})
	var apiErr *runtime.APIError
	if !errors.As(err, &apiErr) || !apiErr.IsServer() {
		t.Fatalf("expected server APIError, got %T (%v)", err, err)
	}
	modifyCalls := filterCalls(http.calls, "/tms/shipments/modify")
	if n := len(modifyCalls); n != 1 {
		t.Fatalf("modify must not be retried automatically, got %d calls", n)
	}
	if modifyCalls[0].URL != "https://api.example.test/api/v1/tms/shipments/modify" {
		t.Errorf("modify URL=%q", modifyCalls[0].URL)
	}
}

func TestTrailingSlashOnBaseURLIsDropped(t *testing.T) {
	http := newFakeHTTP()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{
		"access_token": "tk",
		"token_type":   "Bearer",
		"expires_in":   3600,
	}, nil)
	http.addJSON("POST", "/tms/shipments", 200, map[string]any{"ok": true}, nil)

	client, err := New(Options{
		ClientID:     "cid",
		ClientSecret: "secret",
		BaseURL:      "https://api.example.test/",
		HTTP:         http,
		Clock:        runtime.NewFakeClock(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Tms.Shipments.Create(context.Background(), shipmentsBody("REF-1")); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://api.example.test/api/v1/oauth/token",
		"https://api.example.test/api/v1/tms/shipments",
	}
	if len(http.calls) != len(want) {
		t.Fatalf("calls=%d, want %d", len(http.calls), len(want))
	}
	for i, w := range want {
		if http.calls[i].URL != w {
			t.Errorf("call %d URL=%q, want %q", i, http.calls[i].URL, w)
		}
	}
}

// BaseURL is the domain; a path (such as the old /v1 or /api/v1) is rejected
// at construction time instead of producing /api/v1/api/v1/...
func TestBaseURLMustBeDomainOnly(t *testing.T) {
	for _, baseURL := range []string{
		"https://api.example.test/api/v1",
		"https://api.example.test/v1/",
		"https://api.example.test?x=1",
		"api.example.test",
	} {
		http := newFakeHTTP()
		_, err := New(Options{
			ClientID:     "cid",
			ClientSecret: "secret",
			BaseURL:      baseURL,
			HTTP:         http,
			Clock:        runtime.NewFakeClock(),
		})
		if err == nil || !strings.Contains(err.Error(), "domain only") {
			t.Errorf("BaseURL %q: expected a domain-only error, got %v", baseURL, err)
		}
		if len(http.calls) != 0 {
			t.Errorf("BaseURL %q: no request may be sent", baseURL)
		}
	}
}
