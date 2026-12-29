package fmtracker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Totals counts plays and the time spent on them.
type Totals struct {
	Plays         int      `json:"plays"`
	ListeningTime Duration `json:"listening_ms"`
	// UnknownDurationPlays is how many plays ListeningTime leaves out, for want of a duration.
	UnknownDurationPlays int `json:"unknown_duration_plays"`
}

// NowPlaying is what a user is listening to.
type NowPlaying struct {
	Artist    Named     `json:"artist"`
	Track     Titled    `json:"track"`
	Album     *Titled   `json:"album"`            // nil if unknown
	Client    string    `json:"client,omitempty"` // empty if unknown
	StartedAt Timestamp `json:"started_at"`
	Cover     string    `json:"cover,omitempty"` // a path for [Client.Image] when the user set a cover
}

// Profile is a user's public page.
type Profile struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name,omitempty"` // empty if none
	Avatar      string `json:"avatar,omitempty"`       // a path for [Client.Image]; empty if none
	Banner      string `json:"banner,omitempty"`       // a path for [Client.Image]; empty if none
	// About is Markdown and HTML exactly as the user typed it. Sanitize it before showing it as
	// HTML.
	About       string              `json:"about,omitempty"`
	AccentColor string              `json:"accent_color,omitempty"` // such as "#ffb454"; empty for the site's own
	Country     string              `json:"country,omitempty"`      // an ISO 3166-1 code such as "SE", or "XK"; empty if none
	Widget      Widget              `json:"widget"`
	Connections []ProfileConnection `json:"connections"` // only those the user chose to show
	CreatedAt   Timestamp           `json:"created_at"`
	Totals
	Followers int `json:"followers"`
	Following int `json:"following"`
	// You is how the client's user and this one follow each other. It is nil without a token, and
	// on one's own profile.
	You        *Relation   `json:"you"`
	NowPlaying *NowPlaying `json:"now_playing"` // nil if nothing is
	// LastPlayed is the newest play of the history. It is nil without plays, and when the user hides
	// what is playing.
	LastPlayed *NowPlaying `json:"last_played"`
}

// ProfileConnection is an account at another service that a profile shows.
type ProfileConnection struct {
	Service string `json:"service"` // such as "spotify"
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"` // empty if none
}

// Relation is how two users follow each other.
type Relation struct {
	Follows    bool `json:"follows"`     // the client's user follows the other
	FollowedBy bool `json:"followed_by"` // the other follows the client's user
}

// Summary describes a user's plays in a [TimeRange].
type Summary struct {
	Totals
	Artists           int       `json:"artists"`
	Albums            int       `json:"albums"`
	Tracks            int       `json:"tracks"`
	FirstAt           Timestamp `json:"first_at"` // zero without plays
	LastAt            Timestamp `json:"last_at"`  // zero without plays
	LongestStreakDays int       `json:"longest_streak_days"`
	CurrentStreakDays int       `json:"current_streak_days"`
}

// TimeRange limits statistics to a span of time. The zero value is all time, in UTC.
type TimeRange struct {
	From     time.Time // inclusive; zero means no limit
	To       time.Time // exclusive; zero means no limit
	TimeZone string    // IANA name, such as "Europe/Madrid", that decides when days start
}

func (r TimeRange) query() url.Values {
	query := url.Values{}
	setTime(query, "from", r.From)
	setTime(query, "to", r.To)
	setString(query, "tz", r.TimeZone)
	return query
}

func setTime(query url.Values, name string, value time.Time) {
	if !value.IsZero() {
		query.Set(name, strconv.FormatInt(value.Unix(), 10))
	}
}

// BucketKind is how [Client.Activity] groups plays.
type BucketKind string

// Kinds of buckets, with the keys they have.
const (
	ByDay       BucketKind = "day"         // "2026-12-24"
	ByWeek      BucketKind = "week"        // the week's Monday, "2026-12-21"
	ByMonth     BucketKind = "month"       // "2026-12"
	ByHourOfDay BucketKind = "hour_of_day" // "0" to "23"
	ByWeekday   BucketKind = "weekday"     // "1", Monday, to "7"
)

