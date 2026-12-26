package fmtracker_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

func TestSubmitScrobbles(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"accepted":1,"duplicates":0,"ignored":1,"results":["accepted","too_old"]}`)
	got, err := client.SubmitScrobbles(t.Context(),
		fmtracker.Submission{
			Artist: "Portishead", Title: "Roads", Album: "Dummy", AlbumArtist: "Portishead",
			RecordingMBID: "6a6a2d5b-0e5c-4c5e-8f7e-5a5a5a5a5a5a", ListenedAt: christmasEve,
			Duration: fmtracker.Duration{Duration: 5 * time.Minute},
			Played:   fmtracker.Duration{Duration: 90 * time.Second},
			Client:   "mpd",
		},
		// What is unknown is left out rather than sent as empty.
		fmtracker.Submission{Artist: "Björk", Title: "Hyperballad", ListenedAt: fmtracker.Timestamp{Time: time.Unix(1, 0)}},
	)
	equal(t, got, &fmtracker.BatchResult{
		Accepted: 1, Ignored: 1,
		Results: []fmtracker.SubmissionResult{fmtracker.SubmissionAccepted, fmtracker.SubmissionTooOld},
	}, err)
	last.check(t, http.MethodPost, "/v1/scrobbles", `{"scrobbles":[`+
		`{"artist":"Portishead","title":"Roads","album":"Dummy","album_artist":"Portishead",`+
		`"recording_mbid":"6a6a2d5b-0e5c-4c5e-8f7e-5a5a5a5a5a5a","listened_at":1766534400,`+
		`"duration_ms":300000,"played_ms":90000,"client":"mpd"},`+
		`{"artist":"Björk","title":"Hyperballad","listened_at":1}]}`)
}

func TestScrobbleCallsWithoutAResult(t *testing.T) {
	for _, test := range []struct {
		call              func(*fmtracker.Client) error
		method, uri, body string
	}{
		{
			func(c *fmtracker.Client) error { return c.DeleteScrobble(t.Context(), 7) },
			http.MethodDelete, "/v1/scrobbles/7", "",
		},
		{
			func(c *fmtracker.Client) error {
				return c.SetNowPlaying(t.Context(), fmtracker.NowPlayingSubmission{Artist: "Portishead", Title: "Roads"})
			},
			http.MethodPut, "/v1/now-playing", `{"artist":"Portishead","title":"Roads"}`,
		},
		{
			func(c *fmtracker.Client) error { return c.ClearNowPlaying(t.Context()) },
			http.MethodDelete, "/v1/now-playing", "",
		},
	} {
		client, last := serve(t, http.StatusNoContent, "")
		if err := test.call(client); err != nil {
			t.Errorf("%s %s: %v", test.method, test.uri, err)
		}
		last.check(t, test.method, test.uri, test.body)
	}
}

func TestHistory(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"scrobbles":[
		{"id":9,"listened_at":1766534400,"artist":{"id":1,"name":"Portishead"},"track":{"id":2,"title":"Roads"},
		 "album":{"id":3,"title":"Dummy"},"client":"mpd","source":"listenbrainz","cover":null},
		{"id":8,"listened_at":1766534400,"artist":{"id":1,"name":"Portishead"},"track":{"id":2,"title":"Roads","loved":true},
		 "album":null,"client":null,"source":"import","cover":"/v1/art/covers/k"}],"next":"1766534400000000_8"}`)
	portishead, roads := fmtracker.Named{ID: 1, Name: "Portishead"}, fmtracker.ScrobbleTrack{Titled: fmtracker.Titled{ID: 2, Title: "Roads"}}
	loved := roads
	loved.Loved = true

	got, err := client.History(t.Context(), "alice", fmtracker.HistoryOptions{Limit: 2, Before: "5_4"})
	equal(t, got, &fmtracker.History{
		Scrobbles: []fmtracker.Scrobble{
			{
				ID: 9, ListenedAt: christmasEve, Artist: portishead, Track: roads,
				Album: &fmtracker.Titled{ID: 3, Title: "Dummy"}, Client: "mpd", Source: fmtracker.SourceListenBrainz,
			},
			{ID: 8, ListenedAt: christmasEve, Artist: portishead, Track: loved, Source: fmtracker.SourceImport, Cover: "/v1/art/covers/k"},
		},
		Next: "1766534400000000_8",
	}, err)
	last.check(t, http.MethodGet, "/v1/users/alice/scrobbles?before=5_4&limit=2", "")

	_, err = client.History(t.Context(), "alice", fmtracker.HistoryOptions{From: time.Unix(10, 0), To: time.Unix(20, 0)})
	if err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodGet, "/v1/users/alice/scrobbles?from=10&to=20", "")

	// The defaults are the server's to choose.
	if _, err := client.History(t.Context(), "alice", fmtracker.HistoryOptions{}); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodGet, "/v1/users/alice/scrobbles", "")
}

