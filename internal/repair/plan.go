package repair

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/tags"
)

type Kind int

const (
	Keep Kind = iota
	Missing
	Wrong
	Extra
)

type Line struct {
	Kind Kind
	Song catalog.Song
	File library.Track
	Tags map[tags.Field]string
	Name string
	Find bool
	Note string
	On   bool
}

func (l Line) Idle() bool {
	return l.Kind == Keep && len(l.Tags) == 0 && l.Name == "" && !l.Find
}

type Plan struct {
	Album   library.Album
	Edition catalog.Edition
	Lines   []Line
}

const (
	tight = 3 * time.Second
	loose = 10 * time.Second
)

func gap(a, b time.Duration) time.Duration {
	if a > b {
		return a - b
	}
	return b - a
}

type pair struct {
	song, file, level int
	off               time.Duration
}

func match(e catalog.Edition, files []library.Track) (songs map[int]int, wrong map[int]int) {
	titled := func(f library.Track) bool {
		return slices.ContainsFunc(e.Songs, func(s catalog.Song) bool { return catalog.SameTitle(s.Title, f.Name(), e.Artist) })
	}
	var pairs []pair
	for i, s := range e.Songs {
		for j, f := range files {
			off := gap(s.Duration, f.Duration)
			unknown := s.Duration == 0 || f.Duration == 0
			same, near := catalog.SameTitle(s.Title, f.Name(), e.Artist), catalog.NearTitle(s.Title, f.Name(), e.Artist)
			p := pair{song: i, file: j, off: off}
			switch {
			case same && (off <= tight || unknown):
				p.level = 0
			case near && !unknown && off <= tight, !titled(f) && !unknown && off <= tight && catalog.Reworded(s.Title, f.Name(), e.Artist):
				p.level = 1
			case same && off <= loose:
				p.level = 2
			case same:
				p.level = 3
			default:
				continue
			}
			pairs = append(pairs, p)
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		moved := func(p pair) int {
			if files[p.file].Number == e.Songs[p.song].Number {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.level, b.level), cmp.Compare(a.off/time.Second, b.off/time.Second), cmp.Compare(moved(a), moved(b)),
			cmp.Compare(len(files[a.file].Name()), len(files[b.file].Name())), cmp.Compare(a.file, b.file))
	})
	songs, wrong = map[int]int{}, map[int]int{}
	used := map[int]bool{}
	for _, p := range pairs {
		if _, ok := songs[p.song]; ok || used[p.file] {
			continue
		}
		if _, ok := wrong[p.song]; ok {
			continue
		}
		used[p.file] = true
		if p.level == 3 {
			wrong[p.song] = p.file
		} else {
			songs[p.song] = p.file
		}
	}
	return songs, wrong
}

func Best(a library.Album, list []catalog.Edition) []catalog.Edition {
	score := func(e catalog.Edition) float64 {
		songs, wrong := match(e, a.Tracks)
		return float64(len(songs)) - float64(len(e.Songs)-len(songs)) - 0.25*float64(len(a.Tracks)-len(songs)-len(wrong))
	}
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(x, y catalog.Edition) int { return cmp.Compare(score(y), score(x)) })
	return out
}

func Related(a library.Album, e catalog.Edition) bool {
	songs, _ := match(e, a.Tracks)
	return len(songs)*3 >= min(len(e.Songs), len(a.Tracks))
}

func Build(a library.Album, e catalog.Edition) Plan {
	p := Plan{Album: a, Edition: e}
	songs, wrong := match(e, a.Tracks)
	used := map[int]bool{}
	longest := time.Duration(0)
	for i, s := range e.Songs {
		longest = max(longest, s.Duration)
		l := Line{Song: s, On: true}
		if j, ok := songs[i]; ok {
			used[j] = true
			l.File = a.Tracks[j]
			p.keep(&l)
			l.On = !l.Idle()
		} else if j, ok := wrong[i]; ok {
			used[j] = true
			l.Kind, l.File = Wrong, a.Tracks[j]
			l.Note = fmt.Sprintf("wrong version, %s instead of %s: download it", clock(l.File.Duration), clock(s.Duration))
		} else {
			l.Kind, l.Note = Missing, "missing: download it"
		}
		p.Lines = append(p.Lines, l)
	}
	for j, f := range a.Tracks {
		if used[j] {
			continue
		}
		l := Line{Kind: Extra, File: f, Note: "extra, not on this edition"}
		if i := slices.IndexFunc(e.Songs, func(s catalog.Song) bool { return catalog.SameTitle(s.Title, f.Name(), e.Artist) }); i >= 0 {
			l.Note = fmt.Sprintf("extra copy of %d", e.Songs[i].Number)
		}
		if f.Duration > 20*time.Minute && longest > 0 && f.Duration > 2*longest {
			l.Note, l.On = "extra, looks like a mix", true
		}
		p.Lines = append(p.Lines, l)
	}
	return p
}

func (p Plan) wanted(s catalog.Song, f library.Track) map[tags.Field]string {
	artist := f.Artist
	if !strings.Contains(catalog.Fold(artist), catalog.Fold(p.Edition.Artist)) {
		artist = cmp.Or(s.Artist, p.Edition.Artist)
	}
	want := map[tags.Field]string{tags.Title: s.Title, tags.Artist: artist, tags.AlbumArtist: p.Edition.Artist, tags.Album: p.Edition.Title, tags.Number: strconv.Itoa(s.Number)}
	if p.Edition.Year != "" {
		want[tags.Year] = p.Edition.Year
	}
	return want
}

func current(t library.Track, f tags.Field) string {
	switch f {
	case tags.Title:
		return t.Title
	case tags.Artist:
		return t.Artist
	case tags.AlbumArtist:
		return t.AlbumArtist
	case tags.Album:
		return t.Album
	case tags.Year:
		return t.Year
	}
	if t.Number == 0 {
		return ""
	}
	return strconv.Itoa(t.Number)
}

func FileName(s catalog.Song) string { return fmt.Sprintf("%02d - %s", s.Number, echo.Clean(s.Title)) }

func (p Plan) keep(l *Line) {
	l.Tags = map[tags.Field]string{}
	var notes []string
	for f, v := range p.wanted(l.Song, l.File) {
		if current(l.File, f) != v {
			l.Tags[f] = v
		}
	}
	if _, ok := l.Tags[tags.Number]; ok {
		from := "had no number"
		if l.File.Number > 0 {
			from = fmt.Sprintf("was %d", l.File.Number)
		}
		notes = append(notes, from)
	}
	if _, ok := l.Tags[tags.Title]; ok {
		notes = append(notes, "title")
	}
	for _, f := range []tags.Field{tags.Artist, tags.AlbumArtist, tags.Album, tags.Year} {
		if _, ok := l.Tags[f]; ok {
			notes = append(notes, string(f))
		}
	}
	if base := strings.TrimSuffix(filepath.Base(l.File.Path), filepath.Ext(l.File.Path)); base != FileName(l.Song) {
		l.Name = FileName(l.Song)
		if len(notes) == 0 {
			notes = append(notes, "file name")
		}
	}
	if l.File.Lyrics == "" {
		l.Find = true
		notes = append(notes, "look for lyrics")
	}
	l.Note = "ok"
	if len(notes) > 0 {
		l.Note = strings.Join(notes, ", ")
	}
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (p Plan) together(t library.Track) map[tags.Field]string {
	out := map[tags.Field]string{}
	if t.Album != p.Edition.Title {
		out[tags.Album] = p.Edition.Title
	}
	if t.AlbumArtist != p.Edition.Artist {
		out[tags.AlbumArtist] = p.Edition.Artist
	}
	return out
}
