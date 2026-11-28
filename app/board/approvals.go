package board

import (
	"context"
	"time"

	"github.com/lukeskelhorn/ingle/internal/chores"
)

// Completion and claim statuses.
const (
	StatusPending  = chores.StatusPending
	StatusApproved = chores.StatusApproved
	StatusRejected = chores.StatusRejected
)

// Completion is a chore someone did, for an adult to check.
type Completion struct {
	ID           int64
	OccurrenceID int64
	Status       string
	CompletedAt  time.Time
	ReviewedAt   time.Time
	Points       int64
	Pence        int64
	Person       Person
	ReviewerName string
	ForName      string
	Title        string
	Emoji        string
	DueOn        string
	DueTime      string
	CanReverse   bool
}

// Redemption is someone's claim on a reward.
type Redemption struct {
	ID          int64
	RewardID    int64
	Status      string
	RequestedAt time.Time
	Points      int64
	Pence       int64
	Person      Person
	Title       string
	Emoji       string
}

// Approvals is what's waiting for an adult.
type Approvals struct {
	Completions []Completion
	Redemptions []Redemption
}

func newCompletion(c chores.CompletionDetail) Completion {
	out := Completion{
		ID: c.ID, OccurrenceID: c.OccurrenceID, Status: c.Status, CompletedAt: time.Unix(c.CompletedAt, 0),
		Points: c.Points, Pence: c.Pence, Person: newPerson(c.Person), ReviewerName: c.ReviewerName,
		ForName: c.ForName, Title: c.Title, Emoji: c.Emoji, DueOn: c.DueOn, CanReverse: c.CanReverse,
	}
	if c.ReviewedAt != nil {
		out.ReviewedAt = time.Unix(*c.ReviewedAt, 0)
	}
	if c.DueTime != nil {
		out.DueTime = *c.DueTime
	}
	return out
}

func newRedemption(d chores.RedemptionDetail) Redemption {
	return Redemption{
		ID: d.ID, RewardID: d.RewardID, Status: d.Status, RequestedAt: time.Unix(d.RequestedAt, 0),
		Points: d.Points, Pence: d.Pence, Person: newPerson(d.Person), Title: d.Title, Emoji: d.Emoji,
	}
}

func redemptions(ds []chores.RedemptionDetail) []Redemption {
	out := make([]Redemption, len(ds))
	for i, d := range ds {
		out[i] = newRedemption(d)
	}
	return out
}

// Approvals lists the completions and reward claims waiting for an adult.
func (s *Service) Approvals(ctx context.Context, a Actor) (Approvals, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return Approvals{}, err
	}
	all, err := s.d.Chores.Completions(ctx, hh)
	if err != nil {
		return Approvals{}, err
	}
	var out Approvals
	for _, c := range all {
		if c.Pending() {
			out.Completions = append(out.Completions, newCompletion(c))
		}
	}
	if s.moduleOn(ctx, hh, modRewards) {
		claims, err := s.d.Chores.PendingRedemptions(ctx, hh, nil)
		if err != nil {
			return Approvals{}, err
		}
		out.Redemptions = redemptions(claims)
	}
	return out, nil
}

// Completion is one completion, for an adult to check.
func (s *Service) Completion(ctx context.Context, a Actor, id int64) (Completion, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return Completion{}, err
	}
	if err := s.unlocked(ctx, a, hh); err != nil {
		return Completion{}, err
	}
	c, err := s.d.Chores.Completion(ctx, hh, id)
	if err != nil {
		return Completion{}, err
	}
	return newCompletion(c), nil
}

// Redemption is one waiting reward claim, for an adult to check.
func (s *Service) Redemption(ctx context.Context, a Actor, id int64) (Redemption, error) {
	hh, err := s.adult(ctx, a)
	if err != nil {
		return Redemption{}, err
	}
	if err := s.unlocked(ctx, a, hh); err != nil {
		return Redemption{}, err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return Redemption{}, ErrModuleOff
	}
	d, err := s.d.Chores.Redemption(ctx, hh, id)
	if err != nil {
		return Redemption{}, err
	}
	if !d.Pending() {
		return Redemption{}, ErrNotPending
	}
	return newRedemption(d), nil
}

