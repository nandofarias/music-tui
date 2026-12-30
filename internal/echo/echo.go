package echo

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/nandofarias/music-tui/internal/library"
)

type Status int

const (
	Missing Status = iota
	Changed
	Synced
)

type Folder struct {
	Name   string
	Path   string
	Artist string
	Album  string
	Loose  bool
	Tracks []library.Track
	Size   int64
}

type Device struct {
	Mount   string
	Mounted bool
	Free    int64
	Total   int64
	Folders []Folder
}

const (
	newPrefix = ".music-tui-new-"
	oldPrefix = ".music-tui-old-"
)

func Mounted(mount string) bool {
	info, err := os.Stat(mount)
	return err == nil && info.IsDir()
}

func space(mount string) (free, total int64) {
	var s unix.Statfs_t
	if unix.Statfs(mount, &s) != nil {
		return 0, 0
	}
	return int64(s.Bavail) * int64(s.Bsize), int64(s.Blocks) * int64(s.Bsize)
}

func Scan(mount string) (Device, error) {
	d := Device{Mount: mount, Mounted: Mounted(mount)}
	if !d.Mounted {
		return d, nil
	}
	d.Free, d.Total = space(mount)
	entries, err := os.ReadDir(mount)
	if err != nil {
		return d, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(mount, e.Name())
		if !e.IsDir() {
			if library.Supported(path) {
				t := library.Read(path)
				d.Folders = append(d.Folders, Folder{Name: e.Name(), Path: path, Artist: t.Artist, Album: t.Name(), Loose: true, Tracks: []library.Track{t}, Size: t.Size})
			}
			continue
		}
		tracks, err := library.Scan(path)
		if err != nil || len(tracks) == 0 {
			continue
		}
		a := slices.MaxFunc(library.Albums(mount, tracks), func(a, b library.Album) int {
			return cmp.Compare(len(a.Tracks), len(b.Tracks))
		})
		f := Folder{Name: e.Name(), Path: path, Artist: a.Artist, Album: a.Name, Tracks: tracks}
		for _, t := range tracks {
			f.Size += t.Size
		}
		d.Folders = append(d.Folders, f)
	}
	slices.SortFunc(d.Folders, func(a, b Folder) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return d, nil
}

func (d Device) Find(a library.Album) (Folder, bool) {
	for _, f := range d.Folders {
		if !f.Loose && strings.EqualFold(f.Artist, a.Artist) && strings.EqualFold(f.Album, a.Name) {
			return f, true
		}
	}
	for _, f := range d.Folders {
		if !f.Loose && strings.EqualFold(f.Name, FolderName(a)) {
			return f, true
		}
	}
	return Folder{}, false
}

type print struct {
	size                      int64
	title, artist, album, who string
	number                    int
	lyrics                    bool
}

func fingerprint(t library.Track) print {
	return print{t.Size, t.Title, t.Artist, t.Album, t.AlbumArtist, t.Number, t.Lyrics != ""}
}

func (d Device) Compare(a library.Album) (Status, int) {
	f, ok := d.Find(a)
	if !ok {
		return Missing, len(a.Tracks)
	}
	left := map[print]int{}
	for _, t := range f.Tracks {
		left[fingerprint(t)]++
	}
	differ := 0
	for _, t := range a.Tracks {
		if p := fingerprint(t); left[p] > 0 {
			left[p]--
		} else {
			differ++
		}
	}
	if differ > 0 {
		return Changed, differ
	}
	return Synced, 0
}

func (d Device) Extra(a library.Album) int {
	f, ok := d.Find(a)
	if !ok {
		return 0
	}
	extra := 0
	for _, t := range f.Tracks {
		known := slices.ContainsFunc(a.Tracks, func(o library.Track) bool {
			return strings.EqualFold(o.Name(), t.Name()) || (o.Number != 0 && o.Number == t.Number)
		})
		if !known {
			extra++
		}
	}
	return extra
}

var forbidden = strings.NewReplacer(": ", " - ", "/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "'", "<", "", ">", "", "|", "-")

func Clean(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, forbidden.Replace(name))
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	return cmp.Or(strings.TrimLeft(name, "."), "Unknown")
}

func FolderName(a library.Album) string { return Clean(a.Artist + " - " + a.Name) }

func inside(mount, path string) bool {
	rel, err := filepath.Rel(mount, path)
	return err == nil && rel != "." && !strings.Contains(rel, string(filepath.Separator)) && !strings.HasPrefix(rel, "..")
}
