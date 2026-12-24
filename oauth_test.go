package fmtracker_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

const appTokenJSON = `{"access_token":"at","token_type":"Bearer","scope":"scrobble read:private"}`

var appToken = &fmtracker.AppToken{
	AccessToken: "at", TokenType: "Bearer", Scopes: fmtracker.Scopes{fmtracker.ScopeScrobble, fmtracker.ScopeReadPrivate},
}

func TestAuthCodeURL(t *testing.T) {
	oauth := newClient(t, "https://fm.example.com").OAuth("c1")
	flow := fmtracker.NewAuthCodeFlow("https://a.example/cb?x=1", fmtracker.ScopeScrobble, fmtracker.ScopeReadPrivate)
	if len(flow.Verifier) != 43 || len(flow.State) != 43 || flow.State == flow.Verifier {
		t.Errorf("state %q, verifier %q", flow.State, flow.Verifier)
	}
	if other := fmtracker.NewAuthCodeFlow(""); other.State == flow.State || other.Verifier == flow.Verifier {
		t.Error("two flows share a secret")
	}

	got, err := url.Parse(oauth.AuthCodeURL(flow))
	if err != nil {
		t.Fatal(err)
	}
	challenge := sha256.Sum256([]byte(flow.Verifier))
	equal(t, got.Query(), url.Values{
		"response_type":         {"code"},
		"client_id":             {"c1"},
		"redirect_uri":          {"https://a.example/cb?x=1"},
		"scope":                 {"scrobble read:private"},
		"state":                 {flow.State},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}, nil)
	if got.Host != "fm.example.com" || got.Path != "/oauth/authorize" {
		t.Errorf("URL = %s", got)
	}
	if strings.Contains(got.String(), flow.Verifier) {
		t.Error("the URL gives the verifier away")
	}
}

func TestExchange(t *testing.T) {
	client, last := serve(t, http.StatusOK, appTokenJSON, fmtracker.WithToken("session"))
	flow := fmtracker.AuthCodeFlow{RedirectURI: "https://a.example/cb", State: "s", Verifier: "v"}
	got, err := client.OAuth("c1").Exchange(t.Context(), flow, url.Values{"code": {"x"}, "state": {"s"}})
	equal(t, got, appToken, err)
	last.check(t, http.MethodPost, "/oauth/token",
		"client_id=c1&code=x&code_verifier=v&grant_type=authorization_code&redirect_uri=https%3A%2F%2Fa.example%2Fcb")
	if got := last.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := last.Header.Get("Authorization"); got != "" {
		t.Errorf("the client's own token was sent: %q", got)
	}
}

func TestExchangeRefusesBadCallbacks(t *testing.T) {
	client := serveFunc(t, func(http.ResponseWriter, *http.Request) { t.Error("a request was made") })
	for name, test := range map[string]struct {
		state    string
		callback url.Values
		want     error
	}{
		"another state":     {"s", url.Values{"code": {"x"}, "state": {"other"}}, nil},
		"no state":          {"s", url.Values{"code": {"x"}}, nil},
		"none on our side":  {"", url.Values{"code": {"x"}}, nil},
		"the user refused":  {"s", url.Values{"error": {"access_denied"}, "state": {"s"}}, fmtracker.ErrAccessDenied},
		"a forged refusal":  {"s", url.Values{"error": {"access_denied"}}, nil},
		"an unknown reason": {"s", url.Values{"error": {"new"}, "state": {"s"}}, fmtracker.ErrorCode("new")},
	} {
		flow := fmtracker.AuthCodeFlow{State: test.state}
		token, err := client.OAuth("c1").Exchange(t.Context(), flow, test.callback)
		if token != nil || err == nil {
			t.Errorf("%s: Exchange = %v, %v", name, token, err)
		}
		if test.want != nil && !errors.Is(err, test.want) {
			t.Errorf("%s: err = %v, want %v", name, err, test.want)
		}
		if test.want == nil && errors.Is(err, fmtracker.ErrAccessDenied) {
			t.Errorf("%s: believed the refusal", name)
		}
	}
}

