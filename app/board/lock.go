package board

import (
	"context"

	"github.com/lukeskelhorn/ingle/internal/lock"
)

func (s *Service) lockState(ctx context.Context, a Actor, hh int64) (Lock, error) {
	if s.d.Lock == nil {
		return Lock{}, nil
	}
	st, err := s.d.Lock.State(ctx, hh)
	if err != nil {
		return Lock{}, err
	}
	out := Lock{Locked: st.Locked, Reason: st.Reason, Since: st.Since, CanLock: true}
	if a.IsDisplay() {
		if out.CanLock, err = s.d.Auth.CanUnlockOnDisplay(ctx, hh); err != nil {
			return Lock{}, err
		}
	}
	return out, nil
}

// LockState is whether the displays are locked; it works while they are.
func (s *Service) LockState(ctx context.Context, a Actor) (Lock, error) {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return Lock{}, err
	}
	return s.lockState(ctx, a, hh)
}

// Lock locks every household display, and admin on them. It works while the household is read-only.
// A display can only lock when an unlock code or adult PIN can unlock it again.
func (s *Service) Lock(ctx context.Context, a Actor) error {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return err
	}
	if s.d.Lock == nil {
		return ErrNotFound
	}
	reason, by := lock.Remote, (*int64)(nil)
	if a.IsAdult() {
		by = &a.AdultID
	}
	if a.IsDisplay() {
		reason = lock.Manual
		ok, err := s.d.Auth.CanUnlockOnDisplay(ctx, hh)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoUnlock
		}
	}
	return s.d.Lock.Lock(fromClient(ctx, a), hh, by, reason)
}

// UnlockByPhone unlocks the displays for an adult on their own device. Admin on the displays stays locked.
func (s *Service) UnlockByPhone(ctx context.Context, a Actor) error {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return err
	}
	if s.d.Lock == nil {
		return ErrNotFound
	}
	if a.IsDisplay() || !a.IsAdult() {
		return ErrForbidden
	}
	return s.d.Lock.Unlock(fromClient(ctx, a), hh, &a.AdultID, lock.ByPhone)
}

// UnlockDisplay unlocks the displays from a display, with personID's PIN when byPIN, or else
// the household unlock code or any adult's PIN. Admin on the displays stays locked.
func (s *Service) UnlockDisplay(ctx context.Context, a Actor, personID int64, byPIN bool, code string) error {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return err
	}
	if s.d.Lock == nil {
		return ErrNotFound
	}
	if !a.IsDisplay() {
		return ErrNotDisplay
	}
	who, how := &personID, lock.ByPIN
	if byPIN {
		err = s.d.Auth.CheckUnlockPIN(ctx, a.device(hh), personID, code, a.Addr)
	} else {
		who, err = s.d.Auth.CheckUnlockCode(ctx, a.device(hh), code, a.Addr)
		if who == nil {
			how = lock.ByCode
		}
	}
	if err != nil {
		return err
	}
	return s.d.Lock.Unlock(fromClient(ctx, a), hh, who, how)
}
