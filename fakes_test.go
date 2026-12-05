package flowabbit

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// fakeHTTPClient is an in-memory HTTPClient used by smoke + boundary tests.
type fakeHTTPClient struct {
	calls  []recordedCall
	routes []route
}

type recordedCall struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    []byte
}

type route struct {
	method  string
	suffix  string
	respond func() *HTTPResponse
}

func newFakeHTTP() *fakeHTTPClient { return &fakeHTTPClient{} }

func (f *fakeHTTPClient) addJSON(method, suffix string, status int, payload any, headers map[string]string) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	resp := &HTTPResponse{Status: status, Headers: headers, Body: body}
	f.routes = append(f.routes, route{strings.ToUpper(method), suffix, func() *HTTPResponse { return resp }})
}

func (f *fakeHTTPClient) addSequence(method, suffix string, responses []*HTTPResponse) {
	idx := 0
	f.routes = append(f.routes, route{
		method: strings.ToUpper(method),
		suffix: suffix,
		respond: func() *HTTPResponse {
			r := responses[idx]
			if idx < len(responses)-1 {
				idx++
			}
			return r
		},
	})
}

func (f *fakeHTTPClient) Request(_ context.Context, method, url string, headers map[string]string, body []byte, _ time.Duration) (*HTTPResponse, error) {
	f.calls = append(f.calls, recordedCall{
		Method:  strings.ToUpper(method),
		URL:     url,
		Headers: cloneStrMap(headers),
		Body:    body,
	})
	for _, r := range f.routes {
		if r.method == strings.ToUpper(method) && strings.HasSuffix(url, r.suffix) {
			return r.respond(), nil
		}
	}
	return &HTTPResponse{
		Status: 404,
		Body:   []byte(`{"error_code":"route_not_mocked"}`),
	}, nil
}

func cloneStrMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func filterCalls(calls []recordedCall, suffix string) []recordedCall {
	var out []recordedCall
	for _, c := range calls {
		if strings.HasSuffix(c.URL, suffix) {
			out = append(out, c)
		}
	}
	return out
}

// newTestClient builds a FlowabbitClient wired with a fake HTTP + fake
// clock that share state with the caller for assertions.
//
// maxRetries is honoured exactly (passed via an explicit RetryPolicy so
// the boundary test for max_retries=0 is not collapsed into Options'
// zero-value-means-default-3 carve-out). jitter is disabled for
// determinism, mirroring the Python/PHP/Java boundary regression tests.
func newTestClient(maxRetries int, http HTTPClient, clock runtime.Clock) (*FlowabbitClient, error) {
	retry, err := runtime.NewRetryPolicyDetailed(maxRetries, 0.5, 30.0, true, true, false)
	if err != nil {
		return nil, err
	}
	return New(Options{
		ClientID:     "cid",
		ClientSecret: "secret",
		BaseURL:      "https://api.example.test",
		HTTP:         http,
		Clock:        clock,
		Retry:        retry,
	})
}
