package fmtracker

import (
	"cmp"
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Submission is a play to submit.
type Submission struct {
	Artist        string    `json:"artist"`
	Title         string    `json:"title"`
	Album         string    `json:"album,omitempty"`
	AlbumArtist   string    `json:"album_artist,omitempty"`
	RecordingMBID string    `json:"recording_mbid,omitempty"` // MusicBrainz recording ID
	ListenedAt    Timestamp `json:"listened_at"`              // when playback started; without it the server refuses the whole batch
	Duration      Duration  `json:"duration_ms,omitzero"`     // length of the track
	Played        Duration  `json:"played_ms,omitzero"`       // how much of it was heard
	Client        string    `json:"client,omitempty"`         // name of the player
	// Cover is a JPEG, PNG or WebP image of at most 1 MB, shown on the user's own plays of the
	// track. A request holds at most 2 MB, and the server takes the covers of the first 50 plays.
	Cover []byte `json:"cover,omitempty"`
}

// SubmissionResult tells what became of one [Submission].
type SubmissionResult string

// Results of a submission. All but the first two mean it was ignored.
const (
	SubmissionAccepted  SubmissionResult = "accepted"
	SubmissionDuplicate SubmissionResult = "duplicate"
	SubmissionTooShort  SubmissionResult = "too_short" // too little of the track was heard
	SubmissionBadArtist SubmissionResult = "bad_artist"
	SubmissionBadTrack  SubmissionResult = "bad_track"
	SubmissionTooOld    SubmissionResult = "too_old"
	SubmissionTooNew    SubmissionResult = "too_new" // from the future
)

// BatchResult is the outcome of [Client.SubmitScrobbles].
type BatchResult struct {
	Accepted   int                `json:"accepted"`
	Duplicates int                `json:"duplicates"`
	Ignored    int                `json:"ignored"`
	Results    []SubmissionResult `json:"results"` // one for each submission, in order
	// CoversRefused counts covers that were no usable image, did not fit, or came after the first
	// 50. Their plays are stored all the same.
	CoversRefused int `json:"covers_refused"`
}

// NowPlayingSubmission is a track that is playing.
type NowPlayingSubmission struct {
	Artist        string   `json:"artist"`
	Title         string   `json:"title"`
	Album         string   `json:"album,omitempty"`
	AlbumArtist   string   `json:"album_artist,omitempty"`
	RecordingMBID string   `json:"recording_mbid,omitempty"`
	Duration      Duration `json:"duration_ms,omitzero"`
	Client        string   `json:"client,omitempty"`
	Cover         []byte   `json:"cover,omitempty"` // as in [Submission]; one that cannot be used is ignored
}

// Named is an artist or genre.
type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Titled is an album or track.
type Titled struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// Source is the protocol a play came in through.
type Source string

// Sources of plays.
const (
	SourceNative       Source = "native"
	SourceListenBrainz Source = "listenbrainz"
	SourceLastfm       Source = "lastfm"
	SourceImport       Source = "import"     // from a file, with [Client.StartImport]
	SourceConnection   Source = "connection" // read from an account at another service
)

// ScrobbleTrack is the track of a [Scrobble].
type ScrobbleTrack struct {
	Titled
	Loved bool `json:"loved"` // by the user who played it
}

// Scrobble is a recorded play.
type Scrobble struct {
	ID         int64         `json:"id"`
	ListenedAt Timestamp     `json:"listened_at"`
	Artist     Named         `json:"artist"`
	Track      ScrobbleTrack `json:"track"`
	Album      *Titled       `json:"album"`            // nil if unknown
	Client     string        `json:"client,omitempty"` // empty if unknown
	Source     Source        `json:"source"`
	Cover      string        `json:"cover,omitempty"` // a path for [Client.Image] when the user set a cover
}

// History is a page of plays, newest first.
type History struct {
	Scrobbles []Scrobble `json:"scrobbles"`
	// Next is the [HistoryOptions] cursor of the next page, or empty on the last one.
	Next string `json:"next,omitempty"`
}

// HistoryOptions selects a page of plays. The zero value is the newest page.
type HistoryOptions struct {
	Limit  int       // plays per page, 1 to 200; 0 means the server's default of 50
	Before string    // [History.Next] of the previous page
	From   time.Time // inclusive; zero means no limit
	To     time.Time // exclusive; zero means no limit
}

// ScrobbleFilter selects plays to delete. A play must match every filter that is set, and at least
// one must be.
type ScrobbleFilter struct {
	IDs    []int64 // up to 1000
	Artist int64   // ID of the artist
	Album  int64   // ID of the album
	Track  int64   // ID of the track
	From   time.Time
	To     time.Time
	Source Source // [SourceImport] undoes every import
}

// PlayChanges give a play other names. Nil fields stay as they are.
type PlayChanges struct {
	Artist      *string `json:"artist,omitempty"`
	Title       *string `json:"title,omitempty"`
	Album       *string `json:"album,omitempty"` // empty takes the play off its album
	AlbumArtist *string `json:"album_artist,omitempty"`
}

const maxHistoryLimit = 200

// SubmitScrobbles records 1 to 1000 plays. It needs a token that may scrobble. The server ignores
// plays it cannot take without failing the others, so look at the result too. Submitting a play
// again is harmless.
func (c *Client) SubmitScrobbles(ctx context.Context, plays ...Submission) (*BatchResult, error) {
	return call[BatchResult](ctx, c, http.MethodPost, "/v1/scrobbles", nil, struct {
		Scrobbles []Submission `json:"scrobbles"`
	}{plays})
}

// DeleteScrobble deletes one of the user's own plays. It needs a session token.
func (c *Client) DeleteScrobble(ctx context.Context, id int64) error {
	return c.exec(ctx, http.MethodDelete, idPath("/v1/scrobbles/", id), nil)
}

// DeleteScrobbles deletes the user's plays that match the filter, for good, and returns how many
// there were. It needs a session token.
func (c *Client) DeleteScrobbles(ctx context.Context, filter ScrobbleFilter) (deleted int, err error) {
	query := url.Values{}
	if len(filter.IDs) > 0 {
		ids := make([]string, len(filter.IDs))
		for i, id := range filter.IDs {
			ids[i] = strconv.FormatInt(id, 10)
		}
		query.Set("ids", strings.Join(ids, ","))
	}
	setID(query, "artist", filter.Artist)
	setID(query, "album", filter.Album)
	setID(query, "track", filter.Track)
	setTime(query, "from", filter.From)
	setTime(query, "to", filter.To)
	setString(query, "source", string(filter.Source))
	result, err := call[struct {
		Deleted int `json:"deleted"`
	}](ctx, c, http.MethodDelete, "/v1/scrobbles", query, nil)
	if err != nil {
		return 0, err
	}
	return result.Deleted, nil
}

// EditScrobble gives one of the user's plays other names. A name that a correction replaces is
// replaced here too. A player that sends the play again stores it again under its old names; see
// [Client.AddCorrection] to change those as well. The error is [ErrConflict] when the user has that
// play already. It needs a session token.
func (c *Client) EditScrobble(ctx context.Context, id int64, changes PlayChanges) error {
	return c.exec(ctx, http.MethodPatch, idPath("/v1/scrobbles/", id), changes)
}

// SetNowPlaying shows a track as playing. It needs a token that may scrobble.
func (c *Client) SetNowPlaying(ctx context.Context, track NowPlayingSubmission) error {
	return c.exec(ctx, http.MethodPut, "/v1/now-playing", track)
}

// ClearNowPlaying shows nothing as playing. It needs a token that may scrobble.
func (c *Client) ClearNowPlaying(ctx context.Context) error {
	return c.exec(ctx, http.MethodDelete, "/v1/now-playing", nil)
}

// History returns one page of a user's plays. See [Client.Scrobbles] to go through all of them.
func (c *Client) History(ctx context.Context, username string, opts HistoryOptions) (*History, error) {
	query := url.Values{}
	setInt(query, "limit", opts.Limit)
	setString(query, "before", opts.Before)
	setTime(query, "from", opts.From)
	setTime(query, "to", opts.To)
	return call[History](ctx, c, http.MethodGet, userPath(username)+"/scrobbles", query, nil)
}

// Scrobbles goes through a user's plays from newest to oldest, starting at the page opts selects
// and requesting the next one when it is needed. Without a limit it asks for the most plays a page
// can have. It stops after the first error; to go on from the same place later, use
// [Client.History] and keep [History.Next].
func (c *Client) Scrobbles(ctx context.Context, username string, opts HistoryOptions) iter.Seq2[Scrobble, error] {
	return func(yield func(Scrobble, error) bool) {
		opts := opts // each iteration starts over
		opts.Limit = cmp.Or(opts.Limit, maxHistoryLimit)
		for {
			page, err := c.History(ctx, username, opts)
			if err != nil {
				yield(Scrobble{}, err)
				return
			}
			for _, scrobble := range page.Scrobbles {
				if !yield(scrobble, nil) {
					return
				}
			}
			if page.Next == "" {
				return
			}
			opts.Before = page.Next
		}
	}
}

func userPath(username string) string { return "/v1/users/" + url.PathEscape(username) }

// setInt adds a parameter unless it is 0, which every endpoint takes as its default.
func setInt(query url.Values, name string, value int) {
	if value != 0 {
		query.Set(name, strconv.Itoa(value))
	}
}

func setID(query url.Values, name string, id int64) {
	if id != 0 {
		query.Set(name, strconv.FormatInt(id, 10))
	}
}

func setString(query url.Values, name, value string) {
	if value != "" {
		query.Set(name, value)
	}
}
