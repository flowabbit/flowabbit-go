package flowabbit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// Every Open API operation exposed by FlowabbitClient, against the fake HTTP
// client: method, URL (path + query), body, headers, retry rule, binary
// downloads and error mapping. Mirrors Python tests/test_tms_operations.py.

const opsBase = "https://api.example.test/api/v1"

type jsonOperation struct {
	name    string
	call    func(*FlowabbitClient) (*APIResponse, error)
	method  string
	path    string
	body    map[string]any
	retried bool
}

type downloadOperation struct {
	name string
	call func(*FlowabbitClient) (*BinaryResponse, error)
	path string
}

func jsonOperations() []jsonOperation {
	ctx := context.Background()
	ids := map[string]any{"shipment_ids": []any{"shp_1", "shp_2"}}
	remove := map[string]any{"shipment_ids": []any{"shp_1"}, "reason": "not_handed"}
	split := map[string]any{"groups": []any{[]any{float64(1)}, []any{float64(2), float64(3)}}, "reference_nos": []any{"R1-A", "R1-B"}}
	savedPayment := map[string]any{"method": "saved_payment_method", "saved_payment_method_id": "spm_1"}
	createPaid := map[string]any{"shipments": []any{map[string]any{"reference_no": "R1"}}, "payment": savedPayment}
	splitPaid := map[string]any{"groups": []any{[]any{float64(1)}, []any{float64(2)}}, "payment": savedPayment}
	rates := map[string]any{"requests": []any{map[string]any{"x": float64(1)}}}
	query := map[string]any{"reference_nos": []any{"R1"}}
	trackers := map[string]any{"tracking_nos": []any{"T1"}}
	listQuery := map[string]any{"status": "completed", "page": 2, "page_size": 50, "handover_no": nil}
	return []jsonOperation{
		{"get_me", func(c *FlowabbitClient) (*APIResponse, error) { return c.Me(ctx) }, "GET", "/me", nil, true},
		{"list_origins", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Origins.List(ctx) }, "GET", "/tms/origins", nil, true},
		{"list_accounts", func(c *FlowabbitClient) (*APIResponse, error) { return c.Bms.Accounts.List(ctx) }, "GET", "/bms/accounts", nil, true},
		{"list_accounts_by_currency", func(c *FlowabbitClient) (*APIResponse, error) { return c.Bms.Accounts.ListByCurrency(ctx, "USD") }, "GET", "/bms/accounts?currency=USD", nil, true},
		{"list_payment_methods", func(c *FlowabbitClient) (*APIResponse, error) { return c.Bms.PaymentMethods.List(ctx) }, "GET", "/bms/payment-methods", nil, true},
		{"list_rates", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Rates.List(ctx, rates) }, "POST", "/tms/rates", rates, true},
		{"query_shipments", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Query(ctx, query) }, "POST", "/tms/shipments/query", query, true},
		{"get_shipment", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Get(ctx, "shp_1") }, "GET", "/tms/shipments/shp_1", nil, true},
		{"cancel_shipment", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Cancel(ctx, "shp_1") }, "POST", "/tms/shipments/shp_1/cancel", nil, true},
		{"split_shipment", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Split(ctx, "shp_1", split) }, "POST", "/tms/shipments/shp_1/split", split, false},
		{"split_shipment_with_payment", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Split(ctx, "shp_1", splitPaid) }, "POST", "/tms/shipments/shp_1/split", splitPaid, false},
		{"create_shipments_with_payment", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Shipments.Create(ctx, createPaid) }, "POST", "/tms/shipments", createPaid, true},
		{"query_trackers", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Trackers.Query(ctx, trackers) }, "POST", "/tms/trackers/query", trackers, true},
		{"request_manifest", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Manifests.Request(ctx, ids) }, "POST", "/tms/shipments/manifest", ids, true},
		{"list_manifests", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Manifests.List(ctx, nil) }, "GET", "/tms/manifests", nil, true},
		{"get_manifest", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Manifests.Get(ctx, "M001") }, "GET", "/tms/manifests/M001", nil, true},
		{"create_handovers", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Handovers.Create(ctx, ids) }, "POST", "/tms/handovers", ids, true},
		{"list_handovers", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Handovers.List(ctx, listQuery) }, "GET", "/tms/handovers?page=2&page_size=50&status=completed", nil, true},
		{"get_handover", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Handovers.Get(ctx, "H001") }, "GET", "/tms/handovers/H001", nil, true},
		{"find_handovers_by_document", func(c *FlowabbitClient) (*APIResponse, error) { return c.Tms.Handovers.FindByDocument(ctx, "F-9") }, "GET", "/tms/handovers/by-document/F-9", nil, true},
		{"list_documents", func(c *FlowabbitClient) (*APIResponse, error) { return c.Doc.Documents.List(ctx, "waybill", "shp_1") }, "GET", "/doc/documents?ref=shp_1&ref_type=waybill", nil, true},
		{"get_document", func(c *FlowabbitClient) (*APIResponse, error) { return c.Doc.Documents.Get(ctx, "doc_1") }, "GET", "/doc/documents/doc_1", nil, true},
		{"list_document_types", func(c *FlowabbitClient) (*APIResponse, error) { return c.Doc.Documents.Types(ctx) }, "GET", "/doc/document-types", nil, true},
		{"remove_handover_items", func(c *FlowabbitClient) (*APIResponse, error) {
			return c.Tms.Handovers.RemoveItems(ctx, "H001", remove)
		}, "POST", "/tms/handovers/H001/items/remove", remove, false},
	}
}

