package repair

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nandofarias/music-tui/internal/audiotest"
	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/library"
)

func song(n int, title string, secs int) catalog.Song {
	return catalog.Song{Number: n, Title: title, Artist: "Olivia", Duration: time.Duration(secs) * time.Second}
}

func file(n int, title string, secs int) library.Track {
	return library.Track{Path: fmt.Sprintf("/m/a/%02d - %s.flac", n, title), Format: "flac", Number: n, Title: title, Artist: "Olivia", AlbumArtist: "Olivia", Album: "sad", Year: "2026", Lyrics: "x", Duration: time.Duration(secs) * time.Second}
}

func edition(songs ...catalog.Song) catalog.Edition {
	return catalog.Edition{Title: "sad", Artist: "Olivia", Year: "2026", Songs: songs}
}

func kinds(p Plan) string {
	var out []string
	for _, l := range p.Lines {
		mark := "-"
		if l.On {
			mark = "+"
		}
		out = append(out, fmt.Sprintf("%s%s %d<%d", mark, []string{"keep", "missing", "wrong", "extra"}[l.Kind], l.Song.Number, l.File.Number))
	}
	return strings.Join(out, ", ")
}

func TestPlan(t *testing.T) {
	a := library.Album{Dir: "/m/a", Tracks: []library.Track{
		file(1, "drop dead", 225), file(2, "honeybee", 223), file(3, "stupid song (Lyrics)", 210), file(4, "Music Mix 2026", 29380),
		file(5, "less", 260), file(6, "honeybee (Official Video)", 224), file(7, "bonus", 100)}}
	p := Build(a, edition(song(1, "drop dead", 225), song(2, "stupid song", 209), song(3, "honeybee", 223), song(4, "less", 193), song(5, "begged", 217)))
	if got := kinds(p); got != "-keep 1<1, +keep 2<3, +keep 3<2, +wrong 4<5, +missing 5<0, +extra 0<4, -extra 0<6, -extra 0<7" {
		t.Fatalf("got %s", got)
	}
	if l := p.Lines[1]; l.Name != "02 - stupid song" || l.Note != "was 3, title" {
		t.Fatalf("got %+v", l)
	}
	if n := p.Lines[6].Note; n != "extra copy of 3" {
		t.Fatalf("note %q", n)
	}
}

func TestAGuestStaysAndAWrongArtistGoes(t *testing.T) {
	guest, wrong := file(1, "a", 100), file(2, "b", 100)
	guest.Artist, wrong.Artist = "Olivia, Robert Smith", "Top Hits"
	p := Build(library.Album{Tracks: []library.Track{guest, wrong}}, edition(song(1, "a", 100), song(2, "b", 100)))
	if len(p.Lines[0].Tags) != 0 || p.Lines[1].Tags["artist"] != "Olivia" {
		t.Fatalf("got %+v", p.Lines)
	}
}

func TestARewordedTitleMatchesOnlyWithTheSameLength(t *testing.T) {
	s := song(1, "Prime Time of Your Life / Brainwasher / Rollin' and Scratchin' / Alive", 621)
	name := "The Prime Time of Your Life/The Brainwasher/Rollin'/Alive"
	if got := kinds(Build(library.Album{Tracks: []library.Track{file(1, name, 622)}}, edition(s))); got != "+keep 1<1" {
		t.Fatalf("got %s", got)
	}
	if got := kinds(Build(library.Album{Tracks: []library.Track{file(1, name, 640)}}, edition(s))); got != "+missing 1<0, -extra 0<1" {
		t.Fatalf("got %s", got)
	}
}

