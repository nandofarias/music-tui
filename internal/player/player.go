package player

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
)

type State int

const (
	Stopped State = iota
	Playing
	Paused
)

type Player struct {
	mu       sync.Mutex
	state    State
	ctrl     *beep.Ctrl
	streamer beep.StreamSeekCloser
	format   beep.Format
	done     chan struct{}
	Title    string
	Artist   string
	inited   bool
}

func New() *Player {
	return &Player{
		state: Stopped,
		done:  make(chan struct{}),
	}
}

func (p *Player) Play(path string, title string, artist string) error {
	p.Stop()

	f, err := os.Open(path)
	if err != nil {
		return err
	}

	ext := strings.ToLower(filepath.Ext(path))
	var streamer beep.StreamSeekCloser
	var format beep.Format

	switch ext {
	case ".flac":
		streamer, format, err = flac.Decode(f)
	case ".mp3":
		streamer, format, err = mp3.Decode(f)
	default:
		f.Close()
		return nil
	}
	if err != nil {
		f.Close()
		return err
	}

	p.mu.Lock()
	p.streamer = streamer
	p.format = format
	p.Title = title
	p.Artist = artist
	p.ctrl = &beep.Ctrl{Streamer: streamer, Paused: false}
	p.state = Playing
	p.done = make(chan struct{})
	p.mu.Unlock()

	if !p.inited {
		speaker.Init(format.SampleRate, format.SampleRate.N(time.Second/10))
		p.inited = true
	}

	done := p.done
	speaker.Play(beep.Seq(p.ctrl, beep.Callback(func() {
		p.mu.Lock()
		p.state = Stopped
		p.mu.Unlock()
		close(done)
	})))

	return nil
}

func (p *Player) TogglePause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctrl == nil {
		return
	}
	speaker.Lock()
	p.ctrl.Paused = !p.ctrl.Paused
	speaker.Unlock()
	if p.ctrl.Paused {
		p.state = Paused
	} else {
		p.state = Playing
	}
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.streamer != nil {
		speaker.Clear()
		p.streamer.Close()
		p.streamer = nil
		p.ctrl = nil
		p.state = Stopped
	}
}

func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.streamer == nil || p.format.SampleRate == 0 {
		return 0
	}
	speaker.Lock()
	pos := p.format.SampleRate.D(p.streamer.Position())
	speaker.Unlock()
	return pos
}

func (p *Player) Duration() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.streamer == nil || p.format.SampleRate == 0 {
		return 0
	}
	return p.format.SampleRate.D(p.streamer.Len())
}
