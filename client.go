package flowabbit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// apiPrefix is the path prefix of every Open API operation, the token
// endpoint included. BaseURL is only the domain the customer uses (there is
// no default domain); request URLs are BaseURL + apiPrefix + operation path.
const apiPrefix = "/api/v1"

// maxRedirects bounds the redirects a download follows (a document file
// answers 302 with a short-lived signed storage link).
const maxRedirects = 5

// Options carries FlowabbitClient configuration. ClientID, ClientSecret,
// and BaseURL are required; BaseURL is the domain only, such as
// https://example.com (no path). Optional fields use zero values to mean
// "default" (see Build for the defaults applied).
type Options struct {
	ClientID       string
	ClientSecret   string
	BaseURL        string
	Timeout        time.Duration
	MaxRetries     int
	UserAgentExtra string

	// HTTP is the transport. Defaults to a new StdHTTPClient with
	// Options.Timeout (or 30s).
	HTTP HTTPClient
	// Retry overrides the auto-built RetryPolicy. When nil, MaxRetries is
	// used to build the default policy.
	Retry *runtime.RetryPolicy
	// Token overrides the auto-built TokenManager. When nil, a fresh one
	// is constructed against {BaseURL}/api/v1/oauth/token using the HTTP client.
	Token *runtime.TokenManager
	// Clock overrides time. When nil, runtime.SystemClock is used.
	Clock runtime.Clock
}

// FlowabbitClient is the entry struct. Construct with New(opts).
type FlowabbitClient struct {
	baseURL   string
	timeout   time.Duration
	http      HTTPClient
	retry     *runtime.RetryPolicy
	token     *runtime.TokenManager
	userAgent string
	clock     runtime.Clock

	// Tms holds the TMS resource namespace. Same field name across
	// Python/PHP/Java for cross-language parity.
	Tms *TmsResource
	// Bms is the BMS namespace (Accounts, PaymentMethods).
	Bms *BmsResource
	// Doc is the document center namespace (Documents).
	Doc *DocResource
}

