package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// wireCase is one entry of the cross-SDK fixture
// testdata/business_error_wire.json (the same file ships with every
// Flowabbit SDK).
type wireCase struct {
	Name      string         `json:"name"`
	Status    int            `json:"status"`
	Kind      string         `json:"kind"`
	Body      map[string]any `json:"body"`
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id"`
}

func kindOf(err *APIError) string {
	switch {
	case err.IsAuth():
		return "auth"
	case err.IsRateLimit():
		return "rate_limit"
	case err.IsValidation():
		return "validation"
	case err.IsServer():
		return "server"
	default:
		return "base"
	}
}

func TestSharedBusinessWire(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "business_error_wire.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []wireCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("empty business wire fixture")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := FromCustomerErrorResponse(c.Status, c.Body, nil)
			if got.ErrorCode != c.Code || got.APIMessage != c.Message || got.RequestID != c.RequestID || got.HTTPStatus != c.Status {
				t.Fatalf("got %+v; want code=%q message=%q request_id=%q status=%d", got, c.Code, c.Message, c.RequestID, c.Status)
			}
			if k := kindOf(got); k != c.Kind {
				t.Fatalf("kind=%q want %q", k, c.Kind)
			}
		})
	}
}

func TestFromCustomerErrorResponseBuckets(t *testing.T) {
	cases := []struct {
		name           string
		status         int
		wantValidation bool
		wantAuth       bool
		wantRateLimit  bool
		wantServer     bool
	}{
		{"400 validation", 400, true, false, false, false},
		{"422 validation", 422, true, false, false, false},
		{"401 auth", 401, false, true, false, false},
		{"403 auth", 403, false, true, false, false},
		{"429 rate limit", 429, false, false, true, false},
		{"500 server", 500, false, false, false, true},
		{"503 server", 503, false, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := FromCustomerErrorResponse(tc.status, map[string]any{
				"code":       "code",
				"detail":     "msg",
				"request_id": "rid",
			}, nil)
			if got := err.IsValidation(); got != tc.wantValidation {
				t.Errorf("IsValidation=%v want %v", got, tc.wantValidation)
			}
			if got := err.IsAuth(); got != tc.wantAuth {
				t.Errorf("IsAuth=%v want %v", got, tc.wantAuth)
			}
			if got := err.IsRateLimit(); got != tc.wantRateLimit {
				t.Errorf("IsRateLimit=%v want %v", got, tc.wantRateLimit)
			}
			if got := err.IsServer(); got != tc.wantServer {
				t.Errorf("IsServer=%v want %v", got, tc.wantServer)
			}
			if err.HTTPStatus != tc.status {
				t.Errorf("HTTPStatus=%d want %d", err.HTTPStatus, tc.status)
			}
			if err.ErrorCode != "code" {
				t.Errorf("ErrorCode=%q want %q", err.ErrorCode, "code")
			}
			if err.APIMessage != "msg" {
				t.Errorf("APIMessage=%q want %q", err.APIMessage, "msg")
			}
			if err.RequestID != "rid" {
				t.Errorf("RequestID=%q want %q", err.RequestID, "rid")
			}
		})
	}
}

func TestFromCustomerErrorResponseMissingFields(t *testing.T) {
	err := FromCustomerErrorResponse(500, nil, nil)
	if err.ErrorCode != "unknown_error" {
		t.Fatalf("ErrorCode=%q want unknown_error", err.ErrorCode)
	}
	if !err.IsServer() {
		t.Fatalf("expected IsServer for 500")
	}
}

func TestSentinelsAreSiblings(t *testing.T) {
	// ErrWebhookSignature and ErrWebhookDuplicateEvent are
	// sibling sentinels; neither matches the other under errors.Is.
	sig := &WebhookSignatureError{Reason: "x"}
	dup := &WebhookDuplicateEventError{EventID: "e", EventType: "t", Timestamp: 1}

	if !errors.Is(sig, ErrWebhookSignature) {
		t.Fatal("signature error must match ErrWebhookSignature")
	}
	if errors.Is(sig, ErrWebhookDuplicateEvent) {
		t.Fatal("signature error must NOT match ErrWebhookDuplicateEvent")
	}
	if !errors.Is(dup, ErrWebhookDuplicateEvent) {
		t.Fatal("duplicate error must match ErrWebhookDuplicateEvent")
	}
	if errors.Is(dup, ErrWebhookSignature) {
		t.Fatal("duplicate error must NOT match ErrWebhookSignature")
	}
}

func TestBatchEntryErrorIsValue(t *testing.T) {
	// Value type, NOT an error. The compiler enforces this
	// because BatchEntryError has no Error() method — `var _ error =
	// BatchEntryError{}` would fail to build. Here we assert via type
	// assertion at runtime.
	entry := BatchEntryError{ErrorCode: "not_found", APIMessage: "m", RequestID: "r", Index: 2}
	if _, ok := any(entry).(error); ok {
		t.Fatal("BatchEntryError must NOT satisfy the error interface")
	}
	if entry.ErrorCode != "not_found" {
		t.Errorf("ErrorCode mismatch")
	}
	if entry.Index != 2 {
		t.Errorf("Index mismatch")
	}
}

func TestOAuthErrorIsErrOAuth(t *testing.T) {
	err := &OAuthError{OAuthCode: "invalid_client", HTTPStatus: 401}
	if !errors.Is(err, ErrOAuth) {
		t.Fatal("OAuthError must match ErrOAuth sentinel")
	}
	if errors.Is(err, ErrNetwork) {
		t.Fatal("OAuthError must NOT match ErrNetwork sentinel")
	}
}

func TestNetworkErrorIsErrNetwork(t *testing.T) {
	cause := errors.New("dial tcp: connection refused")
	err := &NetworkError{Message: "connect failed", Cause: cause}
	if !errors.Is(err, ErrNetwork) {
		t.Fatal("NetworkError must match ErrNetwork sentinel")
	}
	if !errors.Is(err, cause) {
		t.Fatal("NetworkError must wrap its cause for errors.Is")
	}
}