func TestBestEditionIsTheClosest(t *testing.T) {
	a := library.Album{Tracks: []library.Track{file(1, "a", 100), file(2, "b", 100), file(3, "other", 100)}}
	short, exact, deluxe := edition(song(1, "a", 100)), edition(song(1, "a", 100), song(2, "b", 100)), edition(song(1, "a", 100), song(2, "b", 100), song(3, "c", 1), song(4, "d", 1))
	if got := Best(a, []catalog.Edition{short, deluxe, exact}); len(got[0].Songs) != 2 {
		t.Fatalf("got %d songs", len(got[0].Songs))
	}
	if Related(a, edition(song(1, "x", 1), song(2, "y", 1), song(3, "z", 1))) || !Related(a, exact) {
		t.Fatal("related")
	}
}

func TestPickIsStrict(t *testing.T) {
	s := song(1, "less", 193)
	c := func(id, channel, title string, secs int) candidate {
		return candidate{id, channel, title, time.Duration(secs) * time.Second}
	}
	got, ok := pick("Olivia", s, []candidate{
		c("cover", "Fan", "Olivia - less (cover)", 193), c("live", "Olivia", "less live", 193), c("long", "Olivia", "less", 210), c("other", "Someone", "less", 193),
		c("video", "OliviaVEVO", "Olivia - less (Official Audio)", 193), c("topic", "Olivia - Topic", "less", 194)})
	if !ok || got.id != "topic" {
		t.Fatalf("got %+v, %v", got, ok)
	}
	if _, ok := pick("Olivia", s, []candidate{c("long", "Olivia", "less", 210)}); ok {
		t.Fatal("guessed")
	}
	if l := parse("a\t193.0\tch\tt\tx\nb\tNA\tch\tlive now\n"); len(l) != 1 || l[0].title != "t\tx" {
		t.Fatalf("got %+v", l)
	}
}

type disk struct {
	dir     string
	trashed []string
}

func (d *disk) tools(t *testing.T) Tools {
	return Tools{
		Trash: func(paths ...string) error {
			for _, p := range paths {
				d.trashed = append(d.trashed, filepath.Base(p))
				if err := os.Remove(p); err != nil {
					return err
				}
			}
			return nil
		},
		Fetch: func(_ context.Context, artist string, s catalog.Song, dir string) (string, error) {
			switch s.Title {
			case "none":
				return "", errors.New("not found")
			case "short":
				return audiotest.Tone(t, filepath.Join(dir, "song.flac"), "1", nil), nil
			}
			return audiotest.Tone(t, filepath.Join(dir, "song.flac"), fmt.Sprint(s.Duration.Seconds()), map[string]string{"title": "junk"}), nil
		},
		Lyrics: func(_ context.Context, artist, title string, length time.Duration) (string, error) {
			if title == "two" || title == "five" {
				return "la " + title + "\n", nil
			}
			return "", nil
		},
	}
}

func (d *disk) add(t *testing.T, name, title string, n int, secs string, lyrics bool) {
	p := audiotest.Tone(t, filepath.Join(d.dir, name+".flac"), secs, map[string]string{"title": title, "artist": "Olivia", "album": "sad", "track": fmt.Sprint(n)})
	if lyrics {
		os.WriteFile(filepath.Join(d.dir, name+".lrc"), []byte("words of "+title), 0o644)
	}
	if n == 1 {
		audiotest.AddCover(t, p)
	}
}

func (d *disk) album(t *testing.T) library.Album {
	tracks, err := library.Scan(filepath.Dir(d.dir))
	if err != nil {
		t.Fatal(err)
	}
	return library.Albums(filepath.Dir(d.dir), tracks)[0]
}

func (d *disk) list(t *testing.T) string {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, "|")
}

