package lyrics

import (
	"testing"
	"time"
)

func TestSyncedLyricsFollowThePosition(t *testing.T) {
	l := Parse("[ar:Laufey]\r\n[00:10.5] two\n[00:01.25][00:20.00] one\n[00:15.00]\n")
	if !l.Synced || len(l.Lines) != 4 || l.Lines[0].Text != "one" || l.Lines[0].At != 1250*time.Millisecond {
		t.Fatalf("got %+v", l)
	}
	for pos, want := range map[time.Duration]int{0: -1, 2 * time.Second: 0, 10500 * time.Millisecond: 1, time.Minute: 3} {
		if got := l.At(pos); got != want {
			t.Fatalf("at %v = %d, want %d", pos, got, want)
		}
	}
}

func TestPlainLyricsKeepTheirLines(t *testing.T) {
	l := Parse("first\n\nsecond\n\n")
	if l.Synced || len(l.Lines) != 3 || l.At(time.Second) != -1 {
		t.Fatalf("got %+v", l)
	}
}
