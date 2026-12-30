package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestConfigDefaultsAndOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	c, err := LoadConfig(path, "/home/me")
	if err != nil || c.Library != "/home/me/Music/Downloads" || c.Echo != "/Volumes/ECHO MINI" {
		t.Fatalf("got %+v, %v", c, err)
	}
	os.WriteFile(path, []byte("library = \"~/songs\"\n"), 0o644)
	c, err = LoadConfig(path, "/home/me")
	if err != nil || c.Library != "/home/me/songs" || c.MusicDL != "music-dl" {
		t.Fatalf("got %+v, %v", c, err)
	}
	os.WriteFile(path, []byte("library = ["), 0o644)
	if _, err = LoadConfig(path, "/home/me"); err == nil {
		t.Fatal("want an error")
	}
}

func TestStateRoundTripAndBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "state.json")
	want := State{Queue: []string{"/a"}, Position: time.Second, Volume: 40}
	if err := SaveState(path, want); err != nil {
		t.Fatal(err)
	}
	if got := LoadState(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	os.WriteFile(path, []byte("{"), 0o644)
	if got := LoadState(path); got.Volume != 100 || len(got.Queue) != 0 {
		t.Fatalf("got %+v", got)
	}
}
