package board_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/module"
	"github.com/lukeskelhorn/ingle/internal/settings"
	"github.com/lukeskelhorn/ingle/internal/store"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

type testModule struct {
	id       string
	requires []string
}

func (m testModule) ID() string                 { return m.id }
func (m testModule) Name() string               { return m.id }
func (m testModule) Description() string        { return "" }
func (m testModule) Requires() []string         { return m.requires }
func (m testModule) DefaultOn() bool            { return true }
func (m testModule) Routes(module.Router)       {}
func (m testModule) AdminNav() []module.NavItem { return nil }
func (m testModule) Loops() []module.Loop       { return nil }

func testModules(st *store.Store) *module.Service {
	reg := module.NewRegistry()
	for _, id := range []string{board.ModuleRewards, board.ModuleMoney, board.ModulePhotos, board.ModuleCalendar, board.ModuleCountdowns} {
		reg.Register(testModule{id: id})
	}
	return module.NewService(st, reg)
}

func (f *fixture) hh() int64 { return store.HouseholdFrom(f.ctx) }

func (f *fixture) setModules(want map[string]bool) {
	f.t.Helper()
	st, err := f.mods.State(f.ctx, f.hh())
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.mods.Set(f.ctx, f.hh(), &f.mum.ID, f.mods.Registry().Plan(st.On, want).Final); err != nil {
		f.t.Fatal(err)
	}
}

// otherHousehold is a second household, with its own adult, child and display.
type otherHousehold struct {
	ctx     context.Context
	hh      int64
	adult   board.Actor
	display board.Actor
	child   board.Person
}

