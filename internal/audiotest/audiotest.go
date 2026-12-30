package audiotest

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func Need(t testing.TB, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

func Tone(t testing.TB, path string, seconds string, meta map[string]string) string {
	t.Helper()
	Need(t, "ffmpeg")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=" + seconds}
	for k, v := range meta {
		args = append(args, "-metadata", k+"="+v)
	}
	if out, err := exec.Command("ffmpeg", append(args, path)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	return path
}

func JPEG(t testing.TB) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 4), 160, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func AddCover(t testing.TB, flac string) {
	t.Helper()
	Need(t, "metaflac")
	jpg := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(jpg, JPEG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("metaflac", "--import-picture-from="+jpg, flac).CombinedOutput(); err != nil {
		t.Fatalf("metaflac: %v %s", err, out)
	}
}
