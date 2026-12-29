// Package contract checks the client against femme's OpenAPI document. It is a module of its own so
// that programs using the client do not depend on an OpenAPI validator.
//
// openapi.yaml is a copy of femme's openapi/openapi.yaml.
package contract

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pb33f/libopenapi-validator/config"
	"github.com/pb33f/libopenapi-validator/errors"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"

	fmtracker "github.com/fmtracker/libgo"
)

//go:embed openapi.yaml
var spec []byte

const notYet = "not in the client yet"

// uncovered lists the operations the client leaves out, with the reason.
var uncovered = map[string]string{
	"lastfmRead":         "lastfmCall has the same methods and keeps tokens out of URLs",
	"submitListensShort": "the same as submitListens, for players that take a whole address",
	// Playlists, following, connected accounts and the dashboard of owners and moderators.
	"addToPlaylist":       notYet,
	"adminDeleteApp":      notYet,
	"adminDeletePlaylist": notYet,
	"adminDeleteShout":    notYet,
	"adminDeleteUser":     notYet,
	"adminEditItem":       notYet,
	"adminEditPlaylist":   notYet,
	"adminEditUser":       notYet,
	"adminGetItem":        notYet,
	"adminGetUser":        notYet,
	"adminListApps":       notYet,
	"adminListPlaylists":  notYet,
	"adminListShouts":     notYet,
	"adminListUsers":      notYet,
	"adminOverview":       notYet,
	"adminRemoveAvatar":   notYet,
	"adminRemoveBanner":   notYet,
	"adminSignOut":        notYet,
	"changeConnection":    notYet,
	"changeSettings":      notYet,
	"closeInvitation":     notYet,
	"createPlaylist":      notYet,
	"deleteConnection":    notYet,
	"deletePlaylist":      notYet,
	"finishConnection":    notYet,
	"follow":              notYet,
	"followingActivity":   notYet,
	"getPlaylist":         notYet,
	"getSite":             notYet,
	"inviteToPlaylist":    notYet,
	"joinPlaylist":        notYet,
	"listAdminLog":        notYet,
	"listAdmins":          notYet,
	"listConnections":     notYet,
	"listFollowers":       notYet,
	"listFollowing":       notYet,
	"listItemPictures":    notYet,
	"listMyPlaylists":     notYet,
	"listPlaylists":       notYet,
	"listSettings":        notYet,
	"lookUpItem":          notYet,
	"makePasswordReset":   notYet,
	"mergeItem":           notYet,
	"moveInPlaylist":      notYet,
	"refetchArt":          notYet,
	"removeAdmin":         notYet,
	"removeFromPlaylist":  notYet,
	"removeItemPicture":   notYet,
	"removeMember":        notYet,
	"resetPassword":       notYet,
	"setAdmin":            notYet,
	"setItemPicture":      notYet,
	"splitArtist":         notYet,
	"startConnection":     notYet,
	"suspendUser":         notYet,
	"takeItemPicture":     notYet,
	"unfollow":            notYet,
	"unsuspendUser":       notYet,
	"updatePlaylist":      notYet,
}

// unsent lists parameters and body properties the client never sends, with the reason.
var unsent = map[string]string{
	"lastfmCall .api_sig": "the server does not verify signatures",
	"submitListens .payload[].track_metadata.additional_info": "free-form, which the validator's strict mode refuses",
}

// discarded is what an operation returns when the client drops a response body on purpose.
type discarded struct{}

var (
	when     = fmtracker.Timestamp{Time: time.Unix(1766534400, 0)}
	length   = fmtracker.Duration{Duration: 5 * time.Minute}
	within   = fmtracker.TimeRange{From: when.Time, To: when.Add(time.Hour), TimeZone: "Europe/Madrid"}
	scopes   = fmtracker.Scopes{fmtracker.ScopeScrobble, fmtracker.ScopeReadPrivate}
	codeFlow = fmtracker.NewAuthCodeFlow("https://app.example.com/callback", scopes...)
	callback = url.Values{"code": {"code"}, "state": {codeFlow.State}}
	fmTrack  = fmtracker.LastfmTrack{Artist: "a", Track: "t", Album: "l", AlbumArtist: "b", Duration: time.Minute}
	png      = []byte("\x89PNG\r\n\x1a\n") // enough to tell the type
	lookup   = fmtracker.Lookup{Artist: "a", Title: "t", MBID: "m"}
)

