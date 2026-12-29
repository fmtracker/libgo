//go:build integration

// These tests need a femme server at FEMME_URL, running with FEMME_TRUST_PROXY=1 so that each test
// has an address, and with it rate limits, of its own. The ci workflow starts one.

package fmtracker_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

// connect returns a client without a token.
func connect(t *testing.T, opts ...fmtracker.Option) *fmtracker.Client {
	t.Helper()
	baseURL := os.Getenv("FEMME_URL")
	if baseURL == "" {
		t.Fatal("FEMME_URL is not set")
	}
	address := rand.Text()
	opts = append(opts, fmtracker.WithHTTPClient(&http.Client{
		Timeout: 20 * time.Second,
		Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
			r = r.Clone(r.Context())
			r.Header.Set("X-Forwarded-For", address)
			return http.DefaultTransport.RoundTrip(r)
		}),
	}))
	return newClient(t, baseURL, opts...)
}

const password = "correct horse"

// signUp returns a client with a new user's session token, and their name.
func signUp(t *testing.T) (*fmtracker.Client, string) {
	t.Helper()
	client, username := connect(t), "u"+strings.ToLower(rand.Text())
	session, err := client.Register(t.Context(), username, password)
	ok(t, err)
	if session.Token == "" || session.User.Username != username || time.Since(session.User.CreatedAt.Time).Abs() > time.Minute {
		t.Fatalf("Register = %+v", session)
	}
	return client.WithToken(session.Token), username
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fails(t *testing.T, err error, want fmtracker.ErrorCode) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestFemmeServesTheDocumentTheContractUses(t *testing.T) {
	t.Parallel()
	client := connect(t)
	ok(t, client.Health(t.Context()))
	served, err := client.OpenAPISpec(t.Context())
	ok(t, err)
	copied, err := os.ReadFile("internal/contract/openapi.yaml")
	ok(t, err)
	if !bytes.Equal(served, copied) {
		t.Error("internal/contract/openapi.yaml is not the server's document")
	}
}

func TestFemmeAccounts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)

	_, err := client.Register(ctx, username, password)
	fails(t, err, fmtracker.ErrUsernameTaken)
	_, err = client.Register(ctx, "no spaces", password)
	fails(t, err, fmtracker.ErrInvalidRequest)
	_, err = client.Login(ctx, username, "wrong password")
	fails(t, err, fmtracker.ErrUnauthorized)

	user, err := client.SetPrivate(ctx, true)
	ok(t, err)
	if !user.IsPrivate {
		t.Error("the account is not private")
	}
	user, err = client.Me(ctx)
	ok(t, err)
	if user.Username != username || !user.IsPrivate {
		t.Errorf("Me = %+v", user)
	}

	created, err := client.CreateToken(ctx, "mpd")
	ok(t, err)
	tokens, err := client.Tokens(ctx)
	ok(t, err)
	if !slices.Equal(tokens, []fmtracker.Token{created.Token}) {
		t.Errorf("Tokens = %+v, want %+v", tokens, created.Token)
	}
	_, err = client.WithToken(created.Secret).Tokens(ctx)
	fails(t, err, fmtracker.ErrForbidden) // a player may not manage the account
	ok(t, client.DeleteToken(ctx, created.ID))
	fails(t, client.DeleteToken(ctx, created.ID), fmtracker.ErrNotFound)

	fails(t, client.ChangePassword(ctx, "wrong password", "battery staple"), fmtracker.ErrForbidden)
	ok(t, client.ChangePassword(ctx, password, "battery staple"))
	session, err := client.Login(ctx, username, "battery staple")
	ok(t, err)
	other := client.WithToken(session.Token)
	ok(t, other.Logout(ctx))
	_, err = other.Me(ctx)
	fails(t, err, fmtracker.ErrUnauthorized)

	fails(t, client.DeleteMe(ctx, password), fmtracker.ErrForbidden)
	ok(t, client.DeleteMe(ctx, "battery staple"))
	_, err = client.Me(ctx)
	fails(t, err, fmtracker.ErrUnauthorized)
}

