package board

import (
	"context"
	"time"

	"github.com/lukeskelhorn/ingle/internal/avatar"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

// Person kinds.
const (
	KindAdult = "adult"
	KindChild = "child"
)

// Occurrence states.
const (
	StateToDo     = "to_do"
	StateDone     = "done"
	StateAwaiting = "awaiting_approval"
)

// Person is someone in the household. Photo is an avatar name served at /avatars/{Photo}.
// PictureCards is a child's chores showing as big picture cards on the board.
type Person struct {
	ID           int64
	Name         string
	Kind         string
	Colour       string
	Emoji        string
	Photo        string
	HasPIN       bool
	Archived     bool
	PictureCards bool
}

// Board is the board for one board day.
type Board struct {
	Day        string
	Columns    []Column
	Pool       []Occurrence
	Holiday    *Holiday
	Rewards    []Reward
	Lock       Lock
	NextChange time.Time
	Adult      bool
}

// Column is one person on the board: their balance, goal and chores.
type Column struct {
	Person     Person
	Points     int64
	Pence      int64
	Waiting    int
	Goal       *Goal
	DoneToday  int
	TotalToday int
	Today      []Occurrence
	Away       *Holiday
}

// Occurrence is one chore on the board. For is the person a shared chore's copy is for, With the others sharing it.
// PictureEmoji leads it as a picture card, for someone with Person.PictureCards.
type Occurrence struct {
	ID           int64
	Title        string
	Emoji        string
	PictureEmoji string
	DueOn        string
	DueTime      string
	Points       int64
	Pence        int64
	AdultPoints  int64
	State        string
	Pool         bool
	Claimed      bool
	Shared       bool
	Overdue      bool
	OnTheDay     bool
	Until        string
	Flex         string
	LastChance   bool
	CompletionID int64
	CompletedAt  time.Time
	DoneBy       string
	For          int64
	With         []int64
}

// Goal is what someone is saving for and how far they've got.
type Goal struct {
	RewardID      int64
	Title         string
	Emoji         string
	CostPoints    int64
	CostPence     int64
	HavePoints    int64
	HavePence     int64
	Percent       int
	Reached       bool
	Waiting       bool
	MatchedPoints int64
	MatchedPence  int64
	MatchPercent  int
}

// Holiday is a break from chores for everyone, or for one person when PersonID is set.
type Holiday struct {
	ID       int64
	PersonID int64
	StartsOn string
	EndsOn   string
}

// Reward is something to spend points or money on. People is who it's for unless Everyone.
type Reward struct {
	ID          int64
	Title       string
	Description string
	Emoji       string
	CostPoints  int64
	CostPence   int64
	Everyone    bool
	People      []int64
	Archived    bool
}

// Lock is whether the displays are locked, and whether this actor can lock them.
type Lock struct {
	Locked  bool
	Reason  string
	Since   time.Time
	CanLock bool
}

// PersonDetail is one person's sheet on the board.
type PersonDetail struct {
	Person      Person
	Points      int64
	Pence       int64
	HeldPoints  int64
	HeldPence   int64
	Waiting     int
	Goal        *Goal
	WeekPoints  int64
	WeekPence   int64
	Rewards     []RewardOption
	Claims      []Redemption
	Adjustments []Adjustment
}

// RewardOption is a reward someone could claim, and how much more they need for it.
type RewardOption struct {
	Reward     Reward
	NeedPoints int64
	NeedPence  int64
}

// Affordable reports whether they have enough for it now.
func (o RewardOption) Affordable() bool { return o.NeedPoints == 0 && o.NeedPence == 0 }

// Adjustment is points an adult gave or took away by hand.
type Adjustment struct {
	ID     int64
	Points int64
	Note   string
	At     time.Time
	By     string
}

const adjustmentHistory = 30 * 24 * time.Hour

func newPerson(p dbq.Person) Person {
	out := Person{
		ID: p.ID, Name: p.Name, Kind: p.Kind, Colour: p.Colour,
		HasPIN: p.PinHash != nil, Archived: p.ArchivedAt != nil, PictureCards: p.PictureCards == 1,
	}
	switch kind, v := avatar.Parse(p.Avatar); kind {
	case avatar.Emoji:
		out.Emoji = v
	case avatar.Photo:
		out.Photo = v
	}
	return out
}

func newGoal(g *chores.Goal) *Goal {
	if g == nil {
		return nil
	}
	return &Goal{
		RewardID: g.RewardID, Title: g.Title, Emoji: g.Emoji(),
		CostPoints: g.CostPoints, CostPence: g.CostPence,
		HavePoints: g.HavePoints, HavePence: g.HavePence,
		Percent: g.Percent, Reached: g.Reached, Waiting: g.Waiting,
		MatchedPoints: g.MatchedPoints, MatchedPence: g.MatchedPence, MatchPercent: g.MatchPercent,
	}
}

func newHoliday(h *chores.Holiday) *Holiday {
	if h == nil {
		return nil
	}
	out := &Holiday{ID: h.ID, StartsOn: h.StartsOn, EndsOn: h.EndsOn}
	if h.Person != nil {
		out.PersonID = h.Person.ID
	}
	return out
}

func newOccurrence(c chores.Card) Occurrence {
	o := Occurrence{
		ID: c.OccurrenceID, Title: c.Title, Emoji: c.Emoji, PictureEmoji: c.PictureEmoji(), DueOn: c.DueOn,
		Points: c.Points, Pence: c.Pence, AdultPoints: c.AdultPoints,
		State: StateToDo, Pool: c.Pool, Claimed: c.Claimed, Shared: c.Shared, Overdue: c.Overdue,
		OnTheDay: c.OnTheDay, Until: c.Until, Flex: c.Flex, LastChance: c.LastChance,
		CompletionID: c.CompletionID, DoneBy: c.DoneBy, For: c.For,
	}
	if c.DueTime != nil {
		o.DueTime = *c.DueTime
	}
	switch {
	case c.Pending:
		o.State = StateAwaiting
	case c.Done:
		o.State = StateDone
	}
	if c.CompletedAt != 0 {
		o.CompletedAt = time.Unix(c.CompletedAt, 0)
	}
	for _, p := range c.With {
		o.With = append(o.With, p.ID)
	}
	return o
}

func newReward(r dbq.Reward, people []int64) Reward {
	return Reward{
		ID: r.ID, Title: r.Title, Description: r.Description, Emoji: r.Emoji,
		CostPoints: r.CostPoints, CostPence: r.CostPence,
		Everyone: r.Everyone == 1, People: people, Archived: r.ArchivedAt != nil,
	}
}

func occurrences(cards []chores.Card) []Occurrence {
	out := make([]Occurrence, len(cards))
	for i, c := range cards {
		out[i] = newOccurrence(c)
	}
	return out
}

// Board is today's board as the actor sees it.
func (s *Service) Board(ctx context.Context, a Actor) (Board, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return Board{}, err
	}
	b, err := s.d.Chores.Board(ctx, hh, s.boardDay(ctx, hh))
	if err != nil {
		return Board{}, err
	}
	out := Board{
		Day: b.Day, Pool: occurrences(b.Pool), Holiday: newHoliday(b.Holiday),
		NextChange: b.NextChange, Adult: a.IsAdult(),
		Columns: make([]Column, len(b.Columns)),
	}
	for i, c := range b.Columns {
		out.Columns[i] = Column{
			Person: newPerson(c.Person), Points: c.Points, Pence: c.Pence, Waiting: c.Waiting,
			Goal: newGoal(c.Goal), DoneToday: c.DoneToday, TotalToday: c.TotalToday,
			Today: occurrences(c.Cards), Away: newHoliday(c.Away),
		}
	}
	if out.Lock, err = s.lockState(ctx, a, hh); err != nil {
		return Board{}, err
	}
	if s.moduleOn(ctx, hh, modRewards) {
		if out.Rewards, err = s.rewards(ctx, hh); err != nil {
			return Board{}, err
		}
	}
	return out, nil
}

