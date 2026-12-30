package repair

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/tags"
)

type Tools struct {
	Trash  func(paths ...string) error
	Fetch  func(ctx context.Context, artist string, s catalog.Song, dir string) (string, error)
	Lyrics func(ctx context.Context, artist, title string, length time.Duration) (string, error)
}

type Result struct {
	Fixed      int
	Downloaded int
	Trashed    int
	Lyrics     int
	Problems   []string
	Moved      map[string]string
	Gone       map[string]bool
	Stopped    bool
}

const stage = ".music-tui-fix"

type job struct {
	line Line
	path string
	song catalog.Song
}

func Apply(ctx context.Context, p Plan, t Tools, report func(string)) Result {
	r := Result{Moved: map[string]string{}, Gone: map[string]bool{}}
	bad := func(what string, err error) { r.Problems = append(r.Problems, what+": "+err.Error()) }
	dir := p.Album.Dir
	tmp := filepath.Join(dir, stage)
	if err := os.RemoveAll(tmp); err != nil {
		bad("clean up", err)
		return r
	}
	defer os.RemoveAll(tmp)

	fresh := p.fetch(ctx, t, tmp, report, bad)

	var trash []Line
	for _, l := range p.Lines {
		if l.On && (l.Kind == Extra || (l.Kind == Wrong && fresh[l.Song.Number] != "")) {
			trash = append(trash, l)
		}
	}
	stuck := map[int]bool{}
	for _, l := range trash {
		report("moving " + l.File.Name() + " to the Trash")
		if err := throw(t.Trash, l.File); err != nil {
			bad(l.File.Name(), err)
			stuck[l.Song.Number] = l.Kind == Wrong
			continue
		}
		r.Trashed++
		r.Gone[l.File.Path] = true
	}

	var ready []job
	for _, l := range p.Lines {
		switch {
		case !l.On || l.Kind == Extra:
		case l.Kind == Keep:
			report("tagging " + l.Song.Title)
			if err := tags.Write(l.File.Path, l.Tags); err != nil {
				bad(l.Song.Title, err)
				continue
			}
			ready = append(ready, job{l, l.File.Path, l.Song})
		case fresh[l.Song.Number] != "" && !stuck[l.Song.Number]:
			if err := tags.Write(fresh[l.Song.Number], p.wanted(l.Song, library.Track{})); err != nil {
				bad(l.Song.Title, err)
				continue
			}
			ready = append(ready, job{l, fresh[l.Song.Number], l.Song})
		}
	}

	if len(ready) > 0 {
		done := map[string]bool{}
		for _, j := range ready {
			done[j.path] = true
		}
		for _, l := range p.Lines {
			if l.File.Path == "" || done[l.File.Path] || r.Gone[l.File.Path] {
				continue
			}
			if err := tags.Write(l.File.Path, p.together(l.File)); err != nil {
				bad(l.File.Name(), err)
			}
		}
	}

	var moves []move
	for _, j := range ready {
		ext := filepath.Ext(j.path)
		to := filepath.Join(dir, FileName(j.song))
		if j.line.Kind == Keep && j.line.Name == "" {
			continue
		}
		moves = append(moves, move{j.path, to + ext})
		if j.line.Kind == Keep && j.line.File.Lyrics != "" {
			moves = append(moves, move{j.line.File.Lyrics, to + ".lrc"})
		}
	}
	report("putting the files in order")
	where, err := reorder(moves)
	if err != nil {
		bad("rename", err)
	}

	for _, j := range ready {
		path := j.path
		if to, ok := where[path]; ok {
			path = to
		}
		if j.line.Kind == Keep {
			if path != j.path {
				r.Moved[j.path] = path
			}
			if len(j.line.Tags) > 0 || j.line.Name != "" {
				r.Fixed++
			}
		} else if filepath.Dir(path) == dir {
			r.Downloaded++
		} else {
			continue
		}
		if j.line.Kind == Keep && !j.line.Find || ctx.Err() != nil {
			continue
		}
		report("looking for lyrics of " + j.song.Title)
		text, err := t.Lyrics(ctx, p.Edition.Artist, j.song.Title, library.Read(path).Duration)
		if err != nil && ctx.Err() == nil {
			bad("lyrics of "+j.song.Title, err)
		}
		if text != "" {
			if err := create(strings.TrimSuffix(path, filepath.Ext(path))+".lrc", text); err != nil {
				bad("lyrics of "+j.song.Title, err)
				continue
			}
			r.Lyrics++
		}
	}
	r.Stopped = ctx.Err() != nil
	return r
}

