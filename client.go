package fmtracker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout   = 30 * time.Second
	defaultUserAgent = "fmtracker-libgo"

	// maxErrorBody bounds how much of a failed response is read; it may come from a proxy.
	maxErrorBody = 64 << 10
)

// Client calls the API of one server. Create it with [NewClient]. It is safe for concurrent use.
type Client struct {
	baseURL    string
	httpClient *http.Client
	token      string
	apiKey     string
	userAgent  string
}

// Option configures a [Client].
type Option func(*Client)

// WithToken authenticates requests with a session, player or app token.
//
// The server treats a token it does not know, such as an expired one, as none. Reads of public data
// then still work, and the user's own private profile is [ErrNotFound]. Use [Client.Me] to find out
// whether a session or app token is still good.
func WithToken(token string) Option {
	return func(c *Client) { c.token = token }
}

// WithAPIKey identifies the program by its app's client ID, which raises the rate limit of reads
// made without a token. The server refuses such reads when it does not know the key.
func WithAPIKey(clientID string) Option {
	return func(c *Client) { c.apiKey = clientID }
}

// WithHTTPClient sends requests through httpClient instead of one with a 30 second timeout.
// Nil keeps the default. Redirects are errors, unless httpClient has a CheckRedirect of its own:
// following one can turn a write into a read that succeeds. [Client.WatchNowPlaying] and
// [Client.Export] ignore its Timeout, since they can take as long as they need.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithUserAgent replaces the User-Agent header.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) { c.userAgent = userAgent }
}

// NewClient returns a client for the server at baseURL, such as "https://fm.example.com". The URL
// may have a path when the server is mounted under one.
func NewClient(baseURL string, opts ...Option) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("fmtracker: base URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("fmtracker: base URL %q is not an absolute http or https URL", baseURL)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("fmtracker: base URL %q has a query or fragment", baseURL)
	}
	c := &Client{
		baseURL:    strings.TrimRight(u.String(), "/"),
		httpClient: &http.Client{Timeout: defaultTimeout},
		userAgent:  defaultUserAgent,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient.CheckRedirect == nil {
		httpClient := *c.httpClient // the caller's stays as it is
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		c.httpClient = &httpClient
	}
	return c, nil
}

// WithToken returns a copy of the client that authenticates with token, or with nothing when it is
// empty. The copy shares the original's connections, so making one per call is cheap.
func (c *Client) WithToken(token string) *Client {
	clone := *c
	clone.token = token
	return &clone
}

// Health reports whether the server and its database answer.
func (c *Client) Health(ctx context.Context) error {
	return c.exec(ctx, http.MethodGet, "/healthz", nil)
}

// OpenAPISpec returns the server's OpenAPI document, in YAML.
func (c *Client) OpenAPISpec(ctx context.Context) ([]byte, error) {
	_, body, err := c.send(ctx, http.MethodGet, "/openapi.yaml", nil, nil)
	return body, err
}

// exec makes a request whose response has nothing to return.
func (c *Client) exec(ctx context.Context, method, path string, in any) error {
	_, _, err := c.send(ctx, method, path, nil, in)
	return err
}

// call makes a request and decodes the JSON response.
func call[T any](ctx context.Context, c *Client, method, path string, query url.Values, in any) (*T, error) {
	_, body, err := c.send(ctx, method, path, query, in)
	if err != nil {
		return nil, err
	}
	return decode[T](body)
}

func decode[T any](body []byte) (*T, error) {
	out := new(T)
	if err := json.Unmarshal(body, out); err != nil {
		return nil, fmt.Errorf("fmtracker: decode response: %w", err)
	}
	return out, nil
}

// list makes a GET request whose JSON response is an array.
func list[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	items, err := call[[]T](ctx, c, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	return *items, nil
}

// send makes a request with a JSON body, unless in is nil, and Bearer authentication.
func (c *Client) send(ctx context.Context, method, path string, query url.Values, in any) (http.Header, []byte, error) {
	return c.sendAs(ctx, "Bearer", method, path, query, in)
}

// sendAs is send with another authentication scheme.
func (c *Client) sendAs(ctx context.Context, scheme, method, path string, query url.Values, in any) (http.Header, []byte, error) {
	var body []byte
	contentType := ""
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return nil, nil, fmt.Errorf("fmtracker: encode request: %w", err)
		}
		body, contentType = data, "application/json"
	}
	req, err := c.request(ctx, scheme, method, path, query, contentType, body)
	if err != nil {
		return nil, nil, err
	}
	return c.do(req)
}

// sendRaw makes a request with a body of another type than JSON, and Bearer authentication.
func (c *Client) sendRaw(ctx context.Context, method, path, contentType string, body []byte) ([]byte, error) {
	req, err := c.request(ctx, "Bearer", method, path, nil, contentType, body)
	if err != nil {
		return nil, err
	}
	_, out, err := c.do(req)
	return out, err
}

// sendImage uploads an image in the type its first bytes show.
func (c *Client) sendImage(ctx context.Context, path string, image []byte) error {
	_, err := c.sendRaw(ctx, http.MethodPut, path, http.DetectContentType(image), image)
	return err
}

// request builds a request with the client's credentials. A nil body is none.
func (c *Client) request(ctx context.Context, scheme, method, path string, query url.Values, contentType string, body []byte) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body) // which also sets the Content-Length
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url(path, query), reader)
	if err != nil {
		return nil, fmt.Errorf("fmtracker: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", scheme+" "+c.token)
	}
	if c.apiKey != "" {
		req.Header.Set("X-Api-Key", c.apiKey)
	}
	return req, nil
}

// stream makes a GET request whose response may take longer than the HTTP client's timeout, so
// only ctx bounds it. The caller closes the body.
func (c *Client) stream(ctx context.Context, path string) (*http.Response, error) {
	req, err := c.request(ctx, "Bearer", http.MethodGet, path, nil, "", nil)
	if err != nil {
		return nil, err
	}
	httpClient := *c.httpClient // the same connections, without the timeout
	httpClient.Timeout = 0
	return c.open(&httpClient, req)
}

// callForm sends a form and decodes the JSON response.
func callForm[T any](ctx context.Context, c *Client, path string, form url.Values) (*T, error) {
	body, err := c.sendForm(ctx, path, form)
	if err != nil {
		return nil, err
	}
	return decode[T](body)
}

// sendForm makes a request with a form body and, unlike send, no authentication.
func (c *Client) sendForm(ctx context.Context, path string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(path, nil), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("fmtracker: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_, body, err := c.do(req)
	return body, err
}

// url joins an escaped path to the base URL.
func (c *Client) url(path string, query url.Values) string {
	if len(query) == 0 {
		return c.baseURL + path
	}
	return c.baseURL + path + "?" + query.Encode()
}

// do makes the request and returns the headers and body of a successful response.
func (c *Client) do(req *http.Request) (http.Header, []byte, error) {
	res, err := c.open(c.httpClient, req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("fmtracker: read response: %w", err)
	}
	return res.Header, body, nil
}

// open makes the request and returns a successful response, whose body the caller closes.
func (c *Client) open(httpClient *http.Client, req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", c.userAgent)
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fmtracker: %w", err)
	}
	if res.StatusCode/100 != 2 {
		defer res.Body.Close()
		// Whatever part of the body arrives only adds detail to the status.
		body, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		return nil, newError(res, body)
	}
	return res, nil
}