func TestUsernamesAreEscaped(t *testing.T) {
	client, last := serve(t, http.StatusNotFound, "")
	_, err := client.History(t.Context(), "../me?a=b#c", fmtracker.HistoryOptions{})
	if !errors.Is(err, fmtracker.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	last.check(t, http.MethodGet, "/v1/users/..%2Fme%3Fa=b%23c/scrobbles", "")
}

// pagedServer has plays with IDs 5 to 1, two per page, and fails at the cursor failAt.
func pagedServer(t *testing.T, failAt string) (*fmtracker.Client, *[]string) {
	cursors := new([]string)
	pages := map[string]string{
		"":  `{"scrobbles":[{"id":5},{"id":4}],"next":"4"}`,
		"4": `{"scrobbles":[{"id":3},{"id":2}],"next":"2"}`,
		"2": `{"scrobbles":[{"id":1}],"next":null}`,
	}
	return serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		if limit := r.FormValue("limit"); limit != "200" {
			t.Errorf("limit = %q, want the most there is", limit)
		}
		cursor := r.FormValue("before")
		*cursors = append(*cursors, cursor)
		if failAt != "" && cursor == failAt {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, pages[cursor])
	}), cursors
}

func TestScrobblesGoesThroughAllPages(t *testing.T) {
	client, cursors := pagedServer(t, "")
	all := client.Scrobbles(t.Context(), "alice", fmtracker.HistoryOptions{})
	for range 2 { // the sequence can be used again
		*cursors = nil
		var ids []int64
		for scrobble, err := range all {
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, scrobble.ID)
		}
		if want := []int64{5, 4, 3, 2, 1}; !slices.Equal(ids, want) {
			t.Errorf("ids = %v, want %v", ids, want)
		}
		if want := []string{"", "4", "2"}; !slices.Equal(*cursors, want) {
			t.Errorf("cursors = %q, want %q", *cursors, want)
		}
	}
}

func TestScrobblesRequestsNoPageItDoesNotNeed(t *testing.T) {
	client, cursors := pagedServer(t, "")
	for scrobble, err := range client.Scrobbles(t.Context(), "alice", fmtracker.HistoryOptions{Before: "4"}) {
		if err != nil {
			t.Fatal(err)
		}
		if scrobble.ID == 2 { // the last one of its page
			break
		}
	}
	if want := []string{"4"}; !slices.Equal(*cursors, want) {
		t.Errorf("cursors = %q, want %q", *cursors, want)
	}
}

func TestScrobblesStopsAtAnError(t *testing.T) {
	client, _ := pagedServer(t, "4")
	var ids []int64
	var errs []error
	for scrobble, err := range client.Scrobbles(t.Context(), "alice", fmtracker.HistoryOptions{}) {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		ids = append(ids, scrobble.ID)
	}
	if !slices.Equal(ids, []int64{5, 4}) || len(errs) != 1 || !errors.Is(errs[0], fmtracker.ErrInternal) {
		t.Errorf("ids = %v, errors = %v", ids, errs)
	}
}
