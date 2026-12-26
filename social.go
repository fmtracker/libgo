package fmtracker

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Person is a user as lists of users show them.
type Person struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"` // empty if none
	Avatar      string `json:"avatar,omitempty"`       // a path for [Client.Image]; empty if none
}

// FoundUser is a user that [Client.SearchUsers] found.
type FoundUser struct {
	Person
	CreatedAt Timestamp `json:"created_at"`
}

// UsersOptions selects users by name.
type UsersOptions struct {
	Prefix string // the start of the username
	Limit  int    // 1 to 50; 0 means the server's default of 10
}

// Shout is a message on a profile.
type Shout struct {
	ID        int64     `json:"id"`
	Author    Person    `json:"author"`
	Body      string    `json:"body"` // plain text, with its line breaks
	CreatedAt Timestamp `json:"created_at"`
}

// ShoutPage is a page of shouts, newest first.
type ShoutPage struct {
	Items []Shout `json:"items"`
	// Next is the [ShoutsOptions] cursor of the next page, or 0 on the last one.
	Next int64 `json:"next,omitempty"`
}

// ShoutsOptions selects a page of shouts. The zero value is the newest page.
type ShoutsOptions struct {
	Limit  int   // 1 to 100; 0 means the server's default of 20
	Before int64 // [ShoutPage.Next] of the previous page
}

// LovedItem is an artist, album or track that a user loves.
type LovedItem struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name"`
	Artist  string    `json:"artist,omitempty"` // only for albums and tracks
	LovedAt Timestamp `json:"loved_at"`
}

// LovePage is a page of what a user loves, latest first.
type LovePage struct {
	Items []LovedItem `json:"items"`
	// Next is the [LovesOptions] cursor of the next page, or empty on the last one.
	Next string `json:"next,omitempty"`
}

// LovesOptions selects a page of loves. The zero value is the latest page.
type LovesOptions struct {
	Limit  int    // 1 to 200; 0 means the server's default of 50
	Before string // [LovePage.Next] of the previous page
}

// SearchUsers lists public users whose name starts with a prefix. Private users never appear.
func (c *Client) SearchUsers(ctx context.Context, opts UsersOptions) ([]FoundUser, error) {
	query := url.Values{}
	setString(query, "q", opts.Prefix)
	setInt(query, "limit", opts.Limit)
	found, err := call[struct {
		Users []FoundUser `json:"users"`
	}](ctx, c, http.MethodGet, "/v1/users", query, nil)
	if err != nil {
		return nil, err
	}
	return found.Users, nil
}

// Shouts returns a page of the shouts on a user's profile. What a private user wrote shows only to
// that user.
func (c *Client) Shouts(ctx context.Context, username string, opts ShoutsOptions) (*ShoutPage, error) {
	query := url.Values{}
	setInt(query, "limit", opts.Limit)
	setID(query, "before", opts.Before)
	return call[ShoutPage](ctx, c, http.MethodGet, userPath(username)+"/shouts", query, nil)
}

// Shout leaves a message of 1 to 1000 characters on a user's profile. A private user can shout
// only on their own, and anyone at most 30 times an hour. It needs a session token.
func (c *Client) Shout(ctx context.Context, username, body string) (*Shout, error) {
	return call[Shout](ctx, c, http.MethodPost, userPath(username)+"/shouts", nil, struct {
		Body string `json:"body"`
	}{body})
}

// DeleteShout deletes a shout the user wrote, or one on their profile. It needs a session token.
func (c *Client) DeleteShout(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/shouts/", id), nil)
}

// Loves returns a page of the artists, albums or tracks a user loves.
func (c *Client) Loves(ctx context.Context, username string, kind Kind, opts LovesOptions) (*LovePage, error) {
	query := url.Values{"kind": {string(kind)}}
	setInt(query, "limit", opts.Limit)
	setString(query, "before", opts.Before)
	return call[LovePage](ctx, c, http.MethodGet, userPath(username)+"/loves", query, nil)
}

// Love marks an artist, album or track as loved. Loving it again keeps the first date. A love
// counts as ten plays in shared taste and recommendations. It needs a token that may scrobble.
func (c *Client) Love(ctx context.Context, kind Kind, id int64) error {
	return c.exec(ctx, http.MethodPut, lovePath(kind, id), nil)
}

// Unlove stops loving an artist, album or track, if the user did. It needs a token that may
// scrobble.
func (c *Client) Unlove(ctx context.Context, kind Kind, id int64) error {
	return c.exec(ctx, http.MethodDelete, lovePath(kind, id), nil)
}

func lovePath(kind Kind, id int64) string {
	return "/v1/me/loves/" + url.PathEscape(string(kind)) + "/" + strconv.FormatInt(id, 10)
}