func downloadOperations() []downloadOperation {
	ctx := context.Background()
	return []downloadOperation{
		{"download_document", func(c *FlowabbitClient) (*BinaryResponse, error) { return c.Doc.Documents.Download(ctx, "doc_1") }, "/doc/documents/doc_1/file"},
		{"merge_documents", func(c *FlowabbitClient) (*BinaryResponse, error) {
			return c.Doc.Documents.Merged(ctx, "waybill", "shp_1", nil)
		}, "/doc/documents/merged?ref=shp_1&ref_type=waybill"},
	}
}

func opsClient(t *testing.T, http *fakeHTTPClient) *FlowabbitClient {
	t.Helper()
	http.addJSON("POST", "/oauth/token", 200, map[string]any{"access_token": "tk", "token_type": "Bearer", "expires_in": 3600}, nil)
	client, err := newTestClient(3, http, runtime.NewFakeClock())
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func businessCalls(http *fakeHTTPClient) []recordedCall {
	var out []recordedCall
	for _, c := range http.calls {
		if !strings.HasSuffix(c.URL, "/oauth/token") {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeHTTPClient) addRaw(method, suffix string, resp *HTTPResponse) {
	f.routes = append(f.routes, route{strings.ToUpper(method), suffix, func() *HTTPResponse { return resp }})
}

func TestJSONOperationRequestAndResponse(t *testing.T) {
	for _, op := range jsonOperations() {
		t.Run(op.name, func(t *testing.T) {
			http := newFakeHTTP()
			client := opsClient(t, http)
			http.addJSON(op.method, op.path, 200, map[string]any{"success": true, "data": map[string]any{"op": op.name}},
				map[string]string{"X-Request-Id": "req_1"})

			res, err := op.call(client)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]any{"success": true, "data": map[string]any{"op": op.name}}
			if res.HTTPStatus != 200 || !reflect.DeepEqual(res.Data, want) || res.RequestID != "req_1" {
				t.Fatalf("unexpected response: %+v", res)
			}
			calls := businessCalls(http)
			if len(calls) != 1 {
				t.Fatalf("calls=%d", len(calls))
			}
			c := calls[0]
			if c.Method != op.method || c.URL != opsBase+op.path {
				t.Fatalf("request %s %s", c.Method, c.URL)
			}
			if c.Headers["Authorization"] != "Bearer tk" || c.Headers["Accept"] != "application/json" {
				t.Fatalf("headers %v", c.Headers)
			}
			if _, ok := c.Headers["Idempotency-Key"]; ok {
				t.Fatal("Idempotency-Key must not be sent")
			}
			if op.body == nil {
				if c.Body != nil || c.Headers["Content-Type"] != "" {
					t.Fatalf("unexpected body %q / content type %q", c.Body, c.Headers["Content-Type"])
				}
				return
			}
			var sent map[string]any
			if err := json.Unmarshal(c.Body, &sent); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sent, op.body) || c.Headers["Content-Type"] != "application/json" {
				t.Fatalf("body %v", sent)
			}
		})
	}
}

func TestJSONOperationRetryRule(t *testing.T) {
	for _, op := range jsonOperations() {
		t.Run(op.name, func(t *testing.T) {
			http := newFakeHTTP()
			client := opsClient(t, http)
			http.addSequence(op.method, op.path, []*HTTPResponse{
				{Status: 503, Headers: map[string]string{"Retry-After": "0"}, Body: []byte(`{"code":"OAUTH_SERVICE_UNAVAILABLE"}`)},
				{Status: 200, Body: []byte(`{"success":true}`)},
			})

			res, err := op.call(client)
			if op.retried {
				if err != nil || !reflect.DeepEqual(res.Data, map[string]any{"success": true}) {
					t.Fatalf("res=%v err=%v", res, err)
				}
				if n := len(businessCalls(http)); n != 2 {
					t.Fatalf("calls=%d, want 2", n)
				}
				return
			}
			var apiErr *runtime.APIError
			if !errors.As(err, &apiErr) || !apiErr.IsServer() || apiErr.ErrorCode != "OAUTH_SERVICE_UNAVAILABLE" {
				t.Fatalf("err=%v", err)
			}
			if n := len(businessCalls(http)); n != 1 {
				t.Fatalf("%s must not be retried automatically: calls=%d", op.name, n)
			}
		})
	}
}

func TestDownloadReturnsBytesAndContentType(t *testing.T) {
	for _, op := range downloadOperations() {
		t.Run(op.name, func(t *testing.T) {
			http := newFakeHTTP()
			client := opsClient(t, http)
			payload := []byte("%PDF-1.7\n\xff\xfe\x00binary")
			http.addRaw("GET", op.path, &HTTPResponse{Status: 200, Body: payload, Headers: map[string]string{
				"Content-Type":        "application/pdf",
				"Content-Disposition": `attachment; filename="x.pdf"; filename*=UTF-8''na%C3%AFve.pdf`,
				"X-Request-Id":        "req_dl",
				"RateLimit-Remaining": "9",
			}})

			res, err := op.call(client)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(res.Content, payload) || res.ContentType != "application/pdf" || res.Filename != "naïve.pdf" ||
				res.RequestID != "req_dl" || res.RateLimit.Remaining == nil || *res.RateLimit.Remaining != 9 {
				t.Fatalf("unexpected response: %+v", res)
			}
			calls := businessCalls(http)
			if len(calls) != 1 || calls[0].Method != "GET" || calls[0].URL != opsBase+op.path ||
				calls[0].Headers["Accept"] != "*/*" || calls[0].Body != nil {
				t.Fatalf("calls %+v", calls)
			}
		})
	}
}

func TestDownloadErrorMapsProblemDetails(t *testing.T) {
	for _, op := range downloadOperations() {
		t.Run(op.name, func(t *testing.T) {
			http := newFakeHTTP()
			client := opsClient(t, http)
			http.addJSON("GET", op.path, 409, map[string]any{
				"type": "about:blank", "status": 409, "code": "TMS_LABEL_NOT_READY", "detail": "not ready", "request_id": "req_409",
			}, map[string]string{"Content-Type": "application/problem+json"})

			_, err := op.call(client)
			var apiErr *runtime.APIError
			if !errors.As(err, &apiErr) || !apiErr.IsValidation() || apiErr.ErrorCode != "TMS_LABEL_NOT_READY" ||
				apiErr.APIMessage != "not ready" || apiErr.RequestID != "req_409" {
				t.Fatalf("err=%v", err)
			}
			if n := len(businessCalls(http)); n != 1 {
				t.Fatalf("calls=%d", n)
			}
		})
	}
}

func TestDownloadWithoutDispositionHasNoFilename(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	http.addRaw("GET", "/doc/documents/doc_1/file", &HTTPResponse{Status: 200, Body: []byte("^XA^XZ"),
		Headers: map[string]string{"Content-Type": "application/octet-stream"}})

	res, err := client.Doc.Documents.Download(context.Background(), "doc_1")
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Content) != "^XA^XZ" || res.ContentType != "application/octet-stream" || res.Filename != "" {
		t.Fatalf("unexpected response: %+v", res)
	}
}

