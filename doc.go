// Package fmtracker is a client for fmtracker's API, a listening tracker: scrobbling, statistics,
// discovery and cover art.
//
// A [Client] talks to one server. Most reads work without a token; everything else needs one, set
// with [WithToken] or, for programs that serve many accounts, per call with [Client.WithToken]:
//
//	client, err := fmtracker.NewClient("https://fm.example.com")
//	if err != nil {
//		return err
//	}
//	alice := client.WithToken(aliceToken)
//
// A failed response is returned as an [*Error], which matches its [ErrorCode]:
//
//	if errors.Is(err, fmtracker.ErrNotFound) {
//		// no such user, or a private one
//	}
//
// The client never retries. When the server says how long to wait, [Error.RetryAfter] has it.
package fmtracker