// New constructs a FlowabbitClient. Returns an error for missing required
// fields (BaseURL has no default).
func New(opts Options) (*FlowabbitClient, error) {
	if opts.ClientID == "" {
		return nil, errors.New("FlowabbitClient: ClientID is required")
	}
	if opts.ClientSecret == "" {
		return nil, errors.New("FlowabbitClient: ClientSecret is required")
	}
	if opts.BaseURL == "" {
		return nil, errors.New("FlowabbitClient: BaseURL is required (no default placeholder)")
	}
	baseURL, err := domainOrigin(opts.BaseURL)
	if err != nil {
		return nil, err
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	httpClient := opts.HTTP
	if httpClient == nil {
		httpClient = NewStdHTTPClient(timeout)
	}

	maxRetries := opts.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	if maxRetries == 0 && opts.Retry == nil {
		// Default = 3.
		maxRetries = 3
	}

	retry := opts.Retry
	if retry == nil {
		var err error
		retry, err = runtime.NewRetryPolicy(maxRetries)
		if err != nil {
			return nil, err
		}
	}

	clock := opts.Clock
	if clock == nil {
		clock = runtime.SystemClock{}
	}

	token := opts.Token
	if token == nil {
		tokenAdapter := tokenRequesterAdapter{http: httpClient}
		var err error
		token, err = runtime.NewTokenManager(opts.ClientID, opts.ClientSecret, joinURL(baseURL, "/oauth/token"), tokenAdapter, 60.0, clock)
		if err != nil {
			return nil, err
		}
	}

	userAgent := "flowabbit-sdk-go/" + SDKVersion
	if opts.UserAgentExtra != "" {
		userAgent = userAgent + " " + opts.UserAgentExtra
	}

	c := &FlowabbitClient{
		baseURL:   baseURL,
		timeout:   timeout,
		http:      httpClient,
		retry:     retry,
		token:     token,
		userAgent: userAgent,
		clock:     clock,
	}
	c.Tms = &TmsResource{
		client:    c,
		Origins:   &OriginsResource{client: c},
		Rates:     &RatesResource{client: c},
		Shipments: &ShipmentsResource{client: c},
		Trackers:  &TrackersResource{client: c},
		Manifests: &ManifestsResource{client: c},
		Handovers: &HandoversResource{client: c},
	}
	c.Bms = &BmsResource{client: c, Accounts: &AccountsResource{client: c}, PaymentMethods: &PaymentMethodsResource{client: c}}
	c.Doc = &DocResource{client: c, Documents: &DocumentsResource{client: c}}
	return c, nil
}

// TokenManager returns the wired token manager (for advanced callers /
// tests).
func (c *FlowabbitClient) TokenManager() *runtime.TokenManager { return c.token }

// RetryPolicy returns the wired retry policy.
func (c *FlowabbitClient) RetryPolicy() *runtime.RetryPolicy { return c.retry }

// Me issues GET /me: the client, App, customer and scopes behind the
// credentials.
func (c *FlowabbitClient) Me(ctx context.Context) (*APIResponse, error) {
	return c.internalRequest(ctx, "GET", "/me", nil, false)
}

// internalRequest is the resource-level entry point. Public for the
// resources package, treated as @internal. replaySafe lets a POST be
// retried; set it only when a replay cannot duplicate side effects.
func (c *FlowabbitClient) internalRequest(ctx context.Context, method, path string, body map[string]any, replaySafe bool) (*APIResponse, error) {
	resp, err := c.send(ctx, method, path, body, replaySafe, "application/json", false)
	if err != nil {
		return nil, err
	}
	return c.buildResponse(resp), nil
}

// internalDownload issues GET path and returns the body as bytes, never
// parsed as JSON. Errors still come back as Problem Details and map to the
// typed errors. A redirect (a short-lived signed storage link in Location)
// is followed here without the Authorization header: the access token is
// only ever sent to the API domain. After a redirect, the headers (and Raw)
// are those of the storage response.
func (c *FlowabbitClient) internalDownload(ctx context.Context, path string) (*BinaryResponse, error) {
	resp, err := c.send(ctx, "GET", path, nil, false, "*/*", true)
	if err != nil {
		return nil, err
	}
	return &BinaryResponse{
		Content:     resp.Body,
		ContentType: header(resp.Headers, "Content-Type"),
		Filename:    dispositionFilename(header(resp.Headers, "Content-Disposition")),
		RateLimit:   runtime.RateLimitFromHeaders(resp.Headers),
		RequestID:   header(resp.Headers, "X-Request-Id"),
		HTTPStatus:  resp.Status,
		Raw:         resp,
	}, nil
}

// send performs the request with retries and returns the 2xx response;
// anything else is returned as a typed error.
func (c *FlowabbitClient) send(ctx context.Context, method, path string, body map[string]any, replaySafe bool, accept string, followRedirects bool) (*HTTPResponse, error) {
	methodUpper := strings.ToUpper(method)
	url := c.buildURL(path)

	var bodyBytes []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyBytes = b
	}

	attempt := 0
	var lastNetErr error

	for {
		attempt++
		token, err := c.token.Fetch(ctx)
		if err != nil {
			return nil, err
		}

		headers := map[string]string{
			"Authorization": token.TokenType + " " + token.Value,
			"Accept":        accept,
			"User-Agent":    c.userAgent,
		}
		if bodyBytes != nil {
			headers["Content-Type"] = "application/json"
		}

		resp, reqErr := c.http.Request(ctx, methodUpper, url, headers, bodyBytes, c.timeout)
		redirected := false
		if reqErr == nil && followRedirects && isRedirect(resp.Status) {
			redirected = true
			resp, reqErr = c.followRedirects(ctx, resp, url)
		}
		networkError := false
		status := 0
		if reqErr != nil {
			if errors.Is(reqErr, runtime.ErrNetwork) {
				networkError = true
				lastNetErr = reqErr
			} else {
				return nil, reqErr
			}
		} else {
			status = resp.Status
		}

		// A 401 from the storage link is not about the access token.
		if status == 401 && attempt == 1 && !redirected {
			c.token.Invalidate()
			continue
		}

		if !networkError && status >= 200 && status < 300 {
			return resp, nil
		}

		shouldRetry := c.retry.ShouldRetry(attempt, methodUpper, replaySafe, status, networkError)
		if !shouldRetry {
			if networkError {
				return nil, lastNetErr
			}
			return nil, c.raiseAPIError(resp)
		}

		var respHeaders map[string]string
		if resp != nil {
			respHeaders = resp.Headers
		}
		delay := c.retry.NextDelaySeconds(attempt, respHeaders, c.clock.Now())
		c.clock.Sleep(delay)
	}
}

func isRedirect(status int) bool {
	switch status {
	case 301, 302, 303, 307, 308:
		return true
	}
	return false
}

// followRedirects GETs each Location in turn without Authorization (at most
// maxRedirects hops; a further redirect is returned as it is).
func (c *FlowabbitClient) followRedirects(ctx context.Context, resp *HTTPResponse, from string) (*HTTPResponse, error) {
	current := from
	for i := 0; i < maxRedirects; i++ {
		location := header(resp.Headers, "Location")
		if !isRedirect(resp.Status) || location == "" {
			return resp, nil
		}
		base, err := url.Parse(current)
		if err != nil {
			return nil, &runtime.NetworkError{Message: "redirect: " + err.Error(), Cause: err}
		}
		next, err := base.Parse(location)
		if err != nil {
			return nil, &runtime.NetworkError{Message: "redirect Location: " + err.Error(), Cause: err}
		}
		current = next.String()
		resp, err = c.http.Request(ctx, "GET", current, map[string]string{"Accept": "*/*", "User-Agent": c.userAgent}, nil, c.timeout)
		if err != nil {
			return nil, err
		}
	}
	return resp, nil
}