func (s *Service) rewards(ctx context.Context, hh int64) ([]Reward, error) {
	rs, err := s.d.Household.Rewards(ctx, hh)
	if err != nil {
		return nil, err
	}
	people, err := s.d.Household.AllRewardPeople(ctx, hh)
	if err != nil {
		return nil, err
	}
	out := make([]Reward, len(rs))
	for i, r := range rs {
		out[i] = newReward(r, people[r.ID])
	}
	return out, nil
}

// Person is one person's sheet: their balance, this week, the rewards they can claim and what's waiting.
func (s *Service) Person(ctx context.Context, a Actor, personID int64) (PersonDetail, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return PersonDetail{}, err
	}
	loc := s.d.Locale
	loc.Location = s.d.Settings.Location(ctx, hh)
	sum, err := s.d.Chores.PersonSummary(ctx, hh, personID, loc.StartOfWeek(s.now()))
	if err != nil {
		return PersonDetail{}, err
	}
	out := PersonDetail{
		Person: newPerson(sum.Person), Points: sum.Points, Pence: sum.Pence,
		HeldPoints: sum.HeldPoints, HeldPence: sum.HeldPence, Waiting: sum.Waiting,
		Goal: newGoal(sum.Goal), WeekPoints: sum.WeekPoints, WeekPence: sum.WeekPence,
	}
	rewards, err := s.d.Household.RewardsFor(ctx, hh, personID)
	if err != nil {
		return PersonDetail{}, err
	}
	people, err := s.d.Household.AllRewardPeople(ctx, hh)
	if err != nil {
		return PersonDetail{}, err
	}
	for _, rw := range rewards {
		out.Rewards = append(out.Rewards, RewardOption{
			Reward:     newReward(rw, people[rw.ID]),
			NeedPoints: max(0, rw.CostPoints-sum.Points),
			NeedPence:  max(0, rw.CostPence-sum.Pence),
		})
	}
	waiting, err := s.d.Chores.PendingRedemptions(ctx, hh, &personID)
	if err != nil {
		return PersonDetail{}, err
	}
	out.Claims = redemptions(waiting)
	adj, err := s.d.Chores.Adjustments(ctx, hh, personID, s.now().Add(-adjustmentHistory), 5)
	if err != nil {
		return PersonDetail{}, err
	}
	for _, j := range adj {
		out.Adjustments = append(out.Adjustments, Adjustment(j))
	}
	return out, nil
}
