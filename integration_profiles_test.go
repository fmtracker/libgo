//go:build integration

package fmtracker_test

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

// picture returns a small PNG.
func picture(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	ok(t, png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 2, 2))))
	return encoded.Bytes()
}

func TestFemmeProfiles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	alice, _ := signUp(t)
	bob, bobName := signUp(t)

	renamed := "r" + strings.ToLower(rand.Text())[:20]
	user, err := alice.UpdateMe(ctx, fmtracker.AccountChanges{Username: &renamed, DisplayName: new("Alice"), About: new("*hi*")})
	ok(t, err)
	if user.Username != renamed || user.DisplayName != "Alice" {
		t.Errorf("UpdateMe = %+v", user)
	}
	_, err = alice.UpdateMe(ctx, fmtracker.AccountChanges{Username: &bobName})
	fails(t, err, fmtracker.ErrUsernameTaken)

	user, err = alice.UpdateMe(ctx, fmtracker.AccountChanges{
		Accent: new("#FFB454"), Country: new("SE"),
		Widget: &fmtracker.WidgetChanges{Visualizer: new(fmtracker.VisualizerRings), Cover: new(false)},
	})
	ok(t, err)
	if user.Country != "SE" || user.Widget.Visualizer != fmtracker.VisualizerRings || user.Widget.Cover ||
		user.Widget.Visibility != fmtracker.VisibleToEveryone || user.IsAdmin || user.Role != "" {
		t.Errorf("UpdateMe = %+v", user)
	}

	ok(t, alice.SetAvatar(ctx, picture(t)))
	ok(t, alice.SetBanner(ctx, picture(t)))
	profile, err := bob.Profile(ctx, renamed)
	ok(t, err)
	if !strings.EqualFold(profile.AccentColor, "#ffb454") || profile.Country != "SE" || profile.Widget.Visualizer != fmtracker.VisualizerRings ||
		profile.You == nil || profile.You.Follows || profile.LastPlayed != nil {
		t.Errorf("Profile = %+v", profile)
	}
	if profile.About != "*hi*" || profile.DisplayName != "Alice" || profile.Avatar == "" || profile.Banner == "" {
		t.Fatalf("Profile = %+v", profile)
	}
	avatar, err := connect(t).Image(ctx, profile.Avatar)
	ok(t, err)
	if avatar.ContentType != "image/png" || len(avatar.Data) == 0 {
		t.Errorf("the avatar is %s, %d bytes", avatar.ContentType, len(avatar.Data))
	}
	var animated bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	ok(t, gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}))
	ok(t, alice.SetAvatar(ctx, animated.Bytes()))
	user, err = alice.Me(ctx)
	ok(t, err)
	avatar, err = connect(t).Image(ctx, user.Avatar)
	ok(t, err)
	if avatar.ContentType != "image/gif" {
		t.Errorf("the animated avatar is %s", avatar.ContentType)
	}
	fails(t, alice.SetAvatar(ctx, []byte("not an image")), fmtracker.ErrInvalidRequest)
	ok(t, alice.RemoveAvatar(ctx))
	ok(t, alice.RemoveBanner(ctx))
	user, err = alice.Me(ctx)
	ok(t, err)
	if user.Avatar != "" || user.Banner != "" {
		t.Errorf("Me = %+v", user)
	}

	found, err := bob.SearchUsers(ctx, fmtracker.UsersOptions{Prefix: renamed[:15]})
	ok(t, err)
	if len(found) != 1 || found[0].Username != renamed || found[0].DisplayName != "Alice" {
		t.Errorf("SearchUsers = %+v", found)
	}

	shout, err := bob.Shout(ctx, renamed, "hello\nthere")
	ok(t, err)
	if shout.Author.Username != bobName || shout.Body != "hello\nthere" {
		t.Errorf("Shout = %+v", shout)
	}
	_, err = bob.Shout(ctx, renamed, "")
	fails(t, err, fmtracker.ErrInvalidRequest)
	page, err := connect(t).Shouts(ctx, renamed, fmtracker.ShoutsOptions{})
	ok(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != shout.ID || page.Next != 0 {
		t.Errorf("Shouts = %+v", page)
	}
	ok(t, alice.DeleteShout(ctx, shout.ID)) // on her profile
	fails(t, alice.DeleteShout(ctx, shout.ID), fmtracker.ErrNotFound)
}

