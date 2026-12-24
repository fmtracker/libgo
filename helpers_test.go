package fmtracker_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	fmtracker "github.com/fmtracker/libgo"
)

// request is what the client sent.
type request struct {
	Method, URI, Body string
	Header            http.Header
}

// serve starts a server that answers everything with status and body. It returns a client for it
// and the last request the server saw.
func serve(t *testing.T, status int, body string, opts ...fmtracker.Option) (*fmtracker.Client, *request) {
	t.Helper()
	last := new(request)
	client := serveFunc(t, func(w http.ResponseWriter, r *http.Request) {
		sent, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		*last = request{Method: r.Method, URI: r.RequestURI, Body: string(sent), Header: r.Header}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}, opts...)
	return client, last
}

// serveFunc starts a server with a handler of its own and returns a client for it.
func serveFunc(t *testing.T, handler http.HandlerFunc, opts ...fmtracker.Option) *fmtracker.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return newClient(t, server.URL, opts...)
}

func newClient(t *testing.T, baseURL string, opts ...fmtracker.Option) *fmtracker.Client {
	t.Helper()
	client, err := fmtracker.NewClient(baseURL, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// check fails the test unless the request was the one expected. An empty body means none.
func (r *request) check(t *testing.T, method, uri, body string) {
	t.Helper()
	if r.Method != method || r.URI != uri {
		t.Errorf("sent %s %s, want %s %s", r.Method, r.URI, method, uri)
	}
	if r.Body != body {
		t.Errorf("sent body %s, want %s", r.Body, body)
	}
}

// equal fails the test unless err is nil and got is want.
func equal(t *testing.T, got, want any, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