// operations calls the client for each operation in the document, with every parameter set. It
// returns the response in the shape the API sent it.
var operations = map[string]func(context.Context, *fmtracker.Client) (any, error){
	"register": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Register(ctx, "alice", "hunter22")
	},
	"login": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Login(ctx, "alice", "hunter22")
	},
	"logout": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.Logout(ctx) },
	"getMe":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Me(ctx) },
	"updateMe": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.UpdateMe(ctx, fmtracker.AccountChanges{
			IsPrivate: new(false), Username: new("alice2"), DisplayName: new("Alice"), About: new("hi"),
			Accent: new("banner"), BannerColor: new("#ffb454"), Country: new("SE"),
			Widget: &fmtracker.WidgetChanges{
				Color: new("cover"), Visualizer: new(fmtracker.VisualizerWave), Background: new(fmtracker.BackgroundStill),
				Cover: new(true), Client: new(false), Visibility: new(fmtracker.VisibleToMe),
			},
		})
	},
	"setAvatar":    func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.SetAvatar(ctx, png) },
	"removeAvatar": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.RemoveAvatar(ctx) },
	"setBanner":    func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.SetBanner(ctx, png) },
	"removeBanner": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.RemoveBanner(ctx) },
	"authorizeLastfmCallback": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		redirect, err := c.ApproveLastfmCallback(ctx, "https://app.example.com/callback", "key")
		return map[string]any{"redirect_to": redirect}, err
	},
	"deleteMe": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.DeleteMe(ctx, "hunter22")
	},
	"changePassword": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.ChangePassword(ctx, "hunter22", "hunter23")
	},
	"listTokens": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		tokens, err := c.Tokens(ctx)
		return map[string]any{"tokens": tokens}, err
	},
	"createToken": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.CreateToken(ctx, "mpd")
	},
	"deleteToken": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.DeleteToken(ctx, 1) },
	"approveLastfm": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.ApproveLastfm(ctx, "token")
	},

	"submitScrobbles": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.SubmitScrobbles(ctx, fmtracker.Submission{
			Artist: "a", Title: "t", Album: "l", AlbumArtist: "b", RecordingMBID: "m",
			ListenedAt: when, Duration: length, Played: length, Client: "c", Cover: png,
		}, fmtracker.Submission{Artist: "a", Title: "t", ListenedAt: when})
	},
	"deleteScrobble": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.DeleteScrobble(ctx, 1)
	},
	"deleteScrobbles": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		deleted, err := c.DeleteScrobbles(ctx, fmtracker.ScrobbleFilter{
			IDs: []int64{1, 2}, Artist: 3, Album: 4, Track: 5, From: within.From, To: within.To, Source: fmtracker.SourceImport,
		})
		return map[string]any{"deleted": deleted}, err
	},
	"editScrobble": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.EditScrobble(ctx, 1, fmtracker.PlayChanges{
			Artist: new("a"), Title: new("t"), Album: new(""), AlbumArtist: new("b"),
		})
	},
	"setNowPlaying": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.SetNowPlaying(ctx, fmtracker.NowPlayingSubmission{
			Artist: "a", Title: "t", Album: "l", AlbumArtist: "b", RecordingMBID: "m", Duration: length, Client: "c", Cover: png,
		})
	},
	"clearNowPlaying": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.ClearNowPlaying(ctx)
	},
	"history": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.History(ctx, "alice", fmtracker.HistoryOptions{Limit: 200, Before: "1_2", From: within.From, To: within.To})
	},
	"addCorrection": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.AddCorrection(ctx, fmtracker.KindTracks, fmtracker.Name{Artist: "a", Title: "t"}, fmtracker.Name{Artist: "b", Title: "u"})
	},
	"listCorrections": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		corrections, err := c.Corrections(ctx)
		return map[string]any{"corrections": corrections}, err
	},
	"deleteCorrection": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.DeleteCorrection(ctx, 1)
	},
	"exportAll": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.Export(ctx, io.Discard) },
	"startImport": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.StartImport(ctx, []byte(`{"artist":"a","title":"t","listened_at":1}`))
	},
	"listImports": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		imports, err := c.Imports(ctx)
		return map[string]any{"imports": imports}, err
	},
	"getImport":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Import(ctx, 1) },
	"stopImport": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.StopImport(ctx, 1) },

	"getProfile": func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Profile(ctx, "alice") },
	"streamNowPlaying": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		var events []*fmtracker.NowPlaying
		for now, err := range c.WatchNowPlaying(ctx, "alice") {
			if err != nil {
				return nil, err
			}
			events = append(events, now)
		}
		if len(events) != 2 || events[0] != nil || events[1].Track.Title != "t" {
			return nil, fmt.Errorf("events = %v", events)
		}
		return nil, nil
	},
	"searchUsers": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		users, err := c.SearchUsers(ctx, fmtracker.UsersOptions{Prefix: "al", Limit: 50})
		return map[string]any{"users": users}, err
	},
	"listShouts": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Shouts(ctx, "alice", fmtracker.ShoutsOptions{Limit: 100, Before: 9})
	},
	"shout":       func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Shout(ctx, "alice", "hi") },
	"deleteShout": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.DeleteShout(ctx, 1) },
	"listLoves": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Loves(ctx, "alice", fmtracker.KindAlbums, fmtracker.LovesOptions{Limit: 200, Before: "1_2"})
	},
	"love": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.Love(ctx, fmtracker.KindArtists, 1)
	},
	"unlove": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.Unlove(ctx, fmtracker.KindTracks, 1)
	},
	"summary": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Summary(ctx, "alice", within)
	},
	"activity": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Activity(ctx, "alice", fmtracker.ByWeekday, within)
	},
	"top": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		items, err := c.Top(ctx, "alice", fmtracker.TopTracks, fmtracker.TopOptions{TimeRange: within, Artist: 1, Limit: 200, Offset: 1})
		return map[string]any{"items": items}, err
	},
	"similarity": func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Similarity(ctx, "bob") },
	"neighbours": func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Neighbours(ctx) },
	"recommendations": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Recommendations(ctx, fmtracker.RecommendTracks, fmtracker.RecommendationsOptions{Limit: 100})
	},

	"getArtist":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Artist(ctx, 1) },
	"getAlbum":   func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Album(ctx, 1) },
	"getTrack":   func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Track(ctx, 1) },
	"findArtist": func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.FindArtist(ctx, lookup) },
	"findAlbum":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.FindAlbum(ctx, lookup) },
	"findTrack":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.FindTrack(ctx, lookup) },
	"artistTop": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		items, err := c.ArtistTop(ctx, 1, fmtracker.KindAlbums, fmtracker.ArtistTopOptions{Limit: 200, Offset: 1})
		return map[string]any{"items": items}, err
	},
	"albumTracks": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		items, err := c.AlbumTracks(ctx, 1)
		return map[string]any{"items": items}, err
	},
	"artistListeners": listeners(fmtracker.KindArtists),
	"albumListeners":  listeners(fmtracker.KindAlbums),
	"trackListeners":  listeners(fmtracker.KindTracks),
	"search": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.Search(ctx, "q", fmtracker.SearchOptions{Kind: fmtracker.KindTracks, Artist: "a", Limit: 50})
	},
	"chart": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		items, err := c.Chart(ctx, fmtracker.KindTracks, fmtracker.ChartOptions{Days: 30, Limit: 100, Offset: 1})
		return map[string]any{"items": items}, err
	},
	"getGenre": func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.Genre(ctx, 1) },
	"listGenres": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		genres, err := c.Genres(ctx, fmtracker.GenresOptions{Query: "hop", Limit: 200, Offset: 1})
		return map[string]any{"genres": genres}, err
	},
	"albumArt": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		_, err := c.AlbumArt(ctx, 1, fmtracker.ArtLarge)
		return nil, err
	},
	"artistArt": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		_, err := c.ArtistArt(ctx, 1, fmtracker.ArtSmall)
		return nil, err
	},
	"trackArt": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		_, err := c.TrackArt(ctx, 1, fmtracker.ArtMedium)
		return nil, err
	},
	"coverArt": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		_, err := c.Image(ctx, "/v1/art/covers/k")
		return nil, err
	},
	"setCover":    func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.SetCover(ctx, 1, png) },
	"removeCover": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.RemoveCover(ctx, 1) },

	"listApps": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		apps, err := c.Apps(ctx)
		return map[string]any{"apps": apps}, err
	},
	"createApp": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.CreateApp(ctx, "ahorn", "https://app.example.com/callback")
	},
	"deleteApp": func(ctx context.Context, c *fmtracker.Client) (any, error) { return nil, c.DeleteApp(ctx, 1) },
	"aboutApp":  func(ctx context.Context, c *fmtracker.Client) (any, error) { return c.App(ctx, "c1") },
	"decideAuthorization": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		redirect, err := c.DecideAuthorization(ctx, fmtracker.AuthorizationRequest{
			ClientID: "c1", RedirectURI: "https://app.example.com/callback", Scopes: scopes, State: "s", CodeChallenge: "ch",
		}, true)
		return map[string]any{"redirect_to": redirect}, err
	},
	"showDevice": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.DeviceRequest(ctx, "BCDF-GHJK")
	},
	"decideDevice": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.DecideDevice(ctx, "BCDF-GHJK", false)
	},
	"listAuthorizations": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		authorizations, err := c.Authorizations(ctx)
		return map[string]any{"authorizations": authorizations}, err
	},
	"deleteAuthorization": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, c.DeleteAuthorization(ctx, "c1")
	},
	"authorize": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return nil, browse(ctx, c.OAuth("c1").AuthCodeURL(codeFlow))
	},
	"startDevice": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.OAuth("c1").StartDevice(ctx, scopes...)
	},
	"issueToken": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		if _, err := c.OAuth("c1").WaitDevice(ctx, &fmtracker.DeviceAuth{DeviceCode: "d", Interval: 1}); err != nil {
			return nil, err
		}
		return c.OAuth("c1").Exchange(ctx, codeFlow, callback)
	},
	"revokeToken": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return discarded{}, c.OAuth("c1").Revoke(ctx, "token")
	},

	"submitListens": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return discarded{}, c.ListenBrainz().SubmitListens(ctx, fmtracker.ListenSingle, fmtracker.Listen{
			ListenedAt: when,
			TrackMetadata: fmtracker.TrackMetadata{
				ArtistName: "a", TrackName: "t", ReleaseName: "l",
			},
		})
	},
	"validateToken": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return c.ListenBrainz().ValidateToken(ctx)
	},
	"deletePlayingNow": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		return discarded{}, c.ListenBrainz().DeletePlayingNow(ctx)
	},
	"lastfmCall": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		lastfm := c.Lastfm("key")
		if _, err := lastfm.Token(ctx); err != nil {
			return nil, err
		}
		if _, err := lastfm.Session(ctx, "token"); err != nil {
			return nil, err
		}
		if _, err := lastfm.MobileSession(ctx, "alice", "hunter22"); err != nil {
			return nil, err
		}
		if _, err := lastfm.UpdateNowPlaying(ctx, "sk", fmTrack); err != nil {
			return nil, err
		}
		if err := lastfm.RemoveNowPlaying(ctx, "sk"); err != nil {
			return nil, err
		}
		if err := lastfm.Love(ctx, "sk", "a", "t"); err != nil {
			return nil, err
		}
		if err := lastfm.Unlove(ctx, "sk", "a", "t"); err != nil {
			return nil, err
		}
		_, err := lastfm.Scrobble(ctx, "sk", fmtracker.LastfmScrobble{LastfmTrack: fmTrack, Timestamp: when.Time})
		return nil, err
	},
	"lastfmApprovalPage": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		if err := browse(ctx, c.Lastfm("key").ApprovalURL("token")); err != nil {
			return nil, err
		}
		return nil, browse(ctx, c.Lastfm("key").CallbackURL("https://app.example.com/callback"))
	},

	"healthz": func(ctx context.Context, c *fmtracker.Client) (any, error) { return discarded{}, c.Health(ctx) },
	"getOpenAPISpec": func(ctx context.Context, c *fmtracker.Client) (any, error) {
		_, err := c.OpenAPISpec(ctx)
		return nil, err
	},
}

