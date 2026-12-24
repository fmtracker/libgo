package fmtracker_test

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	fmtracker "github.com/fmtracker/libgo"
)

func ExampleClient_SubmitScrobbles() {
	client, err := fmtracker.NewClient("https://fm.example.com", fmtracker.WithToken("token"))
	if err != nil {
		log.Fatal(err)
	}
	result, err := client.SubmitScrobbles(context.Background(), fmtracker.Submission{
		Artist:     "Portishead",
		Title:      "Roads",
		Album:      "Dummy",
		ListenedAt: fmtracker.Timestamp{Time: time.Now().Add(-5 * time.Minute)},
		Duration:   fmtracker.Duration{Duration: 5*time.Minute + 5*time.Second},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Results[0])
}

func ExampleClient_Scrobbles() {
	client, err := fmtracker.NewClient("https://fm.example.com")
	if err != nil {
		log.Fatal(err)
	}
	for scrobble, err := range client.Scrobbles(context.Background(), "alice", fmtracker.HistoryOptions{Limit: 200}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(scrobble.ListenedAt.Format(time.DateTime), scrobble.Artist.Name, scrobble.Track.Title)
	}
}

// A program on the user's machine signs in through their browser.
func ExampleOAuth_Exchange() {
	client, err := fmtracker.NewClient("https://fm.example.com")
	if err != nil {
		log.Fatal(err)
	}
	oauth := client.OAuth("client-id")
	flow := fmtracker.NewAuthCodeFlow("http://127.0.0.1:8089/callback", fmtracker.ScopeScrobble)

	http.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		token, err := oauth.Exchange(r.Context(), flow, r.URL.Query())
		if err != nil {
			http.Error(w, "sign-in failed", http.StatusForbidden)
			return
		}
		user, err := client.WithToken(token.AccessToken).Me(r.Context())
		if err != nil {
			http.Error(w, "sign-in failed", http.StatusBadGateway)
			return
		}
		fmt.Fprintln(w, "Hello", user.Username)
	})
	fmt.Println("Open", oauth.AuthCodeURL(flow))
	log.Fatal(http.ListenAndServe("127.0.0.1:8089", nil))
}

func ExampleOAuth_WaitDevice() {
	client, err := fmtracker.NewClient("https://fm.example.com")
	if err != nil {
		log.Fatal(err)
	}
	oauth := client.OAuth("client-id")
	device, err := oauth.StartDevice(context.Background(), fmtracker.ScopeScrobble)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Go to", device.VerificationURI, "and type", device.UserCode)
	token, err := oauth.WaitDevice(context.Background(), device)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("signed in with", token.Scopes)
}
