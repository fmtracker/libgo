package fmtracker_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

var christmasEve = fmtracker.Timestamp{Time: time.Date(2025, time.December, 24, 0, 0, 0, 0, time.UTC)}

const (
	userJSON    = `{"username":"alice","is_private":true,"created_at":1766534400}`
	sessionJSON = `{"token":"secret","user":` + userJSON + `}`
)

var alice = fmtracker.User{Username: "alice", IsPrivate: true, CreatedAt: christmasEve}

func TestSignIn(t *testing.T) {
	const sent = `{"username":"alice","password":"hunter22"}`
	want := &fmtracker.Session{Token: "secret", User: alice}

	client, last := serve(t, http.StatusCreated, sessionJSON)
	got, err := client.Register(t.Context(), "alice", "hunter22")
	equal(t, got, want, err)
	last.check(t, http.MethodPost, "/v1/auth/register", sent)
	if got := last.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}

	client, last = serve(t, http.StatusOK, sessionJSON)
	got, err = client.Login(t.Context(), "alice", "hunter22")
	equal(t, got, want, err)
	last.check(t, http.MethodPost, "/v1/auth/login", sent)
}

func TestFailedCallReturnsNothing(t *testing.T) {
	client, _ := serve(t, http.StatusConflict, `{"error":{"code":"username_taken","message":"that username is taken"}}`)
	session, err := client.Register(t.Context(), "alice", "hunter22")
	if session != nil || !errors.Is(err, fmtracker.ErrUsernameTaken) {
		t.Errorf("Register = %v, %v", session, err)
	}

	client, _ = serve(t, http.StatusOK, `{"token":`)
	session, err = client.Login(t.Context(), "alice", "hunter22")
	if session != nil || err == nil {
		t.Errorf("Login with a cut off response = %v, %v", session, err)
	}
}

func TestOwnAccount(t *testing.T) {
	client, last := serve(t, http.StatusOK, userJSON)
	got, err := client.Me(t.Context())
	equal(t, got, &alice, err)
	last.check(t, http.MethodGet, "/v1/me", "")

	got, err = client.SetPrivate(t.Context(), true)
	equal(t, got, &alice, err)
	last.check(t, http.MethodPatch, "/v1/me", `{"is_private":true}`)

	// The field is required, so false must be sent too.
	if _, err := client.SetPrivate(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	last.check(t, http.MethodPatch, "/v1/me", `{"is_private":false}`)
}

func TestAccountCallsWithoutAResult(t *testing.T) {
	for _, test := range []struct {
		call              func(*fmtracker.Client) error
		method, uri, body string
	}{
		{
			func(c *fmtracker.Client) error { return c.Logout(t.Context()) },
			http.MethodPost, "/v1/auth/logout", "",
		},
		{
			func(c *fmtracker.Client) error { return c.DeleteMe(t.Context(), "hunter22") },
			http.MethodDelete, "/v1/me", `{"password":"hunter22"}`,
		},
		{
			func(c *fmtracker.Client) error { return c.ChangePassword(t.Context(), "hunter22", "hunter23") },
			http.MethodPost, "/v1/me/password", `{"current_password":"hunter22","new_password":"hunter23"}`,
		},
		{
			func(c *fmtracker.Client) error { return c.DeleteToken(t.Context(), 7) },
			http.MethodDelete, "/v1/me/tokens/7", "",
		},
		{
			func(c *fmtracker.Client) error { return c.ApproveLastfm(t.Context(), "request") },
			http.MethodPost, "/v1/me/lastfm/approve", `{"token":"request"}`,
		},
	} {
		client, last := serve(t, http.StatusNoContent, "")
		if err := test.call(client); err != nil {
			t.Errorf("%s %s: %v", test.method, test.uri, err)
		}
		last.check(t, test.method, test.uri, test.body)
	}
}

func TestTokens(t *testing.T) {
	client, last := serve(t, http.StatusOK, `{"tokens":[
		{"id":1,"kind":"api","name":"mpd","created_at":1766534400},
		{"id":2,"kind":"lastfm","name":null,"created_at":1766534400}]}`)
	got, err := client.Tokens(t.Context())
	equal(t, got, []fmtracker.Token{
		{ID: 1, Kind: fmtracker.TokenAPI, Name: "mpd", CreatedAt: christmasEve},
		{ID: 2, Kind: fmtracker.TokenLastfm, CreatedAt: christmasEve},
	}, err)
	last.check(t, http.MethodGet, "/v1/me/tokens", "")

	client, last = serve(t, http.StatusCreated, `{"id":3,"kind":"api","name":"mpd","created_at":1766534400,"token":"secret"}`)
	created, err := client.CreateToken(t.Context(), "mpd")
	equal(t, created, &fmtracker.CreatedToken{
		Token:  fmtracker.Token{ID: 3, Kind: fmtracker.TokenAPI, Name: "mpd", CreatedAt: christmasEve},
		Secret: "secret",
	}, err)
	last.check(t, http.MethodPost, "/v1/me/tokens", `{"name":"mpd"}`)
}
