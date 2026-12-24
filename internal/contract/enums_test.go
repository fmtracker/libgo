package contract

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	fmtracker "github.com/fmtracker/libgo"
)

// enums are the client's constants for each enum in the document.
var enums = []string{
	names(fmtracker.ErrInvalidRequest, fmtracker.ErrUnauthorized, fmtracker.ErrForbidden, fmtracker.ErrNotFound,
		fmtracker.ErrUsernameTaken, fmtracker.ErrRateLimited, fmtracker.ErrInternal),
	names(fmtracker.TokenAPI, fmtracker.TokenLastfm),
	names(fmtracker.SubmissionAccepted, fmtracker.SubmissionDuplicate, fmtracker.SubmissionTooShort,
		fmtracker.SubmissionBadArtist, fmtracker.SubmissionBadTrack, fmtracker.SubmissionTooOld, fmtracker.SubmissionTooNew),
	names(fmtracker.SourceNative, fmtracker.SourceListenBrainz, fmtracker.SourceLastfm),
	names(fmtracker.ByDay, fmtracker.ByWeek, fmtracker.ByMonth, fmtracker.ByHourOfDay, fmtracker.ByWeekday),
	names(fmtracker.TopArtists, fmtracker.TopAlbums, fmtracker.TopTracks, fmtracker.TopGenres, fmtracker.TopCountries, fmtracker.TopYears),
	names(fmtracker.RecommendArtists, fmtracker.RecommendTracks),
	names(fmtracker.RecommendationsReady, fmtracker.RecommendationsNotEnoughData),
	names(fmtracker.ArtSmall, fmtracker.ArtMedium, fmtracker.ArtLarge),
	names(fmtracker.ListenSingle, fmtracker.ListenPlayingNow, fmtracker.ListenImport),
	// The client writes these itself.
	names("auth.getToken", "auth.getSession", "auth.getMobileSession", "track.updateNowPlaying", "track.scrobble"),
	names("xml", "json"),
}

func names[T ~string](values ...T) string {
	texts := make([]string, len(values))
	for i, value := range values {
		texts[i] = string(value)
	}
	slices.Sort(texts)
	return strings.Join(texts, " ")
}

func TestEnumsMatch(t *testing.T) {
	var document any
	if err := yaml.Unmarshal(spec, &document); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	collectEnums(document, found)
	got, want := slices.Sorted(maps.Keys(found)), slices.Sorted(slices.Values(enums))
	if !slices.Equal(got, want) {
		t.Errorf("the document has these enums\n%s\nand the client these\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func collectEnums(node any, found map[string]bool) {
	switch node := node.(type) {
	case map[string]any:
		if values, ok := node["enum"].([]any); ok {
			texts := make([]string, len(values))
			for i, value := range values {
				texts[i] = fmt.Sprint(value)
			}
			found[names(texts...)] = true
		}
		for _, child := range node {
			collectEnums(child, found)
		}
	case []any:
		for _, child := range node {
			collectEnums(child, found)
		}
	}
}
