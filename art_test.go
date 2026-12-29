package fmtracker_test

import (
	"errors"
	"io"
	"net/http"
	"testing"

	fmtracker "github.com/fmtracker/libgo"
)

func TestArt(t *testing.T) {
	var uri string
	client := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		uri = r.RequestURI
		if r.URL.Path == "/v1/art/artists/1" {
			w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
			_, _ = io.WriteString(w, "<svg/>")
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = io.WriteString(w, "\xff\xd8\xff")
	})

	cover, err := client.AlbumArt(t.Context(), 3, fmtracker.ArtLarge)
	equal(t, cover, &fmtracker.Art{ContentType: "image/jpeg", Data: []byte("\xff\xd8\xff")}, err)
	if cover.IsPlaceholder() {
		t.Error("a JPEG is a placeholder")
	}
	if uri != "/v1/art/albums/3?size=large" {
		t.Errorf("requested %s", uri)
	}

	cover, err = client.TrackArt(t.Context(), 2, fmtracker.ArtSmall)
	equal(t, cover, &fmtracker.Art{ContentType: "image/jpeg", Data: []byte("\xff\xd8\xff")}, err)
	if uri != "/v1/art/tracks/2?size=small" {
		t.Errorf("requested %s", uri)
	}

	portrait, err := client.ArtistArt(t.Context(), 1, "")
	equal(t, portrait, &fmtracker.Art{ContentType: "image/svg+xml", Data: []byte("<svg/>")}, err)
	if !portrait.IsPlaceholder() {
		t.Error("the SVG is not a placeholder")
	}
	if uri != "/v1/art/artists/1" {
		t.Errorf("requested %s", uri)
	}
}

func TestArtOfNothing(t *testing.T) {
	client, _ := serve(t, http.StatusNotFound, `{"error":{"code":"not_found","message":"no such album"}}`)
	if art, err := client.AlbumArt(t.Context(), 3, fmtracker.ArtSmall); art != nil || !errors.Is(err, fmtracker.ErrNotFound) {
		t.Errorf("AlbumArt = %v, %v", art, err)
	}
}