func TestApplyFixesTheWholeAlbum(t *testing.T) {
	audiotest.Need(t, "metaflac")
	d := &disk{dir: filepath.Join(t.TempDir(), "album")}
	d.add(t, "01 - one", "one", 1, "5", true)
	d.add(t, "02 - three", "three", 2, "7", true)
	d.add(t, "03 - two", "two (Lyrics)", 3, "6", false)
	d.add(t, "04 - four", "four", 4, "30", true)
	d.add(t, "05 - extra", "extra", 5, "3", false)
	d.add(t, "07 - none", "none", 7, "30", false)
	e := edition(song(1, "one", 5), song(2, "two", 6), song(3, "three", 7), song(4, "four", 8), song(5, "five", 9), song(6, "short", 9), song(7, "none", 9))
	p := Build(d.album(t), e)
	p.Lines[slices.IndexFunc(p.Lines, func(l Line) bool { return l.Kind == Extra })].On = true
	r := Apply(context.Background(), p, d.tools(t), func(string) {})
	if got := d.list(t); got != "01 - one.flac|01 - one.lrc|02 - two.flac|02 - two.lrc|03 - three.flac|03 - three.lrc|04 - four.flac|05 - five.flac|05 - five.lrc|07 - none.flac" {
		t.Fatalf("files %s", got)
	}
	if got := strings.Join(d.trashed, "|"); got != "04 - four.flac|04 - four.lrc|05 - extra.flac" {
		t.Fatalf("trashed %s", got)
	}
	if r.Fixed != 3 || r.Downloaded != 2 || r.Trashed != 2 || r.Lyrics != 2 || len(r.Problems) != 2 {
		t.Fatalf("result %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(d.dir, "03 - three.lrc")); string(b) != "words of three" {
		t.Fatalf("lyrics went astray: %q", b)
	}
	if r.Moved[filepath.Join(d.dir, "02 - three.flac")] != filepath.Join(d.dir, "03 - three.flac") {
		t.Fatalf("moved %v", r.Moved)
	}
	after := d.album(t)
	for _, tr := range after.Tracks[:5] {
		if tr.AlbumArtist != "Olivia" || tr.Album != "sad" || tr.Year != "2026" || tr.Artist != "Olivia" {
			t.Fatalf("tags %+v", tr)
		}
	}
	if f := after.Tracks[4]; f.Title != "five" || f.Number != 5 || !f.Cover {
		t.Fatalf("download %+v", f)
	}
	again := Build(after, edition(e.Songs[:5]...))
	for _, l := range again.Lines[:5] {
		if len(l.Tags) > 0 || l.Name != "" || l.Kind != Keep {
			t.Fatalf("a second run would change %+v", l)
		}
	}
}

func TestNothingIsLostWhenTheTrashOrTheNetworkFails(t *testing.T) {
	audiotest.Need(t, "metaflac")
	d := &disk{dir: filepath.Join(t.TempDir(), "album")}
	d.add(t, "01 - one", "one", 1, "30", false)
	p := Build(d.album(t), edition(song(1, "one", 5)))
	tools := d.tools(t)
	tools.Trash = func(...string) error { return errors.New("no permission") }
	r := Apply(context.Background(), p, tools, func(string) {})
	if d.list(t) != "01 - one.flac" || r.Downloaded != 0 || len(r.Problems) != 1 {
		t.Fatalf("files %s, result %+v", d.list(t), r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r = Apply(ctx, p, d.tools(t), func(string) {}); !r.Stopped || len(d.trashed) != 0 || d.list(t) != "01 - one.flac" {
		t.Fatalf("files %s, result %+v", d.list(t), r)
	}
}

func TestReorderSwapsAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	for _, n := range []string{"a", "b", "c", "taken", "Case"} {
		os.WriteFile(at(n), []byte(n), 0o644)
	}
	_, err := reorder([]move{{at("a"), at("b")}, {at("b"), at("a")}, {at("c"), at("taken")}, {at("Case"), at("case")}})
	if err == nil {
		t.Fatal("want an error for the taken name")
	}
	for name, want := range map[string]string{"a": "b", "b": "a", "c": "c", "taken": "taken", "case": "Case"} {
		if b, _ := os.ReadFile(at(name)); string(b) != want {
			t.Fatalf("%s holds %q", name, b)
		}
	}
}
