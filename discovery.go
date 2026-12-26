package fmtracker

import (
	"context"
	"net/http"
	"net/url"
)

// Neighbour is a user with similar taste.
type Neighbour struct {
	Username      string   `json:"username"`
	DisplayName   string   `json:"display_name,omitempty"` // empty if none
	Avatar        string   `json:"avatar,omitempty"`       // a path for [Client.Image]; empty if none
	SharedTaste   float64  `json:"shared_taste"`           // 0 to 100
	SharedArtists []string `json:"shared_artists"`
	SharedGenres  []string `json:"shared_genres"`
}

// RecommendationKind is what [Client.Recommendations] suggests.
type RecommendationKind string

// Kinds of recommendations.
const (
	RecommendArtists RecommendationKind = "artists"
	RecommendTracks  RecommendationKind = "tracks"
)

// RecommendationStatus tells whether the server knows the user well enough.
type RecommendationStatus string

// Statuses of recommendations.
const (
	RecommendationsReady         RecommendationStatus = "ready"
	RecommendationsNotEnoughData RecommendationStatus = "not_enough_data"
)

// Recommendations are things the user has not heard yet, best first.
type Recommendations struct {
	Status RecommendationStatus `json:"status"`
	Items  []Recommendation     `json:"items"`
}

// Recommendation is an artist or track the user may like.
type Recommendation struct {
	Item          RecommendedItem `json:"item"`
	Score         float64         `json:"score"`
	BecauseGenres []string        `json:"because_genres"`
}

// RecommendedItem is the subject of a [Recommendation].
type RecommendedItem struct {
	Named
	Artist string `json:"artist,omitempty"` // only for tracks
}

// RecommendationsOptions selects how much to suggest.
type RecommendationsOptions struct {
	Limit int // 1 to 100; 0 means the server's default of 20
}

// Neighbours returns the users whose taste is closest. It needs a session token, or an app token
// with [ScopeReadPrivate].
func (c *Client) Neighbours(ctx context.Context) ([]Neighbour, error) {
	return list[Neighbour](ctx, c, "/v1/me/neighbours", nil)
}

// Recommendations suggests artists or tracks. It needs a session token, or an app token with
// [ScopeReadPrivate].
func (c *Client) Recommendations(ctx context.Context, kind RecommendationKind, opts RecommendationsOptions) (*Recommendations, error) {
	query := url.Values{"kind": {string(kind)}}
	setInt(query, "limit", opts.Limit)
	return call[Recommendations](ctx, c, http.MethodGet, "/v1/me/recommendations", query, nil)
}
