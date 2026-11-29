package board_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/auth"
	"github.com/lukeskelhorn/ingle/internal/calendar"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/locale"
	"github.com/lukeskelhorn/ingle/internal/lock"
	"github.com/lukeskelhorn/ingle/internal/module"
	"github.com/lukeskelhorn/ingle/internal/settings"
	"github.com/lukeskelhorn/ingle/internal/store"
	"github.com/lukeskelhorn/ingle/internal/store/storetest"
)

type fixture struct {
	t        *testing.T
	ctx      context.Context
	svc      *board.Service
	auth     *auth.Service
	st       *store.Store
	set      *settings.Service
	chores   *chores.Service
	people   *household.Service
	mods     *module.Service
	cal      *calendar.Service
	readOnly bool
	refuse   string
	mum      board.Person
	alfie    board.Person
	adult    board.Actor
	display  board.Actor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := storetest.OpenScoped(t, filepath.Join(t.TempDir(), "ingle.db"))
	st := store.New(db)
	uk := locale.UK()
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, uk.Location)
	clock := func() time.Time { return now }

	h, err := st.EnsureHousehold(t.Context(), "Home", now)
	if err != nil {
		t.Fatal(err)
	}
	ctx := store.WithHousehold(t.Context(), h.ID)
	set := settings.New(st)
	if err := set.Ensure(ctx, h.ID, uk.Location); err != nil {
		t.Fatal(err)
	}
	au := auth.New(st, set)
	au.SetClock(clock)
	ch := chores.New(st, set.Location)
	ch.SetDayStart(set.DayStart)
	ch.SetClock(clock)
	hh := household.New(st)
	hh.SetClock(clock)
	lk := lock.New(st, set, au.EndDisplaySessions)
	lk.SetClock(clock)

	mods := testModules(st)
	ch.SetModules(mods.EnabledWith)
	cal := calendar.New(st, set.Location, nil, slog.New(slog.DiscardHandler))

	f := &fixture{t: t, ctx: ctx, auth: au, st: st, set: set, chores: ch, people: hh, mods: mods, cal: cal}
	f.svc = board.New(board.Deps{
		Store: st, Settings: set, Chores: ch, Household: hh, Auth: au, Lock: lk, Locale: uk,
		Modules: mods, Calendars: cal,
		ReadOnly: func(context.Context, int64) (string, bool) { return "Paused for now.", f.readOnly },
		Restrict: func(context.Context, string, int64) string { return f.refuse },
	})
	f.svc.SetClock(clock)

	mum, err := hh.Setup(ctx, h.ID, household.SetupInput{
		HouseholdName: "Home", Person: household.PersonInput{Name: "Mum", Colour: "#E5484D"},
		Email: "mum@example.com", Password: "correct horse battery", PIN: "1234",
	})
	if err != nil {
		t.Fatal(err)
	}
	f.adult = board.Actor{AdultID: mum.ID}
	f.mum = board.Person{ID: mum.ID, Name: "Mum"}
	if f.alfie, err = f.svc.CreatePerson(ctx, f.adult, board.PersonInput{Name: "Alfie", Kind: board.KindChild, Colour: "#46A758"}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetPIN(ctx, f.adult, f.alfie.ID, "4321"); err != nil {
		t.Fatal(err)
	}
	_, dev, err := au.RegisterDisplay(ctx, h.ID, "Kitchen", mum.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.display = board.Actor{DeviceID: dev.ID, Addr: "192.0.2.1"}
	return f
}

func (f *fixture) chore(title, mode string, assignee *int64, approval bool) board.Chore {
	f.t.Helper()
	c, err := f.svc.CreateChore(f.ctx, f.adult, board.ChoreInput{
		Title: title, Mode: mode, AssigneeID: assignee,
		Repeat: board.Recurrence{Kind: chores.RepeatDaily}, StartsOn: "2026-11-02", Points: 5,
		RequiresApproval: approval,
	})
	if err != nil {
		f.t.Fatalf("CreateChore: %v", err)
	}
	return c
}

func (f *fixture) today(personID int64, title string) board.Occurrence {
	f.t.Helper()
	b, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		f.t.Fatal(err)
	}
	if personID == 0 {
		for _, o := range b.Pool {
			if o.Title == title {
				return o
			}
		}
	}
	for _, c := range b.Columns {
		if c.Person.ID != personID {
			continue
		}
		for _, o := range c.Today {
			if o.Title == title {
				return o
			}
		}
	}
	f.t.Fatalf("no %q for %d on the board", title, personID)
	return board.Occurrence{}
}