func TestFemmeLibrary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)
	artist, start := "Artist "+rand.Text(), time.Now().Add(-time.Hour).Truncate(time.Second)
	play := func(title string, minutes int) fmtracker.Submission {
		return fmtracker.Submission{
			Artist: artist, Title: title, Album: "Album",
			ListenedAt: fmtracker.Timestamp{Time: start.Add(time.Duration(minutes) * time.Minute)},
		}
	}
	covered := play("One", 0)
	covered.Cover = picture(t)
	result, err := client.SubmitScrobbles(ctx, covered, play("Two", 5), play("Three", 10))
	ok(t, err)
	if result.Accepted != 3 || result.CoversRefused != 0 {
		t.Fatalf("SubmitScrobbles = %+v", result)
	}

	history, err := client.History(ctx, username, fmtracker.HistoryOptions{To: start.Add(time.Minute)})
	ok(t, err)
	if len(history.Scrobbles) != 1 || history.Scrobbles[0].Cover == "" || history.Scrobbles[0].Track.Loved {
		t.Fatalf("History = %+v", history)
	}
	one := history.Scrobbles[0]
	cover, err := client.Image(ctx, one.Cover)
	ok(t, err)
	if cover.ContentType != "image/png" {
		t.Errorf("the cover is %s", cover.ContentType)
	}
	ok(t, client.RemoveCover(ctx, one.Track.ID))

	ok(t, client.Love(ctx, fmtracker.KindTracks, one.Track.ID))
	loves, err := client.Loves(ctx, username, fmtracker.KindTracks, fmtracker.LovesOptions{})
	ok(t, err)
	if len(loves.Items) != 1 || loves.Items[0].ID != one.Track.ID || loves.Items[0].Artist != artist {
		t.Errorf("Loves = %+v", loves)
	}
	track, err := client.FindTrack(ctx, fmtracker.Lookup{Artist: strings.ToUpper(artist), Title: "one"})
	ok(t, err)
	if track.ID != one.Track.ID || track.You == nil || !track.You.Loved || track.You.Plays != 1 {
		t.Errorf("FindTrack = %+v, you %+v", track, track.You)
	}
	anonymous, err := connect(t).Track(ctx, one.Track.ID)
	ok(t, err)
	if anonymous.You != nil {
		t.Errorf("a client without a token has a history: %+v", anonymous.You)
	}
	ok(t, client.Unlove(ctx, fmtracker.KindTracks, one.Track.ID))

	found, err := client.FindArtist(ctx, fmtracker.Lookup{Artist: artist})
	ok(t, err)
	if found.ID != one.Artist.ID {
		t.Errorf("FindArtist = %+v", found)
	}
	album, err := client.FindAlbum(ctx, fmtracker.Lookup{Artist: artist, Title: "Album"})
	ok(t, err)
	tracks, err := client.AlbumTracks(ctx, album.ID)
	ok(t, err)
	top, err := client.ArtistTop(ctx, found.ID, fmtracker.KindTracks, fmtracker.ArtistTopOptions{Limit: 2})
	ok(t, err)
	listeners, err := client.Listeners(ctx, fmtracker.KindArtists, found.ID, fmtracker.ListenersOptions{})
	ok(t, err)
	if len(tracks) != 3 || len(top) != 2 || len(listeners) != 1 || listeners[0].Username != username || listeners[0].Plays != 3 {
		t.Errorf("AlbumTracks = %+v, ArtistTop = %+v, Listeners = %+v", tracks, top, listeners)
	}
	results, err := client.Search(ctx, artist, fmtracker.SearchOptions{Kind: fmtracker.KindArtists})
	ok(t, err)
	if len(results.Artists) != 1 || results.Artists[0].ID != found.ID || results.Tracks != nil {
		t.Errorf("Search = %+v", results)
	}
	_, err = client.Chart(ctx, fmtracker.KindArtists, fmtracker.ChartOptions{Days: 1, Limit: 5})
	ok(t, err)

	two, err := client.History(ctx, username, fmtracker.HistoryOptions{From: start.Add(time.Minute), To: start.Add(6 * time.Minute)})
	ok(t, err)
	ok(t, client.EditScrobble(ctx, two.Scrobbles[0].ID, fmtracker.PlayChanges{Title: new("Two (live)"), Album: new("")}))
	edited, err := client.History(ctx, username, fmtracker.HistoryOptions{From: start.Add(time.Minute), To: start.Add(6 * time.Minute)})
	ok(t, err)
	if got := edited.Scrobbles[0]; got.Track.Title != "Two (live)" || got.Album != nil {
		t.Errorf("edited play = %+v", got)
	}

	correction, err := client.AddCorrection(ctx, fmtracker.KindArtists, fmtracker.Name{Artist: artist}, fmtracker.Name{Artist: artist + " (fixed)"})
	ok(t, err)
	corrections, err := client.Corrections(ctx)
	ok(t, err)
	if len(corrections) != 1 || *correction != corrections[0] || correction.To.Artist != artist+" (fixed)" {
		t.Errorf("Corrections = %+v, AddCorrection = %+v", corrections, correction)
	}
	ok(t, client.DeleteCorrection(ctx, correction.ID))

	deleted, err := client.DeleteScrobbles(ctx, fmtracker.ScrobbleFilter{From: start.Add(time.Minute)})
	equal(t, deleted, 2, err)
	_, err = client.DeleteScrobbles(ctx, fmtracker.ScrobbleFilter{})
	fails(t, err, fmtracker.ErrInvalidRequest)
}

