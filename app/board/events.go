package board

import (
	"context"
	"sync"
)

type hub struct {
	mu     sync.Mutex
	subs   map[int64]map[chan struct{}]string
	closed chan struct{}
	once   sync.Once
}

func newHub() *hub {
	return &hub{subs: map[int64]map[chan struct{}]string{}, closed: make(chan struct{})}
}

func (h *hub) subscribe(householdID int64, client string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[householdID] == nil {
		h.subs[householdID] = map[chan struct{}]string{}
	}
	h.subs[householdID][ch] = client
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[householdID], ch)
		h.mu.Unlock()
	}
}

func (h *hub) publish(householdID int64, from string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, client := range h.subs[householdID] {
		if from != "" && client == from {
			continue
		}
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *hub) close() { h.once.Do(func() { close(h.closed) }) }

// Subscription tells a subscriber when the board or the lock changes.
// Each channel holds at most one waiting signal, so a slow reader sees one change for many.
// Closed is closed when the server shuts down.
type Subscription struct {
	Board  <-chan struct{}
	Lock   <-chan struct{}
	Closed <-chan struct{}
}

// Subscribe listens for changes to household hh until the returned func is called.
// Changes made by client, if it's not "", aren't signalled on Board, nor its locking and unlocking on Lock.
func (s *Service) Subscribe(hh int64, client string) (Subscription, func()) {
	board, stopBoard := s.events.subscribe(hh, client)
	lk, stopLock := s.locks.subscribe(hh, client)
	return Subscription{Board: board, Lock: lk, Closed: s.events.closed}, func() {
		stopBoard()
		stopLock()
	}
}

// Changed tells subscribers of household hh, except client from, that the board changed.
func (s *Service) Changed(hh int64, from string) { s.events.publish(hh, from) }

// LockChanged tells subscribers of household hh that the lock, or what the displays show, changed.
func (s *Service) LockChanged(hh int64) { s.locks.publish(hh, "") }

type clientKey struct{}

func fromClient(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, clientKey{}, a.Client)
}

func (s *Service) lockChanged(ctx context.Context, hh int64) {
	from, _ := ctx.Value(clientKey{}).(string)
	s.locks.publish(hh, from)
}

// Close ends every subscription.
func (s *Service) Close() { s.events.close() }
