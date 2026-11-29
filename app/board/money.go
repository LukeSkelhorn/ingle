package board

import (
	"context"
	"time"

	"github.com/lukeskelhorn/ingle/internal/auth"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/store"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

// Money is one person's My money.
type Money struct {
	Person     Person
	Points     int64
	Pence      int64
	HeldPoints int64
	HeldPence  int64
	WeekPoints int64
	WeekPence  int64
	Goal       *Goal
	Claims     []HistoryItem
	Waiting    *Transfer
	Declined   *Transfer
	Bank       *BankBalance
	Interest   *Interest
	History    []HistoryItem
	Next       int64
}

// HistoryItem is one line of someone's money history.
type HistoryItem struct {
	ID      int64
	Kind    string
	Title   string
	Emoji   string
	DueTime string
	Note    string
	For     string
	Points  int64
	Pence   int64
	At      time.Time
}

// Transfer is a request to move money to someone's bank.
type Transfer struct {
	ID          int64
	Pence       int64
	Status      string
	Reason      string
	RequestedAt time.Time
}

// BankBalance is the balance of someone's linked bank account, as last set.
type BankBalance struct {
	Label     string
	Pence     int64
	Source    string
	UpdatedAt time.Time
}

// Interest is the interest someone earns: the rate in basis points, on what, the most it pays
// in a month (0 for no limit), and what it's paid so far. NextYearPoints and NextYearPence are about
// what each balance becomes this time next year if they keep saving it; 0 when it's empty or earns no interest.
type Interest struct {
	RateBP         int64
	Money          bool
	Points         bool
	CapPoints      int64
	CapPence       int64
	PointsSoFar    int64
	PenceSoFar     int64
	NextYearPoints int64
	NextYearPence  int64
}

const (
	moneyHistoryDays = 30
	declinedShown    = 7 * 24 * time.Hour
)

func newHistory(items []chores.HistoryItem) []HistoryItem {
	out := make([]HistoryItem, len(items))
	for i, h := range items {
		out[i] = HistoryItem{
			ID: h.ID, Kind: h.Kind, Title: h.Title, Emoji: h.Emoji, DueTime: h.DueTime,
			Note: h.Note, For: h.For, Points: h.Points, Pence: h.Pence, At: time.Unix(h.At, 0),
		}
	}
	return out
}

func newTransfer(t *dbq.TransferRequest) *Transfer {
	if t == nil {
		return nil
	}
	return &Transfer{ID: t.ID, Pence: t.Pence, Status: t.Status, Reason: t.Reason, RequestedAt: time.Unix(t.RequestedAt, 0)}
}

// How long a token from CheckMoneyPIN lasts: MoneyTokenIdle after it was last used, and never more than MoneyTokenMax.
const (
	MoneyTokenIdle = auth.MoneyTokenTTL
	MoneyTokenMax  = auth.MoneyTokenMax
)

// CheckMoneyPIN checks personID's own PIN on a display and returns a short-lived token for their My money.
func (s *Service) CheckMoneyPIN(ctx context.Context, a Actor, personID int64, pin string) (string, error) {
	hh, err := s.moneyHousehold(ctx, a, personID)
	if err != nil {
		return "", err
	}
	return s.d.Auth.CheckMoneyPIN(ctx, a.device(hh), personID, pin, a.Addr)
}

func (s *Service) moneyHousehold(ctx context.Context, a Actor, personID int64) (int64, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return 0, err
	}
	if !s.moduleOn(ctx, hh, modMoney) {
		return 0, ErrModuleOff
	}
	p, err := s.d.Household.Person(ctx, hh, personID)
	if err != nil {
		return 0, notFound(err)
	}
	if p.ArchivedAt != nil {
		return 0, ErrNotFound
	}
	return hh, nil
}

// CanSeeMoney reports whether the actor can open personID's My money: an adult on their own
// device can; on a display it takes the token from CheckMoneyPIN, even with admin unlocked.
func (s *Service) CanSeeMoney(ctx context.Context, a Actor, personID int64, token string) bool {
	if a.personal() {
		return true
	}
	who, ok := s.d.Auth.MoneyToken(a.device(store.HouseholdFrom(ctx)), token)
	return ok && who == personID
}

