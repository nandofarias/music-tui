package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	Library string `toml:"library"`
	Echo    string `toml:"echo"`
	MusicDL string `toml:"music_dl"`
	Images  string `toml:"images"`
}

type State struct {
	Queue    []string      `json:"queue"`
	Index    int           `json:"index"`
	Position time.Duration `json:"position"`
	Volume   int           `json:"volume"`
}

type Paths struct {
	Config string
	State  string
}

func DefaultPaths(getenv func(string) string) Paths {
	if home := getenv("MUSIC_TUI_HOME"); home != "" {
		return Paths{Config: filepath.Join(home, "config.toml"), State: filepath.Join(home, "state.json")}
	}
	home := getenv("HOME")
	return Paths{
		Config: filepath.Join(home, ".config", "music-tui", "config.toml"),
		State:  filepath.Join(home, ".local", "share", "music-tui", "state.json"),
	}
}

func LoadConfig(path, home string) (Config, error) {
	c := Config{Library: "~/Music/Downloads", Echo: "/Volumes/ECHO MINI", MusicDL: "music-dl", Images: "auto"}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c, err
	}
	if err == nil {
		if err := toml.Unmarshal(b, &c); err != nil {
			return c, err
		}
	}
	c.Library = expand(c.Library, home)
	c.Echo = expand(c.Echo, home)
	c.MusicDL = expand(c.MusicDL, home)
	return c, nil
}

func expand(path, home string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[1:])
	}
	return path
}

func LoadState(path string) State {
	s := State{Volume: 100}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &s) != nil {
			return State{Volume: 100}
		}
	}
	return s
}

func SaveState(path string, s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
