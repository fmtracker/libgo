package fmtracker

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// GenreVotes is a genre of an artist, album or track.
type GenreVotes struct {
	Named
	Votes int `json:"votes"` // how strongly it applies
}

// Artist is an artist with totals over all users.
type Artist struct {
	Named
	MBID      string       `json:"mbid,omitempty"`    // MusicBrainz artist ID, empty if unknown
	Country   string       `json:"country,omitempty"` // empty if unknown
	Genres    []GenreVotes `json:"genres"`
	Plays     int          `json:"plays"`
	Listeners int          `json:"listeners"`
}

// Album is an album with totals over all users.
type Album struct {
	Titled
	Artist      Named        `json:"artist"`
	MBID        string       `json:"mbid,omitempty"`         // MusicBrainz release group ID, empty if unknown
	ReleaseYear int          `json:"release_year,omitempty"` // 0 if unknown
	Genres      []GenreVotes `json:"genres"`
	Plays       int          `json:"plays"`
	Listeners   int          `json:"listeners"`
}

// Track is a track with totals over all users.
type Track struct {
	Titled
	Artist      Named        `json:"artist"`
	MBID        string       `json:"mbid,omitempty"`         // MusicBrainz recording ID, empty if unknown
	Duration    Duration     `json:"duration_ms,omitzero"`   // 0 if unknown
	ReleaseYear int          `json:"release_year,omitempty"` // 0 if unknown
	Genres      []GenreVotes `json:"genres"`
	Plays       int          `json:"plays"`
	Listeners   int          `json:"listeners"`
}

// Genre is a genre with its most played artists and the genres closest to it.
type Genre struct {
	Named
	TopArtists []GenreArtist  `json:"top_artists"`
	Related    []RelatedGenre `json:"related"`
}

// GenreArtist is an artist of a [Genre].
type GenreArtist struct {
	Named
	Plays int `json:"plays"`
}

// RelatedGenre is a genre that shares artists with a [Genre].
type RelatedGenre struct {
	Named
	Score float64 `json:"score"` // up to 1, the most alike
}

// GenresOptions selects part of the list of genres. The zero value is the first 50.
type GenresOptions struct {
	Query  string // part of a name, in any case
	Limit  int    // 1 to 200; 0 means the server's default of 50
	Offset int    // how many to skip
}

// Artist returns an artist by its ID on this server.
func (c *Client) Artist(ctx context.Context, id int64) (*Artist, error) {
	return call[Artist](ctx, c, http.MethodGet, idPath("/v1/artists/", id), nil, nil)
}

// Album returns an album by its ID on this server.
func (c *Client) Album(ctx context.Context, id int64) (*Album, error) {
	return call[Album](ctx, c, http.MethodGet, idPath("/v1/albums/", id), nil, nil)
}

// Track returns a track by its ID on this server.
func (c *Client) Track(ctx context.Context, id int64) (*Track, error) {
	return call[Track](ctx, c, http.MethodGet, idPath("/v1/tracks/", id), nil, nil)
}

// Genre returns a genre by its ID on this server.
func (c *Client) Genre(ctx context.Context, id int64) (*Genre, error) {
	return call[Genre](ctx, c, http.MethodGet, idPath("/v1/genres/", id), nil, nil)
}

// Genres lists genres by name.
func (c *Client) Genres(ctx context.Context, opts GenresOptions) ([]Named, error) {
	query := url.Values{}
	setString(query, "q", opts.Query)
	setInt(query, "limit", opts.Limit)
	setInt(query, "offset", opts.Offset)
	found, err := call[struct {
		Genres []Named `json:"genres"`
	}](ctx, c, http.MethodGet, "/v1/genres", query, nil)
	if err != nil {
		return nil, err
	}
	return found.Genres, nil
}

func idPath(prefix string, id int64) string { return prefix + strconv.FormatInt(id, 10) }