func (c *FlowabbitClient) buildURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return joinURL(c.baseURL, path)
}

// joinURL is origin + apiPrefix + operation path.
func joinURL(origin, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return origin + apiPrefix + path
}

// domainOrigin returns baseURL without trailing "/"; it must be a domain
// only (https://example.com), because the SDK adds apiPrefix itself.
func domainOrigin(baseURL string) (string, error) {
	origin := strings.TrimRight(baseURL, "/")
	u, err := url.Parse(origin)
	scheme := ""
	if err == nil {
		scheme = strings.ToLower(u.Scheme)
	}
	if err != nil || (scheme != "http" && scheme != "https") || u.Host == "" ||
		u.Opaque != "" || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fmt.Errorf("FlowabbitClient: BaseURL must be the domain only, such as https://example.com, without a path (the SDK adds %s); got %q", apiPrefix, baseURL)
	}
	return origin, nil
}

func (c *FlowabbitClient) buildResponse(resp *HTTPResponse) *APIResponse {
	var data any
	if len(resp.Body) > 0 {
		_ = json.Unmarshal(resp.Body, &data)
	}
	return &APIResponse{
		Data:       data,
		RateLimit:  runtime.RateLimitFromHeaders(resp.Headers),
		RequestID:  header(resp.Headers, "X-Request-Id"),
		HTTPStatus: resp.Status,
		Raw:        resp,
	}
}

// header is a case-insensitive header lookup ("" when absent).
func header(headers map[string]string, name string) string {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v
		}
	}
	return ""
}

// percentEncoded matches visible ASCII with well-formed %XX escapes (the
// RFC 8187 value-chars).
var percentEncoded = regexp.MustCompile(`^(?:[\x21-\x24\x26-\x7e]|%[0-9A-Fa-f]{2})*$`)

// dispositionFilename is the file name from a Content-Disposition header
// (RFC 6266): a UTF-8 filename* (RFC 8187) wins over filename; "" when
// neither is given.
func dispositionFilename(value string) string {
	if value == "" {
		return ""
	}
	plain, extended := "", ""
	for _, p := range dispositionParams(value) {
		switch p[0] {
		case "filename*":
			extended = ""
			parts := strings.SplitN(p[1], "'", 3)
			if len(parts) == 3 && strings.EqualFold(parts[0], "utf-8") && percentEncoded.MatchString(parts[2]) {
				if decoded, err := url.PathUnescape(parts[2]); err == nil && utf8.ValidString(decoded) {
					extended = decoded
				}
			}
		case "filename":
			plain = p[1]
		}
	}
	if extended != "" {
		return extended
	}
	return plain
}

// dispositionParams returns the name=value parameters after the disposition
// type; names lowercased, quoted values unquoted (backslash escapes honoured).
func dispositionParams(value string) [][2]string {
	i := strings.IndexByte(value, ';')
	if i < 0 {
		return nil
	}
	n := len(value)
	var out [][2]string
	i++
	for i < n {
		for i < n && (value[i] == ' ' || value[i] == '\t' || value[i] == ';') {
			i++
		}
		start := i
		for i < n && value[i] != '=' && value[i] != ';' {
			i++
		}
		name := strings.ToLower(strings.TrimSpace(value[start:i]))
		if i >= n || value[i] == ';' {
			continue
		}
		i++
		for i < n && (value[i] == ' ' || value[i] == '\t') {
			i++
		}
		var text string
		if i < n && value[i] == '"' {
			i++
			var sb strings.Builder
			for i < n && value[i] != '"' {
				if value[i] == '\\' && i+1 < n {
					i++
				}
				sb.WriteByte(value[i])
				i++
			}
			text = sb.String()
			for i < n && value[i] != ';' {
				i++
			}
		} else {
			start = i
			for i < n && value[i] != ';' {
				i++
			}
			text = strings.TrimSpace(value[start:i])
		}
		if name != "" {
			out = append(out, [2]string{name, text})
		}
	}
	return out
}

func (c *FlowabbitClient) raiseAPIError(resp *HTTPResponse) error {
	// A non-JSON body is not a business response: no code or message is
	// derived from it; the raw response stays attached.
	var body map[string]any
	if len(resp.Body) > 0 {
		if err := json.Unmarshal(resp.Body, &body); err != nil {
			body = nil
		}
	}
	return runtime.FromCustomerErrorResponse(resp.Status, body, resp)
}

// tokenRequesterAdapter wraps the wrapper-level HTTPClient as a
// runtime.TokenRequester so the token manager can post to the OAuth
// endpoint without re-implementing transport.
type tokenRequesterAdapter struct {
	http HTTPClient
}

func (a tokenRequesterAdapter) Request(ctx context.Context, method, url string, headers map[string]string, body []byte, timeout time.Duration) (int, []byte, error) {
	resp, err := a.http.Request(ctx, method, url, headers, body, timeout)
	if err != nil {
		return 0, nil, err
	}
	return resp.Status, resp.Body, nil
}
