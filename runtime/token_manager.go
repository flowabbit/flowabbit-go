package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TokenRequester is the minimal HTTP-transport contract TokenManager
// needs. The wrapper's HttpClient implementation satisfies this directly.
type TokenRequester interface {
	Request(ctx context.Context, method, url string, headers map[string]string, body []byte, timeout time.Duration) (status int, respBody []byte, err error)
}

// TokenManager fetches and caches OAuth2 client_credentials access tokens.
//
// Behaviour:
//   - client_credentials only; no refresh_token; no explicit scope arg
//     (server returns all authorized scopes).
//   - In-memory cache. Multi-instance clients each fetch independently —
//     distributed cache is the customer's responsibility, not the SDK's.
type TokenManager struct {
	clientID                   string
	clientSecret               string
	tokenURL                   string
	http                       TokenRequester
	cacheLifetimeBufferSeconds float64
	clock                      Clock
	cached                     *AccessToken
}

// NewTokenManager validates input and returns a manager.
func NewTokenManager(clientID, clientSecret, tokenURL string, http TokenRequester, cacheLifetimeBufferSeconds float64, clock Clock) (*TokenManager, error) {
	if clientID == "" || clientSecret == "" {
		return nil, errors.New("TokenManager: clientID and clientSecret are required")
	}
	if tokenURL == "" {
		return nil, errors.New("TokenManager: tokenURL is required")
	}
	if http == nil {
		return nil, errors.New("TokenManager: http is required")
	}
	if clock == nil {
		clock = SystemClock{}
	}
	return &TokenManager{
		clientID:                   clientID,
		clientSecret:               clientSecret,
		tokenURL:                   tokenURL,
		http:                       http,
		cacheLifetimeBufferSeconds: cacheLifetimeBufferSeconds,
		clock:                      clock,
	}, nil
}

// Fetch returns a valid access token, fetching from the server when the
// cached token is stale (or absent).
func (m *TokenManager) Fetch(ctx context.Context) (*AccessToken, error) {
	now := m.clock.Now()
	if m.cached != nil && m.cached.ExpiresAt-m.cacheLifetimeBufferSeconds > now {
		return m.cached, nil
	}
	tok, err := m.doFetch(ctx)
	if err != nil {
		return nil, err
	}
	m.cached = tok
	return tok, nil
}

// Invalidate drops the cached token. The next Fetch re-requests from the
// server.
func (m *TokenManager) Invalidate() {
	m.cached = nil
}

func (m *TokenManager) doFetch(ctx context.Context) (*AccessToken, error) {
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", m.clientID)
	form.Set("client_secret", m.clientSecret)
	body := []byte(form.Encode())

	status, respBody, err := m.http.Request(ctx, "POST", m.tokenURL, map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Accept":       "application/json",
	}, body, 0)
	if err != nil {
		return nil, err
	}

	var payload map[string]any
	if len(respBody) > 0 {
		if jsonErr := json.Unmarshal(respBody, &payload); jsonErr != nil {
			return nil, &OAuthError{
				OAuthCode:        "invalid_response",
				ErrorDescription: fmt.Sprintf("token endpoint returned non-JSON body: %s", jsonErr.Error()),
				HTTPStatus:       status,
				RawResponse:      string(respBody),
			}
		}
	}
	if payload == nil {
		return nil, &OAuthError{
			OAuthCode:        "invalid_response",
			ErrorDescription: "empty body",
			HTTPStatus:       status,
			RawResponse:      nil,
		}
	}

	if status >= 400 || payload["access_token"] == nil {
		oauthCode := stringOr(payload["error"], "token_request_failed")
		desc := stringOr(payload["error_description"], "")
		return nil, &OAuthError{
			OAuthCode:        oauthCode,
			ErrorDescription: desc,
			HTTPStatus:       status,
			RawResponse:      payload,
		}
	}

	accessToken, _ := payload["access_token"].(string)
	if accessToken == "" {
		// Some servers might return access_token as something other than
		// string — surface that as an oauth error rather than a panic.
		return nil, &OAuthError{
			OAuthCode:        "invalid_response",
			ErrorDescription: "access_token is not a string",
			HTTPStatus:       status,
			RawResponse:      payload,
		}
	}

	expiresIn := 3600.0
	switch v := payload["expires_in"].(type) {
	case float64:
		expiresIn = v
	case int:
		expiresIn = float64(v)
	case string:
		if n, err := parseFloat(v); err == nil {
			expiresIn = n
		}
	}

	tokenType := stringOr(payload["token_type"], "Bearer")
	if !strings.EqualFold(tokenType, "Bearer") {
		// Per spec lock we assume Bearer; tolerate but record verbatim.
		tokenType = stringOr(payload["token_type"], "Bearer")
	}

	return &AccessToken{
		Value:     accessToken,
		ExpiresAt: m.clock.Now() + expiresIn,
		TokenType: tokenType,
	}, nil
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}
