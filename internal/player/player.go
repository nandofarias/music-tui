package player

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

type State struct {
	Index    int
	Playing  bool
	Paused   bool
	Position time.Duration
	Duration time.Duration
	Volume   int
	Err      string
}

type Starter func() (io.ReadWriteCloser, error)

type Player struct {
	start Starter

	do      sync.Mutex
	mu      sync.Mutex
	conn    io.ReadWriteCloser
	id      int
	waiting map[int]chan reply
	quiet   bool
	at      int
	state   State
	told    time.Time
	notify  chan struct{}
}

type reply struct {
	Error string `json:"error"`
}

type message struct {
	Event     string          `json:"event"`
	Name      string          `json:"name"`
	Data      json.RawMessage `json:"data"`
	Reason    string          `json:"reason"`
	FileError string          `json:"file_error"`
	RequestID int             `json:"request_id"`
	Error     string          `json:"error"`
}

var ErrStopped = errors.New("mpv stopped")

func New(start Starter) *Player {
	return &Player{start: start, notify: make(chan struct{}, 1), state: State{Index: -1, Volume: 100}, at: -1}
}

func Mpv(extra ...string) Starter {
	return func() (io.ReadWriteCloser, error) {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
		if err != nil {
			return nil, err
		}
		syscall.CloseOnExec(fds[0])
		syscall.CloseOnExec(fds[1])
		ours, theirs := os.NewFile(uintptr(fds[0]), "mpv"), os.NewFile(uintptr(fds[1]), "mpv-child")
		defer theirs.Close()
		conn, err := net.FileConn(ours)
		ours.Close()
		if err != nil {
			return nil, err
		}
		args := append([]string{"--no-config", "--idle=yes", "--no-video", "--no-terminal", "--gapless-audio=yes", "--volume-max=100", "--input-ipc-client=fd://3"}, extra...)
		cmd := exec.Command("mpv", args...)
		cmd.ExtraFiles = []*os.File{theirs}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := cmd.Start(); err != nil {
			conn.Close()
			if errors.Is(err, exec.ErrNotFound) {
				return nil, errors.New("mpv is not installed: brew install mpv")
			}
			return nil, err
		}
		go cmd.Wait()
		return conn, nil
	}
}

func (p *Player) Changes() <-chan struct{} { return p.notify }

func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Player) tell() {
	p.told = time.Now()
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *Player) ensure() error {
	p.mu.Lock()
	up := p.conn != nil
	volume := p.state.Volume
	p.mu.Unlock()
	if up {
		return nil
	}
	conn, err := p.start()
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.conn = conn
	p.waiting = map[int]chan reply{}
	p.mu.Unlock()
	go p.read(conn)
	for i, name := range []string{"playlist-pos", "time-pos", "duration", "pause", "idle-active"} {
		if err := p.call("observe_property", i+1, name); err != nil {
			return err
		}
	}
	return p.call("set_property", "volume", volume)
}

func (p *Player) call(args ...any) error {
	p.mu.Lock()
	if p.conn == nil {
		p.mu.Unlock()
		return ErrStopped
	}
	p.id++
	id, ch := p.id, make(chan reply, 1)
	p.waiting[id] = ch
	conn := p.conn
	p.mu.Unlock()
	b, err := json.Marshal(map[string]any{"command": args, "request_id": id})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return ErrStopped
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return ErrStopped
		}
		if r.Error != "success" {
			return fmt.Errorf("mpv: %s", r.Error)
		}
		return nil
	case <-time.After(5 * time.Second):
		return errors.New("mpv does not answer")
	}
}

func (p *Player) read(conn io.ReadWriteCloser) {
	r := bufio.NewReader(conn)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			break
		}
		var m message
		if json.Unmarshal(line, &m) == nil {
			p.handle(m)
		}
	}
	conn.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn != conn {
		return
	}
	p.conn = nil
	for _, ch := range p.waiting {
		close(ch)
	}
	p.waiting = nil
	if p.state.Playing {
		p.state.Err = ErrStopped.Error()
	}
	p.state.Playing, p.state.Paused, p.state.Index = false, false, -1
	p.tell()
}

func seconds(raw json.RawMessage) time.Duration {
	var s float64
	json.Unmarshal(raw, &s)
	return time.Duration(s * float64(time.Second))
}

