// Package runtime provides the SDK helper components (token manager, retry
// policy, rate-limit parsing, webhook verifier, clock) plus the typed error
// model.
//
// The two webhook errors are exposed as **sibling sentinels** — ErrWebhookSignature and ErrWebhookDuplicateEvent — neither
// wraps the other. Callers route on errors.Is:
//
//	if errors.Is(err, runtime.ErrWebhookDuplicateEvent) {
//	    // normal idempotent dedup — ACK 200
//	} else if errors.Is(err, runtime.ErrWebhookSignature) {
//	    // real auth failure — reject + alert
//	}
package runtime

import (
	"errors"
	"fmt"
)

// Sentinel errors.
var (
	// ErrWebhookSignature wraps any auth-level webhook failure (bad HMAC,
	// timestamp skew, missing required header).
	ErrWebhookSignature = errors.New("flowabbit: webhook signature invalid")

	// ErrWebhookDuplicateEvent is raised when the dedup hook reports the
	// event was already processed. Sibling of ErrWebhookSignature — NOT
	// wrapped by it.
	ErrWebhookDuplicateEvent = errors.New("flowabbit: webhook duplicate event")

	// ErrNetwork wraps connect / read / DNS / TCP-reset failures (no HTTP
	// response received).
	ErrNetwork = errors.New("flowabbit: network error")

	// ErrOAuth wraps OAuth2 token endpoint failures (RFC 6749 §5.2).
	ErrOAuth = errors.New("flowabbit: oauth error")
)

// APIError is the typed error for business endpoints (CustomerErrorResponse
// envelope).
//
// Five HTTP status classes are distinguished by HTTPStatus; callers switch
// on ErrorCode (see the error directory in the API documentation) rather
// than on per-code types.
type APIError struct {
	HTTPStatus  int
	ErrorCode   string
	APIMessage  string
	RequestID   string
	RawResponse any
}

// Error implements the error interface.
func (e *APIError) Error() string {
	return fmt.Sprintf("[%d %s] %s", e.HTTPStatus, e.ErrorCode, e.APIMessage)
}

// IsValidation reports whether the error is a 4xx (other than 401/403/429).
func (e *APIError) IsValidation() bool {
	if e == nil {
		return false
	}
	return e.HTTPStatus >= 400 && e.HTTPStatus < 500 &&
		e.HTTPStatus != 401 && e.HTTPStatus != 403 && e.HTTPStatus != 429
}

// IsAuth reports whether the error is 401 or 403.
func (e *APIError) IsAuth() bool {
	if e == nil {
		return false
	}
	return e.HTTPStatus == 401 || e.HTTPStatus == 403
}

// IsRateLimit reports whether the error is 429.
func (e *APIError) IsRateLimit() bool {
	return e != nil && e.HTTPStatus == 429
}

// IsServer reports whether the error is 5xx.
func (e *APIError) IsServer() bool {
	if e == nil {
		return false
	}
	return e.HTTPStatus >= 500 && e.HTTPStatus < 600
}

// OAuthError is the typed error for OAuth2 token endpoint failures.
type OAuthError struct {
	OAuthCode        string // "invalid_client", "invalid_grant", etc.
	ErrorDescription string
	HTTPStatus       int
	RawResponse      any
}

// Error implements the error interface.
func (e *OAuthError) Error() string {
	if e.ErrorDescription == "" {
		return fmt.Sprintf("OAuth error: %s", e.OAuthCode)
	}
	return fmt.Sprintf("OAuth error: %s — %s", e.OAuthCode, e.ErrorDescription)
}

// Is implements errors.Is so callers can match the ErrOAuth sentinel.
func (e *OAuthError) Is(target error) bool {
	return target == ErrOAuth
}

// NetworkError wraps a transport-level failure.
type NetworkError struct {
	Message string
	Cause   error
}

// Error implements the error interface.
func (e *NetworkError) Error() string {
	if e.Cause == nil {
		return fmt.Sprintf("flowabbit: network error: %s", e.Message)
	}
	return fmt.Sprintf("flowabbit: network error: %s (%s)", e.Message, e.Cause.Error())
}

// Unwrap returns the underlying transport cause.
func (e *NetworkError) Unwrap() error {
	return e.Cause
}

// Is implements errors.Is so callers can match the ErrNetwork sentinel.
func (e *NetworkError) Is(target error) bool {
	return target == ErrNetwork
}

// WebhookSignatureError implements errors.Is(err, ErrWebhookSignature).
// Sibling of WebhookDuplicateEventError.
type WebhookSignatureError struct {
	Reason string
}

// Error implements the error interface.
func (e *WebhookSignatureError) Error() string {
	return "flowabbit: webhook signature invalid: " + e.Reason
}

// Is matches the ErrWebhookSignature sentinel ONLY; never matches the
// duplicate sentinel.
func (e *WebhookSignatureError) Is(target error) bool {
	return target == ErrWebhookSignature
}

// WebhookDuplicateEventError carries the event identity that the dedup hook
// rejected. Sibling of WebhookSignatureError.
type WebhookDuplicateEventError struct {
	EventID   string
	EventType string
	Timestamp int64
}

// Error implements the error interface.
func (e *WebhookDuplicateEventError) Error() string {
	return fmt.Sprintf("flowabbit: duplicate webhook event: %s (%s)", e.EventID, e.EventType)
}

// Is matches the ErrWebhookDuplicateEvent sentinel ONLY; never matches the
// signature sentinel.
func (e *WebhookDuplicateEventError) Is(target error) bool {
	return target == ErrWebhookDuplicateEvent
}

// BatchEntryError is the value type for OpenAPI V1EntryError schema entries
// in batch results.
//
// NOT an error — returned as a value alongside successful results. Iterate
// batch outputs and check via type assertion or a typed slice. The same
// name is used by the Python, PHP and Java SDKs.
type BatchEntryError struct {
	ErrorCode  string
	APIMessage string
	RequestID  string
	Index      int
}

// FromCustomerErrorResponse maps (httpStatus, parsed CustomerErrorResponse)
// to a typed *APIError.
//
// The returned error always has the correct HTTPStatus set; callers can
// branch via APIError.IsAuth() / IsRateLimit() / IsServer() /
// IsValidation(), or switch on .ErrorCode.
func FromCustomerErrorResponse(httpStatus int, body map[string]any, raw any) *APIError {
	if body == nil {
		body = map[string]any{}
	}
	// Problem Details wire: code / detail / request_id. Legacy fields and
	// OAuth token-endpoint fields (error, error_description) are not read
	// here; the token manager has its own RFC 6749 adapter.
	errorCode := problemString(body["code"], "unknown_error")
	message := problemString(body["detail"], "")
	requestID := problemString(body["request_id"], "")
	return &APIError{
		HTTPStatus:  httpStatus,
		ErrorCode:   errorCode,
		APIMessage:  message,
		RequestID:   requestID,
		RawResponse: raw,
	}
}

// problemString accepts only non-empty JSON strings; numbers, objects and
// other values are never coerced into business metadata.
func problemString(value any, fallback string) string {
	if s, ok := value.(string); ok && s != "" {
		return s
	}
	return fallback
}

func stringOr(value any, fallback string) string {
	if value == nil {
		return fallback
	}
	if s, ok := value.(string); ok {
		if s == "" {
			return fallback
		}
		return s
	}
	return fmt.Sprintf("%v", value)
}