func (p Plan) fetch(ctx context.Context, t Tools, tmp string, report func(string), bad func(string, error)) map[int]string {
	fresh := map[int]string{}
	var need []Line
	for _, l := range p.Lines {
		if l.On && (l.Kind == Missing || l.Kind == Wrong) {
			need = append(need, l)
		}
	}
	for i, l := range need {
		if ctx.Err() != nil {
			break
		}
		report(fmt.Sprintf("downloading %s (%d of %d)", l.Song.Title, i+1, len(need)))
		dir := filepath.Join(tmp, fmt.Sprint(l.Song.Number))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			bad(l.Song.Title, err)
			continue
		}
		path, err := t.Fetch(ctx, p.Edition.Artist, l.Song, dir)
		if err == nil {
			err = p.verify(ctx, path, l.Song)
		}
		if err != nil {
			if ctx.Err() == nil {
				bad(l.Song.Title, err)
			}
			continue
		}
		fresh[l.Song.Number] = path
	}
	return fresh
}

func (p Plan) verify(ctx context.Context, path string, s catalog.Song) error {
	got := library.Read(path)
	if gap(got.Duration, s.Duration) > tight {
		return fmt.Errorf("the download is %s long, not %s", clock(got.Duration), clock(s.Duration))
	}
	if out, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", path, "-map", "0:a", "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
		return errors.New("the download is damaged")
	}
	if strings.EqualFold(filepath.Ext(path), ".flac") {
		for _, l := range p.Lines {
			if l.Kind == Keep && l.File.Cover {
				return cover(path, library.Picture(l.File.Path))
			}
		}
	}
	return nil
}

func cover(path string, picture []byte) error {
	if len(picture) == 0 {
		return nil
	}
	img := filepath.Join(filepath.Dir(path), "cover")
	if err := os.WriteFile(img, picture, 0o644); err != nil {
		return err
	}
	exec.Command("metaflac", "--remove", "--block-type=PICTURE", path).Run()
	if out, err := exec.Command("metaflac", "--import-picture-from="+img, path).CombinedOutput(); err != nil {
		return fmt.Errorf("cover: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func throw(trash func(...string) error, t library.Track) error {
	paths := []string{t.Path}
	if t.Lyrics != "" {
		paths = append(paths, t.Lyrics)
	}
	if err := trash(paths...); err != nil {
		return err
	}
	if _, err := os.Lstat(t.Path); !os.IsNotExist(err) {
		return errors.New("it is still there")
	}
	return nil
}

func create(path, text string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

type move struct{ from, to string }

func free(from, to string) bool {
	a, err := os.Lstat(to)
	if err != nil {
		return os.IsNotExist(err)
	}
	b, err := os.Lstat(from)
	return err == nil && os.SameFile(a, b)
}

func reorder(moves []move) (map[string]string, error) {
	where := map[string]string{}
	at := map[string]string{}
	var left []move
	for _, m := range moves {
		at[m.from] = m.from
		left = append(left, m)
	}
	place := func(m move, to string) error {
		if err := os.Rename(at[m.from], to); err != nil {
			return err
		}
		at[m.from] = to
		where[m.from] = to
		return nil
	}
	var problems []error
	aside := false
	for len(left) > 0 {
		var next []move
		for _, m := range left {
			if !free(at[m.from], m.to) {
				next = append(next, m)
				continue
			}
			if err := place(m, m.to); err != nil {
				problems = append(problems, err)
			}
		}
		if len(next) == len(left) {
			if aside {
				for _, m := range next {
					problems = append(problems, fmt.Errorf("%s is taken", filepath.Base(m.to)))
					if free(at[m.from], m.from) {
						if err := place(m, m.from); err != nil {
							problems = append(problems, err)
						}
					}
				}
				break
			}
			aside = true
			for _, m := range next {
				if err := place(m, sideways(m.from)); err != nil {
					problems = append(problems, err)
				}
			}
		}
		left = next
	}
	return where, errors.Join(problems...)
}

func sideways(path string) string {
	ext := filepath.Ext(path)
	for n := 1; ; n++ {
		to := fmt.Sprintf("%s (moving %d)%s", strings.TrimSuffix(path, ext), n, ext)
		if _, err := os.Lstat(to); os.IsNotExist(err) {
			return to
		}
	}
}
