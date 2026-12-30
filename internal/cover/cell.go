package cover

import (
	"fmt"
	"math"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"
)

const usualRatio = 2.0

func CellRatio(f *os.File, getenv func(string) string) float64 {
	if getenv("TMUX") != "" {
		out, _ := exec.Command("tmux", "display-message", "-p", "-t", getenv("TMUX_PANE"), "#{client_cell_width} #{client_cell_height}").Output()
		if w, h := tmuxCell(string(out)); w > 0 && h > 0 {
			return ratio(1, 1, w, h)
		}
	}
	s, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return usualRatio
	}
	return ratio(int(s.Col), int(s.Row), int(s.Xpixel), int(s.Ypixel))
}

func tmuxCell(out string) (w, h int) {
	fmt.Sscanf(out, "%d %d", &w, &h)
	return w, h
}

func ratio(cols, rows, width, height int) float64 {
	if cols == 0 || rows == 0 || width == 0 || height == 0 {
		return usualRatio
	}
	r := (float64(height) / float64(rows)) / (float64(width) / float64(cols))
	if r < 1.2 || r > 4 {
		return usualRatio
	}
	return r
}

func Fit(maxW, maxH int, ratio float64) (w, h int) {
	maxW = min(maxW, MaxCells())
	h = min(maxH, MaxCells(), int(math.Round(float64(maxW)/ratio)))
	return min(maxW, int(math.Round(float64(h)*ratio))), h
}