func listeners(kind fmtracker.Kind) func(context.Context, *fmtracker.Client) (any, error) {
	return func(ctx context.Context, c *fmtracker.Client) (any, error) {
		items, err := c.Listeners(ctx, kind, 1, fmtracker.ListenersOptions{Limit: 50})
		return map[string]any{"items": items}, err
	}
}

// bodies are responses the document gives no schema for.
var bodies = map[string]string{
	"lastfmCall": `{"token":"t","session":{"name":"alice","key":"sk"},"nowplaying":{"ignoredMessage":{"code":"0"}},
		"scrobbles":{"@attr":{"accepted":1,"ignored":0},"scrobble":{"ignoredMessage":{"code":"0"}}}}`,
	"streamNowPlaying": ": a comment\n\nevent: now_playing\ndata: null\n\n" +
		`event: now_playing` + "\n" + `data: {"artist":{"id":1,"name":"a"},"track":{"id":2,"title":"t"},` +
		`"album":null,"client":null,"started_at":1,"cover":null}` + "\n\n",
}

// browse follows a link the way a browser would, up to the first redirect.
func browse(ctx context.Context, link string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound {
		return fmt.Errorf("%s: %s", link, res.Status)
	}
	return nil
}

// endpoint is an operation of the document.
type endpoint struct {
	pattern   string // for http.ServeMux, whose patterns look like the document's paths
	operation *v3.Operation
}

