package metadata

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func SetTag(path string, key string, value string) error {
	ext := strings.ToLower(filepath.Ext(path))

	switch ext {
	case ".flac":
		return setFlacTag(path, key, value)

	case ".mp3":
		return setMp3Tag(path, key, value)
	default:
		return fmt.Errorf("unsupported format: %s", ext)
	}
}

func setFlacTag(path string, key string, value string) error {
	tag := fmt.Sprintf("%s=%s", strings.ToUpper(key), value)
	cmd := exec.Command("metaflac", "--remove-tag="+strings.ToUpper(key), "--set-tag="+tag, path)
	return cmd.Run()
}

func setMp3Tag(path string, key string, value string) error {
	tmp := path + ".tmp.mp3"
	cmd := exec.Command("ffmpeg", "-y", "-i", path, "-metadata", fmt.Sprintf("%s=%s", key, value), "-c", "copy", tmp)
	if err := cmd.Run(); err != nil {
		return err
	}
	return exec.Command("mv", tmp, path).Run()
}
