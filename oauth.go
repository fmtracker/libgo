package fmtracker

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// Codes of the OAuth endpoints, besides [ErrInvalidRequest].
const (
	ErrAccessDenied           ErrorCode = "access_denied" // the user refused
	ErrAuthorizationPending   ErrorCode = "authorization_pending"
	ErrExpiredToken           ErrorCode = "expired_token" // the user took too long
	ErrInvalidClient          ErrorCode = "invalid_client"
	ErrInvalidGrant           ErrorCode = "invalid_grant" // a wrong, used or expired code
	ErrInvalidScope           ErrorCode = "invalid_scope"
	ErrServerError            ErrorCode = "server_error"
	ErrSlowDown               ErrorCode = "slow_down"
	ErrTemporarilyUnavailable ErrorCode = "temporarily_unavailable" // too many sign-ins from one address
)

const (
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"

	// pollStep is both the default interval between polls and what slow_down adds to it (RFC 8628).
	pollStep = 5 * time.Second
)

// OAuth gets tokens for one app. Web and desktop apps use the authorization code flow, starting
// with [NewAuthCodeFlow]. Programs without a browser use the device flow, starting with
// [OAuth.StartDevice].
type OAuth struct {
	client   *Client
	clientID string
}

// OAuth returns the OAuth endpoints for the app with clientID. They do not use the client's token.
func (c *Client) OAuth(clientID string) *OAuth { return &OAuth{client: c, clientID: clientID} }

// AppToken lets an app act for a user until either revokes it.
type AppToken struct {
	AccessToken string `json:"access_token"` // for [WithToken]
	TokenType   string `json:"token_type"`
	Scopes      Scopes `json:"scope"`
}

// AuthCodeFlow is one sign-in through the browser. Keep it where the browser cannot read it, such
// as a server-side session, until the user comes back.
type AuthCodeFlow struct {
	RedirectURI string
	Scopes      Scopes
	State       string // ties the callback to this sign-in
	Verifier    string // the PKCE code verifier; a secret
}

// NewAuthCodeFlow prepares a sign-in that returns to redirectURI, one the app has registered.
func NewAuthCodeFlow(redirectURI string, scopes ...Scope) AuthCodeFlow {
	return AuthCodeFlow{RedirectURI: redirectURI, Scopes: scopes, State: randomText(), Verifier: randomText()}
}

// randomText returns 256 random bits as 43 characters, the least a code verifier may have.
func randomText() string {
	var random [32]byte
	_, _ = rand.Read(random[:]) // never fails
	return base64.RawURLEncoding.EncodeToString(random[:])
}

// AuthCodeURL returns where to send the user's browser.
func (o *OAuth) AuthCodeURL(flow AuthCodeFlow) string {
	challenge := sha256.Sum256([]byte(flow.Verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {o.clientID},
		"redirect_uri":          {flow.RedirectURI},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {flow.State},
	}
	setString(query, "scope", flow.Scopes.String())
	return o.client.url("/oauth/authorize", query)
}

// Exchange finishes a sign-in with the query parameters the browser brought to the redirect URI.
// The error is [ErrAccessDenied] when the user refused.
func (o *OAuth) Exchange(ctx context.Context, flow AuthCodeFlow, callback url.Values) (*AppToken, error) {
	if flow.State == "" || callback.Get("state") != flow.State {
		return nil, errors.New("fmtracker: the callback's state is not from this sign-in")
	}
	if code := callback.Get("error"); code != "" {
		return nil, fmt.Errorf("fmtracker: authorization failed: %w", ErrorCode(code))
	}
	return o.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {callback.Get("code")},
		"redirect_uri":  {flow.RedirectURI},
		"code_verifier": {flow.Verifier},
	})
}

// DeviceAuth is one sign-in on another device. Show the user the code and the address to type it
// at, then call [OAuth.WaitDevice].
type DeviceAuth struct {
	DeviceCode              string `json:"device_code"` // a secret
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"` // has the code in it, for a link or QR code
	ExpiresIn               int    `json:"expires_in"`                // seconds
	Interval                int    `json:"interval"`                  // seconds between polls
}

// StartDevice begins a sign-in on another device.
func (o *OAuth) StartDevice(ctx context.Context, scopes ...Scope) (*DeviceAuth, error) {
	form := url.Values{"client_id": {o.clientID}}
	setString(form, "scope", Scopes(scopes).String())
	return callForm[DeviceAuth](ctx, o.client, "/oauth/device_authorization", form)
}

// WaitDevice polls until the user answers and returns the token. The error is [ErrAccessDenied]
// when the user refused and [ErrExpiredToken] when they took too long. After any other error, such
// as a lost connection, it can be called again to go on waiting.
func (o *OAuth) WaitDevice(ctx context.Context, device *DeviceAuth) (*AppToken, error) {
	interval := cmp.Or(time.Duration(device.Interval)*time.Second, pollStep)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		token, err := o.token(ctx, url.Values{"grant_type": {deviceGrant}, "device_code": {device.DeviceCode}})
		switch {
		case errors.Is(err, ErrAuthorizationPending):
		case errors.Is(err, ErrSlowDown):
			interval += pollStep
		default:
			return token, err
		}
	}
}

func (o *OAuth) token(ctx context.Context, form url.Values) (*AppToken, error) {
	form.Set("client_id", o.clientID)
	return callForm[AppToken](ctx, o.client, "/oauth/token", form)
}

// Revoke ends an app token. A token that does not exist is not an error.
func (o *OAuth) Revoke(ctx context.Context, token string) error {
	_, err := o.client.sendForm(ctx, "/oauth/revoke", url.Values{"token": {token}})
	return err
}
