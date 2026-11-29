// Package board is what the board and Admin can do, for any front end: the web pages and other apps share it.
package board

import (
	"context"
	"time"

	"github.com/lukeskelhorn/ingle/internal/auth"
	"github.com/lukeskelhorn/ingle/internal/calendar"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/locale"
	"github.com/lukeskelhorn/ingle/internal/lock"
	"github.com/lukeskelhorn/ingle/internal/module"
	"github.com/lukeskelhorn/ingle/internal/settings"
	"github.com/lukeskelhorn/ingle/internal/store"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

const (
	modRewards = "rewards"
	modMoney   = "money"
)

// Deps are the services a Service is built from. ReadOnly says whether a household refuses changes,
// Restrict why the actor can't do an action to a target ("" if they can), and PersonArchived runs after an archive.
type Deps struct {
	Store          *store.Store
	Settings       *settings.Service
	Chores         *chores.Service
	Household      *household.Service
	Auth           *auth.Service
	Lock           *lock.Service
	Modules        *module.Service
	Calendars      *calendar.Service
	Locale         locale.Locale
	ReadOnly       func(ctx context.Context, hh int64) (notice string, readOnly bool)
	Restrict       func(ctx context.Context, action string, target int64) (reason string)
	PersonArchived func(hh, personID int64)
}

// Service does what the board and Admin do, checking who may do it.
type Service struct {
	d      Deps
	now    func() time.Time
	events *hub
	locks  *hub
}

// New builds a Service.
func New(d Deps) *Service {
	s := &Service{d: d, now: time.Now, events: newHub(), locks: newHub()}
	if d.Lock != nil {
		d.Lock.OnChange(s.lockChanged)
	}
	return s
}

// SetClock replaces the clock (tests).
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Actor is who is acting: a signed-in adult, a household display, or an adult who has unlocked admin on a display.
// Addr limits PIN guesses, Session is kept when adults change their own credentials, and Client's own event stream isn't told of its changes.
type Actor struct {
	AdultID  int64
	DeviceID int64
	Addr     string
	Session  []byte
	Client   string
}

// IsDisplay reports whether the actor is a household display.
func (a Actor) IsDisplay() bool { return a.DeviceID != 0 }

// IsAdult reports whether an adult is signed in, on their own device or on a display.
func (a Actor) IsAdult() bool { return a.AdultID != 0 }

func (a Actor) personal() bool {
	// On a display everyone types their own PIN for money, even with admin unlocked.
	return a.AdultID != 0 && a.DeviceID == 0
}

func (a Actor) device(hh int64) *dbq.Device {
	if a.DeviceID == 0 {
		return nil
	}
	return &dbq.Device{ID: a.DeviceID, HouseholdID: hh}
}

func householdOf(ctx context.Context, a Actor) (int64, error) {
	if a.AdultID == 0 && a.DeviceID == 0 {
		return 0, ErrForbidden
	}
	hh := store.HouseholdFrom(ctx)
	if hh == 0 {
		return 0, ErrForbidden
	}
	return hh, nil
}

func requireAdult(a Actor) error {
	switch {
	case a.AdultID != 0:
		return nil
	case a.DeviceID != 0:
		return ErrPINRequired
	}
	return ErrForbidden
}

func (s *Service) viewer(ctx context.Context, a Actor) (int64, error) {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return 0, err
	}
	if err := s.unlocked(ctx, a, hh); err != nil {
		return 0, err
	}
	return hh, nil
}

func (s *Service) adult(ctx context.Context, a Actor) (int64, error) {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return 0, err
	}
	if err := requireAdult(a); err != nil {
		return 0, err
	}
	return hh, nil
}

func (s *Service) change(ctx context.Context, a Actor) (int64, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return 0, err
	}
	if err := s.writable(ctx, hh); err != nil {
		return 0, err
	}
	return hh, nil
}

func (s *Service) adminChange(ctx context.Context, a Actor) (int64, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return 0, err
	}
	if err := s.writable(ctx, hh); err != nil {
		return 0, err
	}
	return hh, nil
}

func (s *Service) writable(ctx context.Context, hh int64) error {
	if s.d.ReadOnly == nil {
		return nil
	}
	if notice, ro := s.d.ReadOnly(ctx, hh); ro {
		return &ReadOnlyError{Notice: notice}
	}
	return nil
}

func (s *Service) unlocked(ctx context.Context, a Actor, hh int64) error {
	if !a.IsDisplay() || s.d.Lock == nil {
		return nil
	}
	st, err := s.d.Lock.State(ctx, hh)
	if err != nil {
		return err
	}
	if st.Locked {
		return ErrLocked
	}
	return nil
}

func (s *Service) touch(a Actor, hh int64) {
	if a.IsDisplay() && s.d.Lock != nil {
		s.d.Lock.Touch(hh)
	}
}

func (s *Service) boardDay(ctx context.Context, hh int64) time.Time {
	set, err := s.d.Settings.Get(ctx, hh)
	if err != nil {
		return s.now()
	}
	return set.BoardDay(s.now())
}

func (s *Service) moduleOn(ctx context.Context, hh int64, id string) bool {
	if s.d.Modules == nil {
		return true
	}
	return s.d.Modules.Enabled(ctx, hh, id)
}

func (s *Service) done(a Actor, hh int64) {
	s.touch(a, hh)
	s.Changed(hh, a.Client)
}