func (s *Service) moneyAccess(ctx context.Context, a Actor, personID int64, token string) (int64, error) {
	hh, err := s.moneyHousehold(ctx, a, personID)
	if err != nil {
		return 0, err
	}
	if !s.CanSeeMoney(ctx, a, personID, token) {
		return 0, ErrPINRequired
	}
	return hh, nil
}

// Money is personID's balance, goal, bank and the last 30 days of history. On a display, token is from CheckMoneyPIN.
func (s *Service) Money(ctx context.Context, a Actor, personID int64, token string) (Money, error) {
	hh, err := s.moneyAccess(ctx, a, personID, token)
	if err != nil {
		return Money{}, err
	}
	loc := s.d.Locale
	loc.Location = s.d.Settings.Location(ctx, hh)
	sum, err := s.d.Chores.PersonSummary(ctx, hh, personID, loc.StartOfWeek(s.now()))
	if err != nil {
		return Money{}, err
	}
	out := Money{
		Person: newPerson(sum.Person), Points: sum.Points, Pence: sum.Pence,
		HeldPoints: sum.HeldPoints, HeldPence: sum.HeldPence,
		WeekPoints: sum.WeekPoints, WeekPence: sum.WeekPence,
	}
	if s.moduleOn(ctx, hh, modRewards) {
		out.Goal = newGoal(sum.Goal)
		claims, err := s.d.Chores.WaitingClaims(ctx, hh, personID)
		if err != nil {
			return Money{}, err
		}
		out.Claims = newHistory(claims)
	}
	bank, err := s.d.Chores.BankStatus(ctx, hh, personID, s.now().Add(-declinedShown))
	if err != nil {
		return Money{}, err
	}
	out.Waiting, out.Declined = newTransfer(bank.Waiting), newTransfer(bank.Declined)
	inBank, err := s.d.Chores.PersonBank(ctx, hh, personID)
	if err != nil {
		return Money{}, err
	}
	if inBank != nil {
		out.Bank = &BankBalance{Label: inBank.Label, Pence: inBank.Pence, Source: inBank.Source, UpdatedAt: inBank.UpdatedAt}
	}
	in, err := s.d.Chores.InterestSettings(ctx, hh)
	if err != nil {
		return Money{}, err
	}
	if in.Earns(sum.Person) {
		points, pence, err := s.d.Chores.InterestTotals(ctx, hh, personID)
		if err != nil {
			return Money{}, err
		}
		out.Interest = &Interest{
			RateBP: in.RateBP, Money: in.Money, Points: in.Points, CapPoints: in.CapPoints, CapPence: in.CapPence,
			PointsSoFar: points, PenceSoFar: pence,
		}
		if in.Points && sum.Points > 0 {
			out.Interest.NextYearPoints = chores.InterestAfter(sum.Points, in.RateBP, in.CapPoints, 12)
		}
		if in.Money && sum.Pence > 0 {
			out.Interest.NextYearPence = chores.InterestAfter(sum.Pence, in.RateBP, in.CapPence, 12)
		}
	}
	items, next, err := s.d.Chores.History(ctx, hh, personID, s.now().AddDate(0, 0, -moneyHistoryDays), 0)
	if err != nil {
		return Money{}, err
	}
	out.History, out.Next = newHistory(items), next
	return out, nil
}

// MoneyHistory is the page of personID's money history before the cursor before, and the cursor for the next page.
func (s *Service) MoneyHistory(ctx context.Context, a Actor, personID int64, token string, before int64) ([]HistoryItem, int64, error) {
	hh, err := s.moneyAccess(ctx, a, personID, token)
	if err != nil {
		return nil, 0, err
	}
	items, next, err := s.d.Chores.History(ctx, hh, personID, time.Time{}, before)
	if err != nil {
		return nil, 0, err
	}
	return newHistory(items), next, nil
}
