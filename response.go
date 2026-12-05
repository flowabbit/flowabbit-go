package flowabbit

import (
	"github.com/flowabbit/flowabbit-go/runtime"
)

// APIResponse wraps a successful business-endpoint result.
//
// Data is the **untyped** parsed JSON body — either map[string]any
// (object), []any (array), or nil (204 / empty body).
type APIResponse struct {
	Data       any // map[string]any | []any | nil
	RateLimit  runtime.RateLimitInfo
	RequestID  string
	HTTPStatus int
	Raw        *HTTPResponse
}

// BinaryResponse is a downloaded file (label, carrier form, handover sheet).
//
// Content is the response body as raw bytes, never parsed as JSON;
// ContentType is the Content-Type header ("" when absent); Filename comes
// from Content-Disposition when the server sends one ("" otherwise) and is
// the server's suggestion only: sanitize it before using it as a local path.
type BinaryResponse struct {
	Content     []byte
	ContentType string
	Filename    string
	RateLimit   runtime.RateLimitInfo
	RequestID   string
	HTTPStatus  int
	Raw         *HTTPResponse
}