func TestFemmeWatchNowPlaying(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)
	watcher := connect(t)
	want := []string{"", "Roads", ""} // what plays: nothing, then Roads, then nothing again
	var got []string
	for now, err := range watcher.WatchNowPlaying(ctx, username) {
		ok(t, err)
		title := ""
		if now != nil {
			title = now.Track.Title
		}
		got = append(got, title)
		switch len(got) {
		case 1:
			ok(t, client.SetNowPlaying(ctx, fmtracker.NowPlayingSubmission{Artist: "Portishead", Title: "Roads"}))
		case 2:
			ok(t, client.ClearNowPlaying(ctx))
		}
		if len(got) == len(want) {
			break
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("watched %q, want %q", got, want)
	}
}

func TestFemmeExportAndImport(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	from, fromName := signUp(t)
	to, _ := signUp(t)
	listenedAt := fmtracker.Timestamp{Time: time.Now().Add(-time.Hour).Truncate(time.Second)}
	_, err := from.SubmitScrobbles(ctx, fmtracker.Submission{Artist: "Portishead", Title: "Roads", ListenedAt: listenedAt})
	ok(t, err)

	var file bytes.Buffer
	ok(t, from.Export(ctx, &file))
	if !strings.Contains(file.String(), fromName) || strings.Count(file.String(), "\n") < 2 {
		t.Fatalf("the export is %s", file.String())
	}
	started, err := to.StartImport(ctx, file.Bytes())
	ok(t, err)
	imports, err := to.Imports(ctx)
	ok(t, err)
	if len(imports) != 1 || imports[0].ID != started.ID {
		t.Errorf("Imports = %+v", imports)
	}
	// The worker stores imports, and none runs here, so the import waits.
	waiting, err := to.Import(ctx, started.ID)
	ok(t, err)
	if waiting.ID != started.ID || !waiting.FinishedAt.IsZero() {
		t.Errorf("Import = %+v", waiting)
	}
	ok(t, to.StopImport(ctx, started.ID))
	_, err = to.Import(ctx, started.ID)
	fails(t, err, fmtracker.ErrNotFound)
}

func TestFemmeLastfmWebSignIn(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	client, username := signUp(t)
	lastfm := client.Lastfm("any key")
	const callback = "https://app.example.com/back"

	page := redirect(t, lastfm.CallbackURL(callback))
	if page.Path != "/connect/lastfm" || page.Query().Get("cb") != callback || page.Query().Get("api_key") != "any key" {
		t.Fatalf("the sign-in page is %s", page)
	}
	back, err := client.ApproveLastfmCallback(ctx, callback, "any key")
	ok(t, err)
	returned, err := url.Parse(back)
	ok(t, err)
	session, err := lastfm.Session(ctx, returned.Query().Get("token"))
	ok(t, err)
	if session.Name != username {
		t.Errorf("Session = %+v", session)
	}

	ok(t, lastfm.Love(ctx, session.Key, "Portishead", "Roads"))
	loves, err := client.Loves(ctx, username, fmtracker.KindTracks, fmtracker.LovesOptions{})
	ok(t, err)
	if len(loves.Items) != 1 || loves.Items[0].Name != "Roads" {
		t.Errorf("Loves = %+v", loves)
	}
	ok(t, lastfm.Unlove(ctx, session.Key, "Portishead", "Roads"))
	_, err = lastfm.UpdateNowPlaying(ctx, session.Key, fmtracker.LastfmTrack{Artist: "Portishead", Track: "Roads"})
	ok(t, err)
	ok(t, lastfm.RemoveNowPlaying(ctx, session.Key))
	profile, err := client.Profile(ctx, username)
	ok(t, err)
	if profile.NowPlaying != nil {
		t.Errorf("still playing %+v", profile.NowPlaying)
	}
}
