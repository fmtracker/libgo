package fmtracker_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

func TestLastfmSignIn(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"token":"request"}`, fmtracker.WithToken("session"))
	token, err := client.Lastfm("key").Token(t.Context())
	equal(t, token, "request", err)
	last.check(t, http.MethodPost, "/2.0/", "api_key=key&format=json&method=auth.getToken")
	if got := last.Header.Get("Authorization"); got != "" {
		t.Errorf("the client's own token was sent: %q", got)
	}

	client, last = serve(t, http.StatusOK, `{"session":{"name":"alice","key":"sk","subscriber":0}}`)
	want := &fmtracker.LastfmSession{Name: "alice", Key: "sk"}
	session, err := client.Lastfm("key").Session(t.Context(), "request")
	equal(t, session, want, err)
	last.check(t, http.MethodPost, "/2.0/", "api_key=key&format=json&method=auth.getSession&token=request")

	session, err = client.Lastfm("key").MobileSession(t.Context(), "alice", "hunter22")
	equal(t, session, want, err)
	last.check(t, http.MethodPost, "/2.0/", "api_key=key&format=json&method=auth.getMobileSession&password=hunter22&username=alice")
}

func TestLastfmApprovalURL(t *testing.T) {
	got := newClient(t, "https://fm.example.com").Lastfm("a&b").ApprovalURL("request")
	if want := "https://fm.example.com/api/auth/?api_key=a%26b&token=request"; got != want {
		t.Errorf("ApprovalURL = %s, want %s", got, want)
	}
}

func TestLastfmUpdateNowPlaying(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"nowplaying":{"track":{"corrected":"0","#text":"Roads"},"ignoredMessage":{"code":"0","#text":""}}}`)
	ignored, err := client.Lastfm("key").UpdateNowPlaying(t.Context(), "sk", fmtracker.LastfmTrack{
		Artist: "Portishead", Track: "Roads", Album: "Dummy", AlbumArtist: "Portishead", Duration: 305*time.Second + 999*time.Millisecond,
	})
	equal(t, ignored, fmtracker.LastfmNotIgnored, err)
	last.check(t, http.MethodPost, "/2.0/",
		"album=Dummy&albumArtist=Portishead&api_key=key&artist=Portishead&duration=305&format=json&method=track.updateNowPlaying&sk=sk&track=Roads")

	client, _ = serve(t, http.StatusOK, `{"nowplaying":{"ignoredMessage":{"code":"1","#text":""}}}`)
	ignored, err = client.Lastfm("key").UpdateNowPlaying(t.Context(), "sk", fmtracker.LastfmTrack{})
	equal(t, ignored, fmtracker.LastfmBadArtist, err)
}

func TestLastfmScrobble(t *testing.T) {
	play := fmtracker.LastfmScrobble{
		LastfmTrack: fmtracker.LastfmTrack{Artist: "Portishead", Track: "Roads"}, Timestamp: christmasEve.Time,
	}
	client, last := serve(t, http.StatusOK, `{"scrobbles":{"scrobble":{"timestamp":"1766534400","ignoredMessage":{"code":"0","#text":""}},
		"accepted":1,"ignored":0,"@attr":{"accepted":1,"ignored":0}}}`)
	got, err := client.Lastfm("key").Scrobble(t.Context(), "sk", play)
	equal(t, got, &fmtracker.LastfmResult{Accepted: 1, Reasons: []fmtracker.LastfmIgnored{fmtracker.LastfmNotIgnored}}, err)
	last.check(t, http.MethodPost, "/2.0/",
		"api_key=key&artist=Portishead&format=json&method=track.scrobble&sk=sk&timestamp=1766534400&track=Roads")

	client, last = serve(t, http.StatusOK, `{"scrobbles":{"scrobble":[{"ignoredMessage":{"code":"0"}},{"ignoredMessage":{"code":"3"}}],
		"accepted":1,"ignored":1,"@attr":{"accepted":1,"ignored":1}}}`)
	old := play
	old.Timestamp = time.Unix(1, 0)
	got, err = client.Lastfm("key").Scrobble(t.Context(), "sk", play, old)
	equal(t, got, &fmtracker.LastfmResult{
		Accepted: 1, Ignored: 1, Reasons: []fmtracker.LastfmIgnored{fmtracker.LastfmNotIgnored, fmtracker.LastfmTooOld},
	}, err)
	last.check(t, http.MethodPost, "/2.0/", "api_key=key&artist%5B0%5D=Portishead&artist%5B1%5D=Portishead&format=json&method=track.scrobble"+
		"&sk=sk&timestamp%5B0%5D=1766534400&timestamp%5B1%5D=1&track%5B0%5D=Roads&track%5B1%5D=Roads")
}

func TestCodesThatMeanTheSame(t *testing.T) {
	for _, test := range []struct {
		code, same, different fmtracker.ErrorCode
	}{
		{fmtracker.ErrLastfmRateLimited, fmtracker.ErrRateLimited, fmtracker.ErrInternal},
		{fmtracker.ErrTemporarilyUnavailable, fmtracker.ErrRateLimited, fmtracker.ErrInternal},
		{fmtracker.ErrLastfmTryAgain, fmtracker.ErrInternal, fmtracker.ErrRateLimited},
		{fmtracker.ErrServerError, fmtracker.ErrInternal, fmtracker.ErrRateLimited},
		{fmtracker.ErrLastfmNotApproved, fmtracker.ErrLastfmNotApproved, fmtracker.ErrInternal},
	} {
		err := error(&fmtracker.Error{Code: test.code})
		if !errors.Is(err, test.code) || !errors.Is(err, test.same) || errors.Is(err, test.different) {
			t.Errorf("%s does not match only %s", test.code, test.same)
		}
	}
}

func TestLastfmErrors(t *testing.T) {
	client, _ := serve(t, http.StatusForbidden, `{"error":14,"message":"this token has not been approved"}`)
	session, err := client.Lastfm("key").Session(t.Context(), "request")
	var got *fmtracker.Error
	if session != nil || !errors.As(err, &got) || !errors.Is(err, fmtracker.ErrLastfmNotApproved) {
		t.Fatalf("Session = %v, %v", session, err)
	}
	if want := "fmtracker: 403 lastfm_14: this token has not been approved"; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}
