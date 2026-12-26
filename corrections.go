package fmtracker

import (
	"context"
	"net/http"
)

// Name names an artist, album or track as plays do.
type Name struct {
	Artist string `json:"artist"`
	Title  string `json:"title,omitempty"` // of the album or track; empty for an artist
}

// Correction always replaces one name with another in a user's plays.
type Correction struct {
	ID   int64 `json:"id"`
	Kind Kind  `json:"kind"`
	From Name  `json:"from"`
	To   Name  `json:"to"`
}

// AddCorrection always replaces a name: in the user's past plays, loves and covers, and in every new
// play from any player. Other users are not affected, and past plays cannot be separated again. A
// user has at most 1000 corrections. The result is the correction as stored: when another
// correction replaces its new name, it leads to the final one. It needs a session token.
func (c *Client) AddCorrection(ctx context.Context, kind Kind, from, to Name) (*Correction, error) {
	return call[Correction](ctx, c, http.MethodPost, "/v1/me/corrections", nil, struct {
		Kind Kind `json:"kind"`
		From Name `json:"from"`
		To   Name `json:"to"`
	}{kind, from, to})
}

// Corrections lists the user's corrections. It needs a session token.
func (c *Client) Corrections(ctx context.Context) ([]Correction, error) {
	list, err := call[struct {
		Corrections []Correction `json:"corrections"`
	}](ctx, c, http.MethodGet, "/v1/me/corrections", nil, nil)
	if err != nil {
		return nil, err
	}
	return list.Corrections, nil
}

// DeleteCorrection stops replacing a name. Plays corrected so far keep their names. It needs a
// session token.
func (c *Client) DeleteCorrection(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/me/corrections/", id), nil)
}
