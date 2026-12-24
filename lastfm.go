package fmtracker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// Codes of the Last.fm protocol, whose numbers come after "lastfm_".
const (
	ErrLastfmUnknownMethod    ErrorCode = "lastfm_3"
	ErrLastfmBadCredentials   ErrorCode = "lastfm_4" // wrong password, or unknown request token
	ErrLastfmMissingParameter ErrorCode = "lastfm_6"
	ErrLastfmBadSession       ErrorCode = "lastfm_9" // the session key is wrong or may not scrobble
	ErrLastfmBadAPIKey        ErrorCode = "lastfm_10"
	ErrLastfmNotApproved      ErrorCode = "lastfm_14" // the user has not approved the request token yet
	ErrLastfmExpired          ErrorCode = "lastfm_15" // the request token is too old
	ErrLastfmTryAgain         ErrorCode = "lastfm_16" // the server failed
	ErrLastfmRateLimited      ErrorCode = "lastfm_29"
)

// Lastfm speaks the Last.fm 2.0 protocol, for programs written for it. New programs are better off
// with [Client.SubmitScrobbles] and [Client.OAuth].
type Lastfm struct {
	client *Client
	apiKey string
}

// Lastfm returns the Last.fm endpoints. The server takes any API key but an empty one, and does not
// check signatures, so there are none. They do not use the client's token.
func (c *Client) Lastfm(apiKey string) *Lastfm { return &Lastfm{client: c, apiKey: apiKey} }

// LastfmSession is a signed-in user of the Last.fm protocol.
type LastfmSession struct {
	Name string `json:"name"` // username
	Key  string `json:"key"`  // a player token
}

// LastfmTrack is a track in the Last.fm protocol.
type LastfmTrack struct {
	Artist      string
	Track       string
	Album       string
	AlbumArtist string
	Duration    time.Duration // to the second
}

// LastfmScrobble is a play in the Last.fm protocol.
type LastfmScrobble struct {
	LastfmTrack
	Timestamp time.Time // when playback started
}

// LastfmIgnored is why a play was ignored.
type LastfmIgnored int

// Reasons to ignore a play.
const (
	LastfmNotIgnored LastfmIgnored = iota
	LastfmBadArtist
	LastfmBadTrack
	LastfmTooOld
	LastfmTooNew
)

// LastfmResult is the outcome of [Lastfm.Scrobble].
type LastfmResult struct {
	Accepted int
	Ignored  int
	Reasons  []LastfmIgnored // one for each play, in order
}

// Token returns a request token. Send the user to its [Lastfm.ApprovalURL], and call
// [Lastfm.Session] once they are done.
func (l *Lastfm) Token(ctx context.Context) (string, error) {
	response, err := lastfmCall[struct {
		Token string `json:"token"`
	}](ctx, l, "auth.getToken", url.Values{})
	if err != nil {
		return "", err
	}
	return response.Token, nil
}

// ApprovalURL returns where the user approves a request token.
func (l *Lastfm) ApprovalURL(token string) string {
	return l.client.url("/api/auth/", url.Values{"api_key": {l.apiKey}, "token": {token}})
}

// Session trades an approved request token for a session. The error is [ErrLastfmNotApproved]
// until the user approves it.
func (l *Lastfm) Session(ctx context.Context, token string) (*LastfmSession, error) {
	return l.session(ctx, "auth.getSession", url.Values{"token": {token}})
}

// MobileSession signs in with a password.
func (l *Lastfm) MobileSession(ctx context.Context, username, password string) (*LastfmSession, error) {
	return l.session(ctx, "auth.getMobileSession", url.Values{"username": {username}, "password": {password}})
}

func (l *Lastfm) session(ctx context.Context, method string, form url.Values) (*LastfmSession, error) {
	response, err := lastfmCall[struct {
		Session LastfmSession `json:"session"`
	}](ctx, l, method, form)
	if err != nil {
		return nil, err
	}
	return &response.Session, nil
}

type lastfmOutcome struct {
	IgnoredMessage struct {
		Code LastfmIgnored `json:"code,string"`
	} `json:"ignoredMessage"`
}

// UpdateNowPlaying shows a track as playing, unless the server ignores it.
func (l *Lastfm) UpdateNowPlaying(ctx context.Context, sessionKey string, track LastfmTrack) (LastfmIgnored, error) {
	form := url.Values{"sk": {sessionKey}}
	track.set(form, "")
	response, err := lastfmCall[struct {
		NowPlaying lastfmOutcome `json:"nowplaying"`
	}](ctx, l, "track.updateNowPlaying", form)
	if err != nil {
		return 0, err
	}
	return response.NowPlaying.IgnoredMessage.Code, nil
}

// Scrobble submits 1 to 50 plays.
func (l *Lastfm) Scrobble(ctx context.Context, sessionKey string, plays ...LastfmScrobble) (*LastfmResult, error) {
	form := url.Values{"sk": {sessionKey}}
	for i, play := range plays {
		suffix := ""
		if len(plays) > 1 {
			suffix = "[" + strconv.Itoa(i) + "]"
		}
		play.set(form, suffix)
		form.Set("timestamp"+suffix, strconv.FormatInt(play.Timestamp.Unix(), 10))
	}
	response, err := lastfmCall[struct {
		Scrobbles struct {
			Counts struct {
				Accepted int `json:"accepted"`
				Ignored  int `json:"ignored"`
			} `json:"@attr"`
			Scrobble json.RawMessage `json:"scrobble"`
		} `json:"scrobbles"`
	}](ctx, l, "track.scrobble", form)
	if err != nil {
		return nil, err
	}
	// One play comes back as an object, several as an array.
	outcomes := make([]lastfmOutcome, 1)
	if len(plays) == 1 {
		err = json.Unmarshal(response.Scrobbles.Scrobble, &outcomes[0])
	} else {
		err = json.Unmarshal(response.Scrobbles.Scrobble, &outcomes)
	}
	if err != nil {
		return nil, fmt.Errorf("fmtracker: decode response: %w", err)
	}
	result := &LastfmResult{Accepted: response.Scrobbles.Counts.Accepted, Ignored: response.Scrobbles.Counts.Ignored}
	for _, outcome := range outcomes {
		result.Reasons = append(result.Reasons, outcome.IgnoredMessage.Code)
	}
	return result, nil
}

func (t LastfmTrack) set(form url.Values, suffix string) {
	form.Set("artist"+suffix, t.Artist)
	form.Set("track"+suffix, t.Track)
	setString(form, "album"+suffix, t.Album)
	setString(form, "albumArtist"+suffix, t.AlbumArtist)
	setInt(form, "duration"+suffix, int(t.Duration.Seconds()))
}

// lastfmCall always uses POST, although some methods also take GET, to keep tokens out of URLs.
func lastfmCall[T any](ctx context.Context, l *Lastfm, method string, form url.Values) (*T, error) {
	form.Set("method", method)
	form.Set("api_key", l.apiKey)
	form.Set("format", "json")
	return callForm[T](ctx, l.client, "/2.0/", form)
}
