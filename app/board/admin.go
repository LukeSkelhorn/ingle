package board

import (
	"context"
	"errors"
	"log/slog"

	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
	"github.com/lukeskelhorn/ingle/internal/valid"
)

// ChoreInput is a chore as Admin saves it.
type ChoreInput = chores.Input

// Recurrence is how a chore repeats.
type Recurrence = chores.Recurrence

// PersonInput is a person as Admin saves them.
type PersonInput = household.PersonInput

// RewardInput is a reward as Admin saves it.
type RewardInput = household.RewardInput

// FieldErrors are a message for each invalid input field.
type FieldErrors = valid.Errors

// Chore modes.
const (
	ModeAssigned = chores.ModeAssigned
	ModePool     = chores.ModePool
	ModeShared   = chores.ModeShared
	ModeEach     = chores.ModeEach
)

// Actions the program running Ingle can refuse through Deps.Restrict.
const (
	ActionArchivePerson = "person.archive"
)

// ErrKidPINOff is setting a child's PIN while My money, which it opens, is off.
var ErrKidPINOff = errors.New("my money is off")

// Chore is a chore as Admin edits it.
type Chore struct {
	ID               int64
	Title            string
	Emoji            string
	Description      string
	Mode             string
	AssigneeID       int64
	People           []int64
	Everyone         bool
	Repeat           string
	StartsOn         string
	DayMode          string
	DueTimes         string
	ShowBefore       *int64
	Points           int64
	Pence            int64
	AdultPoints      int64
	RequiresApproval bool
	OnTheDay         bool
	Archived         bool
}

func newChore(c dbq.Chore, people []int64) Chore {
	out := Chore{
		ID: c.ID, Title: c.Title, Emoji: c.Emoji, Description: c.Description, Mode: c.Mode,
		People: people, Everyone: c.ForEveryone == 1, StartsOn: c.StartsOn, DayMode: c.DayMode,
		DueTimes: c.DueTimes, ShowBefore: c.ShowBefore, Points: c.Points, Pence: c.Pence,
		AdultPoints: c.AdultPoints, RequiresApproval: c.RequiresApproval == 1, OnTheDay: c.OnTheDay == 1,
		Archived: c.ArchivedAt != nil,
	}
	if c.AssigneeID != nil {
		out.AssigneeID = *c.AssigneeID
	}
	if c.Rrule != nil {
		out.Repeat = *c.Rrule
	}
	return out
}

func (s *Service) chore(ctx context.Context, hh int64, c dbq.Chore) (Chore, error) {
	people, err := s.d.Chores.ChorePeople(ctx, hh, c.ID)
	if err != nil {
		return Chore{}, err
	}
	return newChore(c, people), nil
}

// Chores lists the active chores, in the order an adult chose.
func (s *Service) Chores(ctx context.Context, a Actor) ([]Chore, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return nil, err
	}
	cs, err := s.d.Chores.Chores(ctx, hh)
	if err != nil {
		return nil, err
	}
	out := make([]Chore, len(cs))
	for i, c := range cs {
		if out[i], err = s.chore(ctx, hh, c); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Chore is one chore.
func (s *Service) Chore(ctx context.Context, a Actor, id int64) (Chore, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return Chore{}, err
	}
	c, err := s.d.Chores.Chore(ctx, hh, id)
	if err != nil {
		return Chore{}, err
	}
	return s.chore(ctx, hh, c)
}

// CreateChore adds a chore and puts its upcoming days on the board; invalid input is FieldErrors.
func (s *Service) CreateChore(ctx context.Context, a Actor, in ChoreInput) (Chore, error) {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return Chore{}, err
	}
	c, err := s.d.Chores.CreateChore(ctx, hh, a.AdultID, in, s.boardDay(ctx, hh))
	if err != nil {
		return Chore{}, err
	}
	s.done(a, hh)
	return s.chore(ctx, hh, c)
}