func TestBoardNeedsSomeone(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Board(f.ctx, board.Actor{}); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if _, err := f.svc.Board(context.Background(), f.display); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("no household: err = %v, want ErrForbidden", err)
	}
}

func TestCompleteThenUndo(t *testing.T) {
	f := newFixture(t)
	f.chore("Bins", board.ModeAssigned, &f.alfie.ID, false)
	o := f.today(f.alfie.ID, "Bins")
	if o.State != board.StateToDo {
		t.Fatalf("state = %q", o.State)
	}
	sub, stop := f.svc.Subscribe(store.HouseholdFrom(f.ctx), "")
	defer stop()
	d, err := f.svc.Complete(f.ctx, f.display, o.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if d.Person.ID != f.alfie.ID || d.Pending {
		t.Fatalf("done = %+v", d)
	}
	select {
	case <-sub.Board:
	default:
		t.Fatal("no board event")
	}
	b, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range b.Columns {
		if c.Person.ID == f.alfie.ID && c.Points != 5 {
			t.Fatalf("points = %d, want 5", c.Points)
		}
	}
	if got := f.today(f.alfie.ID, "Bins"); got.State != board.StateDone {
		t.Fatalf("state = %q, want done", got.State)
	}
	if err := f.svc.Undo(f.ctx, f.display, d.CompletionID); err != nil {
		t.Fatal(err)
	}
	if got := f.today(f.alfie.ID, "Bins"); got.State != board.StateToDo {
		t.Fatalf("after undo state = %q", got.State)
	}
}

func TestOwnClientIsNotTold(t *testing.T) {
	f := newFixture(t)
	hh := store.HouseholdFrom(f.ctx)
	mine, stopMine := f.svc.Subscribe(hh, "tab1")
	defer stopMine()
	other, stopOther := f.svc.Subscribe(hh, "tab2")
	defer stopOther()
	f.chore("Bins", board.ModePool, nil, false)
	o := f.today(0, "Bins")
	<-mine.Board
	<-other.Board
	a := f.display
	a.Client = "tab1"
	if err := f.svc.Claim(f.ctx, a, o.ID, f.alfie.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mine.Board:
		t.Fatal("the client that claimed was told")
	default:
	}
	select {
	case <-other.Board:
	default:
		t.Fatal("the other client wasn't told")
	}
}

func TestClaimAndRelease(t *testing.T) {
	f := newFixture(t)
	f.chore("Hoover", board.ModePool, nil, false)
	o := f.today(0, "Hoover")
	if err := f.svc.Claim(f.ctx, f.display, o.ID, 0); !errors.Is(err, board.ErrNoPerson) {
		t.Fatalf("no person: err = %v", err)
	}
	if err := f.svc.Claim(f.ctx, f.display, o.ID, f.alfie.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.today(f.alfie.ID, "Hoover"); !got.Claimed {
		t.Fatalf("not claimed: %+v", got)
	}
	if err := f.svc.Claim(f.ctx, f.display, o.ID, f.mum.ID); !errors.Is(err, board.ErrAlreadyClaimed) {
		t.Fatalf("second claim: err = %v", err)
	}
	if err := f.svc.Release(f.ctx, f.display, o.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Release(f.ctx, f.display, o.ID); !errors.Is(err, board.ErrNotClaimedByYou) {
		t.Fatalf("release again: err = %v", err)
	}
	f.today(0, "Hoover")
}

func TestApprovalsNeedAnAdult(t *testing.T) {
	f := newFixture(t)
	f.chore("Tidy room", board.ModeAssigned, &f.alfie.ID, true)
	o := f.today(f.alfie.ID, "Tidy room")
	d, err := f.svc.Complete(f.ctx, f.display, o.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Pending || f.today(f.alfie.ID, "Tidy room").State != board.StateAwaiting {
		t.Fatalf("not awaiting approval: %+v", d)
	}
	if _, err := f.svc.Approvals(f.ctx, f.display); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("display approvals: err = %v", err)
	}
	if err := f.svc.Approve(f.ctx, f.display, d.CompletionID); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("display approve: err = %v", err)
	}
	ap, err := f.svc.Approvals(f.ctx, f.adult)
	if err != nil {
		t.Fatal(err)
	}
	if len(ap.Completions) != 1 || ap.Completions[0].ID != d.CompletionID || ap.Completions[0].Person.Name != "Alfie" {
		t.Fatalf("approvals = %+v", ap)
	}
	unlocked := f.display
	unlocked.AdultID = f.mum.ID
	if err := f.svc.Approve(f.ctx, unlocked, d.CompletionID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Approve(f.ctx, f.adult, d.CompletionID); !errors.Is(err, board.ErrNotPending) {
		t.Fatalf("approve twice: err = %v", err)
	}
	if err := f.svc.Reverse(f.ctx, f.adult, d.CompletionID); err != nil {
		t.Fatal(err)
	}
}

func TestRewardClaims(t *testing.T) {
	f := newFixture(t)
	rw, err := f.svc.CreateReward(f.ctx, f.adult, board.RewardInput{Title: "Ice cream", Emoji: "🍦", CostPoints: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ClaimReward(f.ctx, f.display, rw.ID, f.alfie.ID); !errors.Is(err, board.ErrInsufficientBalance) {
		t.Fatalf("too poor: err = %v", err)
	}
	f.chore("Bins", board.ModeAssigned, &f.alfie.ID, false)
	if _, err := f.svc.Complete(f.ctx, f.display, f.today(f.alfie.ID, "Bins").ID, 0); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Person(f.ctx, f.display, f.alfie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rewards) != 1 || !p.Rewards[0].Affordable() || p.Rewards[0].Reward.Emoji != "🍦" {
		t.Fatalf("rewards = %+v", p.Rewards)
	}
	c, err := f.svc.ClaimReward(f.ctx, f.display, rw.ID, f.alfie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Approved {
		t.Fatal("a display claim was approved without an adult")
	}
	if err := f.svc.DeclineRedemption(f.ctx, f.display, c.RedemptionID); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("display decline: err = %v", err)
	}
	ap, err := f.svc.Approvals(f.ctx, f.adult)
	if err != nil {
		t.Fatal(err)
	}
	if len(ap.Redemptions) != 1 || ap.Redemptions[0].Title != "Ice cream" {
		t.Fatalf("redemptions = %+v", ap.Redemptions)
	}
	if err := f.svc.ApproveRedemption(f.ctx, f.adult, c.RedemptionID); err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.Board(f.ctx, f.adult)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Rewards) != 1 {
		t.Fatalf("board rewards = %+v", b.Rewards)
	}
}

func TestDoForNeedsAnAdultPIN(t *testing.T) {
	f := newFixture(t)
	f.chore("Feed cat", board.ModeAssigned, &f.alfie.ID, false)
	o := f.today(f.alfie.ID, "Feed cat")
	if _, err := f.svc.DoFor(f.ctx, f.display, o.ID, f.alfie.ID, board.DoForAdult{}); !errors.Is(err, board.ErrNoAdult) {
		t.Fatalf("no adult: err = %v", err)
	}
	if _, err := f.svc.DoFor(f.ctx, f.display, o.ID, f.alfie.ID, board.DoForAdult{AdultID: f.mum.ID, PIN: "9999"}); !errors.Is(err, board.ErrBadPIN) {
		t.Fatalf("wrong PIN: err = %v", err)
	}
	d, err := f.svc.DoFor(f.ctx, f.display, o.ID, f.alfie.ID, board.DoForAdult{AdultID: f.mum.ID, PIN: "1234"})
	if err != nil {
		t.Fatal(err)
	}
	if d.By.ID != f.mum.ID || d.Person.ID != f.alfie.ID {
		t.Fatalf("done = %+v", d)
	}
}

func TestReadOnly(t *testing.T) {
	f := newFixture(t)
	f.chore("Bins", board.ModeAssigned, &f.alfie.ID, false)
	o := f.today(f.alfie.ID, "Bins")
	f.readOnly = true
	_, err := f.svc.Complete(f.ctx, f.display, o.ID, 0)
	if !errors.Is(err, board.ErrReadOnly) {
		t.Fatalf("err = %v, want ErrReadOnly", err)
	}
	if msg, _ := board.Message(err); msg != "Paused for now." {
		t.Fatalf("message = %q", msg)
	}
	if _, err := f.svc.CreateChore(f.ctx, f.adult, board.ChoreInput{Title: "X"}); !errors.Is(err, board.ErrReadOnly) {
		t.Fatalf("admin: err = %v, want ErrReadOnly", err)
	}
	if _, err := f.svc.Board(f.ctx, f.display); err != nil {
		t.Fatalf("reading while read-only: %v", err)
	}
	if err := f.svc.Lock(f.ctx, f.adult); err != nil {
		t.Fatalf("locking while read-only: %v", err)
	}
}

func TestLockAndUnlock(t *testing.T) {
	f := newFixture(t)
	f.chore("Bins", board.ModeAssigned, &f.alfie.ID, false)
	o := f.today(f.alfie.ID, "Bins")
	if err := f.svc.Lock(f.ctx, f.display); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.LockState(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Locked || st.Reason != lock.Manual {
		t.Fatalf("lock = %+v", st)
	}
	if _, err := f.svc.Complete(f.ctx, f.display, o.ID, 0); !errors.Is(err, board.ErrLocked) {
		t.Fatalf("complete while locked: err = %v", err)
	}
	if _, err := f.svc.Board(f.ctx, f.display); !errors.Is(err, board.ErrLocked) {
		t.Fatalf("board while locked: err = %v", err)
	}
	if _, err := f.svc.Board(f.ctx, f.adult); err != nil {
		t.Fatalf("phone board while locked: %v", err)
	}
	if err := f.svc.UnlockByPhone(f.ctx, f.display); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("display unlock by phone: err = %v", err)
	}
	if err := f.svc.UnlockDisplay(f.ctx, f.display, f.mum.ID, true, "0000"); !errors.Is(err, board.ErrBadPIN) {
		t.Fatalf("wrong PIN: err = %v", err)
	}
	if err := f.svc.UnlockByPhone(f.ctx, f.adult); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.svc.LockState(f.ctx, f.adult); st.Locked {
		t.Fatal("still locked")
	}
	if _, err := f.svc.Approvals(f.ctx, f.display); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("admin unlocked by unlocking the board: err = %v", err)
	}
}

func TestMoneyNeedsOwnPINOnADisplay(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Money(f.ctx, f.display, f.alfie.ID, ""); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("no token: err = %v", err)
	}
	unlocked := f.display
	unlocked.AdultID = f.mum.ID
	if _, err := f.svc.Money(f.ctx, unlocked, f.alfie.ID, ""); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("admin unlocked: err = %v", err)
	}
	if _, err := f.svc.CheckMoneyPIN(f.ctx, f.display, f.alfie.ID, "1111"); !errors.Is(err, board.ErrBadPIN) {
		t.Fatalf("wrong PIN: err = %v", err)
	}
	token, err := f.svc.CheckMoneyPIN(f.ctx, f.display, f.alfie.ID, "4321")
	if err != nil {
		t.Fatal(err)
	}
	m, err := f.svc.Money(f.ctx, f.display, f.alfie.ID, token)
	if err != nil {
		t.Fatal(err)
	}
	if m.Person.ID != f.alfie.ID {
		t.Fatalf("money = %+v", m)
	}
	if _, err := f.svc.Money(f.ctx, f.display, f.mum.ID, token); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("someone else's token: err = %v", err)
	}
	if _, err := f.svc.CheckMoneyPIN(f.ctx, f.adult, f.alfie.ID, "4321"); !errors.Is(err, board.ErrNotDisplay) {
		t.Fatalf("PIN off a display: err = %v", err)
	}
	if _, err := f.svc.Money(f.ctx, f.adult, f.alfie.ID, ""); err != nil {
		t.Fatalf("adult on their phone: %v", err)
	}
	if _, _, err := f.svc.MoneyHistory(f.ctx, f.adult, f.alfie.ID, "", 1<<40); err != nil {
		t.Fatal(err)
	}
}

