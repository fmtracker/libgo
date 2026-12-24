package fmtracker_test

import (
	"errors"
	"net/http"
	"testing"

	fmtracker "github.com/fmtracker/libgo"
)

func TestSubmitListens(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"status":"ok"}`, fmtracker.WithToken("secret"))
	listen := fmtracker.Listen{
		ListenedAt: christmasEve,
		TrackMetadata: fmtracker.TrackMetadata{
			ArtistName: "Portishead", TrackName: "Roads", ReleaseName: "Dummy",
			AdditionalInfo: map[string]any{"duration_ms": 305000},
		},
	}
	if err := client.ListenBrainz().SubmitListens(t.Context(), fmtracker.ListenSingle, listen); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPost, "/1/submit-listens", `{"listen_type":"single","payload":[{"listened_at":1766534400,`+
		`"track_metadata":{"artist_name":"Portishead","track_name":"Roads","release_name":"Dummy","additional_info":{"duration_ms":305000}}}]}`)
	if got := last.Header.Get("Authorization"); got != "Token secret" {
		t.Errorf("Authorization = %q", got)
	}

	// The server refuses a listened_at here, and null for additional_info.
	playing := fmtracker.Listen{TrackMetadata: fmtracker.TrackMetadata{ArtistName: "Portishead", TrackName: "Roads"}}
	if err := client.ListenBrainz().SubmitListens(t.Context(), fmtracker.ListenPlayingNow, playing); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPost, "/1/submit-listens",
		`{"listen_type":"playing_now","payload":[{"track_metadata":{"artist_name":"Portishead","track_name":"Roads"}}]}`)
}

func TestValidateToken(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"code":200,"message":"Token valid.","valid":true,"user_name":"alice"}`)
	got, err := client.ListenBrainz().ValidateToken(t.Context())
	equal(t, got, &fmtracker.TokenValidation{Code: 200, Message: "Token valid.", Valid: true, UserName: "alice"}, err)
	last.check(t, http.MethodGet, "/1/validate-token", "")

	client, _ = serve(t, http.StatusOK, `{"code":200,"message":"Token invalid.","valid":false}`)
	got, err = client.ListenBrainz().ValidateToken(t.Context())
	equal(t, got, &fmtracker.TokenValidation{Code: 200, Message: "Token invalid."}, err)
}

func TestDeletePlayingNow(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"status":"ok"}`)
	if err := client.ListenBrainz().DeletePlayingNow(t.Context()); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPost, "/1/playing-now/delete", "")
}

func TestListenBrainzErrors(t *testing.T) {
	client, _ := serve(t, http.StatusUnauthorized, `{"code":401,"error":"invalid authorization token"}`)
	err := client.ListenBrainz().DeletePlayingNow(t.Context())
	var got *fmtracker.Error
	if !errors.As(err, &got) {
		t.Fatalf("err = %v, want an *Error", err)
	}
	if want := (fmtracker.Error{StatusCode: 401, Code: fmtracker.ErrUnauthorized, Message: "invalid authorization token"}); *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}