func TestFemmeScrobbles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)
	artist, start := "Artist "+rand.Text(), time.Now().Add(-time.Hour).Truncate(time.Second)
	play := func(title string, minutes int) fmtracker.Submission {
		return fmtracker.Submission{
			Artist: artist, Title: title, Album: "Album", Client: "libgo",
			ListenedAt: fmtracker.Timestamp{Time: start.Add(time.Duration(minutes) * time.Minute)},
			Duration:   fmtracker.Duration{Duration: 4 * time.Minute},
		}
	}
	short, old, undated := play("One", 30), play("One", 0), play("One", 0)
	short.Played = fmtracker.Duration{Duration: 10 * time.Second}
	old.ListenedAt.Time = time.Unix(0, 0)
	undated.ListenedAt = fmtracker.Timestamp{}

	result, err := client.SubmitScrobbles(ctx, play("One", 0), play("Two", 5), play("One", 10), play("One", 0), short, old)
	equal(t, result, &fmtracker.BatchResult{
		Accepted: 3, Duplicates: 1, Ignored: 2,
		Results: []fmtracker.SubmissionResult{
			fmtracker.SubmissionAccepted, fmtracker.SubmissionAccepted, fmtracker.SubmissionAccepted,
			fmtracker.SubmissionDuplicate, fmtracker.SubmissionTooShort, fmtracker.SubmissionTooOld,
		},
	}, err)
	_, err = client.SubmitScrobbles(ctx, undated)
	fails(t, err, fmtracker.ErrInvalidRequest)
	_, err = client.SubmitScrobbles(ctx)
	fails(t, err, fmtracker.ErrInvalidRequest)

	var titles []string
	var last fmtracker.Scrobble
	for scrobble, err := range client.Scrobbles(ctx, username, fmtracker.HistoryOptions{Limit: 1}) {
		ok(t, err)
		titles, last = append(titles, scrobble.Track.Title), scrobble
	}
	if want := []string{"One", "Two", "One"}; !slices.Equal(titles, want) {
		t.Errorf("titles = %q, want %q", titles, want)
	}
	if !last.ListenedAt.Equal(start) || last.Artist.Name != artist || last.Album == nil || last.Client != "libgo" || last.Source != fmtracker.SourceNative {
		t.Fatalf("oldest play = %+v", last)
	}

	ok(t, client.SetNowPlaying(ctx, fmtracker.NowPlayingSubmission{Artist: artist, Title: "Three"}))
	profile, err := client.Profile(ctx, username)
	ok(t, err)
	want := fmtracker.Totals{Plays: 3, ListeningTime: fmtracker.Duration{Duration: 12 * time.Minute}}
	if profile.Totals != want || profile.NowPlaying == nil || profile.NowPlaying.Track.Title != "Three" || profile.NowPlaying.Album != nil {
		t.Errorf("Profile = %+v", profile)
	}
	ok(t, client.ClearNowPlaying(ctx))
	profile, err = client.Profile(ctx, username)
	ok(t, err)
	if profile.NowPlaying != nil {
		t.Errorf("still playing %+v", profile.NowPlaying)
	}

	summary, err := client.Summary(ctx, username, fmtracker.TimeRange{From: start.Add(time.Minute), TimeZone: "Asia/Tokyo"})
	ok(t, err)
	if summary.Plays != 2 || summary.Tracks != 2 || summary.Albums != 1 || !summary.FirstAt.Equal(start.Add(5*time.Minute)) {
		t.Errorf("Summary = %+v", summary)
	}
	summary, err = client.Summary(ctx, username, fmtracker.TimeRange{To: time.Unix(1, 0)})
	equal(t, summary, &fmtracker.Summary{}, err)
	_, err = client.Summary(ctx, username, fmtracker.TimeRange{TimeZone: "Mars/Olympus"})
	fails(t, err, fmtracker.ErrInvalidRequest)

	for kind, key := range map[fmtracker.BucketKind]string{
		fmtracker.ByMonth:     start.UTC().Format("2006-01"),
		fmtracker.ByHourOfDay: start.UTC().Format("15"),
	} {
		buckets, err := client.Activity(ctx, username, kind, fmtracker.TimeRange{To: start.Add(time.Second)})
		ok(t, err)
		if len(buckets) != 1 || strings.TrimPrefix(key, "0") != strings.TrimPrefix(string(buckets[0].Key), "0") || buckets[0].Plays != 1 {
			t.Errorf("Activity by %s = %+v, want one play at %s", kind, buckets, key)
		}
	}

	top, err := client.Top(ctx, username, fmtracker.TopTracks, fmtracker.TopOptions{Limit: 1})
	ok(t, err)
	if len(top) != 1 || top[0].Name != "One" || top[0].Artist != artist || top[0].Plays != 2 || top[0].ID != last.Track.ID {
		t.Errorf("Top = %+v", top)
	}

	top, err = client.Top(ctx, username, fmtracker.TopTracks, fmtracker.TopOptions{Artist: last.Artist.ID})
	ok(t, err)
	if len(top) != 2 {
		t.Errorf("Top of the artist = %+v", top)
	}
	_, err = client.Top(ctx, username, fmtracker.TopAlbums, fmtracker.TopOptions{Artist: last.Artist.ID})
	fails(t, err, fmtracker.ErrInvalidRequest)

	ok(t, client.DeleteScrobble(ctx, last.ID))
	fails(t, client.DeleteScrobble(ctx, last.ID), fmtracker.ErrNotFound)

	// The catalog, about what was just played.
	foundArtist, err := client.Artist(ctx, last.Artist.ID)
	ok(t, err)
	foundAlbum, err := client.Album(ctx, last.Album.ID)
	ok(t, err)
	foundTrack, err := client.Track(ctx, last.Track.ID)
	ok(t, err)
	if foundArtist.Name != artist || foundArtist.Plays != 2 || foundArtist.Listeners != 1 ||
		foundAlbum.Title != "Album" || foundAlbum.Artist != last.Artist || foundTrack.Title != "One" || foundTrack.Plays != 1 {
		t.Errorf("found %+v, %+v and %+v", foundArtist, foundAlbum, foundTrack)
	}
	_, err = client.Track(ctx, -1)
	fails(t, err, fmtracker.ErrNotFound)
	cover, err := client.AlbumArt(ctx, last.Album.ID, fmtracker.ArtSmall)
	ok(t, err)
	portrait, err := client.ArtistArt(ctx, last.Artist.ID, "")
	ok(t, err)
	trackCover, err := client.TrackArt(ctx, last.Track.ID, fmtracker.ArtSmall)
	ok(t, err)
	if !cover.IsPlaceholder() || !portrait.IsPlaceholder() || !trackCover.IsPlaceholder() || len(cover.Data) == 0 {
		t.Errorf("made up music has art: %s, %s and %s", cover.ContentType, portrait.ContentType, trackCover.ContentType)
	}
}

