package fmtracker

import (
	"context"
	"net/http"
	"strconv"
)

// User is an account as its owner sees it.
type User struct {
	Username  string    `json:"username"`
	IsPrivate bool      `json:"is_private"`
	CreatedAt Timestamp `json:"created_at"`
}

// Session is a signed-in user. Its token may do everything the user may.
type Session struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// TokenKind tells which kind of player a [Token] is for.
type TokenKind string

// Kinds of player tokens.
const (
	TokenAPI    TokenKind = "api"    // made with [Client.CreateToken]
	TokenLastfm TokenKind = "lastfm" // made by signing in over the Last.fm protocol
)

// Token describes a player's token, which submits plays and reads public data.
type Token struct {
	ID        int64     `json:"id"`
	Kind      TokenKind `json:"kind"`
	Name      string    `json:"name,omitempty"` // empty for Last.fm tokens
	CreatedAt Timestamp `json:"created_at"`
}

// CreatedToken is a new [Token] with its secret, which the server never shows again.
type CreatedToken struct {
	Token
	Secret string `json:"token"`
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Register creates an account and signs in. Usernames are 2 to 32 letters, digits, _ or -, and
// passwords 8 to 128 bytes. The error is [ErrUsernameTaken] when the name is in use.
func (c *Client) Register(ctx context.Context, username, password string) (*Session, error) {
	return call[Session](ctx, c, http.MethodPost, "/v1/auth/register", nil, credentials{username, password})
}

// Login signs in. The error is [ErrUnauthorized] when the username or password is wrong.
func (c *Client) Login(ctx context.Context, username, password string) (*Session, error) {
	return call[Session](ctx, c, http.MethodPost, "/v1/auth/login", nil, credentials{username, password})
}

// Logout ends the session of the client's token.
func (c *Client) Logout(ctx context.Context) error {
	return c.exec(ctx, http.MethodPost, "/v1/auth/logout", nil)
}

// Me returns the account the client's session or app token belongs to.
func (c *Client) Me(ctx context.Context) (*User, error) {
	return call[User](ctx, c, http.MethodGet, "/v1/me", nil, nil)
}

// SetPrivate hides the profile from everyone else, or shows it again. It needs a session token.
func (c *Client) SetPrivate(ctx context.Context, private bool) (*User, error) {
	return call[User](ctx, c, http.MethodPatch, "/v1/me", nil, struct {
		IsPrivate bool `json:"is_private"`
	}{private})
}

// DeleteMe deletes the account and all its data. It needs a session token, and the error is
// [ErrForbidden] when the password is wrong.
func (c *Client) DeleteMe(ctx context.Context, password string) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me", struct {
		Password string `json:"password"`
	}{password})
}

// ChangePassword changes the password and ends the user's other sessions. It needs a session token,
// and the error is [ErrForbidden] when the current password is wrong.
func (c *Client) ChangePassword(ctx context.Context, current, replacement string) error {
	return c.exec(ctx, http.MethodPost, "/v1/me/password", struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}{current, replacement})
}

// Tokens lists the user's player tokens. It needs a session token.
func (c *Client) Tokens(ctx context.Context) ([]Token, error) {
	list, err := call[struct {
		Tokens []Token `json:"tokens"`
	}](ctx, c, http.MethodGet, "/v1/me/tokens", nil, nil)
	if err != nil {
		return nil, err
	}
	return list.Tokens, nil
}

// CreateToken makes a token for a player that the user recognizes by name. It needs a session token.
func (c *Client) CreateToken(ctx context.Context, name string) (*CreatedToken, error) {
	return call[CreatedToken](ctx, c, http.MethodPost, "/v1/me/tokens", nil, struct {
		Name string `json:"name"`
	}{name})
}

// DeleteToken revokes a player token. It needs a session token.
func (c *Client) DeleteToken(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me/tokens/"+strconv.FormatInt(id, 10), nil)
}

// ApproveLastfm lets the player that holds a Last.fm request token sign in as the user. It needs a
// session token.
func (c *Client) ApproveLastfm(ctx context.Context, requestToken string) error {
	return c.exec(ctx, http.MethodPost, "/v1/me/lastfm/approve", struct {
		Token string `json:"token"`
	}{requestToken})
}
