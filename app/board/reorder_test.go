package board_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/store"
)

func titles(cs []board.Chore) string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Title
	}
	return strings.Join(out, ",")
}

func (f *fixture) choreTitles() string {
	f.t.Helper()
	cs, err := f.svc.Chores(f.ctx, f.adult)
	if err != nil {
		f.t.Fatal(err)
	}
	return titles(cs)
}

func (f *fixture) poolTitles() string {
	f.t.Helper()
	b, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, o := range b.Pool {
		out = append(out, o.Title)
	}
	return strings.Join(out, ",")
}

func (f *fixture) columns() string {
	f.t.Helper()
	b, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, c := range b.Columns {
		out = append(out, c.Person.Name)
	}
	return strings.Join(out, ",")
}

func (f *fixture) rewardTitles() string {
	f.t.Helper()
	rs, err := f.svc.Rewards(f.ctx, f.adult, false)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, r := range rs {
		out = append(out, r.Title)
	}
	return strings.Join(out, ",")
}

func (f *fixture) elsewhere() (choreID, personID, rewardID int64) {
	f.t.Helper()
	h, p, err := f.people.CreateHousehold(f.ctx, household.NewHouseholdInput{
		HouseholdName: "Next door", Timezone: "Europe/London", Email: "dad@example.com",
		Person: household.PersonInput{Name: "Dad", Colour: "#E5484D"},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := store.WithHousehold(f.t.Context(), h.ID)
	if _, err := f.settings.Get(ctx, h.ID); err != nil {
		f.t.Fatal(err)
	}
	c, err := f.chores.CreateChore(ctx, h.ID, p.ID, chores.Input{
		Title: "Their bins", Mode: chores.ModePool, Repeat: chores.Recurrence{Kind: chores.RepeatDaily}, StartsOn: "2026-11-02", Points: 1,
	}, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := f.people.CreateReward(ctx, h.ID, p.ID, household.RewardInput{Title: "Their treat", CostPoints: 5})
	if err != nil {
		f.t.Fatal(err)
	}
	return c.ID, p.ID, r.ID
}

func TestReorderChores(t *testing.T) {
	f := newFixture(t)
	var c []board.Chore
	for _, title := range []string{"Bins", "Dishes", "Hoover", "Windows"} {
		c = append(c, f.chore(title, board.ModePool, nil, false))
	}
	if got := f.choreTitles(); got != "Bins,Dishes,Hoover,Windows" {
		t.Fatalf("at first: %s", got)
	}
	sub, stop := f.svc.Subscribe(store.HouseholdFrom(f.ctx), "")
	defer stop()
	if err := f.svc.ReorderChores(f.ctx, f.adult, []int64{c[3].ID, c[2].ID, c[1].ID, c[0].ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sub.Board:
	default:
		t.Error("no board event")
	}
	if got := f.choreTitles(); got != "Windows,Hoover,Dishes,Bins" {
		t.Errorf("reversed: %s", got)
	}
	if got := f.poolTitles(); got != "Windows,Hoover,Dishes,Bins" {
		t.Errorf("board: %s", got)
	}

	if err := f.svc.ReorderChores(f.ctx, f.adult, []int64{c[0].ID, c[3].ID}); err != nil {
		t.Fatal(err)
	}
	if got := f.choreTitles(); got != "Bins,Hoover,Dishes,Windows" {
		t.Errorf("after swapping two: %s", got)
	}

	f.chore("Ironing", board.ModePool, nil, false)
	if err := f.svc.ArchiveChore(f.ctx, f.adult, c[2].ID); err != nil {
		t.Fatal(err)
	}
	if got := f.choreTitles(); got != "Bins,Dishes,Windows,Ironing" {
		t.Errorf("after adding and archiving: %s", got)
	}
	if got := f.poolTitles(); got != "Bins,Dishes,Windows,Ironing" {
		t.Errorf("board after adding and archiving: %s", got)
	}
	if err := f.svc.ReorderChores(f.ctx, f.adult, []int64{c[2].ID, c[0].ID}); !errors.Is(err, board.ErrNotFound) {
		t.Errorf("archived chore: err = %v, want ErrNotFound", err)
	}
}

func TestReorderChoresKeepsTimesFirst(t *testing.T) {
	f := newFixture(t)
	late := f.chore("Late", board.ModeAssigned, &f.alfie.ID, false)
	if _, err := f.svc.UpdateChore(f.ctx, f.adult, late.ID, board.ChoreInput{
		Title: "Late", Mode: board.ModeAssigned, AssigneeID: &f.alfie.ID,
		Repeat: board.Recurrence{Kind: chores.RepeatDaily}, StartsOn: "2026-11-02", Points: 5, DueTimes: []string{"18:00"},
	}); err != nil {
		t.Fatal(err)
	}
	a := f.chore("Any time A", board.ModeAssigned, &f.alfie.ID, false)
	b := f.chore("Any time B", board.ModeAssigned, &f.alfie.ID, false)
	if err := f.svc.ReorderChores(f.ctx, f.adult, []int64{b.ID, a.ID, late.ID}); err != nil {
		t.Fatal(err)
	}
	bd, err := f.svc.Board(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, col := range bd.Columns {
		if col.Person.ID == f.alfie.ID {
			for _, o := range col.Today {
				got = append(got, o.Title)
			}
		}
	}
	if s := strings.Join(got, ","); s != "Late,Any time B,Any time A" {
		t.Errorf("Alfie's column: %s", s)
	}
}

func TestReorderPeople(t *testing.T) {
	f := newFixture(t)
	isla, err := f.svc.CreatePerson(f.ctx, f.adult, board.PersonInput{Name: "Isla", Kind: board.KindChild, Colour: "#E54666"})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.columns(); got != "Mum,Alfie,Isla" {
		t.Fatalf("at first: %s", got)
	}
	if err := f.svc.ReorderPeople(f.ctx, f.adult, []int64{isla.ID, f.alfie.ID, f.mum.ID}); err != nil {
		t.Fatal(err)
	}
	if got := f.columns(); got != "Isla,Alfie,Mum" {
		t.Errorf("reordered: %s", got)
	}
	if _, err := f.svc.CreatePerson(f.ctx, f.adult, board.PersonInput{Name: "Gran", Kind: board.KindAdult, Colour: "#3E63DD"}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ArchivePerson(f.ctx, f.adult, isla.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.columns(); got != "Alfie,Mum,Gran" {
		t.Errorf("after adding Gran and archiving Isla: %s", got)
	}
	if err := f.svc.ReorderPeople(f.ctx, f.adult, []int64{isla.ID, f.mum.ID}); !errors.Is(err, board.ErrNotFound) {
		t.Errorf("archived person: err = %v, want ErrNotFound", err)
	}
	if err := f.svc.RestorePerson(f.ctx, f.adult, isla.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.columns(); got != "Alfie,Mum,Gran,Isla" {
		t.Errorf("after restoring Isla: %s", got)
	}
	people, err := f.svc.People(f.ctx, f.display)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(people[0].Name, people[3].Name); got != "AlfieIsla" {
		t.Errorf("People: %v", people)
	}
}

func TestReorderRewards(t *testing.T) {
	f := newFixture(t)
	var ids []int64
	for _, in := range []board.RewardInput{
		{Title: "Sweets", CostPoints: 5},
		{Title: "Film night", CostPoints: 50},
		{Title: "Comic", CostPoints: 20},
	} {
		r, err := f.svc.CreateReward(f.ctx, f.adult, in)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	if got := f.rewardTitles(); got != "Sweets,Film night,Comic" {
		t.Fatalf("at first: %s", got)
	}
	if err := f.svc.ReorderRewards(f.ctx, f.adult, []int64{ids[1], ids[2], ids[0]}); err != nil {
		t.Fatal(err)
	}
	if got := f.rewardTitles(); got != "Film night,Comic,Sweets" {
		t.Errorf("reordered: %s", got)
	}
	d, err := f.svc.Person(f.ctx, f.display, f.alfie.ID)
	if err != nil {
		t.Fatal(err)
	}
	var sheet []string
	for _, o := range d.Rewards {
		sheet = append(sheet, o.Reward.Title)
	}
	if got := strings.Join(sheet, ","); got != "Film night,Comic,Sweets" {
		t.Errorf("person sheet: %s", got)
	}
	if err := f.svc.ArchiveReward(f.ctx, f.adult, ids[1]); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RestoreReward(f.ctx, f.adult, ids[1]); err != nil {
		t.Fatal(err)
	}
	if got := f.rewardTitles(); got != "Comic,Sweets,Film night" {
		t.Errorf("after archiving and restoring Film night: %s", got)
	}
}

func TestReorderRefuses(t *testing.T) {
	f := newFixture(t)
	a := f.chore("Bins", board.ModePool, nil, false)
	b := f.chore("Dishes", board.ModePool, nil, false)
	rw, err := f.svc.CreateReward(f.ctx, f.adult, board.RewardInput{Title: "Sweets", CostPoints: 5})
	if err != nil {
		t.Fatal(err)
	}
	theirChore, theirPerson, theirReward := f.elsewhere()

	for name, err := range map[string]error{
		"foreign chore":  f.svc.ReorderChores(f.ctx, f.adult, []int64{b.ID, theirChore, a.ID}),
		"unknown chore":  f.svc.ReorderChores(f.ctx, f.adult, []int64{b.ID, 999999}),
		"foreign person": f.svc.ReorderPeople(f.ctx, f.adult, []int64{f.alfie.ID, theirPerson}),
		"unknown person": f.svc.ReorderPeople(f.ctx, f.adult, []int64{999999}),
		"foreign reward": f.svc.ReorderRewards(f.ctx, f.adult, []int64{theirReward, rw.ID}),
		"unknown reward": f.svc.ReorderRewards(f.ctx, f.adult, []int64{999999}),
	} {
		if !errors.Is(err, board.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
	if err := f.svc.ReorderChores(f.ctx, f.adult, []int64{b.ID, b.ID}); !errors.Is(err, board.ErrRepeated) {
		t.Errorf("repeated: err = %v, want ErrRepeated", err)
	}
	if got := f.choreTitles(); got != "Bins,Dishes" {
		t.Errorf("chores after refusals: %s", got)
	}
	if got := f.columns(); got != "Mum,Alfie" {
		t.Errorf("people after refusals: %s", got)
	}

	order := []int64{b.ID, a.ID}
	if err := f.svc.ReorderChores(f.ctx, f.display, order); !errors.Is(err, board.ErrPINRequired) {
		t.Errorf("display: err = %v, want ErrPINRequired", err)
	}
	if err := f.svc.ReorderPeople(f.ctx, board.Actor{}, []int64{f.alfie.ID}); !errors.Is(err, board.ErrForbidden) {
		t.Errorf("nobody: err = %v, want ErrForbidden", err)
	}
	f.readOnly = true
	for name, err := range map[string]error{
		"chores":  f.svc.ReorderChores(f.ctx, f.adult, order),
		"people":  f.svc.ReorderPeople(f.ctx, f.adult, []int64{f.alfie.ID, f.mum.ID}),
		"rewards": f.svc.ReorderRewards(f.ctx, f.adult, []int64{rw.ID}),
	} {
		if !errors.Is(err, board.ErrReadOnly) {
			t.Errorf("read-only %s: err = %v, want ErrReadOnly", name, err)
		}
	}
	f.readOnly = false
	if got := f.choreTitles(); got != "Bins,Dishes" {
		t.Errorf("chores after read-only: %s", got)
	}
}