func (s *Service) review(ctx context.Context, a Actor, module string, id int64, fn func(ctx context.Context, hh, id, reviewerID int64) error) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	if module != "" && !s.moduleOn(ctx, hh, module) {
		return ErrModuleOff
	}
	if err := requireAdult(a); err != nil {
		return err
	}
	if err := fn(ctx, hh, id, a.AdultID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// Approve counts a completion that was waiting for an adult.
func (s *Service) Approve(ctx context.Context, a Actor, completionID int64) error {
	return s.review(ctx, a, "", completionID, s.d.Chores.Approve)
}

// Reject doesn't count a completion, and puts the chore back on the board.
func (s *Service) Reject(ctx context.Context, a Actor, completionID int64) error {
	return s.review(ctx, a, "", completionID, s.d.Chores.Reject)
}

// Reverse takes back a counted completion's points and puts the chore back on the board.
func (s *Service) Reverse(ctx context.Context, a Actor, completionID int64) error {
	return s.review(ctx, a, "", completionID, s.d.Chores.Reverse)
}

// ApproveRedemption approves a reward claim, spending its points.
func (s *Service) ApproveRedemption(ctx context.Context, a Actor, redemptionID int64) error {
	return s.review(ctx, a, modRewards, redemptionID, s.d.Chores.ApproveRedemption)
}

// DeclineRedemption turns down a reward claim and frees its points.
func (s *Service) DeclineRedemption(ctx context.Context, a Actor, redemptionID int64) error {
	return s.review(ctx, a, modRewards, redemptionID, s.d.Chores.DeclineRedemption)
}

// CancelRedemption withdraws a waiting reward claim; anyone at the board can.
func (s *Service) CancelRedemption(ctx context.Context, a Actor, redemptionID int64) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return ErrModuleOff
	}
	if err := s.d.Chores.CancelRedemption(ctx, hh, redemptionID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// Claimed is a reward claim just made; it's approved at once when an adult made it.
type Claimed struct {
	RedemptionID int64
	Approved     bool
	Person       Person
}

// ClaimReward claims a reward for personID.
func (s *Service) ClaimReward(ctx context.Context, a Actor, rewardID, personID int64) (Claimed, error) {
	hh, err := s.change(ctx, a)
	if err != nil {
		return Claimed{}, err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return Claimed{}, ErrModuleOff
	}
	if personID == 0 {
		return Claimed{}, ErrNoPerson
	}
	var approver *int64
	if a.IsAdult() {
		approver = &a.AdultID
	}
	red, err := s.d.Chores.ClaimReward(ctx, hh, rewardID, personID, approver)
	if err != nil {
		return Claimed{}, err
	}
	s.done(a, hh)
	out := Claimed{RedemptionID: red.ID, Approved: red.Status == chores.StatusApproved}
	out.Person, _ = s.person(ctx, hh, personID)
	return out, nil
}

// SetGoal makes a reward what personID is saving for.
func (s *Service) SetGoal(ctx context.Context, a Actor, personID, rewardID int64) (Reward, error) {
	hh, err := s.change(ctx, a)
	if err != nil {
		return Reward{}, err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return Reward{}, ErrModuleOff
	}
	rw, err := s.d.Chores.SetGoal(ctx, hh, personID, rewardID)
	if err != nil {
		return Reward{}, err
	}
	s.done(a, hh)
	if rw.Emoji == "" {
		rw.Emoji = chores.DefaultGoalEmoji
	}
	return newReward(rw, nil), nil
}

// ClearGoal stops personID saving for a reward.
func (s *Service) ClearGoal(ctx context.Context, a Actor, personID int64) error {
	hh, err := s.change(ctx, a)
	if err != nil {
		return err
	}
	if !s.moduleOn(ctx, hh, modRewards) {
		return ErrModuleOff
	}
	if err := s.d.Chores.ClearGoal(ctx, hh, personID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}
