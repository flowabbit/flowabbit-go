package runtime

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
)

// Standard Webhooks specification test vector.
const (
	specSecret    = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
	specID        = "msg_p5jXN8AQM9LWM0D4loKWxJek"
	specTS        = int64(1614265330)
	specBody      = `{"test": 2432232314}`
	specSignature = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="
	otherSecret   = "whsec_AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA="
	testBody      = `{"event_type":"shipment.delivered","shipment_id":"shp_1"}`
)

func sign(secret, id string, ts int64, body []byte) string {
	key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + strconv.FormatInt(ts, 10) + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func signedHeaders(body []byte, ts int64) map[string]string {
	return map[string]string{
		"webhook-id":        "evt_abc123",
		"webhook-timestamp": strconv.FormatInt(ts, 10),
		"webhook-signature": sign(specSecret, "evt_abc123", ts, body),
		"X-Flowabbit-Event": "shipment.delivered",
	}
}

func verifier(t *testing.T, secret string, clock Clock, hook DedupHook) *WebhookVerifier {
	t.Helper()
	v, err := NewWebhookVerifier(secret, 300, hook, clock)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSpecVectorSignature(t *testing.T) {
	if got := sign(specSecret, specID, specTS, []byte(specBody)); got != specSignature {
		t.Fatalf("spec vector: %s", got)
	}
	clock := &FakeClock{NowSeconds: float64(specTS)}
	v := verifier(t, specSecret, clock, nil)
	headers := map[string]string{"webhook-id": specID, "webhook-timestamp": strconv.FormatInt(specTS, 10), "webhook-signature": specSignature}
	_, err := v.Verify(headers, []byte(specBody))
	if err == nil || !strings.Contains(err.Error(), "no event_type") {
		t.Fatalf("vector signature verifies, the body without event_type is rejected after it: %v", err)
	}
}

func TestValidSignatureAccepted(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	event, err := verifier(t, specSecret, clock, nil).Verify(signedHeaders(body, int64(clock.Now())), body)
	if err != nil {
		t.Fatal(err)
	}
	if event.EventID != "evt_abc123" || event.EventType != "shipment.delivered" {
		t.Fatalf("unexpected event %+v", event)
	}
}

func TestAnyOfSpaceSeparatedSignaturesAccepted(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	ts := int64(clock.Now())
	headers := signedHeaders(body, ts)
	headers["webhook-signature"] = sign(otherSecret, "evt_abc123", ts, body) + " " + headers["webhook-signature"]
	for _, secret := range []string{specSecret, otherSecret} {
		if _, err := verifier(t, secret, clock, nil).Verify(headers, body); err != nil {
			t.Fatalf("%s: %v", secret, err)
		}
	}
}

func TestBadSignatureRejected(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	ts := int64(clock.Now())
	cases := []map[string]string{signedHeaders(body, ts), signedHeaders(body, ts), signedHeaders(body, ts)}
	cases[0]["webhook-signature"] = sign(otherSecret, "evt_abc123", ts, body)
	cases[1]["webhook-id"] = "evt_other"
	cases[2]["webhook-timestamp"] = strconv.FormatInt(ts-1, 10)
	for _, headers := range cases {
		_, err := verifier(t, specSecret, clock, nil).Verify(headers, body)
		if !errors.Is(err, ErrWebhookSignature) || !strings.Contains(err.Error(), "signature mismatch") {
			t.Fatalf("expected signature mismatch, got %v", err)
		}
	}
	_, err := verifier(t, specSecret, clock, nil).Verify(signedHeaders(body, ts), []byte(strings.Replace(testBody, "shp_1", "shp_2", 1)))
	if !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("body tamper must fail: %v", err)
	}
}

func TestTimestampSkewRejected(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	for _, delta := range []int64{-301, 301} {
		_, err := verifier(t, specSecret, clock, nil).Verify(signedHeaders(body, int64(clock.Now())+delta), body)
		if !errors.Is(err, ErrWebhookSignature) || !strings.Contains(err.Error(), "skew") {
			t.Fatalf("expected skew error, got %v", err)
		}
	}
	if _, err := verifier(t, specSecret, clock, nil).Verify(signedHeaders(body, int64(clock.Now())-300), body); err != nil {
		t.Fatal(err)
	}
}

func TestMissingHeaderRejected(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	for _, name := range []string{"webhook-id", "webhook-timestamp", "webhook-signature"} {
		headers := signedHeaders(body, int64(clock.Now()))
		delete(headers, name)
		_, err := verifier(t, specSecret, clock, nil).Verify(headers, body)
		if !errors.Is(err, ErrWebhookSignature) || !strings.Contains(err.Error(), "missing header: "+name) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestLegacyHeadersAreNotAccepted(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	headers := map[string]string{
		"X-Flowabbit-Signature": "deadbeef", "X-Flowabbit-Timestamp": strconv.FormatInt(int64(clock.Now()), 10),
		"X-Flowabbit-Event-Id": "evt_abc123", "X-Flowabbit-Event": "shipment.delivered",
	}
	if _, err := verifier(t, specSecret, clock, nil).Verify(headers, body); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("legacy headers must be rejected: %v", err)
	}
}

func TestEventTypeComesFromSignedBody(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	headers := signedHeaders(body, int64(clock.Now()))
	headers["X-Flowabbit-Event"] = "spoofed.event"
	event, err := verifier(t, specSecret, clock, nil).Verify(headers, body)
	if err != nil || event.EventType != "shipment.delivered" {
		t.Fatalf("event type must come from the signed body: %+v %v", event, err)
	}
	delete(headers, "X-Flowabbit-Event")
	if _, err := verifier(t, specSecret, clock, nil).Verify(headers, body); err != nil {
		t.Fatalf("routing header is optional: %v", err)
	}
}

func TestDedupHookRaisesDuplicateEventError(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	var seen []string
	v := verifier(t, specSecret, clock, func(id string) bool { seen = append(seen, id); return true })
	_, err := v.Verify(signedHeaders(body, int64(clock.Now())), body)
	if !errors.Is(err, ErrWebhookDuplicateEvent) || errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("expected duplicate (not signature) error, got %v", err)
	}
	var dup *WebhookDuplicateEventError
	if !errors.As(err, &dup) || dup.EventID != "evt_abc123" || dup.EventType != "shipment.delivered" {
		t.Fatalf("duplicate details: %+v", dup)
	}
	if len(seen) != 1 || seen[0] != "evt_abc123" {
		t.Fatalf("hook calls: %v", seen)
	}
	if _, err := verifier(t, specSecret, clock, func(string) bool { return false }).Verify(signedHeaders(body, int64(clock.Now())), body); err != nil {
		t.Fatal(err)
	}
}

func TestCaseInsensitiveHeaders(t *testing.T) {
	clock := NewFakeClock()
	body := []byte(testBody)
	headers := map[string]string{}
	for k, val := range signedHeaders(body, int64(clock.Now())) {
		headers[strings.ToUpper(k)] = val
	}
	if _, err := verifier(t, specSecret, clock, nil).Verify(headers, body); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidSecretRejected(t *testing.T) {
	short := "whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 23))
	for _, secret := range []string{"", "plain-secret", "whsec_not*base64", short} {
		if _, err := NewWebhookVerifier(secret, 300, nil, nil); err == nil {
			t.Fatalf("secret %q must be rejected", secret)
		}
	}
}
