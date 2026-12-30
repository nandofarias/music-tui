package lyrics

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFindIsStrictAndPrefersSynced(t *testing.T) {
	long := "[00:01.00] a line that is long enough to be real lyrics, not a note\\r\\n[00:02.00] two"
	body := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	defer s.Close()
	f := Finder{HTTP: s.Client(), Base: s.URL}
	hit := func(artist, title string, secs float64, synced, plain string) string {
		return fmt.Sprintf(`{"trackName":%q,"artistName":%q,"duration":%v,"syncedLyrics":"%s","plainLyrics":"%s"}`, title, artist, secs, synced, plain)
	}
	for name, c := range map[string]struct{ body, want string }{
		"synced wins":  {hit("Laufey", "Goddess", 100, "", "plain") + "," + hit("LAUFEY", "Goddess", 101, long, ""), "[00:01.00] a line that is long enough to be real lyrics, not a note\n[00:02.00] two\n"},
		"wrong length": {hit("Laufey", "Goddess", 104, long, ""), ""},
		"wrong artist": {hit("Other", "Goddess", 100, long, ""), ""},
		"wrong title":  {hit("Laufey", "Goddess (Live)", 100, long, ""), ""},
		"instrumental": {hit("Laufey", "Goddess", 100, "[00:00.00]Instrumental", ""), ""},
	} {
		body = "[" + c.body + "]"
		got, err := f.Find(context.Background(), "Laufey", "Goddess", 100*time.Second)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}