func load(t *testing.T) (*v3.Document, map[string]endpoint) {
	t.Helper()
	document, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	model, err := document.BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	endpoints := map[string]endpoint{}
	for path, item := range model.Model.Paths.PathItems.FromOldest() {
		for method, operation := range item.GetOperations().FromOldest() {
			endpoints[operation.OperationId] = endpoint{strings.ToUpper(method) + " " + path, operation}
			allowReserved(operation)
		}
	}
	return &model.Model, endpoints
}

// allowReserved lets forms hold reserved characters. The validator looks for them after decoding the
// form, so it would refuse the ones that were properly encoded.
func allowReserved(operation *v3.Operation) {
	if operation.RequestBody == nil {
		return
	}
	form := operation.RequestBody.Content.GetOrZero("application/x-www-form-urlencoded")
	if form == nil {
		return
	}
	form.Encoding = orderedmap.New[string, *v3.Encoding]()
	for name := range form.Schema.Schema().Properties.KeysFromOldest() {
		form.Encoding.Set(name, &v3.Encoding{AllowReserved: true})
	}
}

func TestEveryOperationIsCovered(t *testing.T) {
	_, endpoints := load(t)
	if len(endpoints) < 144 {
		t.Errorf("found only %d operations in the document", len(endpoints))
	}
	for id, endpoint := range endpoints {
		_, covered := operations[id]
		reason, excused := uncovered[id]
		if covered == excused {
			t.Errorf("%s (%s): covered is %t, excuse is %q", id, endpoint.pattern, covered, reason)
		}
	}
	for _, known := range [][]string{slices.Collect(maps.Keys(operations)), slices.Collect(maps.Keys(uncovered))} {
		for _, id := range known {
			if _, exists := endpoints[id]; !exists {
				t.Errorf("%s is not in the document", id)
			}
		}
	}
}

