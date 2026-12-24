package fmtracker_test

import (
	"net/http"
	"testing"

	fmtracker "github.com/fmtracker/libgo"
)

const appJSON = `{"id":7,"client_id":"c1","name":"ahorn","redirect_uris":["https://a.example/cb"],"created_at":1766534400}`

var app = fmtracker.App{
	ID: 7, ClientID: "c1", Name: "ahorn", RedirectURIs: []string{"https://a.example/cb"}, CreatedAt: christmasEve,
}

func TestApps(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"apps":[`+appJSON+`]}`)
	apps, err := client.Apps(t.Context())
	equal(t, apps, []fmtracker.App{app}, err)
	last.check(t, http.MethodGet, "/v1/me/apps", "")

	client, last = serve(t, http.StatusCreated, appJSON)
	created, err := client.CreateApp(t.Context(), "ahorn", "https://a.example/cb")
	equal(t, created, &app, err)
	last.check(t, http.MethodPost, "/v1/me/apps", `{"name":"ahorn","redirect_uris":["https://a.example/cb"]}`)

	// The server takes a missing list but not null.
	if _, err := client.CreateApp(t.Context(), "bot"); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPost, "/v1/me/apps", `{"name":"bot"}`)

	client, last = serve(t, http.StatusOK, `{"name":"ahorn","owner":"alice"}`)
	info, err := client.App(t.Context(), "c1")
	equal(t, info, &fmtracker.AppInfo{Name: "ahorn", Owner: "alice"}, err)
	last.check(t, http.MethodGet, "/v1/apps/c1", "")
}

func TestConsent(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"redirect_to":"https://a.example/cb?code=x"}`)
	redirect, err := client.DecideAuthorization(t.Context(), fmtracker.AuthorizationRequest{
		ClientID: "c1", RedirectURI: "https://a.example/cb", State: "s", CodeChallenge: "ch",
		Scopes: fmtracker.Scopes{fmtracker.ScopeScrobble, fmtracker.ScopeReadPrivate},
	}, true)
	equal(t, redirect, "https://a.example/cb?code=x", err)
	last.check(t, http.MethodPost, "/v1/me/oauth/authorize",
		`{"client_id":"c1","redirect_uri":"https://a.example/cb","scope":"scrobble read:private","state":"s","code_challenge":"ch","approve":true}`)

	client, last = serve(t, http.StatusOK, `{"name":"ahorn","owner":"alice","scope":"scrobble"}`)
	request, err := client.DeviceRequest(t.Context(), "BCDF GHJK")
	equal(t, request, &fmtracker.DeviceRequest{
		AppInfo: fmtracker.AppInfo{Name: "ahorn", Owner: "alice"}, Scopes: fmtracker.Scopes{fmtracker.ScopeScrobble},
	}, err)
	last.check(t, http.MethodGet, "/v1/me/oauth/device/BCDF%20GHJK", "")
}

func TestAuthorizations(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"authorizations":[{"client_id":"c1","name":"ahorn","owner":"alice","scope":"","created_at":1766534400}]}`)
	got, err := client.Authorizations(t.Context())
	equal(t, got, []fmtracker.Authorization{{
		AppInfo: fmtracker.AppInfo{Name: "ahorn", Owner: "alice"}, ClientID: "c1", CreatedAt: christmasEve,
	}}, err)
	last.check(t, http.MethodGet, "/v1/me/authorizations", "")
}

func TestAppCallsWithoutAResult(t *testing.T) {
	for _, test := range []struct {
		call              func(*fmtracker.Client) error
		method, uri, body string
	}{
		{
			func(c *fmtracker.Client) error { return c.DeleteApp(t.Context(), 7) },
			http.MethodDelete, "/v1/me/apps/7", "",
		},
		{
			func(c *fmtracker.Client) error { return c.DecideDevice(t.Context(), "BCDF-GHJK", false) },
			http.MethodPost, "/v1/me/oauth/device", `{"user_code":"BCDF-GHJK","approve":false}`,
		},
		{
			func(c *fmtracker.Client) error { return c.DeleteAuthorization(t.Context(), "c1") },
			http.MethodDelete, "/v1/me/authorizations/c1", "",
		},
	} {
		client, last := serve(t, http.StatusNoContent, "")
		if err := test.call(client); err != nil {
			t.Errorf("%s %s: %v", test.method, test.uri, err)
		}
		last.check(t, test.method, test.uri, test.body)
	}
}
