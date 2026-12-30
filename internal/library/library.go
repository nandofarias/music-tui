package library

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
)

type Track struct {
	Path        string
	Format      string
	Size        int64
	Title       string
	Artist      string
	AlbumArtist string
	Album       string
	Year        string
	Number      int
	Duration    time.Duration
	Cover       bool
	Lyrics      string
}

func (t Track) Name() string {
	if t.Title != "" {
		return t.Title
	}
	return strings.TrimSuffix(filepath.Base(t.Path), filepath.Ext(t.Path))
}

type Album struct {
	Name   string
	Artist string
	Year   string
	Dir    string
	Tracks []Track
}

func (a Album) Key() string { return a.Dir + "\x00" + a.Artist + "\x00" + a.Name }

func (a Album) Size() int64 {
	var n int64
	for _, t := range a.Tracks {
		n += t.Size
	}
	return n
}

func (a Album) Duration() time.Duration {
	var d time.Duration
	for _, t := range a.Tracks {
		d += t.Duration
	}
	return d
}

func (a Album) WithLyrics() int {
	n := 0
	for _, t := range a.Tracks {
		if t.Lyrics != "" {
			n++
		}
	}
	return n
}

func (a Album) WithCover() int {
	n := 0
	for _, t := range a.Tracks {
		if t.Cover {
			n++
		}
	}
	return n
}

func (a Album) Problems(t Track) []string {
	var out []string
	missing := func(value, name string) {
		if value == "" {
			out = append(out, "no "+name)
		}
	}
	missing(t.Title, "title")
	missing(t.Artist, "artist")
	missing(t.AlbumArtist, "album artist")
	missing(t.Album, "album")
	if t.Album != "" && t.Album != a.Name {
		out = append(out, "other album")
	}
	if t.AlbumArtist != "" && t.AlbumArtist != a.Artist {
		out = append(out, "other album artist")
	}
	if t.Number == 0 && len(a.Tracks) > 1 {
		out = append(out, "no track number")
	}
	return out
}

func (a Album) ToFix() int {
	n := 0
	for _, t := range a.Tracks {
		if len(a.Problems(t)) > 0 {
			n++
		}
	}
	return n
}

var formats = map[string]bool{".flac": true, ".mp3": true, ".m4a": true}

func Supported(path string) bool { return formats[strings.ToLower(filepath.Ext(path))] }

func Scan(root string) ([]Track, error) {
	var tracks []Track
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && path != root {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() && Supported(path) {
			tracks = append(tracks, Read(path))
		}
		return nil
	})
	return tracks, err
}

func Read(path string) Track {
	t := Track{Path: path, Format: strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))}
	if lrc := strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"; exists(lrc) {
		t.Lyrics = lrc
	}
	f, err := os.Open(path)
	if err != nil {
		return t
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil {
		t.Size = info.Size()
	}
	if m, err := tag.ReadFrom(f); err == nil {
		t.Title = strings.TrimSpace(m.Title())
		t.Artist = strings.TrimSpace(m.Artist())
		t.AlbumArtist = strings.TrimSpace(m.AlbumArtist())
		t.Album = strings.TrimSpace(m.Album())
		t.Number, _ = m.Track()
		t.Year = year(m)
		t.Cover = m.Picture() != nil
	}
	t.Duration = duration(path, f)
	return t
}

func Picture(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	m, err := tag.ReadFrom(f)
	if err != nil || m.Picture() == nil {
		return nil
	}
	return m.Picture().Data
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func year(m tag.Metadata) string {
	for _, k := range []string{"date", "year", "TDRC", "TYER", "\xa9day"} {
		if s, ok := m.Raw()[k].(string); ok && len(s) >= 4 {
			if _, err := strconv.Atoi(s[:4]); err == nil {
				return s[:4]
			}
		}
	}
	if y := m.Year(); y >= 1000 && y <= 9999 {
		return strconv.Itoa(y)
	}
	return ""
}

func most(tracks []Track, value func(Track) string) string {
	count := map[string]int{}
	best := ""
	for _, t := range tracks {
		v := value(t)
		if v == "" {
			continue
		}
		count[v]++
		if best == "" || count[v] > count[best] {
			best = v
		}
	}
	return best
}

func Albums(root string, tracks []Track) []Album {
	byDir := map[string][]Track{}
	for _, t := range tracks {
		dir := filepath.Dir(t.Path)
		byDir[dir] = append(byDir[dir], t)
	}
	var out []Album
	for dir, list := range byDir {
		groups := map[string][]Track{}
		main := most(list, func(t Track) string { return t.Album })
		for _, t := range list {
			key := t.Album
			if filepath.Clean(dir) == filepath.Clean(root) {
				artist := cmp.Or(t.AlbumArtist, t.Artist)
				key = artist + "\x00" + t.Album
			} else if key == "" {
				key = main
			}
			groups[key] = append(groups[key], t)
		}
		for _, g := range groups {
			out = append(out, album(dir, root, g))
		}
	}
	slices.SortFunc(out, func(a, b Album) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Artist), strings.ToLower(b.Artist)),
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Dir, b.Dir),
		)
	})
	return out
}

func album(dir, root string, g []Track) Album {
	slices.SortStableFunc(g, func(a, b Track) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Path, b.Path))
	})
	a := Album{Dir: dir, Tracks: g}
	a.Artist = cmp.Or(most(g, func(t Track) string { return t.AlbumArtist }), most(g, func(t Track) string { return t.Artist }), "Unknown artist")
	a.Name = most(g, func(t Track) string { return t.Album })
	if a.Name == "" {
		a.Name = "No album"
		if filepath.Clean(dir) != filepath.Clean(root) {
			a.Name = filepath.Base(dir)
		}
	}
	a.Year = most(g, func(t Track) string { return t.Year })
	return a
}
