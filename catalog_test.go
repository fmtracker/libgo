package fmtracker_test

import (
	"net/http"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

var (
	portishead = fmtracker.Named{ID: 1, Name: "Portishead"}
	tripHop    = []fmtracker.GenreVotes{{Named: fmtracker.Named{ID: 4, Name: "trip hop"}, Votes: 9}}
)

const tripHopJSON = `[{"id":4,"name":"trip hop","votes":9}]`

func TestArtist(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"id":1,"name":"Portishead","mbid":"m","country":"GB","genres":`+tripHopJSON+`,"plays":5,"listeners":2}`)
	got, err := client.Artist(t.Context(), 1)
	equal(t, got, &fmtracker.Artist{Named: portishead, MBID: "m", Country: "GB", Genres: tripHop, Plays: 5, Listeners: 2}, err)
	last.check(t, http.MethodGet, "/v1/artists/1", "")
}

func TestAlbum(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"id":3,"title":"Dummy","artist":{"id":1,"name":"Portishead"},"mbid":"m","release_year":1994,"genres":`+tripHopJSON+`,"plays":5,"listeners":2}`)
	got, err := client.Album(t.Context(), 3)
	equal(t, got, &fmtracker.Album{
		Titled: fmtracker.Titled{ID: 3, Title: "Dummy"}, Artist: portishead, MBID: "m", ReleaseYear: 1994,
		Genres: tripHop, Plays: 5, Listeners: 2,
	}, err)
	last.check(t, http.MethodGet, "/v1/albums/3", "")
}

func TestTrack(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"id":2,"title":"Roads","artist":{"id":1,"name":"Portishead"},"mbid":"m","duration_ms":305000,"release_year":1994,"genres":`+tripHopJSON+`,"plays":5,"listeners":2}`)
	got, err := client.Track(t.Context(), 2)
	equal(t, got, &fmtracker.Track{
		Titled: fmtracker.Titled{ID: 2, Title: "Roads"}, Artist: portishead, MBID: "m",
		Duration: fmtracker.Duration{Duration: 5*time.Minute + 5*time.Second}, ReleaseYear: 1994,
		Genres: tripHop, Plays: 5, Listeners: 2,
	}, err)
	last.check(t, http.MethodGet, "/v1/tracks/2", "")

	client, _ = serve(t, http.StatusOK, `{"id":2,"title":"Roads","artist":{"id":1,"name":"Portishead"},"mbid":null,"duration_ms":null,"release_year":null,"genres":[],"plays":0,"listeners":0}`)
	got, err = client.Track(t.Context(), 2)
	equal(t, got, &fmtracker.Track{
		Titled: fmtracker.Titled{ID: 2, Title: "Roads"}, Artist: portishead, Genres: []fmtracker.GenreVotes{},
	}, err)
}

func TestGenres(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"genres":[{"id":4,"name":"trip hop"}]}`)
	got, err := client.Genres(t.Context(), fmtracker.GenresOptions{Query: "trip h", Limit: 5, Offset: 10})
	equal(t, got, []fmtracker.Named{{ID: 4, Name: "trip hop"}}, err)
	last.check(t, http.MethodGet, "/v1/genres?limit=5&offset=10&q=trip+h", "")
}

func TestGenre(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"id":4,"name":"trip hop","top_artists":[{"id":1,"name":"Portishead","plays":5}],"related":[{"id":6,"name":"downtempo","score":0.75}]}`)
	got, err := client.Genre(t.Context(), 4)
	equal(t, got, &fmtracker.Genre{
		Named:      fmtracker.Named{ID: 4, Name: "trip hop"},
		TopArtists: []fmtracker.GenreArtist{{Named: portishead, Plays: 5}},
		Related:    []fmtracker.RelatedGenre{{Named: fmtracker.Named{ID: 6, Name: "downtempo"}, Score: 0.75}},
	}, err)
	last.check(t, http.MethodGet, "/v1/genres/4", "")
}