func TestDownloadIsRetriedLikeAGet(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	http.addSequence("GET", "/doc/documents/doc_1/file", []*HTTPResponse{
		{Status: 502, Headers: map[string]string{"Retry-After": "0"}},
		{Status: 200, Headers: map[string]string{"Content-Type": "application/pdf"}, Body: []byte("%PDF")},
	})

	res, err := client.Doc.Documents.Download(context.Background(), "doc_1")
	if err != nil || string(res.Content) != "%PDF" {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if n := len(businessCalls(http)); n != 2 {
		t.Fatalf("calls=%d", n)
	}
}

func TestPathParametersArePercentEncoded(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	encoded := "/tms/handovers/by-document/A%2FB%20%3F%23%C3%A4~"
	http.addJSON("GET", encoded, 200, map[string]any{"ok": true}, nil)

	if _, err := client.Tms.Handovers.FindByDocument(context.Background(), "A/B ?#ä~"); err != nil {
		t.Fatal(err)
	}
	if got := businessCalls(http)[0].URL; got != opsBase+encoded {
		t.Fatalf("url=%s", got)
	}
}

func TestQueryValuesAreSortedAndPercentEncoded(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	path := "/tms/manifests?manifest_no=M%2F1%26x%3D&page=1&status=partial%20failed"
	http.addJSON("GET", path, 200, map[string]any{"ok": true}, nil)

	if _, err := client.Tms.Manifests.List(context.Background(), map[string]any{"status": "partial failed", "page": 1, "manifest_no": "M/1&x="}); err != nil {
		t.Fatal(err)
	}
	if got := businessCalls(http)[0].URL; got != opsBase+path {
		t.Fatalf("url=%s", got)
	}
}

func TestInvalidPathParameterRejectedBeforeAnyRequest(t *testing.T) {
	for _, bad := range []string{"", ".", ".."} {
		http := newFakeHTTP()
		client := opsClient(t, http)
		_, errA := client.Tms.Shipments.Cancel(context.Background(), bad)
		_, errB := client.Doc.Documents.Download(context.Background(), bad)
		if !errors.Is(errA, ErrInvalidPathParameter) || !strings.Contains(errA.Error(), "shipmentID") {
			t.Fatalf("%q: errA=%v", bad, errA)
		}
		if !errors.Is(errB, ErrInvalidPathParameter) || !strings.Contains(errB.Error(), "documentID") {
			t.Fatalf("%q: errB=%v", bad, errB)
		}
		if len(http.calls) != 0 {
			t.Fatalf("%q: requests were sent", bad)
		}
	}
}

func TestDocumentsMergedPassesEveryParameterThrough(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	path := "/doc/documents/merged?document_ids=doc_c%2Cdoc_a&print_media=a4&ref=shp_1&ref_type=waybill" +
		"&sources=carrier%2Ccustomer&types=customs_declaration%2Ccommercial_invoice"
	http.addRaw("GET", path, &HTTPResponse{Status: 200, Body: []byte("%PDF"), Headers: map[string]string{"Content-Type": "application/pdf"}})

	res, err := client.Doc.Documents.Merged(context.Background(), "waybill", "shp_1", &MergedDocumentsOptions{
		Types:       []string{"customs_declaration", "commercial_invoice"},
		Sources:     []string{"carrier", "customer"},
		PrintMedia:  "a4",
		DocumentIDs: []string{"doc_c", "doc_a"},
	})
	if err != nil || string(res.Content) != "%PDF" {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if calls := businessCalls(http); len(calls) != 1 || calls[0].URL != opsBase+path {
		t.Fatalf("calls %+v", calls)
	}
}

func TestDownloadFollowsRedirectWithoutAuthorization(t *testing.T) {
	http := newFakeHTTP()
	client := opsClient(t, http)
	signed := "https://files.example.test/apps/1/doc_1.pdf?sig=abc"
	http.addRaw("GET", "/doc/documents/doc_1/file", &HTTPResponse{Status: 302, Headers: map[string]string{"Location": signed}})
	http.addRaw("GET", "/apps/1/doc_1.pdf?sig=abc", &HTTPResponse{Status: 200, Body: []byte("%PDF-1.7"),
		Headers: map[string]string{"Content-Type": "application/pdf"}})

	res, err := client.Doc.Documents.Download(context.Background(), "doc_1")
	if err != nil || res.HTTPStatus != 200 || string(res.Content) != "%PDF-1.7" || res.ContentType != "application/pdf" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	calls := businessCalls(http)
	if len(calls) != 2 || calls[0].URL != opsBase+"/doc/documents/doc_1/file" || calls[1].Method != "GET" || calls[1].URL != signed {
		t.Fatalf("calls %+v", calls)
	}
	if calls[0].Headers["Authorization"] != "Bearer tk" {
		t.Fatalf("first hop headers %v", calls[0].Headers)
	}
	if _, ok := calls[1].Headers["Authorization"]; ok || calls[1].Body != nil {
		t.Fatalf("second hop must not carry Authorization: %v", calls[1].Headers)
	}
}

func TestRetiredDownloadMethodsAreGone(t *testing.T) {
	for _, tc := range []struct {
		resource any
		method   string
	}{
		{&ShipmentsResource{}, "Label"},
		{&ManifestsResource{}, "DownloadDocument"},
		{&HandoversResource{}, "DownloadDocument"},
	} {
		if _, ok := reflect.TypeOf(tc.resource).MethodByName(tc.method); ok {
			t.Fatalf("%T still has %s", tc.resource, tc.method)
		}
	}
}
