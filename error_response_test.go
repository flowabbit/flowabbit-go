package flowabbit

import (
	"testing"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// A non-JSON (or non-object) error body is not a business response: the SDK
// derives no code or message from it and keeps the raw response attached.
func TestRaiseAPIErrorNonJSONBody(t *testing.T) {
	bodies := map[string][]byte{
		"html":       []byte("<html>PRIVATE_SQL_TRACE</html>"),
		"empty":      nil,
		"json-array": []byte(`["not","an","object"]`),
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			resp := &HTTPResponse{Status: 502, Body: body}
			err, ok := (&FlowabbitClient{}).raiseAPIError(resp).(*runtime.APIError)
			if !ok {
				t.Fatalf("expected *runtime.APIError")
			}
			if err.ErrorCode != "unknown_error" || err.APIMessage != "" || err.RequestID != "" || !err.IsServer() {
				t.Fatalf("diagnostic leaked into business error: %+v", err)
			}
			if err.RawResponse != resp {
				t.Fatalf("raw response not attached")
			}
		})
	}
}

// A Problem Details body flows through the client into the typed error.
func TestRaiseAPIErrorProblemDetails(t *testing.T) {
	resp := &HTTPResponse{Status: 404, Body: []byte(`{"type":"/docs/errors/SHIPMENT_NOT_FOUND","code":"SHIPMENT_NOT_FOUND","status":404,"title":"Request failed","detail":"Shipment not found","request_id":"req-404"}`)}
	err, ok := (&FlowabbitClient{}).raiseAPIError(resp).(*runtime.APIError)
	if !ok {
		t.Fatalf("expected *runtime.APIError")
	}
	if err.ErrorCode != "SHIPMENT_NOT_FOUND" || err.APIMessage != "Shipment not found" || err.RequestID != "req-404" || !err.IsValidation() {
		t.Fatalf("unexpected business error: %+v", err)
	}
}