func TestFemmePrivacyAndDiscovery(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	alice, aliceName := signUp(t)
	bob, bobName := signUp(t)

	similarity, err := alice.Similarity(ctx, bobName)
	equal(t, similarity, &fmtracker.Similarity{Username: bobName}, err) // too few plays to tell

	_, err = bob.SetPrivate(ctx, true)
	ok(t, err)
	_, err = alice.Profile(ctx, bobName)
	fails(t, err, fmtracker.ErrNotFound)
	_, err = bob.Profile(ctx, bobName)
	ok(t, err)
	_, err = bob.Similarity(ctx, aliceName)
	fails(t, err, fmtracker.ErrNotFound)

	neighbours, err := alice.Neighbours(ctx)
	ok(t, err)
	if len(neighbours) != 0 {
		t.Errorf("Neighbours = %+v", neighbours)
	}
	recommendations, err := alice.Recommendations(ctx, fmtracker.RecommendArtists, fmtracker.RecommendationsOptions{Limit: 5})
	ok(t, err)
	if recommendations.Status != fmtracker.RecommendationsNotEnoughData {
		t.Errorf("Recommendations = %+v", recommendations)
	}
	_, err = alice.Genres(ctx, fmtracker.GenresOptions{Query: "hop", Limit: 5})
	ok(t, err)
	_, err = alice.Genre(ctx, -1)
	fails(t, err, fmtracker.ErrNotFound)
}

func TestFemmeListenBrainz(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	session, username := signUp(t)
	token, err := session.CreateToken(ctx, "player")
	ok(t, err)
	listenBrainz := session.WithToken(token.Secret).ListenBrainz()

	validation, err := listenBrainz.ValidateToken(ctx)
	ok(t, err)
	if !validation.Valid || validation.UserName != username {
		t.Errorf("ValidateToken = %+v", validation)
	}
	validation, err = session.WithToken("nonsense").ListenBrainz().ValidateToken(ctx)
	ok(t, err)
	if validation.Valid {
		t.Error("a made up token is valid")
	}

	track := fmtracker.TrackMetadata{ArtistName: "Artist", TrackName: "Title", AdditionalInfo: map[string]any{"submission_client": "libgo"}}
	playing := fmtracker.Listen{TrackMetadata: track}
	finished := fmtracker.Listen{TrackMetadata: track, ListenedAt: fmtracker.Timestamp{Time: time.Now().Add(-time.Hour)}}
	ok(t, listenBrainz.SubmitListens(ctx, fmtracker.ListenSingle, finished))
	ok(t, listenBrainz.SubmitListens(ctx, fmtracker.ListenPlayingNow, playing))
	profile, err := session.Profile(ctx, username)
	ok(t, err)
	if profile.Plays != 1 || profile.NowPlaying == nil || profile.NowPlaying.Client != "libgo" {
		t.Errorf("Profile = %+v", profile)
	}
	ok(t, listenBrainz.DeletePlayingNow(ctx))

	fails(t, listenBrainz.SubmitListens(ctx, fmtracker.ListenSingle, playing), fmtracker.ErrInvalidRequest)
	fails(t, session.WithToken("").ListenBrainz().SubmitListens(ctx, fmtracker.ListenSingle, finished), fmtracker.ErrUnauthorized)
}

