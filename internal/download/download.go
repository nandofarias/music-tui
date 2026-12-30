package download

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type Request struct {
	Query string
	Song  bool
}

func (r Request) Args() []string {
	q := strings.ReplaceAll(strings.TrimSpace(r.Query), "'", "’")
	if u, err := url.Parse(q); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		list := u.Query().Get("list")
		if list != "" && !strings.HasPrefix(list, "RD") {
			return []string{"--playlist", "https://www.youtube.com/playlist?list=" + url.QueryEscape(list)}
		}
		if v := u.Query().Get("v"); v != "" {
			return []string{"https://www.youtube.com/watch?v=" + v}
		}
		return []string{q}
	}
	if r.Song {
		return []string{q}
	}
	return []string{"--album", q}
}

type Phase int

const (
	Queued Phase = iota
	Searching
	Choosing
	Downloading
	Finishing
	Done
	Failed
	Stopped
)

type Choice struct {
	Number int
	Text   string
}

type Snapshot struct {
	ID      int
	Request Request
	Phase   Phase
	Choices []Choice
	Item    int
	Items   int
	Percent float64
	Note    string
	Log     []string
	Err     string
}

type job struct {
	Snapshot
	cancel context.CancelFunc
	in     io.WriteCloser
	chosen bool
	halted bool
}

type Manager struct {
	bin    string
	dir    string
	mu     sync.Mutex
	jobs   []*job
	next   int
	notify chan struct{}
}

func New(bin, dir string) *Manager {
	return &Manager{bin: bin, dir: dir, notify: make(chan struct{}, 1)}
}

func (m *Manager) Changes() <-chan struct{} { return m.notify }

func (m *Manager) tell() {
	select {
	case m.notify <- struct{}{}:
	default:
	}
}

func (m *Manager) Jobs() []Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Snapshot, 0, len(m.jobs))
	for _, j := range m.jobs {
		s := j.Snapshot
		s.Choices = append([]Choice(nil), j.Choices...)
		s.Log = append([]string(nil), j.Log...)
		out = append(out, s)
	}
	return out
}

func (m *Manager) find(id int) *job {
	for _, j := range m.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

func (p Phase) Active() bool { return p >= Searching && p <= Finishing }

func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, j := range m.jobs {
		if j.Phase.Active() || j.Phase == Queued {
			n++
		}
	}
	return n
}

func (m *Manager) Add(r Request) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	m.jobs = append([]*job{{Snapshot: Snapshot{ID: m.next, Request: r}}}, m.jobs...)
	m.advance()
	m.tell()
	return m.next
}

func (m *Manager) Retry(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.find(id); j != nil && (j.Phase == Failed || j.Phase == Stopped) {
		*j = job{Snapshot: Snapshot{ID: id, Request: j.Request}}
		m.advance()
		m.tell()
	}
}

func (m *Manager) Remove(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, j := range m.jobs {
		if j.ID == id && !j.Phase.Active() {
			m.jobs = append(m.jobs[:i:i], m.jobs[i+1:]...)
			m.tell()
			return
		}
	}
}

func (m *Manager) Stop(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.find(id)
	if j == nil {
		return
	}
	switch {
	case j.Phase == Queued:
		j.Phase = Stopped
	case j.Phase.Active():
		j.halted = true
		j.cancel()
	}
	m.tell()
}

func (m *Manager) Close() {
	for _, j := range m.Jobs() {
		m.Stop(j.ID)
	}
}

func (m *Manager) Choose(id, number int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.find(id)
	if j == nil || j.Phase != Choosing || j.chosen {
		return
	}
	j.chosen = true
	j.Phase = Downloading
	fmt.Fprintln(j.in, number)
	m.tell()
}

func (m *Manager) advance() {
	for _, j := range m.jobs {
		if j.Phase == Downloading || j.Phase == Searching || j.Phase == Finishing || j.Phase == Choosing {
			return
		}
	}
	for i := len(m.jobs) - 1; i >= 0; i-- {
		if m.jobs[i].Phase == Queued {
			m.launch(m.jobs[i])
			if m.jobs[i].Phase != Failed {
				return
			}
		}
	}
}

func (m *Manager) launch(j *job) {
	ctx, cancel := context.WithCancel(context.Background())
	args := j.Request.Args()
	cmd := exec.CommandContext(ctx, m.bin, append(args, "--dir", m.dir)...)
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		j.Phase, j.Err = Failed, err.Error()
		return
	}
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		cancel()
		j.Phase, j.Err = Failed, err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			j.Err = m.bin + " is not installed"
		}
		return
	}
	j.cancel, j.in, j.Phase = cancel, in, Searching
	if args[0] == "--playlist" {
		j.Phase = Downloading
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		s := bufio.NewScanner(r)
		s.Buffer(make([]byte, 64<<10), 4<<20)
		s.Split(lines)
		for s.Scan() {
			m.line(j, s.Text())
		}
		io.Copy(io.Discard, r)
	}()
	go func() {
		err := cmd.Wait()
		w.Close()
		<-read
		cancel()
		m.finish(j, err)
	}()
}

func (m *Manager) finish(j *job, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case j.halted:
		j.Phase = Stopped
	case err != nil:
		j.Phase = Failed
		if j.Err == "" {
			j.Err = err.Error()
		}
	default:
		j.Phase, j.Percent = Done, 100
	}
	m.advance()
	m.tell()
}

func lines(data []byte, eof bool) (int, []byte, error) {
	for i, c := range data {
		if c == '\n' || c == '\r' {
			return i + 1, data[:i], nil
		}
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var (
	colors  = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	choice  = regexp.MustCompile(`^\s*(\d+)\)\s+(.*)$`)
	item    = regexp.MustCompile(`Downloading item (\d+) of (\d+)`)
	percent = regexp.MustCompile(`^\[download\]\s+([\d.]+)%`)
)

func (m *Manager) line(j *job, raw string) {
	text := strings.TrimRight(colors.ReplaceAllString(raw, ""), " ")
	if text == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.tell()
	if p := percent.FindStringSubmatch(text); p != nil {
		j.Percent, _ = strconv.ParseFloat(p[1], 64)
		j.Phase = Downloading
		if len(j.Log) > 0 && percent.MatchString(j.Log[len(j.Log)-1]) {
			j.Log[len(j.Log)-1] = text
			return
		}
	} else if c := choice.FindStringSubmatch(text); c != nil && !j.chosen && (j.Phase == Searching || j.Phase == Choosing) {
		n, _ := strconv.Atoi(c[1])
		j.Choices = append(j.Choices, Choice{Number: n, Text: strings.TrimSpace(c[2])})
		j.Phase = Choosing
	} else if i := item.FindStringSubmatch(text); i != nil {
		j.Item, _ = strconv.Atoi(i[1])
		j.Items, _ = strconv.Atoi(i[2])
		j.Percent = 0
	} else if strings.Contains(text, "Fixing album artist") || strings.Contains(text, "Fetching album art") || strings.Contains(text, "Looking up metadata") {
		j.Phase = Finishing
	}
	if e := strings.Index(text, "ERROR:"); e >= 0 {
		j.Err = strings.TrimSpace(text[e+6:])
	} else if rest, ok := strings.CutPrefix(text, "❌"); ok {
		j.Err = strings.TrimSpace(rest)
	}
	j.Note = text
	j.Log = append(j.Log, text)
	if len(j.Log) > 500 {
		j.Log = j.Log[len(j.Log)-500:]
	}
}
