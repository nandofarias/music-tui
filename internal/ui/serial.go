package ui

import (
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

type serial struct {
	inline bool
	mu     sync.Mutex
	jobs   []func() tea.Msg
	wake   chan struct{}
	out    chan tea.Msg
}

func newSerial(inline bool) *serial {
	s := &serial{inline: inline, wake: make(chan struct{}, 1), out: make(chan tea.Msg, 16)}
	if !inline {
		go s.work()
	}
	return s
}

func (s *serial) work() {
	for range s.wake {
		for {
			s.mu.Lock()
			if len(s.jobs) == 0 {
				s.mu.Unlock()
				break
			}
			next := s.jobs[0]
			s.jobs = s.jobs[1:]
			s.mu.Unlock()
			s.out <- next()
		}
	}
}

func (s *serial) do(f func() error, then tea.Msg) tea.Cmd {
	job := func() tea.Msg {
		if err := f(); err != nil {
			return errMsg{err}
		}
		return then
	}
	if s.inline {
		return job
	}
	s.mu.Lock()
	s.jobs = append(s.jobs, job)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

func (s *serial) wait() tea.Cmd {
	return func() tea.Msg { return doneMsg{<-s.out} }
}