// UpdateChore saves a chore and updates its upcoming days; invalid input is FieldErrors.
func (s *Service) UpdateChore(ctx context.Context, a Actor, id int64, in ChoreInput) (Chore, error) {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return Chore{}, err
	}
	c, err := s.d.Chores.UpdateChore(ctx, hh, a.AdultID, id, in, s.boardDay(ctx, hh))
	if err != nil {
		return Chore{}, err
	}
	s.done(a, hh)
	return s.chore(ctx, hh, c)
}

// ArchiveChore takes a chore off the board, keeping its history.
func (s *Service) ArchiveChore(ctx context.Context, a Actor, id int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Chores.ArchiveChore(ctx, hh, a.AdultID, id, s.boardDay(ctx, hh)); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// ReorderChores puts chores in the order of ids. The chores listed take the places they hold between them now,
// and any left out keep theirs, so a part of the list, like one person's chores, can be reordered alone.
// Each id must be an active chore of the household (ErrNotFound) and listed once (ErrRepeated).
// Archived chores aren't in the order: one put back goes at the end, as a new one does.
func (s *Service) ReorderChores(ctx context.Context, a Actor, ids []int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Chores.ReorderChores(ctx, hh, ids); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// People lists the household's active people, in board order.
func (s *Service) People(ctx context.Context, a Actor) ([]Person, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return nil, err
	}
	ps, err := s.d.Household.People(ctx, hh)
	if err != nil {
		return nil, err
	}
	out := make([]Person, len(ps))
	for i, p := range ps {
		out[i] = newPerson(p)
	}
	return out, nil
}

func (s *Service) fillChores(ctx context.Context, hh int64) {
	if _, err := s.d.Chores.Materialise(ctx, hh, s.boardDay(ctx, hh), chores.Window); err != nil {
		slog.ErrorContext(ctx, "materialise chores", slog.Any("err", err))
	}
}

// CreatePerson adds someone to the household; invalid input is FieldErrors.
func (s *Service) CreatePerson(ctx context.Context, a Actor, in PersonInput) (Person, error) {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return Person{}, err
	}
	p, err := s.d.Household.CreatePerson(ctx, hh, a.AdultID, in)
	if err != nil {
		return Person{}, notFound(err)
	}
	s.fillChores(ctx, hh)
	s.done(a, hh)
	return newPerson(p), nil
}

// UpdatePerson saves someone's details; invalid input is FieldErrors.
func (s *Service) UpdatePerson(ctx context.Context, a Actor, id int64, in PersonInput) (Person, error) {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return Person{}, err
	}
	p, err := s.d.Household.UpdatePerson(ctx, hh, a.AdultID, id, in)
	if err != nil {
		return Person{}, notFound(err)
	}
	s.done(a, hh)
	return newPerson(p), nil
}

// ArchivePerson takes someone off the board, keeping their history, and signs them out.
func (s *Service) ArchivePerson(ctx context.Context, a Actor, id int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if s.d.Restrict != nil {
		if why := s.d.Restrict(ctx, ActionArchivePerson, id); why != "" {
			return &RestrictedError{Reason: why}
		}
	}
	if err := s.d.Household.ArchivePerson(ctx, hh, a.AdultID, id); err != nil {
		return notFound(err)
	}
	if s.d.PersonArchived != nil {
		s.d.PersonArchived(hh, id)
	}
	s.done(a, hh)
	return nil
}

// RestorePerson puts an archived person back on the board.
func (s *Service) RestorePerson(ctx context.Context, a Actor, id int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.RestorePerson(ctx, hh, a.AdultID, id); err != nil {
		return notFound(err)
	}
	s.fillChores(ctx, hh)
	s.done(a, hh)
	return nil
}

// ReorderPeople puts people, and so the board's columns, in the order of ids, as ReorderChores does chores.
// Each id must be an active person of the household (ErrNotFound) and listed once (ErrRepeated).
// Someone restored from the archive goes at the end, as someone new does.
func (s *Service) ReorderPeople(ctx context.Context, a Actor, ids []int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.ReorderPeople(ctx, hh, ids); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}

func (s *Service) keep(a Actor, personID int64) []byte {
	if a.AdultID == personID {
		return a.Session
	}
	return nil
}

