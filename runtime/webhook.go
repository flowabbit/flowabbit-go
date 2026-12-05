package runtime

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Webhook header names of the Standard Webhooks specification
// (https://www.standardwebhooks.com). Lookup is case-insensitive.
const (
	HeaderWebhookID        = "webhook-id"
	HeaderWebhookTimestamp = "webhook-timestamp"
	HeaderWebhookSignature = "webhook-signature"
	// HeaderWebhookEventType is a routing convenience sent with every delivery;
	// it is not signed, so the verified event type comes from the signed body.
	HeaderWebhookEventType = "X-Flowabbit-Event"
)

const webhookSecretPrefix = "whsec_"

// WebhookEvent is the verified webhook value object.
//
// Payload is typed as any (decoded JSON: map / slice / nil) rather than one
// of the WebhookEvent*Payload schemas, so new event types and fields never
// break decoding.
type WebhookEvent struct {
	EventID   string
	EventType string
	Timestamp int64
	RawBody   []byte
	Payload   any
}

// DedupHook reports whether the given event_id was already processed.
// Returning true makes WebhookVerifier raise ErrWebhookDuplicateEvent.
//
// The SDK is stateless; 30-day dedup storage is the customer's
// responsibility.
type DedupHook func(eventID string) bool

// WebhookVerifier validates Standard Webhooks signatures, enforces a
// timestamp skew window, and optionally calls a customer-supplied dedup hook.
type WebhookVerifier struct {
	key         []byte
	skewSeconds int
	dedupHook   DedupHook
	clock       Clock
}

// NewWebhookVerifier returns a verifier for a whsec_<base64> signing secret
// (24-64 decoded bytes). dedupHook may be nil. clock may be nil (defaults to
// SystemClock).
func NewWebhookVerifier(secret string, skewSeconds int, dedupHook DedupHook, clock Clock) (*WebhookVerifier, error) {
	if secret == "" {
		return nil, errors.New("WebhookVerifier: secret is required")
	}
	if !strings.HasPrefix(secret, webhookSecretPrefix) {
		return nil, errors.New("WebhookVerifier: secret must be whsec_<base64>")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, webhookSecretPrefix))
	if err != nil {
		return nil, errors.New("WebhookVerifier: secret must be whsec_<base64>")
	}
	if len(key) < 24 || len(key) > 64 {
		return nil, errors.New("WebhookVerifier: secret must decode to 24-64 bytes")
	}
	if skewSeconds < 0 {
		return nil, errors.New("WebhookVerifier: skewSeconds must be >= 0")
	}
	if clock == nil {
		clock = SystemClock{}
	}
	return &WebhookVerifier{key: key, skewSeconds: skewSeconds, dedupHook: dedupHook, clock: clock}, nil
}

// Verify checks the signature (any of the space-separated v1 signatures,
// constant-time compare), the timestamp skew and (optionally) dedup. Returns
// a typed error matching ErrWebhookSignature or ErrWebhookDuplicateEvent on
// failure. The header map is case-insensitive.
func (v *WebhookVerifier) Verify(headers map[string]string, rawBody []byte) (*WebhookEvent, error) {
	eventID := ciGet(headers, HeaderWebhookID)
	tsStr := ciGet(headers, HeaderWebhookTimestamp)
	signature := ciGet(headers, HeaderWebhookSignature)
	for _, pair := range []struct{ name, value string }{
		{HeaderWebhookID, eventID},
		{HeaderWebhookTimestamp, tsStr},
		{HeaderWebhookSignature, signature},
	} {
		if pair.value == "" {
			return nil, &WebhookSignatureError{Reason: "missing header: " + pair.name}
		}
	}

	timestamp, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil, &WebhookSignatureError{Reason: "invalid timestamp: " + tsStr}
	}
	delta := int64(v.clock.Now()) - timestamp
	if delta < 0 {
		delta = -delta
	}
	if delta > int64(v.skewSeconds) {
		return nil, &WebhookSignatureError{Reason: "timestamp skew exceeds " + strconv.Itoa(v.skewSeconds) + "s"}
	}

	mac := hmac.New(sha256.New, v.key)
	mac.Write([]byte(eventID + "." + tsStr + "."))
	mac.Write(rawBody)
	expected := []byte("v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	matched := false
	for _, candidate := range strings.Split(signature, " ") {
		if hmac.Equal(expected, []byte(candidate)) {
			matched = true
		}
	}
	if !matched {
		return nil, &WebhookSignatureError{Reason: "signature mismatch"}
	}

	var payload any
	if len(rawBody) > 0 {
		_ = json.Unmarshal(rawBody, &payload)
	}
	eventType := ""
	if object, ok := payload.(map[string]any); ok {
		eventType, _ = object["event_type"].(string)
	}
	if eventType == "" {
		return nil, &WebhookSignatureError{Reason: "signed body has no event_type"}
	}

	if v.dedupHook != nil && v.dedupHook(eventID) {
		return nil, &WebhookDuplicateEventError{EventID: eventID, EventType: eventType, Timestamp: timestamp}
	}
	return &WebhookEvent{EventID: eventID, EventType: eventType, Timestamp: timestamp, RawBody: rawBody, Payload: payload}, nil
}
