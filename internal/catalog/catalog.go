package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Song struct {
	Number   int
	Title    string
	Artist   string
	Duration time.Duration
}

type Edition struct {
	Source string
	Title  string
	Artist string
	Year   string
	Songs  []Song
}

type Client struct {
	HTTP        *http.Client
	Deezer      string
	MusicBrainz string
	Pause       time.Duration
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}, Deezer: "https://api.deezer.com", MusicBrainz: "https://musicbrainz.org/ws/2", Pause: 1100 * time.Millisecond}
}

var ErrNotFound = errors.New("no official track list found for this album")

const most = 6

func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 'ł':
			return 'l'
		case r == 'ø':
			return 'o'
		case r == 'ᐸ', r == 'ᐳ':
			return -1
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return r
		}
		return -1
	}, norm.NFKD.String(strings.ToLower(s)))
}

func alike(a, b string) bool {
	a, b = Fold(a), Fold(b)
	return a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

var Wait = 2 * time.Second

func Get(ctx context.Context, c *http.Client, address string, into any) error {
	for try := 1; ; try++ {
		wait, err := get(ctx, c, address, into)
		if err == nil || wait == 0 || try == 5 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(max(wait, time.Duration(try)*Wait)):
		}
	}
}

func get(ctx context.Context, c *http.Client, address string, into any) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "music-tui (https://github.com/nandofarias/music-tui)")
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return 0, json.NewDecoder(res.Body).Decode(into)
	}
	wait := time.Duration(0)
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable {
		secs, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		wait = min(max(time.Duration(secs)*time.Second, 1), 30*time.Second)
	}
	return wait, fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
}

func (c *Client) Find(ctx context.Context, artist, album string) ([]Edition, error) {
	album = Core(album, artist)
	found, first := c.deezer(ctx, artist, album)
	if len(found) > 0 {
		return found, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	found, second := c.musicbrainz(ctx, artist, album)
	if len(found) > 0 {
		return found, nil
	}
	if first != nil && second != nil {
		return nil, first
	}
	return nil, ErrNotFound
}

func plain(s string) string { return strings.ReplaceAll(s, "\"", "") }

func (c *Client) deezer(ctx context.Context, artist, album string) ([]Edition, error) {
	type hit struct {
		ID     int    `json:"id"`
		Title  string `json:"title"`
		Count  int    `json:"nb_tracks"`
		Artist struct {
			Name string `json:"name"`
		} `json:"artist"`
	}
	var hits []hit
	for _, q := range []string{fmt.Sprintf("artist:%q album:%q", plain(artist), plain(album)), plain(artist + " " + album)} {
		var page struct {
			Data []hit `json:"data"`
		}
		if err := Get(ctx, c.HTTP, c.Deezer+"/search/album?limit=15&q="+url.QueryEscape(q), &page); err != nil {
			return nil, err
		}
		for _, h := range page.Data {
			if alike(h.Artist.Name, artist) && alike(h.Title, album) && !slices.ContainsFunc(hits, func(o hit) bool { return o.ID == h.ID }) {
				hits = append(hits, h)
			}
		}
		if len(hits) > 0 {
			break
		}
	}
	var out []Edition
	for _, h := range hits[:min(len(hits), most)] {
		var full struct {
			Date string `json:"release_date"`
		}
		if err := Get(ctx, c.HTTP, fmt.Sprintf("%s/album/%d", c.Deezer, h.ID), &full); err != nil {
			return out, err
		}
		var list struct {
			Data []struct {
				Title    string `json:"title"`
				Duration int    `json:"duration"`
				Artist   struct {
					Name string `json:"name"`
				} `json:"artist"`
			} `json:"data"`
		}
		if err := Get(ctx, c.HTTP, fmt.Sprintf("%s/album/%d/tracks?limit=500", c.Deezer, h.ID), &list); err != nil {
			return out, err
		}
		e := Edition{Source: "Deezer", Title: h.Title, Artist: h.Artist.Name, Year: year(full.Date)}
		for i, t := range list.Data {
			e.Songs = append(e.Songs, Song{Number: i + 1, Title: strings.TrimSpace(t.Title), Artist: t.Artist.Name, Duration: time.Duration(t.Duration) * time.Second})
		}
		out = add(out, e)
	}
	return out, nil
}

func year(date string) string {
	if len(date) < 4 || date[:4] == "0000" {
		return ""
	}
	if _, err := strconv.Atoi(date[:4]); err != nil {
		return ""
	}
	return date[:4]
}

func add(list []Edition, e Edition) []Edition {
	same := func(o Edition) bool {
		return o.Title == e.Title && slices.EqualFunc(o.Songs, e.Songs, func(a, b Song) bool { return Fold(a.Title) == Fold(b.Title) })
	}
	if len(e.Songs) == 0 || slices.ContainsFunc(list, same) {
		return list
	}
	return append(list, e)
}

type credit []struct {
	Name string `json:"name"`
	Join string `json:"joinphrase"`
}

func (c credit) String() string {
	s := ""
	for _, a := range c {
		s += a.Name + a.Join
	}
	return s
}

func (c *Client) musicbrainz(ctx context.Context, artist, album string) ([]Edition, error) {
	var page struct {
		Releases []struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			Credit credit `json:"artist-credit"`
		} `json:"releases"`
	}
	q := fmt.Sprintf("release:%q AND artist:%q", plain(album), plain(artist))
	if err := Get(ctx, c.HTTP, c.MusicBrainz+"/release/?fmt=json&limit=10&query="+url.QueryEscape(q), &page); err != nil {
		return nil, err
	}
	var out []Edition
	tried := 0
	for _, r := range page.Releases {
		if tried == most || !alike(r.Credit.String(), artist) || !alike(r.Title, album) {
			continue
		}
		tried++
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(c.Pause):
		}
		var full struct {
			Date  string `json:"date"`
			Media []struct {
				Tracks []struct {
					Title  string `json:"title"`
					Length int    `json:"length"`
					Credit credit `json:"artist-credit"`
				} `json:"tracks"`
			} `json:"media"`
		}
		if err := Get(ctx, c.HTTP, c.MusicBrainz+"/release/"+url.PathEscape(r.ID)+"?fmt=json&inc=recordings+artist-credits", &full); err != nil {
			return out, err
		}
		e := Edition{Source: "MusicBrainz", Title: r.Title, Artist: r.Credit.String(), Year: year(full.Date)}
		for _, m := range full.Media {
			for _, t := range m.Tracks {
				e.Songs = append(e.Songs, Song{Number: len(e.Songs) + 1, Title: t.Title, Artist: cmp.Or(t.Credit.String(), e.Artist), Duration: time.Duration(t.Length) * time.Millisecond})
			}
		}
		out = add(out, e)
	}
	return out, nil
}
