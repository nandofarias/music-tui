package repair

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nandofarias/music-tui/internal/catalog"
)

type candidate struct {
	id, channel, title string
	length             time.Duration
}

var other = regexp.MustCompile(`(?i)\b(live|cover|karaoke|instrumental|slowed|sped|reverb|nightcore|8d|remix|reaction|tutorial|piano|acoustic|loop|demo)\b`)

func pick(artist string, s catalog.Song, list []candidate) (candidate, bool) {
	who := catalog.Fold(artist)
	var good []candidate
	for _, c := range list {
		off := gap(c.length, s.Duration)
		ours := strings.Contains(catalog.Fold(c.channel), who) || strings.Contains(catalog.Fold(c.title), who)
		if off > tight || !ours || !catalog.SameTitle(c.title, s.Title, artist) {
			continue
		}
		if other.MatchString(c.title) && !other.MatchString(s.Title) {
			continue
		}
		good = append(good, c)
	}
	if len(good) == 0 {
		return candidate{}, false
	}
	rank := func(c candidate) int {
		switch {
		case strings.HasSuffix(c.channel, " - Topic"):
			return 0
		case strings.Contains(catalog.Fold(c.channel), who):
			return 1
		}
		return 2
	}
	return slices.MinFunc(good, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(gap(a.length, s.Duration), gap(b.length, s.Duration)))
	}), true
}

func parse(out string) []candidate {
	var list []candidate
	for _, l := range strings.Split(out, "\n") {
		f := strings.SplitN(l, "\t", 4)
		if len(f) != 4 {
			continue
		}
		secs, err := strconv.ParseFloat(f[1], 64)
		if err != nil {
			continue
		}
		list = append(list, candidate{id: f[0], length: time.Duration(secs * float64(time.Second)), channel: f[2], title: f[3]})
	}
	return list
}

func YouTube(bin string) func(context.Context, string, catalog.Song, string) (string, error) {
	return func(ctx context.Context, artist string, s catalog.Song, dir string) (string, error) {
		if _, err := exec.LookPath(bin); err != nil {
			return "", fmt.Errorf("%s is not installed", bin)
		}
		var found candidate
		ok := false
		for _, extra := range []string{"", " topic", " official audio"} {
			q := "ytsearch15:" + artist + " " + catalog.Core(s.Title, artist) + extra
			out, err := exec.CommandContext(ctx, bin, "--flat-playlist", "--no-warnings", "--print", "%(id)s\t%(duration)s\t%(channel)s\t%(title)s", "--", q).Output()
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if err != nil && len(out) == 0 {
				return "", errors.New("the YouTube search failed")
			}
			if found, ok = pick(artist, s, parse(string(out))); ok {
				break
			}
		}
		if !ok {
			return "", fmt.Errorf("no download is %s long with this title", clock(s.Duration))
		}
		cmd := exec.CommandContext(ctx, bin, "--no-playlist", "--no-warnings", "--extract-audio", "--audio-format", "flac", "--audio-quality", "0", "--embed-thumbnail",
			"--output", filepath.Join(dir, "song.%(ext)s"), "--", "https://www.youtube.com/watch?v="+found.id)
		if out, err := cmd.CombinedOutput(); err != nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			return "", fmt.Errorf("download failed: %s", lines[len(lines)-1])
		}
		return filepath.Join(dir, "song.flac"), nil
	}
}