func TestFemmeLastfm(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)
	lastfm := client.Lastfm("any key")

	token, err := lastfm.Token(ctx)
	ok(t, err)
	_, err = lastfm.Session(ctx, token)
	fails(t, err, fmtracker.ErrLastfmNotApproved)
	if page := redirect(t, lastfm.ApprovalURL(token)); page.Path != "/connect/lastfm" || page.Query().Get("token") != token {
		t.Errorf("the approval page is %s", page)
	}
	ok(t, client.ApproveLastfm(ctx, token))
	session, err := lastfm.Session(ctx, token)
	ok(t, err)
	if session.Name != username {
		t.Errorf("Session = %+v", session)
	}
	_, err = lastfm.MobileSession(ctx, username, "wrong password")
	fails(t, err, fmtracker.ErrLastfmBadCredentials)
	_, err = lastfm.MobileSession(ctx, username, password)
	ok(t, err)
	_, err = client.Lastfm("").Token(ctx)
	fails(t, err, fmtracker.ErrLastfmBadAPIKey)

	track := fmtracker.LastfmTrack{Artist: "Artist", Track: "Title", Album: "Album", Duration: 4 * time.Minute}
	ignored, err := lastfm.UpdateNowPlaying(ctx, session.Key, track)
	equal(t, ignored, fmtracker.LastfmNotIgnored, err)
	_, err = lastfm.UpdateNowPlaying(ctx, "nonsense", track)
	fails(t, err, fmtracker.ErrLastfmBadSession)

	recent := fmtracker.LastfmScrobble{LastfmTrack: track, Timestamp: time.Now().Add(-time.Hour)}
	result, err := lastfm.Scrobble(ctx, session.Key, recent)
	equal(t, result, &fmtracker.LastfmResult{Accepted: 1, Reasons: []fmtracker.LastfmIgnored{fmtracker.LastfmNotIgnored}}, err)
	next, old := recent, recent
	next.Timestamp, old.Timestamp = recent.Timestamp.Add(5*time.Minute), time.Unix(1, 0)
	result, err = lastfm.Scrobble(ctx, session.Key, next, old)
	equal(t, result, &fmtracker.LastfmResult{
		Accepted: 1, Ignored: 1, Reasons: []fmtracker.LastfmIgnored{fmtracker.LastfmNotIgnored, fmtracker.LastfmTooOld},
	}, err)
	profile, err := client.Profile(ctx, username)
	ok(t, err)
	if profile.Plays != 2 {
		t.Errorf("%d plays arrived, want 2", profile.Plays)
	}
}

// redirect follows a link to where the server sends the browser.
func redirect(t *testing.T, link string) *url.URL {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, nil)
	ok(t, err)
	res, err := http.DefaultTransport.RoundTrip(req)
	ok(t, err)
	defer res.Body.Close()
	location, err := res.Location()
	if err != nil {
		t.Fatalf("%s: %s, %v", link, res.Status, err)
	}
	return location
}

