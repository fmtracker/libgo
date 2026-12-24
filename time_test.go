package fmtracker_test

import (
	"encoding/json"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

func TestTimestampJSON(t *testing.T) {
	for text, want := range map[string]time.Time{
		"1766534400": time.Date(2025, time.December, 24, 0, 0, 0, 0, time.UTC),
		"0":          time.Unix(0, 0).UTC(),
		"-1":         time.Unix(-1, 0).UTC(),
		"null":       {},
	} {
		var got fmtracker.Timestamp
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		if got.Time != want {
			t.Errorf("%s = %v, want %v", text, got.Time, want)
		}
		if back, err := json.Marshal(got); err != nil || string(back) != text {
			t.Errorf("%v marshals to %s, %v, want %s", got, back, err, text)
		}
	}
	var got fmtracker.Timestamp
	if err := json.Unmarshal([]byte(`"yesterday"`), &got); err == nil {
		t.Errorf("text decoded to %v", got)
	}
}

func TestDurationJSON(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"0":      0,
		"185500": 3*time.Minute + 5*time.Second + 500*time.Millisecond,
	} {
		var got fmtracker.Duration
		if err := json.Unmarshal([]byte(text), &got); err != nil || got.Duration != want {
			t.Errorf("%s = %v, %v, want %v", text, got, err, want)
		}
		if back, err := json.Marshal(got); err != nil || string(back) != text {
			t.Errorf("%v marshals to %s, %v, want %s", got, back, err, text)
		}
	}
	var got fmtracker.Duration
	if err := json.Unmarshal([]byte("null"), &got); err != nil || got.Duration != 0 {
		t.Errorf("null = %v, %v", got, err)
	}
	if err := json.Unmarshal([]byte(`"3m"`), &got); err == nil {
		t.Errorf("text decoded to %v", got)
	}
}
