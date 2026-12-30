package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func init() { Wait = time.Millisecond }

func server(t *testing.T, routes map[string]string) (*Client, *[]string) {
	t.Helper()
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("q")+r.URL.Query().Get("query"))
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(s.Close)
	return &Client{HTTP: s.Client(), Deezer: s.URL + "/dz", MusicBrainz: s.URL + "/mb"}, &asked
}

func TestDeezerEditions(t *testing.T) {
	c, asked := server(t, map[string]string{
		"/dz/search/album":   `{"data":[{"id":1,"title":"Hearts","artist":{"name":"Mgła"}},{"id":2,"title":"Hearts","artist":{"name":"Someone"}},{"id":3,"title":"Hearts","artist":{"name":"Mgla"}}]}`,
		"/dz/album/1":        `{"release_date":"2012-03-16"}`,
		"/dz/album/1/tracks": `{"data":[{"title":"One ","duration":60,"artist":{"name":"Mgła"}},{"title":"Two","duration":70,"artist":{"name":"Guest"}}]}`,
		"/dz/album/3":        `{"release_date":"2013-01-01"}`,
		"/dz/album/3/tracks": `{"data":[{"title":"one","duration":60},{"title":"two","duration":70}]}`,
	})
	got, err := c.Find(context.Background(), "Mgła", "Mgła - Hearts")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	e := got[0]
	if e.Year != "2012" || len(e.Songs) != 2 || e.Songs[1] != (Song{2, "Two", "Guest", 70 * time.Second}) || e.Songs[0].Title != "One" {
		t.Fatalf("got %+v", e)
	}
	if !strings.Contains((*asked)[0], `album:"Hearts"`) {
		t.Fatalf("asked %q", *asked)
	}
}

func TestMusicBrainzWhenDeezerFails(t *testing.T) {
	c, _ := server(t, map[string]string{
		"/mb/release/":  `{"releases":[{"id":"x","title":"Hearts","artist-credit":[{"name":"Mgła"}]}]}`,
		"/mb/release/x": `{"date":"2012","media":[{"tracks":[{"title":"One","length":60500}]},{"tracks":[{"title":"Two","length":0}]}]}`,
	})
	got, err := c.Find(context.Background(), "Mgła", "Hearts")
	if err != nil || len(got) != 1 || len(got[0].Songs) != 2 || got[0].Songs[1].Number != 2 || got[0].Songs[0].Duration != 60500*time.Millisecond {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestNothingFoundIsNotAnOutage(t *testing.T) {
	c, _ := server(t, map[string]string{"/dz/search/album": `{"data":[]}`, "/mb/release/": `{"releases":[]}`})
	if _, err := c.Find(context.Background(), "a", "b"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
	c, _ = server(t, nil)
	if _, err := c.Find(context.Background(), "a", "b"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}

func TestGetWaitsWhenAskedToSlowDown(t *testing.T) {
	n := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, "7")
	}))
	defer s.Close()
	got := 0
	if err := Get(context.Background(), s.Client(), s.URL, &got); err != nil || got != 7 || n != 3 {
		t.Fatalf("got %d after %d, %v", got, n, err)
	}
}

func TestTitles(t *testing.T) {
	for in, want := range map[string]string{
		"Daft Punk - Robot Rock / Oh Yeah (Live 2007 - Official Audio)":   "Robot Rock / Oh Yeah",
		"Daft Punk & The Weeknd - Only Vice [From GTAVI: Original Score]": "Only Vice",
		"Nocturne (Interlude)":            "Nocturne (Interlude)",
		"Me feat. Philharmonia Orchestra": "Me",
		"Daft Punk":                       "Daft Punk",
		"Left Behind":                     "Left Behind",
	} {
		if got := Core(in, "Daft Punk"); got != want {
			t.Errorf("Core(%q) = %q, want %q", in, got, want)
		}
	}
	if !SameTitle("u + me = <3", "u + me = ᐸ3", "") || SameTitle("One", "One (Live)", "") {
		t.Fatal("same title")
	}
	if !Reworded("Aerodynamic Beats / Gabrielle , Forget About The World", "Aerodynamic Beats / Forget About the World", "") || Reworded("The End of the Night", "The Start of a Day", "") {
		t.Fatal("reworded")
	}
}
