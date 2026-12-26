package fmtracker_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

func TestUpdateMeSendsOnlyWhatChanges(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"username":"alice","display_name":null,"avatar":null,"banner":null,"is_private":false,"created_at":1}`)
	_, err := client.UpdateMe(t.Context(), fmtracker.AccountChanges{DisplayName: new("")})
	if err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPatch, "/v1/me", `{"display_name":""}`) // empty removes it
	if _, err := client.SetPrivate(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPatch, "/v1/me", `{"is_private":false}`)
}

func TestImagesSayTheirType(t *testing.T) {
	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
	for _, test := range []struct {
		call        func(*fmtracker.Client) error
		uri, format string
	}{
		{func(c *fmtracker.Client) error { return c.SetAvatar(t.Context(), webp) }, "/v1/me/avatar", "image/webp"},
		{func(c *fmtracker.Client) error { return c.SetBanner(t.Context(), []byte("\xff\xd8\xff")) }, "/v1/me/banner", "image/jpeg"},
		{func(c *fmtracker.Client) error { return c.SetCover(t.Context(), 7, []byte("\x89PNG\r\n\x1a\n")) }, "/v1/me/covers/7", "image/png"},
	} {
		client, last := serve(t, http.StatusNoContent, "")
		if err := test.call(client); err != nil {
			t.Fatal(err)
		}
		if last.Method != http.MethodPut || last.URI != test.uri || last.Header.Get("Content-Type") != test.format {
			t.Errorf("sent %s %s as %s, want %s", last.Method, last.URI, last.Header.Get("Content-Type"), test.format)
		}
	}
}

func TestImageStaysOnTheServer(t *testing.T) {
	client, last := serve(t, http.StatusOK, "image", fmtracker.WithToken("secret"))
	for _, path := range []string{"evil.example.com/x", ".evil.example.com/x", "@evil.example.com/x", ""} {
		if _, err := client.Image(t.Context(), path); err == nil {
			t.Errorf("Image(%q) made a request", path)
		}
	}
	if last.URI != "" {
		t.Errorf("sent %s", last.URI)
	}
	if _, err := client.Image(t.Context(), "/v1/art/covers/k"); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodGet, "/v1/art/covers/k", "")
}

func TestDeleteScrobbles(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"deleted":3}`)
	deleted, err := client.DeleteScrobbles(t.Context(), fmtracker.ScrobbleFilter{IDs: []int64{1, 2, 3}, Source: fmtracker.SourceImport})
	equal(t, deleted, 3, err)
	last.check(t, http.MethodDelete, "/v1/scrobbles?ids=1%2C2%2C3&source=import", "")
}

func TestEditScrobbleCanEmptyTheAlbum(t *testing.T) {
	client, last := serve(t, http.StatusNoContent, "")
	if err := client.EditScrobble(t.Context(), 4, fmtracker.PlayChanges{Album: new("")}); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPatch, "/v1/scrobbles/4", `{"album":""}`)
}

// streamServer sends the events 20ms apart, and then keeps the stream open until the request ends.
// Its client has a timeout that the stream outlasts.
func streamServer(t *testing.T, events ...string) *fmtracker.Client {
	return serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users/alice/now-playing" {
			t.Errorf("requested %s", r.URL)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range events {
			fmt.Fprint(w, event)
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
		<-r.Context().Done()
	}, fmtracker.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))
}

func TestWatchNowPlaying(t *testing.T) {
	client := streamServer(t,
		": keeps the connection open\n\n",
		"event: now_playing\ndata: null\n\n",
		"event: other\ndata: {}\n\n",
		// Data on several lines joins with line breaks, which JSON takes as space.
		"event: now_playing\ndata: {\"artist\":{\"id\":1,\"name\":\"Portishead\"},\ndata: \"track\":{\"id\":2,\"title\":\"Roads\"},\"started_at\":1}\n\n",
	)
	var got []*fmtracker.NowPlaying
	for now, err := range client.WatchNowPlaying(t.Context(), "alice") {
		if err != nil {
			t.Fatal(err)
		}
		if got = append(got, now); len(got) == 2 {
			break // the stream itself goes on
		}
	}
	if len(got) != 2 || got[0] != nil || got[1].Track.Title != "Roads" || got[1].Artist.Name != "Portishead" {
		t.Errorf("got %v", got)
	}
}

func TestWatchNowPlayingStopsAtABadEvent(t *testing.T) {
	client := streamServer(t, "event: now_playing\ndata: {\n\n")
	for now, err := range client.WatchNowPlaying(t.Context(), "alice") {
		if err == nil || now != nil {
			t.Fatalf("got %v, %v", now, err)
		}
	}
}

func TestWatchNowPlayingReportsTheStatus(t *testing.T) {
	client, _ := serve(t, http.StatusNotFound, `{"error":{"code":"not_found","message":"no such user"}}`)
	for _, err := range client.WatchNowPlaying(t.Context(), "alice") {
		if !errors.Is(err, fmtracker.ErrNotFound) {
			t.Errorf("err = %v", err)
		}
	}
}

func TestExportOutlastsTheTimeout(t *testing.T) {
	client := serveFunc(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"type":"user"}`)
		w.(http.Flusher).Flush()
		time.Sleep(100 * time.Millisecond)
		fmt.Fprintln(w, `{"type":"scrobble"}`)
	}, fmtracker.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))
	var file bytes.Buffer
	if err := client.Export(t.Context(), &file); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(file.String(), "\n"); lines != 2 {
		t.Errorf("got %d lines: %s", lines, file.String())
	}
}

func TestStartImport(t *testing.T) {
	client, last := serve(t, http.StatusAccepted, `{"id":5,"created_at":1,"finished_at":null,"total":2,"accepted":0,"duplicates":0,"ignored":0}`)
	started, err := client.StartImport(t.Context(), []byte("{}\n{}\n"))
	equal(t, started, &fmtracker.Import{ID: 5, CreatedAt: fmtracker.Timestamp{Time: time.Unix(1, 0).UTC()}, Total: 2}, err)
	last.check(t, http.MethodPost, "/v1/me/imports", "{}\n{}\n")
	if last.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("Content-Type = %q", last.Header.Get("Content-Type"))
	}
}

func TestCatalogPaths(t *testing.T) {
	for _, test := range []struct {
		call func(*fmtracker.Client) error
		uri  string
	}{
		{func(c *fmtracker.Client) error {
			_, err := c.Listeners(t.Context(), fmtracker.KindAlbums, 3, fmtracker.ListenersOptions{})
			return err
		}, "/v1/albums/3/listeners"},
		{func(c *fmtracker.Client) error {
			_, err := c.FindArtist(t.Context(), fmtracker.Lookup{Artist: "Björk", Title: "ignored"})
			return err
		}, "/v1/artists?name=Bj%C3%B6rk"},
		{func(c *fmtracker.Client) error {
			_, err := c.Search(t.Context(), "", fmtracker.SearchOptions{})
			return err
		}, "/v1/search?q="},
		{func(c *fmtracker.Client) error { return c.Love(t.Context(), fmtracker.KindTracks, 9) }, "/v1/me/loves/tracks/9"},
	} {
		client, last := serve(t, http.StatusOK, `{}`)
		if err := test.call(client); err != nil {
			t.Fatal(err)
		}
		if last.URI != test.uri {
			t.Errorf("sent %s, want %s", last.URI, test.uri)
		}
	}
}
