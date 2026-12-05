package flowabbit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// HTTPResponse is the pluggable-transport response value.
type HTTPResponse struct {
	Status  int
	Headers map[string]string
	Body    []byte
}

// HTTPClient is the pluggable transport. Tests inject a fake; production
// uses StdHTTPClient (stdlib net/http).
//
// The SDK uses the Go standard library only; no third-party HTTP
// dependency.
type HTTPClient interface {
	Request(ctx context.Context, method, url string, headers map[string]string, body []byte, timeout time.Duration) (*HTTPResponse, error)
}

// StdHTTPClient implements HTTPClient using net/http.
type StdHTTPClient struct {
	defaultTimeout time.Duration
	client         *http.Client
}

// NewStdHTTPClient constructs an HTTPClient backed by net/http. The
// underlying *http.Client is created once and reused for the lifetime of
// the instance.
func NewStdHTTPClient(defaultTimeout time.Duration) *StdHTTPClient {
	if defaultTimeout <= 0 {
		defaultTimeout = 30 * time.Second
	}
	return &StdHTTPClient{
		defaultTimeout: defaultTimeout,
		client: &http.Client{
			Timeout: defaultTimeout,
			// Disable auto-follow: a 3xx is returned as it is. A document
			// download's 302 (signed storage link) is followed by the client
			// itself without the Authorization header.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Request executes a single HTTP request. Network failures are returned as
// runtime.NetworkError (matches the cross-language contract).
func (c *StdHTTPClient) Request(ctx context.Context, method, url string, headers map[string]string, body []byte, timeout time.Duration) (*HTTPResponse, error) {
	if timeout <= 0 {
		timeout = c.defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), url, bodyReader)
	if err != nil {
		return nil, &runtime.NetworkError{Message: "build request: " + err.Error(), Cause: err}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, &runtime.NetworkError{Message: err.Error(), Cause: err}
	}
	defer resp.Body.Close()

	respBody, readErr := io.ReadAll(resp.Body)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return nil, &runtime.NetworkError{Message: "read response body: " + readErr.Error(), Cause: readErr}
	}

	out := &HTTPResponse{
		Status:  resp.StatusCode,
		Headers: make(map[string]string, len(resp.Header)),
		Body:    respBody,
	}
	for k, vs := range resp.Header {
		if len(vs) > 0 {
			out.Headers[k] = strings.Join(vs, ", ")
		}
	}
	return out, nil
}