// SetPIN sets someone's PIN, which is never read back. An adult's unlocks the displays; a child's opens My money.
func (s *Service) SetPIN(ctx context.Context, a Actor, personID int64, pin string) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	p, err := s.d.Household.Person(ctx, hh, personID)
	if err != nil {
		return notFound(err)
	}
	if p.Kind != household.KindAdult && !s.moduleOn(ctx, hh, modMoney) {
		return ErrKidPINOff
	}
	if err := s.d.Household.SetPIN(ctx, hh, a.AdultID, personID, pin, s.keep(a, personID)); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}

// ClearPIN removes someone's PIN.
func (s *Service) ClearPIN(ctx context.Context, a Actor, personID int64) error {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.ClearPIN(ctx, hh, a.AdultID, personID, s.keep(a, personID)); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}

// Rewards lists the household's rewards in the order an adult chose, then archived ones when archived is set.
func (s *Service) Rewards(ctx context.Context, a Actor, archived bool) ([]Reward, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return nil, err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return nil, ErrModuleOff
	}
	out, err := s.rewards(ctx, hh)
	if err != nil || !archived {
		return out, err
	}
	old, err := s.d.Household.ArchivedRewards(ctx, hh)
	if err != nil {
		return nil, err
	}
	people, err := s.d.Household.AllRewardPeople(ctx, hh)
	if err != nil {
		return nil, err
	}
	for _, r := range old {
		out = append(out, newReward(r, people[r.ID]))
	}
	return out, nil
}

func (s *Service) rewardChange(ctx context.Context, a Actor) (int64, error) {
	hh, err := s.adminChange(ctx, a)
	if err != nil {
		return 0, err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return 0, ErrModuleOff
	}
	return hh, nil
}

func (s *Service) reward(ctx context.Context, hh int64, r dbq.Reward) (Reward, error) {
	people, err := s.d.Household.RewardPeople(ctx, hh, r.ID)
	if err != nil {
		return Reward{}, err
	}
	return newReward(r, people), nil
}

// CreateReward adds a reward; invalid input is FieldErrors.
func (s *Service) CreateReward(ctx context.Context, a Actor, in RewardInput) (Reward, error) {
	hh, err := s.rewardChange(ctx, a)
	if err != nil {
		return Reward{}, err
	}
	r, err := s.d.Household.CreateReward(ctx, hh, a.AdultID, in)
	if err != nil {
		return Reward{}, notFound(err)
	}
	s.done(a, hh)
	return s.reward(ctx, hh, r)
}

// UpdateReward saves a reward; invalid input is FieldErrors.
func (s *Service) UpdateReward(ctx context.Context, a Actor, id int64, in RewardInput) (Reward, error) {
	hh, err := s.rewardChange(ctx, a)
	if err != nil {
		return Reward{}, err
	}
	r, err := s.d.Household.UpdateReward(ctx, hh, a.AdultID, id, in)
	if err != nil {
		return Reward{}, notFound(err)
	}
	s.done(a, hh)
	return s.reward(ctx, hh, r)
}

// ArchiveReward stops a reward being offered.
func (s *Service) ArchiveReward(ctx context.Context, a Actor, id int64) error {
	hh, err := s.rewardChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.ArchiveReward(ctx, hh, a.AdultID, id); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}

// ReorderRewards puts rewards in the order of ids, as ReorderChores does chores.
// Each id must be an active reward of the household (ErrNotFound) and listed once (ErrRepeated).
// A reward restored from the archive goes at the end, as a new one does.
func (s *Service) ReorderRewards(ctx context.Context, a Actor, ids []int64) error {
	hh, err := s.rewardChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.ReorderRewards(ctx, hh, ids); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}

// RestoreReward offers an archived reward again.
func (s *Service) RestoreReward(ctx context.Context, a Actor, id int64) error {
	hh, err := s.rewardChange(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Household.RestoreReward(ctx, hh, a.AdultID, id); err != nil {
		return notFound(err)
	}
	s.done(a, hh)
	return nil
}
