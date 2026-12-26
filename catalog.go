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

// Kind is a kind of thing in the catalog.
type Kind string

// Kinds of things.
const (
	KindArtists Kind = "artists"
	KindAlbums  Kind = "albums"
	KindTracks  Kind = "tracks"
)

// You is the history of the client's user with an artist, album or track.
type You struct {
	Plays   int       `json:"plays"`
	FirstAt Timestamp `json:"first_at"` // zero without plays
	LastAt  Timestamp `json:"last_at"`  // zero without plays
	Loved   bool      `json:"loved"`
}

// Artist is an artist with totals over all users.
type Artist struct {
	Named
	MBID      string       `json:"mbid,omitempty"`    // MusicBrainz artist ID, empty if unknown
	Country   string       `json:"country,omitempty"` // empty if unknown
	Genres    []GenreVotes `json:"genres"`
	Plays     int          `json:"plays"`
	Listeners int          `json:"listeners"`
	You       *You         `json:"you"` // nil without a token that may read the user's history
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
	You         *You         `json:"you"` // as in [Artist]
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
	You         *You         `json:"you"` // as in [Artist]
}

// Lookup finds an artist, album or track by name or MusicBrainz ID. Capitals and extra spaces do
// not matter.
type Lookup struct {
	Artist string // the name of the artist, or of the album's or track's artist
	Title  string // of the album or track; unused for an artist
	MBID   string // the MusicBrainz artist, release group or recording ID, tried before the names
}

// ItemPlays is an album or track with totals over all users.
type ItemPlays struct {
	Named
	Plays     int `json:"plays"`
	Listeners int `json:"listeners"`
}

// ArtistTopOptions selects part of an artist's top list. The zero value is the first 50.
type ArtistTopOptions struct {
	Limit  int // 1 to 200; 0 means the server's default of 50
	Offset int // how many to skip
}

// AlbumTrack is a track played from an album.
type AlbumTrack struct {
	Titled
	Artist    Named    `json:"artist"`
	Duration  Duration `json:"duration_ms,omitzero"` // 0 if unknown
	Plays     int      `json:"plays"`
	Listeners int      `json:"listeners"`
}

// Listener is a user who played something, with how often.
type Listener struct {
	Person
	Plays int `json:"plays"`
}

// ListenersOptions selects how many listeners to return.
type ListenersOptions struct {
	Limit int // 1 to 50; 0 means the server's default of 10
}

// SearchOptions narrows a [Client.Search].
type SearchOptions struct {
	Kind   Kind   // empty for all three
	Artist string // only albums and tracks of artists whose name contains this
	Limit  int    // for each kind, 1 to 50; 0 means the server's default of 10
}

// SearchResults are what a search found of each kind. Kinds not asked for are empty.
type SearchResults struct {
	Artists []SearchHit `json:"artists,omitempty"`
	Albums  []SearchHit `json:"albums,omitempty"`
	Tracks  []SearchHit `json:"tracks,omitempty"`
}

// SearchHit is an artist, album or track that a search found.
type SearchHit struct {
	Named
	Artist *Named `json:"artist"`         // nil for artists
	MBID   string `json:"mbid,omitempty"` // MusicBrainz ID, empty if unknown
}

// ChartItem is an entry of a [Client.Chart].
type ChartItem struct {
	ItemPlays
	Artist string `json:"artist,omitempty"` // only for albums and tracks
}

// ChartOptions selects part of a chart. The zero value is the first 50 of the last 7 days.
type ChartOptions struct {
	Days   int // 1 to 30; 0 means the server's default of 7
	Limit  int // 1 to 100; 0 means the server's default of 50
	Offset int // how many to skip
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

// FindArtist returns an artist by name or MusicBrainz ID. Another name of an artist finds the
// artist it belongs to.
func (c *Client) FindArtist(ctx context.Context, lookup Lookup) (*Artist, error) {
	query := url.Values{}
	setString(query, "name", lookup.Artist)
	setString(query, "mbid", lookup.MBID)
	return call[Artist](ctx, c, http.MethodGet, "/v1/artists", query, nil)
}

// FindAlbum returns an album by artist and title, or by MusicBrainz release group ID.
func (c *Client) FindAlbum(ctx context.Context, lookup Lookup) (*Album, error) {
	return call[Album](ctx, c, http.MethodGet, "/v1/albums", lookup.query(), nil)
}

// FindTrack returns a track by artist and title, or by MusicBrainz recording ID.
func (c *Client) FindTrack(ctx context.Context, lookup Lookup) (*Track, error) {
	return call[Track](ctx, c, http.MethodGet, "/v1/tracks", lookup.query(), nil)
}

func (l Lookup) query() url.Values {
	query := url.Values{}
	setString(query, "artist", l.Artist)
	setString(query, "title", l.Title)
	setString(query, "mbid", l.MBID)
	return query
}

// ArtistTop returns an artist's most played albums or tracks, over all users.
func (c *Client) ArtistTop(ctx context.Context, artistID int64, kind Kind, opts ArtistTopOptions) ([]ItemPlays, error) {
	query := url.Values{}
	setInt(query, "limit", opts.Limit)
	setInt(query, "offset", opts.Offset)
	return items[ItemPlays](ctx, c, idPath("/v1/artists/", artistID)+"/top/"+url.PathEscape(string(kind)), query)
}

// AlbumTracks returns the tracks played from an album, most played first, up to 200.
func (c *Client) AlbumTracks(ctx context.Context, albumID int64) ([]AlbumTrack, error) {
	return items[AlbumTrack](ctx, c, idPath("/v1/albums/", albumID)+"/tracks", nil)
}

// Listeners returns who played an artist, album or track most. Private users never appear.
func (c *Client) Listeners(ctx context.Context, kind Kind, id int64, opts ListenersOptions) ([]Listener, error) {
	query := url.Values{}
	setInt(query, "limit", opts.Limit)
	return items[Listener](ctx, c, idPath("/v1/"+url.PathEscape(string(kind))+"/", id)+"/listeners", query)
}

// Search finds artists, albums and tracks by part of their name. The exact name comes first, then
// names that start with query, then names that contain it, each group by plays.
func (c *Client) Search(ctx context.Context, query string, opts SearchOptions) (*SearchResults, error) {
	params := url.Values{"q": {query}}
	setString(params, "kind", string(opts.Kind))
	setString(params, "artist", opts.Artist)
	setInt(params, "limit", opts.Limit)
	return call[SearchResults](ctx, c, http.MethodGet, "/v1/search", params, nil)
}

// Chart returns what everyone played in the last days, by listeners and then plays. Private users
// are not counted.
func (c *Client) Chart(ctx context.Context, kind Kind, opts ChartOptions) ([]ChartItem, error) {
	query := url.Values{}
	setInt(query, "days", opts.Days)
	setInt(query, "limit", opts.Limit)
	setInt(query, "offset", opts.Offset)
	return items[ChartItem](ctx, c, "/v1/charts/"+url.PathEscape(string(kind)), query)
}

// items makes a GET request whose JSON response holds a list under "items".
func items[T any](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	page, err := call[struct {
		Items []T `json:"items"`
	}](ctx, c, http.MethodGet, path, query, nil)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func idPath(prefix string, id int64) string { return prefix + strconv.FormatInt(id, 10) }
