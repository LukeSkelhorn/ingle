package board

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

// Done is a chore just marked done.
type Done struct {
	CompletionID int64
	Pending      bool
	Shared       bool
	Person       Person
	By           Person
}

func (s *Service) occurrence(ctx context.Context, hh, id int64) (dbq.ChoreOccurrence, error) {
	occ, err := s.d.Store.Q.GetOccurrence(ctx, dbq.GetOccurrenceParams{HouseholdID: hh, ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return occ, ErrNotFound
	}
	return occ, err
}

func (s *Service) person(ctx context.Context, hh, id int64) (Person, error) {
	p, err := s.d.Store.Q.GetPerson(ctx, dbq.GetPersonParams{HouseholdID: hh, ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	if err != nil {
		return Person{}, err
	}
	return newPerson(p), nil
}

// Claim puts personID on a chore from the shared pool.
func (s *Service) Claim(ctx context.Context, a Actor, occurrenceID, personID int64) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	if personID == 0 {
		return ErrNoPerson
	}
	if err := s.d.Chores.Claim(ctx, hh, occurrenceID, personID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// Complete marks a chore done by personID, or by whoever it's assigned to or claimed by when personID is 0.
func (s *Service) Complete(ctx context.Context, a Actor, occurrenceID, personID int64) (Done, error) {
	hh, err := s.change(ctx, a)
	if err != nil {
		return Done{}, err
	}
	if personID == 0 {
		occ, err := s.occurrence(ctx, hh, occurrenceID)
		if err != nil {
			return Done{}, ErrNotFound
		}
		switch {
		case occ.AssigneeID != nil:
			personID = *occ.AssigneeID
		case occ.ClaimedBy != nil:
			personID = *occ.ClaimedBy
		default:
			return Done{}, ErrNoPerson
		}
	}
	c, err := s.d.Chores.Complete(ctx, hh, occurrenceID, personID)
	if err != nil {
		return Done{}, err
	}
	s.done(a, hh)
	d := Done{
		CompletionID: c.ID, Pending: c.Status == chores.StatusPending,
		Shared: s.d.Chores.IsShared(ctx, hh, occurrenceID),
	}
	d.Person, _ = s.person(ctx, hh, personID)
	d.By = d.Person
	return d, nil
}

// Release puts a claimed chore back in the shared pool.
func (s *Service) Release(ctx context.Context, a Actor, occurrenceID int64) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	occ, err := s.occurrence(ctx, hh, occurrenceID)
	if err != nil || occ.ClaimedBy == nil {
		return ErrNotClaimedByYou
	}
	if err := s.d.Chores.Release(ctx, hh, occurrenceID, *occ.ClaimedBy); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// Undo reverses a chore marked done in the last chores.UndoWindow.
func (s *Service) Undo(ctx context.Context, a Actor, completionID int64) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Chores.Undo(ctx, hh, completionID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// DoForAdult is who did a child's chore for them, and, on a display without admin unlocked, their PIN.
type DoForAdult struct {
	AdultID int64
	PIN     string
}

// DoFor records an adult doing childID's chore for them. With admin unlocked the adult is by.AdultID,
// or the signed-in adult if that's 0; on a display without it, by.PIN must be by.AdultID's PIN.
func (s *Service) DoFor(ctx context.Context, a Actor, occurrenceID, childID int64, by DoForAdult) (Done, error) {
	hh, err := s.change(ctx, a)
	if err != nil {
		return Done{}, err
	}
	if !a.IsAdult() {
		if !a.IsDisplay() {
			return Done{}, ErrForbidden
		}
		if by.AdultID == 0 {
			return Done{}, ErrNoAdult
		}
		if err := s.d.Auth.CheckUnlockPIN(ctx, a.device(hh), by.AdultID, by.PIN, a.Addr); err != nil {
			return Done{}, err
		}
	}
	if childID == 0 {
		return Done{}, ErrNoPerson
	}
	if by.AdultID == 0 {
		by.AdultID = a.AdultID
	}
	c, err := s.d.Chores.DoFor(ctx, hh, occurrenceID, childID, by.AdultID)
	if err != nil {
		return Done{}, err
	}
	s.done(a, hh)
	d := Done{CompletionID: c.ID, Pending: c.Status == chores.StatusPending}
	d.Person, _ = s.person(ctx, hh, childID)
	d.By, _ = s.person(ctx, hh, by.AdultID)
	return d, nil
}