// BucketKey names a [Bucket] in the way its [BucketKind] says. JSON holds hours and weekdays as
// numbers, and the others as text.
type BucketKey string

// MarshalJSON implements [json.Marshaler].
func (k BucketKey) MarshalJSON() ([]byte, error) {
	if number, err := strconv.Atoi(string(k)); err == nil {
		return json.Marshal(number)
	}
	return json.Marshal(string(k))
}

// UnmarshalJSON implements [json.Unmarshaler].
func (k *BucketKey) UnmarshalJSON(data []byte) error {
	var number int
	if json.Unmarshal(data, &number) == nil {
		*k = BucketKey(strconv.Itoa(number))
		return nil
	}
	return json.Unmarshal(data, (*string)(k))
}

// Bucket counts the plays of one day, week, month, hour or weekday.
type Bucket struct {
	Key BucketKey `json:"bucket"`
	Totals
}

// TopKind is what [Client.Top] ranks.
type TopKind string

// Kinds of top lists.
const (
	TopArtists   TopKind = "artists"
	TopAlbums    TopKind = "albums"
	TopTracks    TopKind = "tracks"
	TopGenres    TopKind = "genres"
	TopCountries TopKind = "countries"
	TopYears     TopKind = "years" // of release
)

// TopItem is an entry of a top list.
type TopItem struct {
	ID     int64  `json:"id,omitempty"` // the year itself for years, and 0 for countries
	Name   string `json:"name"`
	Artist string `json:"artist,omitempty"` // only for albums and tracks
	Totals
}

// TopOptions selects part of a top list. The zero value is the first 50 of all time.
type TopOptions struct {
	TimeRange
	Artist int64 // ID of the artist whose tracks to rank, only for [TopTracks]; 0 means all
	Limit  int   // 1 to 200; 0 means the server's default of 50
	Offset int   // how many to skip
}

// Similarity compares the taste of two users.
type Similarity struct {
	Username string `json:"username"`
	// SharedTaste goes from 0 to 100. It is nil while either user has under 20 plays in the last
	// 365 days.
	SharedTaste *float64 `json:"shared_taste"`
}

// Profile returns a user's totals and what is playing. A private profile is [ErrNotFound], here and
// in every other call that takes a username, unless the client has a token of its owner. An app
// token needs [ScopeReadPrivate] for that.
func (c *Client) Profile(ctx context.Context, username string) (*Profile, error) {
	return call[Profile](ctx, c, http.MethodGet, userPath(username), nil, nil)
}

// Summary returns a user's counts, listening time and streaks.
func (c *Client) Summary(ctx context.Context, username string, within TimeRange) (*Summary, error) {
	return call[Summary](ctx, c, http.MethodGet, userPath(username)+"/stats/summary", within.query(), nil)
}

// Activity returns a user's plays over time, in order and without empty buckets.
func (c *Client) Activity(ctx context.Context, username string, by BucketKind, within TimeRange) ([]Bucket, error) {
	query := within.query()
	query.Set("bucket", string(by))
	return list[Bucket](ctx, c, userPath(username)+"/stats/activity", query)
}

// Top returns what a user played most.
func (c *Client) Top(ctx context.Context, username string, kind TopKind, opts TopOptions) ([]TopItem, error) {
	query := opts.query()
	setID(query, "artist", opts.Artist)
	setInt(query, "limit", opts.Limit)
	setInt(query, "offset", opts.Offset)
	top, err := call[struct {
		Items []TopItem `json:"items"`
	}](ctx, c, http.MethodGet, userPath(username)+"/top/"+url.PathEscape(string(kind)), query, nil)
	if err != nil {
		return nil, err
	}
	return top.Items, nil
}

// Similarity compares a user's taste with that of the client's token. It is [ErrNotFound] when
// either of the two is private, even to its owner.
func (c *Client) Similarity(ctx context.Context, username string) (*Similarity, error) {
	return call[Similarity](ctx, c, http.MethodGet, userPath(username)+"/similarity", nil, nil)
}