func TestOperations(t *testing.T) {
	document, endpoints := load(t)
	validate := validator.NewValidatorFromV3Model(document, config.WithStrictMode(), config.WithURLEncodedBodyValidation())
	for id, operation := range operations {
		for _, sparse := range []bool{false, true} {
			t.Run(id+"/sparse="+strconv.FormatBool(sparse), func(t *testing.T) {
				t.Parallel()
				var want any
				requests, sent := 0, map[string]bool{}
				mux := http.NewServeMux()
				mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					t.Errorf("%s %s is not in the document", r.Method, r.URL)
					w.WriteHeader(http.StatusNotImplemented)
				})
				for other, endpoint := range endpoints {
					mux.HandleFunc(endpoint.pattern, func(w http.ResponseWriter, r *http.Request) {
						requests++
						if other != id {
							t.Errorf("called %s instead", other)
						}
						check(t, validate.ValidateHttpRequestSync, r, sent)
						want = answer(t, validate, w, r, id, endpoint.operation, sparse)
					})
				}
				server := httptest.NewServer(mux)
				defer server.Close()
				client, err := fmtracker.NewClient(server.URL, fmtracker.WithToken("secret"))
				if err != nil {
					t.Fatal(err)
				}

				got, err := operation(t.Context(), client)
				if err != nil {
					t.Fatal(err)
				}
				if requests == 0 {
					t.Error("no request was made")
				}
				for _, name := range sendable(endpoints[id].operation) {
					if _, excused := unsent[id+" "+name]; sent[name] == excused {
						t.Errorf("%s: sent is %t, excused is %t", name, sent[name], excused)
					}
				}
				if _, dropped := got.(discarded); dropped {
					if want == nil {
						t.Error("nothing was discarded")
					}
					return
				}
				// What the client decoded must encode to what the server sent.
				if got, want := prune(normalize(t, got)), prune(want); !reflect.DeepEqual(got, want) {
					t.Errorf("response came back as\n%v, want\n%v", got, want)
				}
			})
		}
	}
}

