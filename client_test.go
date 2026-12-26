package fmtracker_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

// roundTripper answers requests without a network.
type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewClientRejectsUnusableURLs(t *testing.T) {
	for _, baseURL := range []string{
		"", "fm.example.com", "/v1", "ftp://fm.example.com", "https://", "http://[::1",
		"https://fm.example.com?a=b", "https://fm.example.com#a",
	} {
		if _, err := fmtracker.NewClient(baseURL); err == nil {
			t.Errorf("NewClient(%q) succeeded", baseURL)
		}
	}
}

func TestBaseURLMayHaveAPath(t *testing.T) {
	for baseURL, want := range map[string]string{
		"https://fm.example.com":       "https://fm.example.com/healthz",
		"https://fm.example.com/":      "https://fm.example.com/healthz",
		"https://example.com/fm":       "https://example.com/fm/healthz",
		"https://example.com/fm/":      "https://example.com/fm/healthz",
		"http://[::1]:5882/with%20gap": "http://[::1]:5882/with%20gap/healthz",
	} {
		var got string
		client := newClient(t, baseURL, fmtracker.WithHTTPClient(&http.Client{
			Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
				got = r.URL.String()
				return httptest.NewRecorder().Result(), nil
			}),
		}))
		if err := client.Health(t.Context()); err != nil {
			t.Errorf("%s: %v", baseURL, err)
		}
		if got != want {
			t.Errorf("%s: requested %s, want %s", baseURL, got, want)
		}
	}
}

