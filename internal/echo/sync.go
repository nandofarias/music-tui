package echo

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nandofarias/music-tui/internal/library"
)

const reserve = 16 << 20

type Progress struct {
	Done  int64
	Total int64
	File  string
	Step  string
}

type file struct {
	from, to string
	size     int64
}

var (
	ErrNotMounted = errors.New("the Echo Mini is not connected")
	ErrExists     = errors.New("already on the Echo Mini, sync again to replace it")
)

func plan(a library.Album) ([]file, int64) {
	var files []file
	var total int64
	used := map[string]bool{}
	for i, t := range a.Tracks {
		number := t.Number
		if number == 0 {
			number = i + 1
		}
		base := fmt.Sprintf("%02d - %s", number, Clean(t.Name()))
		name := base
		for n := 2; used[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s (%d)", base, n)
		}
		used[strings.ToLower(name)] = true
		files = append(files, file{from: t.Path, to: name + "." + t.Format, size: t.Size})
		total += t.Size
		if t.Lyrics != "" {
			if info, err := os.Stat(t.Lyrics); err == nil {
				files = append(files, file{from: t.Lyrics, to: name + ".lrc", size: info.Size()})
				total += info.Size()
			}
		}
	}
	return files, total
}

func Recover(mount string) error {
	entries, err := os.ReadDir(mount)
	if err != nil {
		return err
	}
	for _, e := range entries {
		path := filepath.Join(mount, e.Name())
		if strings.HasPrefix(e.Name(), newPrefix) {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		}
		if name, ok := strings.CutPrefix(e.Name(), oldPrefix); ok {
			back := filepath.Join(mount, name)
			if Mounted(back) {
				if err := os.RemoveAll(path); err != nil {
					return err
				}
			} else if err := os.Rename(path, back); err != nil {
				return err
			}
		}
	}
	return nil
}

func Sync(ctx context.Context, mount string, a library.Album, replace bool, report func(Progress)) error {
	if !Mounted(mount) {
		return ErrNotMounted
	}
	if err := Recover(mount); err != nil {
		return err
	}
	dev, err := Scan(mount)
	if err != nil {
		return err
	}
	if old, ok := dev.Find(a); ok && !replace {
		return fmt.Errorf("%w: %s", ErrExists, old.Name)
	}
	files, total := plan(a)
	if len(files) == 0 {
		return errors.New("the album has no tracks")
	}
	if need := total + reserve; dev.Free < need {
		return fmt.Errorf("not enough space: needs %s, %s free", Bytes(need), Bytes(dev.Free))
	}
	name := FolderName(a)
	tmp := filepath.Join(mount, newPrefix+name)
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	if err := fill(ctx, tmp, files, total, report); err != nil {
		os.RemoveAll(tmp)
		if !Mounted(mount) {
			return errors.New("the Echo Mini was disconnected; the old copy is untouched")
		}
		return err
	}
	return swap(mount, dev, a, tmp, name)
}

func fill(ctx context.Context, dir string, files []file, total int64, report func(Progress)) error {
	p := Progress{Total: total * 2}
	for _, f := range files {
		p.File = f.to
		step := func(name string) func(int64) {
			return func(n int64) {
				p.Step = name
				p.Done += n
				report(p)
			}
		}
		to := filepath.Join(dir, f.to)
		want, err := copyFile(ctx, f.from, to, step("copying"))
		if err != nil {
			return fmt.Errorf("copy %s: %w", f.to, err)
		}
		got, err := hashFile(ctx, to, step("checking"))
		if err != nil {
			return fmt.Errorf("check %s: %w", f.to, err)
		}
		if got != want {
			return fmt.Errorf("%s does not match after the copy", f.to)
		}
	}
	return dropShadows(dir)
}

func dropShadows(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "._") {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func swap(mount string, dev Device, a library.Album, tmp, name string) error {
	final := filepath.Join(mount, name)
	old, replaces := dev.Find(a)
	if !replaces && Mounted(final) {
		return fmt.Errorf("%s is already there with other music", name)
	}
	aside := ""
	if replaces {
		if !inside(mount, old.Path) {
			return fmt.Errorf("refusing to replace %s", old.Path)
		}
		aside = filepath.Join(mount, oldPrefix+old.Name)
		if err := os.Rename(old.Path, aside); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	defer func() {
		for _, n := range []string{filepath.Base(tmp), name, oldPrefix + old.Name} {
			os.Remove(filepath.Join(mount, "._"+n))
		}
	}()
	if err := os.Rename(tmp, final); err != nil {
		if aside != "" {
			return errors.Join(err, os.Rename(aside, old.Path))
		}
		return err
	}
	if aside != "" {
		return os.RemoveAll(aside)
	}
	return nil
}

func Delete(mount string, f Folder) error {
	if !Mounted(mount) {
		return ErrNotMounted
	}
	if !inside(mount, f.Path) {
		return fmt.Errorf("refusing to delete %s", f.Path)
	}
	if f.Loose {
		lrc := strings.TrimSuffix(f.Path, filepath.Ext(f.Path)) + ".lrc"
		if err := os.Remove(lrc); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.RemoveAll(f.Path)
}

type counter struct {
	ctx context.Context
	r   io.Reader
	add func(int64)
}

func (c counter) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(b)
	c.add(int64(n))
	return n, err
}

func copyFile(ctx context.Context, from, to string, add func(int64)) ([32]byte, error) {
	var sum [32]byte
	in, err := os.Open(from)
	if err != nil {
		return sum, err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return sum, err
	}
	h := sha256.New()
	_, err = io.CopyBuffer(struct{ io.Writer }{io.MultiWriter(out, h)}, counter{ctx, in, add}, make([]byte, 1<<20))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	copy(sum[:], h.Sum(nil))
	return sum, err
}

func hashFile(ctx context.Context, path string, add func(int64)) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	uncached(f)
	h := sha256.New()
	_, err = io.CopyBuffer(struct{ io.Writer }{h}, counter{ctx, f, add}, make([]byte, 1<<20))
	copy(sum[:], h.Sum(nil))
	return sum, err
}

func Bytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n>>10)
}
