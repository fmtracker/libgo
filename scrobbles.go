package fmtracker

import (
	"cmp"
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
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
)

// Scrobble is a recorded play.
type Scrobble struct {
	ID         int64     `json:"id"`
	ListenedAt Timestamp `json:"listened_at"`
	Artist     Named     `json:"artist"`
	Track      Titled    `json:"track"`
	Album      *Titled   `json:"album"`            // nil if unknown
	Client     string    `json:"client,omitempty"` // empty if unknown
	Source     Source    `json:"source"`
}

// History is a page of plays, newest first.
type History struct {
	Scrobbles []Scrobble `json:"scrobbles"`
	// Next is the [HistoryOptions] cursor of the next page, or empty on the last one.
	Next string `json:"next,omitempty"`
}

// HistoryOptions selects a page of plays. The zero value is the newest page.
type HistoryOptions struct {
	Limit  int    // plays per page, 1 to 200; 0 means the server's default of 50
	Before string // [History.Next] of the previous page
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
	return c.exec(ctx, http.MethodDelete, "/v1/scrobbles/"+strconv.FormatInt(id, 10), nil)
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

func setString(query url.Values, name, value string) {
	if value != "" {
		query.Set(name, value)
	}
}
