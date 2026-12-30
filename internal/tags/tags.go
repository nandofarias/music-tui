package tags

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Field string

const (
	Title       Field = "title"
	Artist      Field = "artist"
	AlbumArtist Field = "album artist"
	Album       Field = "album"
	Year        Field = "year"
	Number      Field = "track"
)

var order = []Field{Title, Artist, AlbumArtist, Album, Year, Number}

var flacNames = map[Field]string{Title: "TITLE", Artist: "ARTIST", AlbumArtist: "ALBUMARTIST", Album: "ALBUM", Year: "DATE", Number: "TRACKNUMBER"}

var ffmpegNames = map[Field]string{Title: "title", Artist: "artist", AlbumArtist: "album_artist", Album: "album", Year: "date", Number: "track"}

func Write(path string, change map[Field]string) error {
	if len(change) == 0 {
		return nil
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac":
		return writeFlac(path, change)
	case ".mp3", ".m4a":
		return writeFfmpeg(path, change)
	}
	return fmt.Errorf("cannot edit tags of %s", filepath.Base(path))
}

func writeFlac(path string, change map[Field]string) error {
	var args []string
	for _, f := range order {
		v, ok := change[f]
		if !ok {
			continue
		}
		args = append(args, "--remove-tag="+flacNames[f])
		if f == AlbumArtist {
			args = append(args, "--remove-tag=ALBUM_ARTIST")
		}
		if v != "" {
			args = append(args, "--set-tag="+flacNames[f]+"="+v)
		}
	}
	return run("metaflac", append(args, "--", path)...)
}

func writeFfmpeg(path string, change map[Field]string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), ".music-tui-"+filepath.Base(path))
	defer os.Remove(tmp)
	args := []string{"-v", "error", "-y", "-i", path, "-map", "0", "-c", "copy"}
	for _, f := range order {
		if v, ok := change[f]; ok {
			args = append(args, "-metadata", ffmpegNames[f]+"="+v)
		}
	}
	if err := run("ffmpeg", append(args, tmp)...); err != nil {
		return err
	}
	if err := os.Chmod(tmp, info.Mode()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err == nil {
		return nil
	}
	if text := strings.TrimSpace(string(out)); text != "" {
		lines := strings.Split(text, "\n")
		return fmt.Errorf("%s: %s", name, lines[len(lines)-1])
	}
	return fmt.Errorf("%s: %w", name, err)
}
