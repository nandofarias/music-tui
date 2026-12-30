package player

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nandofarias/music-tui/internal/audiotest"
)

func start(t *testing.T) *Player {
	t.Helper()
	audiotest.Need(t, "mpv")
	p := New(Mpv("--ao=null"))
	t.Cleanup(p.Close)
	return p
}

func wait(t *testing.T, p *Player, what string, ok func(State) bool) State {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		if s := p.State(); ok(s) {
			return s
		}
		select {
		case <-p.Changes():
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatalf("no %s: %+v", what, p.State())
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func files(t *testing.T, seconds ...string) []string {
	dir := t.TempDir()
	var out []string
	for i, s := range seconds {
		out = append(out, audiotest.Tone(t, filepath.Join(dir, string(rune('a'+i))+".flac"), s, nil))
	}
	return out
}

func TestPlaysTheQueueFromTheMiddleToTheEnd(t *testing.T) {
	p := start(t)
	must(t, p.Load(files(t, "1", "1", "1"), 1, 0))
	if s := p.State(); s.Index != 1 || !s.Playing {
		t.Fatalf("state %+v", s)
	}
	wait(t, p, "next track", func(s State) bool { return s.Index == 2 })
	s := wait(t, p, "end", func(s State) bool { return !s.Playing })
	if s.Err != "" || s.Index != -1 {
		t.Fatalf("state %+v", s)
	}
}

func TestControls(t *testing.T) {
	p := start(t)
	paths := files(t, "60", "60", "60")
	must(t, p.SetVolume(30))
	must(t, p.Load(paths, 0, 20*time.Second))
	wait(t, p, "resume position", func(s State) bool { return s.Position > 20*time.Second && s.Duration == time.Minute })
	must(t, p.Seek(10*time.Second))
	wait(t, p, "seek", func(s State) bool { return s.Position >= 30*time.Second })
	must(t, p.Pause(true))
	wait(t, p, "pause", func(s State) bool { return s.Paused })
	time.Sleep(1100 * time.Millisecond)
	must(t, p.Jump(2))
	must(t, p.Pause(false))
	wait(t, p, "jump from the start", func(s State) bool { return s.Index == 2 && s.Position > 0 && s.Position < 10*time.Second })
	must(t, p.Move(2, 0))
	wait(t, p, "move", func(s State) bool { return s.Index == 0 })
	must(t, p.Move(0, 1))
	wait(t, p, "move down", func(s State) bool { return s.Index == 1 })
	must(t, p.Remove(0))
	wait(t, p, "remove", func(s State) bool { return s.Index == 0 })
	must(t, p.Stop())
	wait(t, p, "stop", func(s State) bool { return !s.Playing })
	must(t, p.Load(paths, 2, 0))
	wait(t, p, "play again", func(s State) bool { return s.Playing && s.Index == 2 })
}

func TestAMissingFileIsReportedAndSkipped(t *testing.T) {
	p := start(t)
	must(t, p.Load([]string{"/nope.flac", files(t, "30")[0]}, 0, 0))
	wait(t, p, "error and next", func(s State) bool { return s.Err != "" && s.Index == 1 && s.Playing })
}

func TestMpvQuitsWithTheAppAndStartsAgain(t *testing.T) {
	p := start(t)
	paths := files(t, "60")
	must(t, p.Load(paths, 0, 0))
	p.Close()
	wait(t, p, "closed", func(s State) bool { return !s.Playing && s.Index == -1 })
	must(t, p.Load(paths, 0, 0))
	wait(t, p, "restart", func(s State) bool { return s.Position > 0 })
}

func TestAMissingMpvSaysHowToInstallIt(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := exec.LookPath("mpv"); err == nil {
		t.Skip("mpv is still on PATH")
	}
	if err := New(Mpv()).Load([]string{"/a"}, 0, 0); err == nil || err.Error() != "mpv is not installed: brew install mpv" {
		t.Fatalf("err %v", err)
	}
}
