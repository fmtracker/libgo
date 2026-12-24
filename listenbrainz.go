package fmtracker

import (
	"context"
	"net/http"
)

// ListenBrainz speaks the ListenBrainz protocol, for programs that already have their plays in that
// form. New programs are better off with [Client.SubmitScrobbles].
type ListenBrainz struct{ client *Client }

// ListenBrainz returns the ListenBrainz endpoints, which use the client's token.
func (c *Client) ListenBrainz() *ListenBrainz { return &ListenBrainz{client: c} }

// ListenType is what a ListenBrainz submission holds.
type ListenType string

// Types of submissions.
const (
	ListenSingle     ListenType = "single"      // one finished play
	ListenPlayingNow ListenType = "playing_now" // one track, without ListenedAt
	ListenImport     ListenType = "import"      // up to 1000 plays
)

// Listen is a play in the ListenBrainz protocol.
type Listen struct {
	ListenedAt    Timestamp     `json:"listened_at,omitzero"`
	TrackMetadata TrackMetadata `json:"track_metadata"`
}

// TrackMetadata describes the track of a [Listen].
type TrackMetadata struct {
	ArtistName  string `json:"artist_name"`
	TrackName   string `json:"track_name"`
	ReleaseName string `json:"release_name,omitempty"`
	// AdditionalInfo has the protocol's optional fields. The server reads recording_mbid,
	// duration_ms, duration, duration_played_ms, duration_played and submission_client, and
	// refuses the submission when a duration is not a whole number.
	AdditionalInfo map[string]any `json:"additional_info,omitempty"`
}

// TokenValidation tells whose token the client has.
type TokenValidation struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Valid    bool   `json:"valid"`
	UserName string `json:"user_name,omitempty"` // empty unless valid
}

// SubmitListens submits plays. Unlike [Client.SubmitScrobbles], one bad play fails them all.
func (l *ListenBrainz) SubmitListens(ctx context.Context, listenType ListenType, listens ...Listen) error {
	_, err := l.send(ctx, http.MethodPost, "/1/submit-listens", struct {
		ListenType ListenType `json:"listen_type"`
		Payload    []Listen   `json:"payload"`
	}{listenType, listens})
	return err
}

// ValidateToken tells whether the client's token may submit plays. A token that may not is no error.
func (l *ListenBrainz) ValidateToken(ctx context.Context) (*TokenValidation, error) {
	body, err := l.send(ctx, http.MethodGet, "/1/validate-token", nil)
	if err != nil {
		return nil, err
	}
	return decode[TokenValidation](body)
}

// DeletePlayingNow shows nothing as playing.
func (l *ListenBrainz) DeletePlayingNow(ctx context.Context) error {
	_, err := l.send(ctx, http.MethodPost, "/1/playing-now/delete", nil)
	return err
}

func (l *ListenBrainz) send(ctx context.Context, method, path string, in any) ([]byte, error) {
	_, body, err := l.client.sendAs(ctx, "Token", method, path, nil, in)
	return body, err
}