func (f *fixture) otherHousehold() otherHousehold {
	f.t.Helper()
	h, err := f.st.Q.CreateHousehold(store.AsSystem(f.t.Context()), dbq.CreateHouseholdParams{Name: "Next door", CreatedAt: 1})
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := store.WithHousehold(f.t.Context(), h.ID)
	if err := f.set.Ensure(ctx, h.ID, time.UTC); err != nil {
		f.t.Fatal(err)
	}
	dad, err := f.people.Setup(ctx, h.ID, household.SetupInput{
		HouseholdName: "Next door", Person: household.PersonInput{Name: "Dad", Colour: "#0090FF"},
		Email: "dad@example.com", Password: "correct horse battery", PIN: "5678",
	})
	if err != nil {
		f.t.Fatal(err)
	}
	o := otherHousehold{ctx: ctx, hh: h.ID, adult: board.Actor{AdultID: dad.ID}}
	if o.child, err = f.svc.CreatePerson(ctx, o.adult, board.PersonInput{Name: "Isla", Kind: board.KindChild, Colour: "#FFC53D"}); err != nil {
		f.t.Fatal(err)
	}
	if err := f.svc.SetPIN(ctx, o.adult, o.child.ID, "8765"); err != nil {
		f.t.Fatal(err)
	}
	_, dev, err := f.auth.RegisterDisplay(ctx, h.ID, "Hall", dad.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	o.display = board.Actor{DeviceID: dev.ID, Addr: "192.0.2.2"}
	return o
}

func TestHousehold(t *testing.T) {
	f := newFixture(t)
	if err := f.set.Update(f.ctx, f.hh(), f.mum.ID, settings.Input{
		HouseholdName: "The Smiths", Timezone: "Europe/London", DayStartsAt: "04:00", AdminIdleMinutes: 3,
		ScreensaverIdleMinutes: 7, CalendarIdleMinutes: 2, CalendarChores: true, LockFrom: "09:00", LockUntil: "15:00",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Household(f.ctx, board.Actor{}); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("nobody: err = %v", err)
	}
	for _, a := range []board.Actor{f.adult, f.display} {
		h, err := f.svc.Household(f.ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if h.Name != "The Smiths" || h.TimeZone != "Europe/London" || h.Currency != "GBP" || h.HourCycle != "h23" ||
			h.DateLayout != "02/01/2006" || h.WeekStart != time.Monday || h.DayStartsAt != "04:00" || h.Today != "2026-11-02" ||
			h.ScreensaverIdleMinutes != 7 || h.CalendarIdleMinutes != 2 || h.AdminIdleMinutes != 3 || !h.CalendarChores {
			t.Fatalf("household = %+v", h)
		}
		if len(h.Modules) != 5 || !h.ModuleOn(board.ModuleCalendar) || h.ModuleOn("nope") {
			t.Fatalf("modules = %+v", h.Modules)
		}
	}

	if err := f.svc.Lock(f.ctx, f.adult); err != nil {
		t.Fatal(err)
	}
	h, err := f.svc.Household(f.ctx, f.display)
	if err != nil {
		t.Fatalf("locked display: %v", err)
	}
	if h.Name != "" || h.TimeZone != "Europe/London" {
		t.Fatalf("locked display sees %+v", h)
	}
	if h, _ := f.svc.Household(f.ctx, f.adult); h.Name != "The Smiths" {
		t.Fatalf("adult while locked sees name %q", h.Name)
	}

	o := f.otherHousehold()
	if h, err := f.svc.Household(o.ctx, o.display); err != nil || h.Name != "Next door" || h.TimeZone != "UTC" {
		t.Fatalf("other household = %+v, %v", h, err)
	}
}

func TestHouseholdModules(t *testing.T) {
	f := newFixture(t)
	f.mods.Registry().Register(testModule{id: "extra", requires: []string{board.ModuleCalendar}})
	f.mods.Invalidate(f.hh())
	f.setModules(map[string]bool{board.ModuleRewards: false, board.ModuleCalendar: false})
	h, err := f.svc.Household(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	if h.ModuleOn(board.ModuleRewards) || h.ModuleOn(board.ModuleCalendar) || h.ModuleOn("extra") || !h.ModuleOn(board.ModuleMoney) {
		t.Fatalf("modules = %+v", h.Modules)
	}
	extra := h.Modules[len(h.Modules)-1]
	if extra.ID != "extra" || len(extra.Requires) != 1 || extra.Requires[0] != board.ModuleCalendar {
		t.Fatalf("extra = %+v", extra)
	}
	f.setModules(map[string]bool{"extra": true})
	if h, _ = f.svc.Household(f.ctx, f.display); !h.ModuleOn("extra") || !h.ModuleOn(board.ModuleCalendar) {
		t.Fatalf("turning on extra didn't turn on what it needs: %+v", h.Modules)
	}
}

func TestPictureCards(t *testing.T) {
	f := newFixture(t)
	p, err := f.svc.UpdatePerson(f.ctx, f.adult, f.alfie.ID, board.PersonInput{
		Name: "Alfie", Kind: board.KindChild, Colour: "#46A758", PictureCards: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !p.PictureCards {
		t.Fatalf("person = %+v", p)
	}
	f.chore("Feed the dog", board.ModeAssigned, &f.alfie.ID, false)
	b, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range b.Columns {
		if c.Person.ID == f.alfie.ID && (!c.Person.PictureCards || c.Today[0].PictureEmoji == "") {
			t.Fatalf("column = %+v", c)
		}
		if c.Person.ID == f.mum.ID && c.Person.PictureCards {
			t.Fatal("Mum has picture cards")
		}
	}
}

func TestLockIsNotEchoedToItsClient(t *testing.T) {
	f := newFixture(t)
	mine, stopMine := f.svc.Subscribe(f.hh(), "tab1")
	defer stopMine()
	other, stopOther := f.svc.Subscribe(f.hh(), "tab2")
	defer stopOther()
	phone := f.adult
	phone.Client = "tab1"
	for _, change := range []func() error{
		func() error { return f.svc.Lock(f.ctx, phone) },
		func() error { return f.svc.UnlockByPhone(f.ctx, phone) },
	} {
		if err := change(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-mine.Lock:
			t.Fatal("the client that changed the lock was told")
		default:
		}
		select {
		case <-other.Lock:
		default:
			t.Fatal("the other client wasn't told")
		}
	}
	f.svc.LockChanged(f.hh())
	select {
	case <-mine.Lock:
	default:
		t.Fatal("LockChanged didn't tell every client")
	}
}
