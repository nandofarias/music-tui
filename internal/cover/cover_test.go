package cover

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/nandofarias/music-tui/internal/audiotest"
)

func TestBothRenderingsFillTheirCells(t *testing.T) {
	img, err := Decode(audiotest.JPEG(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, lines := range map[string][]string{"blocks": Blocks(img, 20, 10), "placeholders": Placeholders(0x123456, 20, 10)} {
		if len(lines) != 10 {
			t.Fatalf("%s: %d lines", name, len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) != 20 {
				t.Fatalf("%s: width %d", name, ansi.StringWidth(l))
			}
		}
	}
}

func TestUploadIsChunkedAndWrappedForTmux(t *testing.T) {
	img, _ := Decode(audiotest.JPEG(t))
	plain, err := Upload(img, 7, 20, 10, false)
	if err != nil || !strings.HasPrefix(plain, "\x1b_Gf=100,a=T,U=1,i=7,c=20,r=10,q=2,m=") || !strings.Contains(plain, "m=0;") {
		t.Fatalf("got %.80q, %v", plain, err)
	}
	wrapped, _ := Upload(img, 7, 20, 10, true)
	if !strings.HasPrefix(wrapped, "\x1bPtmux;\x1b\x1b_G") || !strings.HasSuffix(wrapped, "\x1b\x1b\\\x1b\\") {
		t.Fatalf("got %.80q", wrapped)
	}
}

func TestFitKeepsACoverSquareInAnyCell(t *testing.T) {
	for _, c := range []struct{ cols, rows, width, height, w, h int }{
		{100, 50, 1000, 1000, 40, 20}, {137, 55, 2466, 2695, 40, 15}, {100, 50, 0, 0, 40, 20}, {100, 50, 1000, 20000, 40, 20},
	} {
		if w, h := Fit(40, 30, ratio(c.cols, c.rows, c.width, c.height)); w != c.w || h != c.h {
			t.Fatalf("%+v: got %dx%d", c, w, h)
		}
	}
	for out, want := range map[string][2]int{"18 49\n": {18, 49}, " \n": {0, 0}, "": {0, 0}} {
		if w, h := tmuxCell(out); w != want[0] || h != want[1] {
			t.Fatalf("%q: got %dx%d", out, w, h)
		}
	}
	if w, h := Fit(40, 10, 2.5); w != 25 || h != 10 {
		t.Fatalf("got %dx%d", w, h)
	}
}

func TestDecodeRejectsJunk(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("junk")} {
		if _, err := Decode(b); err == nil {
			t.Fatal("want an error")
		}
	}
}

func TestDetect(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	tmux := func(client, pass string) func(...string) string {
		return func(a ...string) string {
			if a[0] == "display-message" {
				return client
			}
			return pass
		}
	}
	for name, c := range map[string]struct {
		got, want Mode
	}{
		"ghostty":        {detect("auto", env(map[string]string{"TERM": "xterm-ghostty"}), nil), Mode{Images: true}},
		"plain terminal": {detect("auto", env(map[string]string{"TERM": "xterm-256color"}), nil), Mode{}},
		"forced blocks":  {detect("blocks", env(map[string]string{"TERM": "xterm-ghostty"}), nil), Mode{}},
		"tmux":           {detect("auto", env(map[string]string{"TMUX": "x"}), tmux("xterm-ghostty", "on")), Mode{true, true}},
		"tmux, off":      {detect("auto", env(map[string]string{"TMUX": "x"}), tmux("xterm-ghostty", "off")), Mode{false, true}},
	} {
		if c.got != c.want {
			t.Fatalf("%s: got %+v", name, c.got)
		}
	}
}