func TestAdminNeedsAnAdult(t *testing.T) {
	f := newFixture(t)
	in := board.ChoreInput{Title: "Bins", Mode: board.ModePool, Repeat: board.Recurrence{Kind: chores.RepeatDaily}, StartsOn: "2026-11-02"}
	if _, err := f.svc.CreateChore(f.ctx, f.display, in); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("display: err = %v", err)
	}
	if _, err := f.svc.CreateChore(f.ctx, f.adult, board.ChoreInput{}); !errors.As(err, new(board.FieldErrors)) {
		t.Fatalf("empty chore: err = %v, want FieldErrors", err)
	}
	c, err := f.svc.CreateChore(f.ctx, f.adult, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Title = "Recycling"
	if c, err = f.svc.UpdateChore(f.ctx, f.adult, c.ID, in); err != nil || c.Title != "Recycling" {
		t.Fatalf("update = %+v, %v", c, err)
	}
	if err := f.svc.ArchiveChore(f.ctx, f.adult, c.ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ := f.svc.Chores(f.ctx, f.adult); len(cs) != 0 {
		t.Fatalf("chores = %+v", cs)
	}
}

func TestArchivePersonCanBeRestricted(t *testing.T) {
	f := newFixture(t)
	isla, err := f.svc.CreatePerson(f.ctx, f.adult, board.PersonInput{Name: "Isla", Kind: board.KindChild, Colour: "#FFC53D"})
	if err != nil {
		t.Fatal(err)
	}
	f.refuse = "Not on this plan."
	err = f.svc.ArchivePerson(f.ctx, f.adult, isla.ID)
	if !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if msg, _ := board.Message(err); msg != "Not on this plan." {
		t.Fatalf("message = %q", msg)
	}
	f.refuse = ""
	if err := f.svc.ArchivePerson(f.ctx, f.adult, isla.ID); err != nil {
		t.Fatal(err)
	}
	people, err := f.svc.People(f.ctx, f.adult)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range people {
		if p.ID == isla.ID {
			t.Fatal("Isla still listed")
		}
	}
	if err := f.svc.RestorePerson(f.ctx, f.adult, isla.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPersonHasNoSecrets(t *testing.T) {
	f := newFixture(t)
	p, err := f.svc.Person(f.ctx, f.display, f.alfie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Person.HasPIN || p.Person.Kind != board.KindChild {
		t.Fatalf("person = %+v", p.Person)
	}
	if _, err := f.svc.Person(f.ctx, f.display, 9999); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("missing: err = %v", err)
	}
}
