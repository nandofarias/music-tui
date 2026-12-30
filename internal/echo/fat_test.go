package echo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nandofarias/music-tui/internal/audiotest"
)

func fatDisk(t *testing.T) (string, func()) {
	t.Helper()
	if runtime.GOOS != "darwin" || os.Getenv("MUSIC_TUI_FAT") == "" {
		t.Skip("set MUSIC_TUI_FAT=1 on macOS to test on a FAT disk image")
	}
	dir := t.TempDir()
	image := filepath.Join(dir, "echo.dmg")
	mount := filepath.Join(dir, "echo")
	os.Mkdir(mount, 0o755)
	if out, err := exec.Command("hdiutil", "create", "-size", "120m", "-fs", "MS-DOS FAT32", "-volname", "ECHOTEST", image).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pull := func() { exec.Command("hdiutil", "detach", "-force", mount).Run() }
	t.Cleanup(pull)
	return mount, pull
}

func TestSyncOnFAT(t *testing.T) {
	mount, pull := fatDisk(t)
	root := t.TempDir()
	for i, title := range []string{"With Hearts: Toward/None?", "Żółć ⧸ 🎧"} {
		audiotest.Tone(t, filepath.Join(root, "m", string(rune('a'+i))+".flac"), "60", map[string]string{
			"title": title, "artist": "Mgła", "album_artist": "Mgła", "album": "Hearts: II", "track": string(rune('1' + i))})
	}
	a := reload(t, root)
	for range 2 {
		if err := Sync(context.Background(), mount, a, true, func(Progress) {}); err != nil {
			t.Fatal(err)
		}
		if s, n := scan(t, mount).Compare(a); s != Synced {
			t.Fatalf("status %v, %d differ", s, n)
		}
	}
	entries, _ := filepath.Glob(filepath.Join(mount, "Mg*", ".*"))
	for _, e := range entries {
		if strings.HasPrefix(filepath.Base(e), "._") {
			t.Fatalf("left %s", e)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(mount, "._*")); len(left) > 0 {
		t.Fatalf("left %v", left)
	}
	pulled := false
	err := Sync(context.Background(), mount, a, true, func(p Progress) {
		if !pulled && p.Done > p.Total/4 {
			pulled = true
			pull()
		}
	})
	if err == nil {
		t.Fatal("a pulled disk did not fail")
	}
	t.Logf("pulled: %v", err)
	image := filepath.Join(filepath.Dir(mount), "echo.dmg")
	os.MkdirAll(mount, 0o755)
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if s, n := scan(t, mount).Compare(a); s != Synced {
		t.Fatalf("the old copy is damaged: %v, %d differ", s, n)
	}
	if err := Sync(context.Background(), mount, a, true, func(Progress) {}); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(mount, ".music-tui-*")); len(left) > 0 {
		t.Fatalf("left %v", left)
	}
}
