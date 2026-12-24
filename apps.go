package fmtracker

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Scope is something an app may do for a user.
type Scope string

// Scopes an app can ask for. None of them reaches account management.
const (
	ScopeScrobble    Scope = "scrobble"     // submit plays
	ScopeReadPrivate Scope = "read:private" // read what a private profile hides, and discovery
)

// Scopes is a set of scopes, which the API writes separated by spaces.
type Scopes []Scope

func (s Scopes) String() string {
	names := make([]string, len(s))
	for i, scope := range s {
		names[i] = string(scope)
	}
	return strings.Join(names, " ")
}

// MarshalText implements [encoding.TextMarshaler].
func (s Scopes) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText implements [encoding.TextUnmarshaler].
func (s *Scopes) UnmarshalText(text []byte) error {
	*s = nil
	for name := range strings.FieldsSeq(string(text)) {
		*s = append(*s, Scope(name))
	}
	return nil
}

// App is a third-party app as its developer sees it. Its client ID is public and there is no
// secret.
type App struct {
	ID           int64     `json:"id"`
	ClientID     string    `json:"client_id"` // also the key for [WithAPIKey]
	Name         string    `json:"name"`
	RedirectURIs []string  `json:"redirect_uris"`
	CreatedAt    Timestamp `json:"created_at"`
}

// AppInfo is what anyone may know about an app.
type AppInfo struct {
	Name  string `json:"name"`
	Owner string `json:"owner"` // username of its developer
}

// AuthorizationRequest is what an app asks of a user on the website's consent page, which gets
// these as query parameters.
type AuthorizationRequest struct {
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	Scopes        Scopes `json:"scope,omitempty"`
	State         string `json:"state,omitempty"`
	CodeChallenge string `json:"code_challenge"`
}

// DeviceRequest is what the app behind a user code asks for.
type DeviceRequest struct {
	AppInfo
	Scopes Scopes `json:"scope"`
}

// Authorization is an app the user has approved.
type Authorization struct {
	AppInfo
	ClientID  string    `json:"client_id"`
	Scopes    Scopes    `json:"scope"`
	CreatedAt Timestamp `json:"created_at"`
}

// Apps lists the apps the user has registered. It needs a session token.
func (c *Client) Apps(ctx context.Context) ([]App, error) {
	registered, err := call[struct {
		Apps []App `json:"apps"`
	}](ctx, c, http.MethodGet, "/v1/me/apps", nil, nil)
	if err != nil {
		return nil, err
	}
	return registered.Apps, nil
}

// CreateApp registers an app. Redirect URIs are https, http://127.0.0.1 or http://[::1] on any
// port, or a scheme like com.example.app; an app that only uses the device flow needs none. It
// needs a session token.
func (c *Client) CreateApp(ctx context.Context, name string, redirectURIs ...string) (*App, error) {
	return call[App](ctx, c, http.MethodPost, "/v1/me/apps", nil, struct {
		Name         string   `json:"name"`
		RedirectURIs []string `json:"redirect_uris,omitempty"`
	}{name, redirectURIs})
}

// DeleteApp deletes an app and every token it holds. It needs a session token.
func (c *Client) DeleteApp(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/me/apps/", id), nil)
}

// App tells the name and developer of any app.
func (c *Client) App(ctx context.Context, clientID string) (*AppInfo, error) {
	return call[AppInfo](ctx, c, http.MethodGet, "/v1/apps/"+url.PathEscape(clientID), nil, nil)
}

// DecideAuthorization is for the website's consent page. It records whether the user approves the
// request, and returns the URL to send the browser to. It needs a session token.
func (c *Client) DecideAuthorization(ctx context.Context, request AuthorizationRequest, approve bool) (redirectTo string, err error) {
	decision, err := call[struct {
		RedirectTo string `json:"redirect_to"`
	}](ctx, c, http.MethodPost, "/v1/me/oauth/authorize", nil, struct {
		AuthorizationRequest
		Approve bool `json:"approve"`
	}{request, approve})
	if err != nil {
		return "", err
	}
	return decision.RedirectTo, nil
}

// DeviceRequest is for the website's device page. It looks up the code a user typed. It needs a
// session token.
func (c *Client) DeviceRequest(ctx context.Context, userCode string) (*DeviceRequest, error) {
	return call[DeviceRequest](ctx, c, http.MethodGet, "/v1/me/oauth/device/"+url.PathEscape(userCode), nil, nil)
}

// DecideDevice is for the website's device page. It records whether the user approves the app
// behind a code. It needs a session token.
func (c *Client) DecideDevice(ctx context.Context, userCode string, approve bool) error {
	return c.exec(ctx, http.MethodPost, "/v1/me/oauth/device", struct {
		UserCode string `json:"user_code"`
		Approve  bool   `json:"approve"`
	}{userCode, approve})
}

// Authorizations lists the apps the user has approved. It needs a session token.
func (c *Client) Authorizations(ctx context.Context) ([]Authorization, error) {
	approved, err := call[struct {
		Authorizations []Authorization `json:"authorizations"`
	}](ctx, c, http.MethodGet, "/v1/me/authorizations", nil, nil)
	if err != nil {
		return nil, err
	}
	return approved.Authorizations, nil
}

// DeleteAuthorization takes back everything the user granted an app. It needs a session token.
func (c *Client) DeleteAuthorization(ctx context.Context, clientID string) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me/authorizations/"+url.PathEscape(clientID), nil)
}