// sendable names the query parameters and body properties of an operation.
func sendable(operation *v3.Operation) []string {
	var names []string
	for _, parameter := range operation.Parameters {
		if parameter.In == "query" {
			names = append(names, "?"+parameter.Name)
		}
	}
	if operation.RequestBody != nil {
		for media := range operation.RequestBody.Content.ValuesFromOldest() {
			if media.Schema != nil { // images have none
				names = append(names, properties("", media.Schema.Schema())...)
			}
		}
	}
	return names
}

func properties(path string, schema *base.Schema) []string {
	if schema.Items != nil {
		return properties(path+"[]", schema.Items.A.Schema())
	}
	var names []string
	if schema.Properties != nil {
		for name, property := range schema.Properties.FromOldest() {
			names = append(names, path+"."+name)
			names = append(names, properties(path+"."+name, property.Schema())...)
		}
	}
	return names
}

// note records the properties of a body under the names that properties gives them.
func note(sent map[string]bool, path string, value any) {
	switch value := value.(type) {
	case map[string]any:
		for name, property := range value {
			sent[path+"."+name] = true
			note(sent, path+"."+name, property)
		}
	case []any:
		for _, item := range value {
			note(sent, path+"[]", item)
		}
	}
}

// check validates a request against the document and adds what it has to sent. It leaves the body
// to be read again.
func check(t *testing.T, validate func(*http.Request) (bool, []*errors.ValidationError), r *http.Request, sent map[string]bool) {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Error(err)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if ok, errs := validate(r); !ok {
		t.Errorf("invalid request %s %s\n%s%s", r.Method, r.RequestURI, body, describe(errs))
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	for name := range r.URL.Query() {
		sent["?"+name] = true
	}
	switch r.Header.Get("Content-Type") {
	case "application/json":
		var value any
		if err := json.Unmarshal(body, &value); err != nil {
			t.Error(err)
		}
		note(sent, "", value)
	case "application/x-www-form-urlencoded":
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Error(err)
		}
		for name := range form {
			sent["."+name] = true
		}
	}
}

