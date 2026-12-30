package lyrics

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nandofarias/music-tui/internal/catalog"
)

type Finder struct {
	HTTP *http.Client
	Base string
}

func NewFinder() Finder {
	return Finder{HTTP: &http.Client{Timeout: 20 * time.Second}, Base: "https://lrclib.net/api"}
}

func (f Finder) Find(ctx context.Context, artist, title string, length time.Duration) (string, error) {
	var hits []struct {
		Track    string  `json:"trackName"`
		Artist   string  `json:"artistName"`
		Duration float64 `json:"duration"`
		Synced   string  `json:"syncedLyrics"`
		Plain    string  `json:"plainLyrics"`
	}
	q := url.Values{"track_name": {catalog.Core(title, artist)}, "artist_name": {artist}}
	if err := catalog.Get(ctx, f.HTTP, f.Base+"/search?"+q.Encode(), &hits); err != nil {
		return "", err
	}
	best, bestOff, synced := "", math.Inf(1), false
	for _, h := range hits {
		off := math.Abs(h.Duration - length.Seconds())
		text := h.Synced
		if text == "" {
			text = h.Plain
		}
		if off > 2 || text == "" || !strings.Contains(catalog.Fold(h.Artist), catalog.Fold(artist)) || !catalog.SameTitle(h.Track, title, artist) {
			continue
		}
		if len(text) < 60 && strings.Contains(strings.ToLower(text), "instrumental") {
			continue
		}
		if s := h.Synced != ""; best == "" || (s && !synced) || (s == synced && off < bestOff) {
			best, bestOff, synced = text, off, s
		}
	}
	if best == "" {
		return "", nil
	}
	return strings.TrimSpace(strings.ReplaceAll(best, "\r", "")) + "\n", nil
}
