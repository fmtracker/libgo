package fmtracker

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// Import is a file of plays that the server stores in the background.
type Import struct {
	ID         int64     `json:"id"`
	CreatedAt  Timestamp `json:"created_at"`
	FinishedAt Timestamp `json:"finished_at"` // zero until the server is done
	Total      int       `json:"total"`       // entries in the file
	Accepted   int       `json:"accepted"`
	Duplicates int       `json:"duplicates"` // plays that were there already
	// Ignored counts entries that cannot be used, such as podcasts, plays under 30 seconds and
	// private sessions.
	Ignored int `json:"ignored"`
}

// Export writes everything the user has to w, as one JSON object per line: the user, then
// scrobbles, loves, corrections and covers. [Client.StartImport] takes the file back. Only ctx
// bounds how long it takes. A user can have one export or import under way. It needs a session
// token, or an app token with [ScopeReadPrivate].
func (c *Client) Export(ctx context.Context, w io.Writer) error {
	res, err := c.stream(ctx, "/v1/me/export")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// A file that broke off lacks its last chunk, which makes this fail.
	if _, err := io.Copy(w, res.Body); err != nil {
		return fmt.Errorf("fmtracker: export: %w", err)
	}
	return nil
}

// StartImport sends a file of plays, of at most 32 MB and 500,000 entries: an export of this
// server, the lines of a ListenBrainz export, Spotify's extended streaming history, a CSV or JSON
// file from an export tool for Last.fm, or one JSON object per line with artist, title and
// listened_at. The server stores the plays in the background; follow it with [Client.Import].
// Sending a file again adds nothing. At most 5 imports wait at a time. It needs a session token,
// and the error is [ErrTooLarge] when the file is too big.
func (c *Client) StartImport(ctx context.Context, file []byte) (*Import, error) {
	body, err := c.sendRaw(ctx, http.MethodPost, "/v1/me/imports", "application/octet-stream", file)
	if err != nil {
		return nil, err
	}
	return decode[Import](body)
}

// Imports lists the user's last 100 imports. It needs a session token.
func (c *Client) Imports(ctx context.Context) ([]Import, error) {
	list, err := call[struct {
		Imports []Import `json:"imports"`
	}](ctx, c, http.MethodGet, "/v1/me/imports", nil, nil)
	if err != nil {
		return nil, err
	}
	return list.Imports, nil
}

// Import tells how far an import is. It needs a session token.
func (c *Client) Import(ctx context.Context, id int64) (*Import, error) {
	return call[Import](ctx, c, http.MethodGet, idPath("/v1/me/imports/", id), nil, nil)
}

// StopImport stops an import and forgets it. The plays stored so far stay. It needs a session token.
func (c *Client) StopImport(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/me/imports/", id), nil)
}
