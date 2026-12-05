package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// fakeTokenRequester is a deterministic TokenRequester for unit tests.
type fakeTokenRequester struct {
	calls   int
	respond func(call int) (status int, body []byte, err error)
}

func (f *fakeTokenRequester) Request(_ context.Context, _, _ string, _ map[string]string, _ []byte, _ time.Duration) (int, []byte, error) {
	f.calls++
	return f.respond(f.calls)
}

func okPayload(token string, expiresIn int) []byte {
	b, _ := json.Marshal(map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
	})
	return b
}

func TestFetchCachesUntilExpiryBuffer(t *testing.T) {
	clock := NewFakeClock()
	req := &fakeTokenRequester{respond: func(call int) (int, []byte, error) {
		return 200, okPayload("tk", 3600), nil
	}}

	mgr, err := NewTokenManager("cid", "secret", "https://x.test/oauth/token", req, 60.0, clock)
	if err != nil {
		t.Fatal(err)
	}

	t1, err := mgr.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t2, err := mgr.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if t1 != t2 {
		t.Fatal("second fetch should reuse cached AccessToken (same pointer)")
	}
	if req.calls != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", req.calls)
	}

	clock.Advance(3600 - 60 - 1)
	if _, err := mgr.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if req.calls != 1 {
		t.Fatalf("still within buffer, expected 1 call, got %d", req.calls)
	}

	clock.Advance(2)
	if _, err := mgr.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if req.calls != 2 {
		t.Fatalf("buffer crossed, expected 2 calls, got %d", req.calls)
	}
}

func TestInvalidateForcesRefetch(t *testing.T) {
	clock := NewFakeClock()
	req := &fakeTokenRequester{respond: func(call int) (int, []byte, error) {
		return 200, okPayload("tk", 3600), nil
	}}
	mgr, _ := NewTokenManager("cid", "secret", "https://x.test/oauth/token", req, 60.0, clock)
	if _, err := mgr.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	mgr.Invalidate()
	if _, err := mgr.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if req.calls != 2 {
		t.Fatalf("expected 2 calls after invalidate, got %d", req.calls)
	}
}

func TestOAuthErrorResponseRaisesTypedError(t *testing.T) {
	clock := NewFakeClock()
	req := &fakeTokenRequester{respond: func(call int) (int, []byte, error) {
		body, _ := json.Marshal(map[string]any{
			"error":             "invalid_client",
			"error_description": "bad secret",
		})
		return 401, body, nil
	}}
	mgr, _ := NewTokenManager("cid", "secret", "https://x.test/oauth/token", req, 60.0, clock)
	_, err := mgr.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected OAuthError")
	}
	var oauthErr *OAuthError
	if !errors.As(err, &oauthErr) {
		t.Fatalf("error is not *OAuthError: %T", err)
	}
	if oauthErr.OAuthCode != "invalid_client" {
		t.Errorf("OAuthCode=%q", oauthErr.OAuthCode)
	}
	if oauthErr.HTTPStatus != 401 {
		t.Errorf("HTTPStatus=%d", oauthErr.HTTPStatus)
	}
	if !errors.Is(err, ErrOAuth) {
		t.Errorf("errors.Is(err, ErrOAuth) must be true")
	}
}

func TestEmptyCredentialsRejected(t *testing.T) {
	req := &fakeTokenRequester{respond: func(int) (int, []byte, error) { return 200, nil, nil }}
	if _, err := NewTokenManager("", "x", "https://x/oauth/token", req, 60.0, NewFakeClock()); err == nil {
		t.Error("empty clientID must error")
	}
	if _, err := NewTokenManager("x", "", "https://x/oauth/token", req, 60.0, NewFakeClock()); err == nil {
		t.Error("empty clientSecret must error")
	}
}