func TestFemmeAuthorizationCode(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	user, username := signUp(t)
	const callback = "https://app.example.com/callback?from=femme"
	app, err := user.CreateApp(ctx, "ahorn", callback)
	ok(t, err)
	apps, err := user.Apps(ctx)
	ok(t, err)
	if len(apps) != 1 || apps[0].ClientID != app.ClientID || !slices.Equal(apps[0].RedirectURIs, []string{callback}) {
		t.Errorf("Apps = %+v, want %+v", apps, app)
	}
	info, err := user.App(ctx, app.ClientID)
	equal(t, info, &fmtracker.AppInfo{Name: "ahorn", Owner: username}, err)

	oauth := connect(t).OAuth(app.ClientID)
	signIn := func(approve bool) (*fmtracker.AppToken, error) {
		flow := fmtracker.NewAuthCodeFlow(callback, fmtracker.ScopeScrobble)
		asked := redirect(t, oauth.AuthCodeURL(flow)).Query() // as the consent page gets it
		if asked.Has("error") {
			t.Fatalf("the server refused the request: %v", asked)
		}
		var scopes fmtracker.Scopes
		ok(t, scopes.UnmarshalText([]byte(asked.Get("scope"))))
		back, err := user.DecideAuthorization(ctx, fmtracker.AuthorizationRequest{
			ClientID: asked.Get("client_id"), RedirectURI: asked.Get("redirect_uri"), Scopes: scopes,
			State: asked.Get("state"), CodeChallenge: asked.Get("code_challenge"),
		}, approve)
		ok(t, err)
		returned, err := url.Parse(back)
		ok(t, err)
		return oauth.Exchange(ctx, flow, returned.Query())
	}
	_, err = signIn(false)
	fails(t, err, fmtracker.ErrAccessDenied)
	token, err := signIn(true)
	ok(t, err)
	if !slices.Equal(token.Scopes, fmtracker.Scopes{fmtracker.ScopeScrobble}) {
		t.Errorf("token = %+v", token)
	}

	asApp := user.WithToken(token.AccessToken)
	me, err := asApp.Me(ctx)
	ok(t, err)
	if me.Username != username {
		t.Errorf("the token belongs to %s", me.Username)
	}
	_, err = asApp.Neighbours(ctx)
	fails(t, err, fmtracker.ErrForbidden) // it has no read:private

	authorizations, err := user.Authorizations(ctx)
	ok(t, err)
	if len(authorizations) != 1 || authorizations[0].ClientID != app.ClientID || authorizations[0].Name != "ahorn" {
		t.Errorf("Authorizations = %+v", authorizations)
	}
	ok(t, oauth.Revoke(ctx, token.AccessToken))
	_, err = asApp.Me(ctx)
	fails(t, err, fmtracker.ErrUnauthorized)
	fails(t, user.DeleteAuthorization(ctx, app.ClientID), fmtracker.ErrNotFound)

	ok(t, user.DeleteApp(ctx, app.ID))
	_, err = oauth.StartDevice(ctx)
	fails(t, err, fmtracker.ErrInvalidClient)
}

func TestFemmeDevice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	user, _ := signUp(t)
	app, err := user.CreateApp(ctx, "bot")
	ok(t, err)
	oauth := connect(t).OAuth(app.ClientID)

	for _, approve := range []bool{true, false} {
		device, err := oauth.StartDevice(ctx, fmtracker.ScopeScrobble, fmtracker.ScopeReadPrivate)
		ok(t, err)
		request, err := user.DeviceRequest(ctx, strings.ToLower(device.UserCode))
		ok(t, err)
		if request.Name != "bot" || request.Scopes.String() != "scrobble read:private" {
			t.Errorf("DeviceRequest = %+v", request)
		}
		// Answer only after the first poll, so that the client has to wait for more than one.
		decided := make(chan error, 1)
		time.AfterFunc(time.Duration(device.Interval)*time.Second+time.Second, func() {
			decided <- user.DecideDevice(ctx, device.UserCode, approve)
		})
		token, err := oauth.WaitDevice(ctx, device)
		ok(t, <-decided)
		if !approve {
			fails(t, err, fmtracker.ErrAccessDenied)
			continue
		}
		ok(t, err)
		_, err = user.WithToken(token.AccessToken).Neighbours(ctx)
		ok(t, err)
	}
	_, err = user.DeviceRequest(ctx, "nonsense")
	fails(t, err, fmtracker.ErrNotFound)
}

func TestFemmeRateLimits(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	user, username := signUp(t)
	app, err := user.CreateApp(ctx, "reader")
	ok(t, err)

	// The server allows 120 anonymous reads a minute from one address.
	anonymous := connect(t)
	for range 121 {
		if _, err = anonymous.Profile(ctx, username); err != nil {
			break
		}
	}
	var limited *fmtracker.Error
	// RetryAfter is what is left of the minute that the first read started.
	if !errors.As(err, &limited) || !errors.Is(err, fmtracker.ErrRateLimited) || limited.RetryAfter <= 0 || limited.RetryAfter > time.Minute {
		t.Errorf("err = %#v", err)
	}
	_, err = anonymous.WithToken("").Artist(ctx, -1)
	fails(t, err, fmtracker.ErrRateLimited)

	_, err = connect(t, fmtracker.WithAPIKey(app.ClientID)).Profile(ctx, username)
	ok(t, err)
	_, err = connect(t, fmtracker.WithAPIKey("nonsense")).Profile(ctx, username)
	fails(t, err, fmtracker.ErrUnauthorized)
}
