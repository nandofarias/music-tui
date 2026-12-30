package download

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const fake = `#!/bin/bash
echo "$@" >> "$FAKE_LOG"
case "$2" in
*fail*) echo "ERROR: [youtube] gone"; exit 1 ;;
*slow*) echo $$ > "$FAKE_LOG.pid"; sleep 60 & wait ;;
esac
printf '\033[1mResults:\033[0m\n'
printf '  \033[0;32m1)\033[0m one [12 tracks]\n  \033[0;32m2)\033[0m two [9 tracks]\n'
read -r choice
echo "chose $choice" >> "$FAKE_LOG"
echo "[download] Downloading item 2 of 9"
printf '[download]  10.0%% of 3MiB\r[download]  55.5%% of 3MiB\n'
sleep 0.3
echo "Fixing album artist tags..."
`

func manager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	bin, log := filepath.Join(dir, "music-dl"), filepath.Join(dir, "log")
	os.WriteFile(bin, []byte(fake), 0o755)
	t.Setenv("FAKE_LOG", log)
	m := New(bin, "/music")
	t.Cleanup(m.Close)
	return m, log
}

func wait(t *testing.T, m *Manager, id int, what string, ok func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, j := range m.Jobs() {
			if j.ID == id && ok(j) {
				return j
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s: %+v", what, m.Jobs())
	return Snapshot{}
}

func in(p Phase) func(Snapshot) bool { return func(s Snapshot) bool { return s.Phase == p } }

func TestPickAResultAndFollowTheDownload(t *testing.T) {
	m, log := manager(t)
	id := m.Add(Request{Query: "Laufey - Bewitched"})
	s := wait(t, m, id, "choices", func(s Snapshot) bool { return len(s.Choices) == 2 })
	if s.Phase != Choosing || s.Choices[1] != (Choice{2, "two [9 tracks]"}) {
		t.Fatalf("got %+v", s)
	}
	m.Choose(id, 2)
	m.Choose(id, 1)
	s = wait(t, m, id, "progress", func(s Snapshot) bool { return s.Percent == 55.5 })
	if s.Item != 2 || s.Items != 9 {
		t.Fatalf("got %+v", s)
	}
	wait(t, m, id, "done", in(Done))
	b, _ := os.ReadFile(log)
	if string(b) != "--album Laufey - Bewitched --dir /music\nchose 2\n" {
		t.Fatalf("log %q", b)
	}
}

func TestAFailureKeepsItsReasonAndRetries(t *testing.T) {
	m, log := manager(t)
	id := m.Add(Request{Query: "fail"})
	if s := wait(t, m, id, "failure", in(Failed)); s.Err != "[youtube] gone" {
		t.Fatalf("err %q", s.Err)
	}
	m.Retry(id)
	wait(t, m, id, "second failure", func(s Snapshot) bool {
		b, _ := os.ReadFile(log)
		return s.Phase == Failed && strings.Count(string(b), "fail") == 2
	})
}

func TestStopEndsTheRunAndStartsTheNext(t *testing.T) {
	m, _ := manager(t)
	slow := m.Add(Request{Query: "slow"})
	next := m.Add(Request{Query: "next"})
	wait(t, m, slow, "start", in(Searching))
	if s := wait(t, m, next, "queue", in(Queued)); s.Phase != Queued {
		t.Fatal("not queued")
	}
	time.Sleep(200 * time.Millisecond)
	m.Stop(slow)
	wait(t, m, slow, "stop", in(Stopped))
	wait(t, m, next, "next one", in(Choosing))
}

func TestAMissingToolIsNamed(t *testing.T) {
	m := New("no-such-music-dl", "/m")
	id := m.Add(Request{Query: "a"})
	if s := wait(t, m, id, "failure", in(Failed)); s.Err != "no-such-music-dl is not installed" {
		t.Fatalf("err %q", s.Err)
	}
}

func TestArgs(t *testing.T) {
	for _, c := range []struct {
		r    Request
		want []string
	}{
		{Request{Query: " Laufey - Bewitched "}, []string{"--album", "Laufey - Bewitched"}},
		{Request{Query: "Laufey - Goddess", Song: true}, []string{"Laufey - Goddess"}},
		{Request{Query: "Guns N' Roses - Lies"}, []string{"--album", "Guns N' Roses - Lies"}},
		{Request{Query: "https://youtube.com/playlist?list=PLx"}, []string{"--playlist", "https://www.youtube.com/playlist?list=PLx"}},
		{Request{Query: "https://www.youtube.com/watch?v=abc&list=RDabc&start_radio=1"}, []string{"https://www.youtube.com/watch?v=abc"}},
	} {
		if got := c.r.Args(); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%+v = %v", c.r, got)
		}
	}
}
