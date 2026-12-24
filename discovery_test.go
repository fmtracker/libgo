package fmtracker_test

import (
	"net/http"
	"testing"

	fmtracker "github.com/fmtracker/libgo"
)

func TestNeighbours(t *testing.T) {
	client, last := serve(t, http.StatusOK, `[{"username":"bob","shared_taste":81.5,"shared_artists":["Portishead"],"shared_genres":["trip hop"]}]`)
	got, err := client.Neighbours(t.Context())
	equal(t, got, []fmtracker.Neighbour{{
		Username: "bob", SharedTaste: 81.5, SharedArtists: []string{"Portishead"}, SharedGenres: []string{"trip hop"},
	}}, err)
	last.check(t, http.MethodGet, "/v1/me/neighbours", "")
}

func TestRecommendations(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"status":"ready","items":[
		{"item":{"id":2,"name":"Roads","artist":"Portishead"},"score":0.5,"because_genres":["trip hop"]}]}`)
	got, err := client.Recommendations(t.Context(), fmtracker.RecommendTracks, fmtracker.RecommendationsOptions{Limit: 5})
	equal(t, got, &fmtracker.Recommendations{
		Status: fmtracker.RecommendationsReady,
		Items: []fmtracker.Recommendation{{
			Item:  fmtracker.RecommendedItem{Named: fmtracker.Named{ID: 2, Name: "Roads"}, Artist: "Portishead"},
			Score: 0.5, BecauseGenres: []string{"trip hop"},
		}},
	}, err)
	last.check(t, http.MethodGet, "/v1/me/recommendations?kind=tracks&limit=5", "")

	client, last = serve(t, http.StatusOK, `{"status":"not_enough_data","items":[]}`)
	got, err = client.Recommendations(t.Context(), fmtracker.RecommendArtists, fmtracker.RecommendationsOptions{})
	equal(t, got, &fmtracker.Recommendations{
		Status: fmtracker.RecommendationsNotEnoughData, Items: []fmtracker.Recommendation{},
	}, err)
	last.check(t, http.MethodGet, "/v1/me/recommendations?kind=artists", "")
}