func TestRequestHeaders(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"status":"ok"}`,
		fmtracker.WithToken("secret"), fmtracker.WithAPIKey("key"), fmtracker.WithUserAgent("test/1"))
	if err := client.Health(t.Context()); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodGet, "/healthz", "")
	for name, want := range map[string]string{
		"Authorization": "Bearer secret",
		"X-Api-Key":     "key",
		"User-Agent":    "test/1",
		"Content-Type":  "", // no body
	} {
		if got := last.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestDefaultHeaders(t *testing.T) {
	client, last := serve(t, http.StatusOK, "", fmtracker.WithHTTPClient(nil))
	if err := client.Health(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := last.Header.Get("User-Agent"); got != "fmtracker-libgo" {
		t.Errorf("User-Agent = %q", got)
	}
	for _, name := range []string{"Authorization", "X-Api-Key"} {
		if _, sent := last.Header[name]; sent {
			t.Errorf("sent %s without one configured", name)
		}
	}
}

func TestWithTokenLeavesTheOriginalAlone(t *testing.T) {
	client, last := serve(t, http.StatusOK, "", fmtracker.WithToken("alice"))
	bob := client.WithToken("bob")
	for _, step := range []struct {
		client *fmtracker.Client
		want   string
	}{{bob, "Bearer bob"}, {client, "Bearer alice"}, {client.WithToken(""), ""}} {
		if err := step.client.Health(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := last.Header.Get("Authorization"); got != step.want {
			t.Errorf("Authorization = %q, want %q", got, step.want)
		}
	}
}

func TestOpenAPISpec(t *testing.T) {
	client, last := serve(t, http.StatusOK, "openapi: 3.1.0\n")
	spec, err := client.OpenAPISpec(t.Context())
	if err != nil || string(spec) != "openapi: 3.1.0\n" {
		t.Errorf("OpenAPISpec = %q, %v", spec, err)
	}
	last.check(t, http.MethodGet, "/openapi.yaml", "")
}

func TestErrors(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		body    string
		want    fmtracker.Error
		is      error
		message string
	}{
		"from the server": {
			http.StatusNotFound, `{"error":{"code":"not_found","message":"no such user"}}`,
			fmtracker.Error{StatusCode: 404, Code: fmtracker.ErrNotFound, Message: "no such user"},
			fmtracker.ErrNotFound, "fmtracker: 404 not_found: no such user",
		},
		"a code this package does not know": {
			http.StatusConflict, `{"error":{"code":"brand_new","message":"hm"}}`,
			fmtracker.Error{StatusCode: 409, Code: "brand_new", Message: "hm"},
			fmtracker.ErrorCode("brand_new"), "fmtracker: 409 brand_new: hm",
		},
		"from a proxy": {
			http.StatusBadGateway, "<h1>Bad Gateway</h1>",
			fmtracker.Error{StatusCode: 502, Code: fmtracker.ErrInternal},
			fmtracker.ErrInternal, "fmtracker: 502 internal: Bad Gateway",
		},
		"too large for a proxy": {
			http.StatusRequestEntityTooLarge, "<h1>413 Request Entity Too Large</h1>",
			fmtracker.Error{StatusCode: 413, Code: fmtracker.ErrTooLarge},
			fmtracker.ErrTooLarge, "fmtracker: 413 too_large: Request Entity Too Large",
		},
		"a status without a code": {
			http.StatusTeapot, "",
			fmtracker.Error{StatusCode: 418},
			nil, "fmtracker: 418: I'm a teapot",
		},
		"the database is down": {
			http.StatusServiceUnavailable, `{"status":"unavailable"}`,
			fmtracker.Error{StatusCode: 503, Code: fmtracker.ErrInternal},
			fmtracker.ErrInternal, "fmtracker: 503 internal: Service Unavailable",
		},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := serve(t, test.status, test.body)
			err := client.Health(t.Context())
			var got *fmtracker.Error
			if !errors.As(err, &got) {
				t.Fatalf("err = %v, want an *Error", err)
			}
			if *got != test.want {
				t.Errorf("got %+v, want %+v", *got, test.want)
			}
			if test.is != nil && !errors.Is(err, test.is) {
				t.Errorf("err is not %v", test.is)
			}
			if errors.Is(err, fmtracker.ErrUsernameTaken) {
				t.Error("err matches a code it does not have")
			}
			if err.Error() != test.message {
				t.Errorf("message = %q, want %q", err.Error(), test.message)
			}
		})
	}
}

func TestRetryAfter(t *testing.T) {
	inAMinute := time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)
	for header, want := range map[string]time.Duration{
		"":                              0,
		"60":                            time.Minute,
		"-1":                            0,
		"soon":                          0,
		inAMinute:                       time.Minute,
		"Wed, 21 Oct 2015 07:28:00 GMT": 0,
	} {
		client := serveFunc(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", header)
			w.WriteHeader(http.StatusTooManyRequests)
		})
		err := client.Health(t.Context())
		var got *fmtracker.Error
		if !errors.As(err, &got) || !errors.Is(err, fmtracker.ErrRateLimited) {
			t.Fatalf("Retry-After %q: err = %v", header, err)
		}
		// A date has whole seconds and time passes meanwhile.
		if got.RetryAfter > want || got.RetryAfter < want-10*time.Second {
			t.Errorf("Retry-After %q = %v, want %v", header, got.RetryAfter, want)
		}
	}
}

func TestRedirectsAreErrors(t *testing.T) {
	requests := 0
	handler := func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/elsewhere" {
			http.Redirect(w, r, "/elsewhere", http.StatusMovedPermanently)
		}
	}
	for name, httpClient := range map[string]*http.Client{"default": nil, "custom": {Timeout: time.Minute}} {
		requests = 0
		err := serveFunc(t, handler, fmtracker.WithHTTPClient(httpClient)).Health(t.Context())
		if err == nil || err.Error() != "fmtracker: 301: redirected to /elsewhere" || requests != 1 {
			t.Errorf("%s: err = %v after %d requests", name, err, requests)
		}
		if httpClient != nil && httpClient.CheckRedirect != nil {
			t.Errorf("%s: the caller's HTTP client was changed", name)
		}
	}

	follow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}
	if err := serveFunc(t, handler, fmtracker.WithHTTPClient(follow)).Health(t.Context()); err != nil {
		t.Errorf("a client that follows redirects: %v", err)
	}
}

func TestCanceledContext(t *testing.T) {
	client, _ := serve(t, http.StatusOK, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := client.Health(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