func TestOAuthErrors(t *testing.T) {
	client, _ := serve(t, http.StatusBadRequest, `{"error":"invalid_client","error_description":"unknown client_id"}`)
	_, err := client.OAuth("c1").StartDevice(t.Context())
	var got *fmtracker.Error
	if !errors.As(err, &got) {
		t.Fatalf("err = %v, want an *Error", err)
	}
	if want := (fmtracker.Error{StatusCode: 400, Code: fmtracker.ErrInvalidClient, Message: "unknown client_id"}); *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestStartDevice(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"device_code":"d","user_code":"BCDF-GHJK","verification_uri":"https://w/oauth/device",
		"verification_uri_complete":"https://w/oauth/device?user_code=BCDF-GHJK","expires_in":600,"interval":5}`)
	got, err := client.OAuth("c1").StartDevice(t.Context(), fmtracker.ScopeScrobble)
	equal(t, got, &fmtracker.DeviceAuth{
		DeviceCode: "d", UserCode: "BCDF-GHJK", VerificationURI: "https://w/oauth/device",
		VerificationURIComplete: "https://w/oauth/device?user_code=BCDF-GHJK", ExpiresIn: 600, Interval: 5,
	}, err)
	last.check(t, http.MethodPost, "/oauth/device_authorization", "client_id=c1&scope=scrobble")
}

func TestRevoke(t *testing.T) {
	client, last := serve(t, http.StatusOK, `[]`) // what femme sends, although its document says {}
	if err := client.OAuth("c1").Revoke(t.Context(), "at"); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPost, "/oauth/revoke", "token=at")
}

// waitDevice polls a server that gives these answers in turn, on a fake clock. It returns when
// each poll came, counted from the start.
func waitDevice(ctx context.Context, t *testing.T, interval int, answers ...string) (*fmtracker.AppToken, []time.Duration, error) {
	t.Helper()
	start := time.Now()
	var polls []time.Duration
	client := newClient(t, "https://fm.example.com", fmtracker.WithHTTPClient(&http.Client{
		Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
			if err := r.ParseForm(); err != nil {
				return nil, err
			}
			want := url.Values{"client_id": {"c1"}, "device_code": {"d"}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}
			equal(t, r.PostForm, want, nil)
			answer := answers[len(polls)]
			polls = append(polls, time.Since(start))
			status := http.StatusOK
			if answer != appTokenJSON {
				status, answer = http.StatusBadRequest, `{"error":"`+answer+`","error_description":""}`
			}
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer))}, nil
		}),
	}))
	token, err := client.OAuth("c1").WaitDevice(ctx, &fmtracker.DeviceAuth{DeviceCode: "d", Interval: interval})
	return token, polls, err
}

func TestWaitDevice(t *testing.T) {
	const s = time.Second
	for name, test := range map[string]struct {
		interval int
		answers  []string
		polls    []time.Duration
		err      error
	}{
		"approved":            {2, []string{"authorization_pending", appTokenJSON}, []time.Duration{2 * s, 4 * s}, nil},
		"told to slow down":   {2, []string{"slow_down", "authorization_pending", appTokenJSON}, []time.Duration{2 * s, 9 * s, 16 * s}, nil},
		"no interval given":   {0, []string{appTokenJSON}, []time.Duration{5 * s}, nil},
		"refused":             {2, []string{"authorization_pending", "access_denied"}, []time.Duration{2 * s, 4 * s}, fmtracker.ErrAccessDenied},
		"never answered":      {2, []string{"expired_token"}, []time.Duration{2 * s}, fmtracker.ErrExpiredToken},
		"used somewhere else": {2, []string{"invalid_grant"}, []time.Duration{2 * s}, fmtracker.ErrInvalidGrant},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				token, polls, err := waitDevice(t.Context(), t, test.interval, test.answers...)
				if !slices.Equal(polls, test.polls) {
					t.Errorf("polled at %v, want %v", polls, test.polls)
				}
				if test.err != nil {
					if token != nil || !errors.Is(err, test.err) {
						t.Errorf("WaitDevice = %v, %v, want %v", token, err, test.err)
					}
					return
				}
				equal(t, token, appToken, err)
			})
		})
	}
}

func TestWaitDeviceStopsWithTheContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		_, polls, err := waitDevice(ctx, t, 2, "authorization_pending")
		if !errors.Is(err, context.DeadlineExceeded) || len(polls) != 1 || time.Since(start) != 3*time.Second {
			t.Errorf("err = %v after %v and %d polls", err, time.Since(start), len(polls))
		}
	})
}