func describe(errs []*errors.ValidationError) string {
	var text strings.Builder
	for _, err := range errs {
		fmt.Fprintf(&text, "\n- %s: %s", err.Message, err.Reason)
		for _, detail := range err.SchemaValidationErrors {
			fmt.Fprintf(&text, "\n  - %s", detail.Reason)
		}
	}
	return text.String()
}

// answer writes a success the document allows, and returns its JSON.
func answer(t *testing.T, validate validator.Validator, w http.ResponseWriter, r *http.Request, id string, operation *v3.Operation, sparse bool) any {
	for code, response := range operation.Responses.Codes.FromOldest() {
		status, err := strconv.Atoi(code)
		if err != nil || status >= http.StatusBadRequest {
			continue
		}
		if body, canned := bodies[id]; canned {
			_, _ = io.WriteString(w, body)
			return nil
		}
		var media *v3.MediaType
		if response.Content != nil {
			media = response.Content.GetOrZero("application/json")
		}
		if media == nil {
			w.WriteHeader(status)
			return nil
		}
		value := normalize(t, (&sampler{sparse: sparse}).value(media.Schema.Schema()))
		body, err := json.Marshal(value)
		if err != nil {
			t.Error(err)
		}
		header := http.Header{"Content-Type": {"application/json"}}
		sent := &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(body))}
		if ok, errs := validate.ValidateHttpResponse(r, sent); !ok {
			t.Errorf("the test made up an invalid response\n%s%s", body, describe(errs))
		}
		maps.Copy(w.Header(), header)
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return value
	}
	t.Errorf("%s has no success response", id)
	return nil
}

// sampler makes up values for schemas. No two leaves are alike, so that mixed up fields show. A
// sparse one leaves out what is optional and prefers null, empty lists and the last alternative.
type sampler struct {
	leaves int
	sparse bool
}

func (s *sampler) value(schema *base.Schema) any {
	s.leaves++
	switch {
	case len(schema.Enum) > 0:
		return schema.Enum[s.leaves%len(schema.Enum)].Value
	case len(schema.AllOf) > 0:
		merged := map[string]any{}
		for _, part := range schema.AllOf {
			maps.Copy(merged, s.value(part.Schema()).(map[string]any))
		}
		return merged
	case len(schema.OneOf) > 0:
		return s.value(pick(s, schema.OneOf).Schema())
	}
	switch kind := pick(s, schema.Type); kind {
	case "null":
		return nil
	case "string":
		return "s" + strconv.Itoa(s.leaves)
	case "integer":
		return s.leaves
	case "number":
		return float64(s.leaves) + 0.5
	case "boolean":
		return !s.sparse
	case "array":
		if s.sparse {
			return []any{}
		}
		return []any{s.value(schema.Items.A.Schema()), s.value(schema.Items.A.Schema())}
	case "object":
		object := map[string]any{}
		if schema.Properties == nil {
			return object
		}
		for name, property := range schema.Properties.FromOldest() {
			if !s.sparse || slices.Contains(schema.Required, name) {
				object[name] = s.value(property.Schema())
			}
		}
		return object
	default:
		panic("no sample for type " + kind)
	}
}

func pick[T any](s *sampler, alternatives []T) T {
	if s.sparse {
		return alternatives[len(alternatives)-1]
	}
	return alternatives[0]
}

// normalize turns a value into what decoding its JSON gives.
func normalize(t *testing.T, value any) any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// prune removes null properties, which mean the same as absent ones.
func prune(value any) any {
	switch value := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for name, property := range value {
			if property != nil {
				out[name] = prune(property)
			}
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = prune(item)
		}
		return out
	default:
		return value
	}
}
