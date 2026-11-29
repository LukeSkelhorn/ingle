package board_test

import (
	"errors"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/auth"
	"github.com/lukeskelhorn/ingle/internal/chores"
)

func (f *fixture) earn(personID, pence int64) {
	f.t.Helper()
	c, err := f.svc.CreateChore(f.ctx, f.adult, board.ChoreInput{
		Title: "Wash the car", Mode: board.ModeAssigned, AssigneeID: &personID,
		Repeat: board.Recurrence{Kind: chores.RepeatDaily}, StartsOn: "2026-11-02", Points: 5, Pence: pence,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.svc.Complete(f.ctx, f.display, f.today(personID, c.Title).ID, 0); err != nil {
		f.t.Fatal(err)
	}
}

func TestTransfers(t *testing.T) {
	f := newFixture(t)
	f.earn(f.alfie.ID, 300)
	token, err := f.svc.CheckMoneyPIN(f.ctx, f.display, f.alfie.ID, "4321")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, "", 100); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("no token: err = %v", err)
	}
	if _, err := f.svc.RequestTransfer(f.ctx, f.adult, f.alfie.ID, "", 100); !errors.Is(err, board.ErrForbidden) {
		t.Fatalf("adult on their phone: err = %v", err)
	}
	for _, pence := range []int64{0, 49, 120} {
		if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, pence); !errors.Is(err, board.ErrBadAmount) {
			t.Fatalf("%dp: err = %v", pence, err)
		}
	}
	if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 350); !errors.Is(err, board.ErrInsufficientBalance) {
		t.Fatalf("too much: err = %v", err)
	}

	sub, stop := f.svc.Subscribe(f.hh(), "")
	defer stop()
	tr, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 100)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Pence != 100 || tr.Status != board.StatusPending {
		t.Fatalf("transfer = %+v", tr)
	}
	select {
	case <-sub.Board:
	default:
		t.Fatal("no board event")
	}
	if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 100); !errors.Is(err, board.ErrTransferPending) {
		t.Fatalf("asking twice: err = %v", err)
	}
	m, err := f.svc.Money(f.ctx, f.display, f.alfie.ID, token)
	if err != nil || m.Waiting == nil || m.Waiting.ID != tr.ID {
		t.Fatalf("money = %+v, %v", m, err)
	}

	o := f.otherHousehold()
	if err := f.svc.CancelTransfer(o.ctx, o.display, f.alfie.ID, token, tr.ID); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("from next door: err = %v", err)
	}
	if err := f.svc.ApproveTransfer(o.ctx, o.adult, tr.ID); !errors.Is(err, board.ErrNotFound) {
		t.Fatalf("approved next door: err = %v", err)
	}
	if err := f.svc.CancelTransfer(f.ctx, f.display, f.alfie.ID, token, tr.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CancelTransfer(f.ctx, f.display, f.alfie.ID, token, tr.ID); !errors.Is(err, board.ErrNotPending) {
		t.Fatalf("cancel twice: err = %v", err)
	}

	tr, err = f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 200)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ApproveTransfer(f.ctx, f.display, tr.ID); !errors.Is(err, board.ErrPINRequired) {
		t.Fatalf("display approve: err = %v", err)
	}
	if err := f.svc.DeclineTransfer(f.ctx, f.adult, tr.ID, " "); !errors.As(err, new(board.FieldErrors)) {
		t.Fatalf("no reason: err = %v", err)
	}
	if err := f.svc.ApproveTransfer(f.ctx, f.adult, tr.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeclineTransfer(f.ctx, f.adult, tr.ID, "Changed my mind"); !errors.Is(err, board.ErrNotPending) {
		t.Fatalf("decline after approving: err = %v", err)
	}
	if m, _ = f.svc.Money(f.ctx, f.adult, f.alfie.ID, ""); m.Pence != 100 {
		t.Fatalf("after approving: pence = %d, want 100", m.Pence)
	}

	tr, err = f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeclineTransfer(f.ctx, f.adult, tr.ID, "Let's talk about it"); err != nil {
		t.Fatal(err)
	}
	if m, _ = f.svc.Money(f.ctx, f.adult, f.alfie.ID, ""); m.Declined == nil || m.Declined.Reason != "Let's talk about it" {
		t.Fatalf("declined = %+v", m.Declined)
	}

	f.readOnly = true
	if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 50); !errors.Is(err, board.ErrReadOnly) {
		t.Fatalf("read-only: err = %v", err)
	}
	f.readOnly = false
	f.setModules(map[string]bool{board.ModuleMoney: false})
	if _, err := f.svc.RequestTransfer(f.ctx, f.display, f.alfie.ID, token, 50); !errors.Is(err, board.ErrModuleOff) {
		t.Fatalf("module off: err = %v", err)
	}
	if err := f.svc.ApproveTransfer(f.ctx, f.adult, tr.ID); !errors.Is(err, board.ErrModuleOff) {
		t.Fatalf("approve, module off: err = %v", err)
	}
}

func TestInterestProjection(t *testing.T) {
	f := newFixture(t)
	f.earn(f.alfie.ID, 300)
	if err := f.chores.SaveInterest(f.ctx, f.hh(), f.mum.ID, chores.InterestInput{On: true, RateBP: 500, Money: true, CapPence: 10}); err != nil {
		t.Fatal(err)
	}
	m, err := f.svc.Money(f.ctx, f.adult, f.alfie.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	in := m.Interest
	if in == nil || in.RateBP != 500 || !in.Money || in.Points || in.CapPence != 10 || in.CapPoints != 0 {
		t.Fatalf("interest = %+v", in)
	}
	if want := chores.InterestAfter(300, 500, 10, 12); in.NextYearPence != want || want <= 300 || want > 300+12*10 {
		t.Fatalf("next year = %dp, want %dp", in.NextYearPence, want)
	}
	if in.NextYearPoints != 0 {
		t.Fatalf("points don't earn interest, but next year = %d", in.NextYearPoints)
	}
}

func TestMoneyTokenLifetimes(t *testing.T) {
	if board.MoneyTokenIdle != auth.MoneyTokenTTL || board.MoneyTokenMax != auth.MoneyTokenMax || board.MoneyTokenIdle > board.MoneyTokenMax || board.MoneyTokenIdle < time.Second {
		t.Fatalf("idle %v, max %v", board.MoneyTokenIdle, board.MoneyTokenMax)
	}
}
