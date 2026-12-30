package ui

import (
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nandofarias/music-tui/internal/cover"
	"github.com/nandofarias/music-tui/internal/library"
)

type want struct {
	path string
	w, h int
}

type art struct {
	lines   []string
	id      int
	loading bool
	used    int
}

type covers struct {
	mode  cover.Mode
	out   io.Writer
	cache map[want]*art
	base  int
	next  int
	clock int
}

type coverMsg struct {
	want  want
	lines []string
}

const keepCovers = 24

func newCovers(mode cover.Mode, out io.Writer) *covers {
	return &covers{mode: mode, out: out, cache: map[want]*art{}, base: (os.Getpid()&0x7fff + 1) << 8}
}

func (c *covers) get(w want) []string {
	if a := c.cache[w]; a != nil {
		return a.lines
	}
	return nil
}

func (c *covers) load(w want) tea.Cmd {
	c.clock++
	if a := c.cache[w]; a != nil {
		a.used = c.clock
		return nil
	}
	c.evict()
	c.next = c.next%255 + 1
	id := c.base | c.next
	c.cache[w] = &art{id: id, loading: true, used: c.clock}
	mode, out := c.mode, c.out
	return func() tea.Msg {
		img, err := cover.Decode(library.Picture(w.path))
		if err != nil {
			return coverMsg{want: w}
		}
		if mode.Images {
			if up, err := cover.Upload(img, id, w.w, w.h, mode.Tmux); err == nil {
				if _, err := io.WriteString(out, up); err == nil {
					return coverMsg{w, cover.Placeholders(id, w.w, w.h)}
				}
			}
		}
		return coverMsg{w, cover.Blocks(img, w.w, w.h)}
	}
}

func (c *covers) evict() {
	if len(c.cache) < keepCovers {
		return
	}
	var oldest want
	low := -1
	for w, a := range c.cache {
		if !a.loading && (low < 0 || a.used < low) {
			oldest, low = w, a.used
		}
	}
	if low >= 0 {
		c.free(c.cache[oldest])
		delete(c.cache, oldest)
	}
}

func (c *covers) free(a *art) {
	if c.mode.Images {
		fmt.Fprint(c.out, cover.Drop(a.id, c.mode.Tmux))
	}
}

func (c *covers) forget() {
	for w, a := range c.cache {
		if !a.loading {
			c.free(a)
			delete(c.cache, w)
		}
	}
}

func (c *covers) drop() {
	for _, a := range c.cache {
		c.free(a)
	}
}
