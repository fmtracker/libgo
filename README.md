# libgo

Go client for [femme](https://github.com/fmtracker/femme), fmtracker's API. It has no dependencies
outside the standard library.

```sh
go get github.com/fmtracker/libgo
```

The package is called `fmtracker`:

```go
import fmtracker "github.com/fmtracker/libgo"

client, err := fmtracker.NewClient("https://fm.example.com", fmtracker.WithToken(token))
```

- `client.WithToken(token)` returns a copy for another user. Copies share connections, so a program
  that serves many accounts can make one per call.
- `WithAPIKey(clientID)` raises the rate limit of reads made without a token.
- Without `WithHTTPClient`, requests time out after 30 seconds.
- The client never retries, and treats redirects as errors.

## Errors

Every failed response is an `*fmtracker.Error` with the status, the server's code and message, and
how long to wait when the server says so.

```go
var apiErr *fmtracker.Error
switch {
case errors.Is(err, fmtracker.ErrNotFound):
	// no such user, or a private one
case errors.As(err, &apiErr) && apiErr.RetryAfter > 0:
	time.Sleep(apiErr.RetryAfter)
}
```

## Development

Tests run in GitHub Actions. The API is described by femme's
[`openapi.yaml`](https://github.com/fmtracker/femme/blob/main/openapi/openapi.yaml).

## License

[MIT](LICENSE)
