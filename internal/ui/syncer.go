package ui

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
)

type outcome struct {
	album library.Album
	err   error
}

type request struct {
	library.Album
	replace bool
}

type syncer struct {
	mu       sync.Mutex
	queue    []request
	running  bool
	progress echo.Progress
	cancel   context.CancelFunc
	finished []outcome
	idle     sync.WaitGroup
	notify   chan struct{}
}

func newSyncer() *syncer { return &syncer{notify: make(chan struct{}, 1)} }

func (s *syncer) tell() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *syncer) add(mount string, albums ...request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, albums...)
	if !s.running && len(s.queue) > 0 {
		s.running = true
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		s.idle.Add(1)
		go s.work(ctx, mount)
	}
}

func (s *syncer) work(ctx context.Context, mount string) {
	defer s.idle.Done()
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.running = false
			s.cancel()
			s.mu.Unlock()
			s.tell()
			return
		}
		a := s.queue[0]
		s.progress = echo.Progress{}
		s.mu.Unlock()
		err := echo.Sync(ctx, mount, a.Album, a.replace, func(p echo.Progress) {
			s.mu.Lock()
			s.progress = p
			s.mu.Unlock()
			s.tell()
		})
		s.mu.Lock()
		s.finished = append(s.finished, outcome{a.Album, err})
		s.queue = s.queue[1:]
		if errors.Is(err, context.Canceled) {
			s.queue = nil
		}
		s.mu.Unlock()
		s.tell()
	}
}

func (s *syncer) active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *syncer) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		s.cancel()
	}
}

func (s *syncer) drain() { s.idle.Wait() }

func (s *syncer) has(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.queue, func(a request) bool { return a.Key() == key })
}

func (s *syncer) state(key string) (percent int, copying, waiting bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.queue {
		if a.Key() != key {
			continue
		}
		if i > 0 {
			return 0, false, true
		}
		if s.progress.Total > 0 {
			percent = int(s.progress.Done * 100 / s.progress.Total)
		}
		return percent, true, false
	}
	return 0, false, false
}

func (s *syncer) now() (library.Album, echo.Progress, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running || len(s.queue) == 0 {
		return library.Album{}, echo.Progress{}, 0, false
	}
	return s.queue[0].Album, s.progress, len(s.queue), true
}

func (s *syncer) take() []outcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.finished
	s.finished = nil
	return out
}
