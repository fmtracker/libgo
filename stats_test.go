package fmtracker_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

const totalsJSON = `"plays":42,"listening_ms":60000,"unknown_duration_plays":3`

var totals = fmtracker.Totals{Plays: 42, ListeningTime: fmtracker.Duration{Duration: time.Minute}, UnknownDurationPlays: 3}

func TestProfile(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"username":"alice","created_at":1766534400,`+totalsJSON+`,"now_playing":
		{"artist":{"id":1,"name":"Portishead"},"track":{"id":2,"title":"Roads"},"album":null,"client":"mpd","started_at":1766534400}}`)
	got, err := client.Profile(t.Context(), "alice")
	equal(t, got, &fmtracker.Profile{
		Username: "alice", CreatedAt: christmasEve, Totals: totals,
		NowPlaying: &fmtracker.NowPlaying{
			Artist: fmtracker.Named{ID: 1, Name: "Portishead"}, Track: fmtracker.Titled{ID: 2, Title: "Roads"},
			Client: "mpd", StartedAt: christmasEve,
		},
	}, err)
	last.check(t, http.MethodGet, "/v1/users/alice", "")

	client, _ = serve(t, http.StatusOK, `{"username":"alice","created_at":1766534400,`+totalsJSON+`,"now_playing":null}`)
	got, err = client.Profile(t.Context(), "alice")
	equal(t, got, &fmtracker.Profile{Username: "alice", CreatedAt: christmasEve, Totals: totals}, err)
}

func TestSummary(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{`+totalsJSON+`,"artists":1,"albums":2,"tracks":3,
		"first_at":1766534400,"last_at":null,"longest_streak_days":5,"current_streak_days":4}`)
	got, err := client.Summary(t.Context(), "alice", fmtracker.TimeRange{
		// The same instant in another zone is the same Unix time.
		From:     time.Unix(100, 0).In(time.FixedZone("", 3600)),
		To:       time.Unix(200, 999),
		TimeZone: "Europe/Madrid",
	})
	equal(t, got, &fmtracker.Summary{
		Totals: totals, Artists: 1, Albums: 2, Tracks: 3, FirstAt: christmasEve,
		LongestStreakDays: 5, CurrentStreakDays: 4,
	}, err)
	last.check(t, http.MethodGet, "/v1/users/alice/stats/summary?from=100&to=200&tz=Europe%2FMadrid", "")

	if _, err := client.Summary(t.Context(), "alice", fmtracker.TimeRange{}); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodGet, "/v1/users/alice/stats/summary", "")
}

func TestActivity(t *testing.T) {
	client, last := serve(t, http.StatusOK, `[{"bucket":"2026-12",`+totalsJSON+`}]`)
	got, err := client.Activity(t.Context(), "alice", fmtracker.ByMonth, fmtracker.TimeRange{From: time.Unix(100, 0)})
	equal(t, got, []fmtracker.Bucket{{Key: "2026-12", Totals: totals}}, err)
	last.check(t, http.MethodGet, "/v1/users/alice/stats/activity?bucket=month&from=100", "")

	client, _ = serve(t, http.StatusOK, `[{"bucket":0,`+totalsJSON+`},{"bucket":23,`+totalsJSON+`}]`)
	got, err = client.Activity(t.Context(), "alice", fmtracker.ByHourOfDay, fmtracker.TimeRange{})
	equal(t, got, []fmtracker.Bucket{{Key: "0", Totals: totals}, {Key: "23", Totals: totals}}, err)
}

func TestBucketKeyJSON(t *testing.T) {
	for _, text := range []string{`"2026-12-24"`, `"2026-12"`, `0`, `23`} {
		var key fmtracker.BucketKey
		if err := json.Unmarshal([]byte(text), &key); err != nil {
			t.Errorf("%s: %v", text, err)
		}
		if back, err := json.Marshal(key); err != nil || string(back) != text {
			t.Errorf("%s came back as %s, %v", text, back, err)
		}
	}
	var key fmtracker.BucketKey
	if err := json.Unmarshal([]byte(`{}`), &key); err == nil {
		t.Errorf("an object decoded to %q", key)
	}
}

func TestTop(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"items":[{"id":2,"name":"Roads","artist":"Portishead",`+totalsJSON+`},{"name":"GB",`+totalsJSON+`}]}`)
	got, err := client.Top(t.Context(), "alice", fmtracker.TopTracks, fmtracker.TopOptions{
		TimeRange: fmtracker.TimeRange{To: time.Unix(200, 0)}, Artist: 1, Limit: 10, Offset: 20,
	})
	equal(t, got, []fmtracker.TopItem{
		{ID: 2, Name: "Roads", Artist: "Portishead", Totals: totals},
		{Name: "GB", Totals: totals},
	}, err)
	last.check(t, http.MethodGet, "/v1/users/alice/top/tracks?artist=1&limit=10&offset=20&to=200", "")
}

func TestSimilarityTellsNothingFromZero(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"username":"bob","shared_taste":0}`)
	got, err := client.Similarity(t.Context(), "bob")
	equal(t, got, &fmtracker.Similarity{Username: "bob", SharedTaste: new(0.0)}, err)
	last.check(t, http.MethodGet, "/v1/users/bob/similarity", "")

	client, _ = serve(t, http.StatusOK, `{"username":"bob","shared_taste":null}`)
	got, err = client.Similarity(t.Context(), "bob")
	equal(t, got, &fmtracker.Similarity{Username: "bob"}, err)
}
