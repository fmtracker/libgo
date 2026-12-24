package fmtracker

import (
	"encoding/json"
	"strconv"
	"time"
)

// Timestamp is a [time.Time] that JSON holds as Unix seconds, so it loses fractions of a second
// there. The zero Timestamp is null.
type Timestamp struct{ time.Time }

// MarshalJSON implements [json.Marshaler].
func (t Timestamp) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}
	return strconv.AppendInt(nil, t.Unix(), 10), nil
}

// UnmarshalJSON implements [json.Unmarshaler]. The time is in UTC.
func (t *Timestamp) UnmarshalJSON(data []byte) error {
	var seconds *int64
	if err := json.Unmarshal(data, &seconds); err != nil {
		return err
	}
	if seconds != nil {
		t.Time = time.Unix(*seconds, 0).UTC()
	}
	return nil
}

// Duration is a [time.Duration] that JSON holds as whole milliseconds.
type Duration struct{ time.Duration }

// MarshalJSON implements [json.Marshaler].
func (d Duration) MarshalJSON() ([]byte, error) {
	return strconv.AppendInt(nil, d.Milliseconds(), 10), nil
}

// UnmarshalJSON implements [json.Unmarshaler].
func (d *Duration) UnmarshalJSON(data []byte) error {
	var milliseconds *int64
	if err := json.Unmarshal(data, &milliseconds); err != nil {
		return err
	}
	if milliseconds != nil {
		d.Duration = time.Duration(*milliseconds) * time.Millisecond
	}
	return nil
}