func (p *Player) handle(m message) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m.Event == "" {
		if ch, ok := p.waiting[m.RequestID]; ok {
			delete(p.waiting, m.RequestID)
			ch <- reply{Error: m.Error}
		}
		return
	}
	switch m.Event {
	case "end-file":
		if m.Reason == "error" {
			p.state.Err = "could not play a track: " + m.FileError
			p.tell()
		}
	case "property-change":
		p.property(m)
	}
}

func (p *Player) property(m message) {
	switch m.Name {
	case "playlist-pos":
		at := -1
		json.Unmarshal(m.Data, &at)
		p.at = at
		if !p.quiet && at >= 0 && at != p.state.Index {
			p.state.Index, p.state.Position = at, 0
			p.tell()
		}
	case "time-pos":
		if len(m.Data) == 0 {
			return
		}
		p.state.Position = seconds(m.Data)
		if time.Since(p.told) >= 200*time.Millisecond {
			p.tell()
		}
	case "duration":
		if len(m.Data) > 0 {
			p.state.Duration = seconds(m.Data)
			p.tell()
		}
	case "pause":
		json.Unmarshal(m.Data, &p.state.Paused)
		p.tell()
	case "idle-active":
		var idle bool
		json.Unmarshal(m.Data, &idle)
		if idle && !p.quiet && p.state.Playing {
			p.state.Playing, p.state.Index, p.state.Position = false, -1, 0
			p.tell()
		}
	}
}

func (p *Player) Load(paths []string, index int, from time.Duration) error {
	if index < 0 || index >= len(paths) {
		return errors.New("nothing to play")
	}
	p.do.Lock()
	defer p.do.Unlock()
	if err := p.ensure(); err != nil {
		return err
	}
	p.hush(true)
	defer p.hush(false)
	start := "none"
	if from > 0 {
		start = fmt.Sprintf("%.3f", from.Seconds())
	}
	steps := [][]any{{"set_property", "start", start}, {"loadfile", paths[index], "replace"}, {"set_property", "pause", false}}
	for i, path := range paths[:index] {
		steps = append(steps, []any{"loadfile", path, "insert-at", i})
	}
	for _, path := range paths[index+1:] {
		steps = append(steps, []any{"loadfile", path, "append"})
	}
	for _, s := range steps {
		if err := p.call(s...); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.state.Playing, p.state.Paused, p.state.Index, p.state.Position, p.state.Err = true, false, index, from, ""
	p.at = index
	p.tell()
	p.mu.Unlock()
	if from > 0 {
		go func() {
			time.Sleep(time.Second)
			p.do.Lock()
			defer p.do.Unlock()
			p.call("set_property", "start", "none")
		}()
	}
	return nil
}

func (p *Player) hush(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.quiet = on
}

func (p *Player) run(args ...any) error {
	p.do.Lock()
	defer p.do.Unlock()
	return p.call(args...)
}

func (p *Player) Append(path string) error   { return p.run("loadfile", path, "append") }
func (p *Player) Remove(index int) error     { return p.run("playlist-remove", index) }
func (p *Player) Jump(index int) error       { return p.run("playlist-play-index", index) }
func (p *Player) Pause(on bool) error        { return p.run("set_property", "pause", on) }
func (p *Player) Seek(d time.Duration) error { return p.run("seek", d.Seconds(), "relative") }
func (p *Player) Restart() error             { return p.run("seek", 0, "absolute") }

func (p *Player) Move(from, to int) error {
	if to > from {
		to++
	}
	return p.run("playlist-move", from, to)
}

func (p *Player) SetVolume(v int) error {
	v = max(0, min(100, v))
	p.mu.Lock()
	p.state.Volume = v
	up := p.conn != nil
	p.tell()
	p.mu.Unlock()
	if !up {
		return nil
	}
	return p.run("set_property", "volume", v)
}

func (p *Player) Stop() error {
	p.mu.Lock()
	up := p.conn != nil
	p.state.Playing, p.state.Paused, p.state.Index, p.state.Position = false, false, -1, 0
	p.tell()
	p.mu.Unlock()
	if !up {
		return nil
	}
	return p.run("stop")
}

func (p *Player) Close() {
	p.mu.Lock()
	conn := p.conn
	p.state.Playing = false
	p.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}
