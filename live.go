package fmtracker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"strings"
)

// maxEvent bounds a line of the now-playing stream, far above what an event holds.
const maxEvent = 1 << 20

// WatchNowPlaying follows what a user is playing. It yields what plays now, then again within
// about a second of each change, with nil when nothing plays. It stops after the first error, or
// when the server ends the stream: it does when the profile turns private, unless the token may
// read it, and when the token of a private profile stops working. Only ctx bounds it otherwise.
// One address can hold 20 streams.
func (c *Client) WatchNowPlaying(ctx context.Context, username string) iter.Seq2[*NowPlaying, error] {
	return func(yield func(*NowPlaying, error) bool) {
		res, err := c.stream(ctx, userPath(username)+"/now-playing")
		if err != nil {
			yield(nil, err)
			return
		}
		defer res.Body.Close()
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(nil, maxEvent)
		var event string
		var data []string
		for lines.Scan() {
			line := lines.Text()
			if line != "" {
				field, value, _ := strings.Cut(line, ":") // a line that starts with one is a comment
				value = strings.TrimPrefix(value, " ")
				switch field {
				case "event":
					event = value
				case "data":
					data = append(data, value)
				}
				continue
			}
			// A blank line ends an event.
			if event == "now_playing" && data != nil {
				var now *NowPlaying
				if err := json.Unmarshal([]byte(strings.Join(data, "\n")), &now); err != nil {
					yield(nil, fmt.Errorf("fmtracker: decode event: %w", err))
					return
				}
				if !yield(now, nil) {
					return
				}
			}
			event, data = "", nil
		}
		if err := lines.Err(); err != nil {
			yield(nil, fmt.Errorf("fmtracker: read stream: %w", err))
		}
	}
}
