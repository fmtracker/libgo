package fmtracker

import (
	"context"
	"net/http"
)

// User is an account as its owner sees it.
type User struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"` // empty if none
	Avatar      string `json:"avatar,omitempty"`       // a path for [Client.Image]; empty if none
	Banner      string `json:"banner,omitempty"`       // a path for [Client.Image]; empty if none
	// Accent is the color of the profile: "banner" for that of the banner, a color such as
	// "#ffb454", or empty for the site's own.
	Accent      string        `json:"accent,omitempty"`
	BannerColor string        `json:"banner_color,omitempty"` // empty if unknown
	Country     string        `json:"country,omitempty"`      // an ISO 3166-1 code such as "SE", or "XK"; empty if none
	Widget      AccountWidget `json:"widget"`
	IsPrivate   bool          `json:"is_private"`
	IsAdmin     bool          `json:"is_admin"`       // an owner or a moderator
	Role        Role          `json:"role,omitempty"` // empty if none
	CreatedAt   Timestamp     `json:"created_at"`
}

// Role is what a user may do for the whole site.
type Role string

// Roles.
const (
	RoleOwner     Role = "owner"
	RoleModerator Role = "moderator"
)

// AccountChanges are what [Client.UpdateMe] changes. Nil fields stay as they are.
type AccountChanges struct {
	IsPrivate *bool `json:"is_private,omitempty"`
	// Username is 2 to 32 letters, digits, _ or -. It can change 5 times a day, and the old one is
	// free for anyone at once.
	Username    *string `json:"username,omitempty"`
	DisplayName *string `json:"display_name,omitempty"` // up to 50 characters; empty removes it
	// About is the text of the profile, up to 10000 characters; empty removes it. The server keeps
	// it as typed, Markdown and HTML included.
	About *string `json:"about,omitempty"`
	// Accent is "default" for the site's own color, "banner" for that of the banner, or a color
	// such as "#ffb454". Black and white are refused.
	Accent *string `json:"accent,omitempty"`
	// BannerColor is the color of the current banner, as the app worked it out. A new banner starts
	// without one.
	BannerColor *string        `json:"banner_color,omitempty"`
	Country     *string        `json:"country,omitempty"` // an ISO 3166-1 code such as "SE", or "XK"; empty removes it
	Widget      *WidgetChanges `json:"widget,omitempty"`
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

// Me returns the account the client's token belongs to. Any kind of token may ask, so a player can
// check the one it was given.
func (c *Client) Me(ctx context.Context) (*User, error) {
	return call[User](ctx, c, http.MethodGet, "/v1/me", nil, nil)
}

// UpdateMe changes the account. At least one change is needed. It needs a session token, and the
// error is [ErrUsernameTaken] when the new username is in use, or [ErrRateLimited] when it changed
// too often.
func (c *Client) UpdateMe(ctx context.Context, changes AccountChanges) (*User, error) {
	return call[User](ctx, c, http.MethodPatch, "/v1/me", nil, changes)
}

// SetPrivate hides the profile from everyone else, or shows it again. It needs a session token.
func (c *Client) SetPrivate(ctx context.Context, private bool) (*User, error) {
	return c.UpdateMe(ctx, AccountChanges{IsPrivate: &private})
}

// SetAvatar sets the user's picture: a JPEG, PNG, WebP or GIF image of at most 2 MB, which can be
// animated. 60 new pictures an hour are allowed. It needs a session token.
func (c *Client) SetAvatar(ctx context.Context, image []byte) error {
	return c.sendImage(ctx, "/v1/me/avatar", image)
}

// RemoveAvatar removes the user's picture, if there is one. It needs a session token.
func (c *Client) RemoveAvatar(ctx context.Context) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me/avatar", nil)
}

// SetBanner sets the image across the top of the profile, as [Client.SetAvatar] does the picture.
func (c *Client) SetBanner(ctx context.Context, image []byte) error {
	return c.sendImage(ctx, "/v1/me/banner", image)
}

// RemoveBanner removes the banner, if there is one. It needs a session token.
func (c *Client) RemoveBanner(ctx context.Context) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me/banner", nil)
}

// DeleteMe deletes the account and all its data. It needs a session token, and the error is
// [ErrForbidden] when the password is wrong.
func (c *Client) DeleteMe(ctx context.Context, password string) error {
	return c.exec(ctx, http.MethodDelete, "/v1/me", struct {
		Password string `json:"password"`
	}{password})
}

// ChangePassword changes the password. Every other token of the user stops working, so players and
// apps have to sign in again; the client's own session stays. It needs a session token, and the
// error is [ErrForbidden] when the current password is wrong.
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
	return c.exec(ctx, http.MethodDelete, idPath("/v1/me/tokens/", id), nil)
}

// ApproveLastfm lets the player that holds a Last.fm request token sign in as the user. It needs a
// session token.
func (c *Client) ApproveLastfm(ctx context.Context, requestToken string) error {
	return c.exec(ctx, http.MethodPost, "/v1/me/lastfm/approve", struct {
		Token string `json:"token"`
	}{requestToken})
}

// ApproveLastfmCallback is for the website's Last.fm page, when it gets a callback and an API key
// from [Lastfm.CallbackURL]. It lets that web app sign in as the user, and returns where to send the
// browser. Anyone can ask for any callback, so show its host to the user first, with a warning when
// it is plain http. It needs a session token.
func (c *Client) ApproveLastfmCallback(ctx context.Context, callback, apiKey string) (redirectTo string, err error) {
	approved, err := call[struct {
		RedirectTo string `json:"redirect_to"`
	}](ctx, c, http.MethodPost, "/v1/me/lastfm/authorize", nil, struct {
		Callback string `json:"callback"`
		APIKey   string `json:"api_key"`
	}{callback, apiKey})
	if err != nil {
		return "", err
	}
	return approved.RedirectTo, nil
}
