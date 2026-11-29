package board

import (
	"context"
	"errors"
)

// MinTransfer is the least, in pence, that can be asked to go to the bank; an amount asked is a whole number of it.
const MinTransfer = 50

// ErrBadAmount is asking to move an amount that isn't a whole number of MinTransfer.
var ErrBadAmount = errors.New("choose an amount to move")

func (s *Service) ownMoney(ctx context.Context, a Actor, personID int64, token string) (int64, error) {
	if a.personal() {
		// Adults move a child's money from Admin, not by asking on their behalf.
		return 0, ErrForbidden
	}
	hh, err := s.moneyAccess(ctx, a, personID, token)
	if err != nil {
		return 0, err
	}
	if err := s.writable(ctx, hh); err != nil {
		return 0, err
	}
	return hh, nil
}

// RequestTransfer asks for pence of personID's money to go to their bank, for an adult to approve.
// They ask from their own My money on a display, with the token from CheckMoneyPIN.
func (s *Service) RequestTransfer(ctx context.Context, a Actor, personID int64, token string, pence int64) (Transfer, error) {
	hh, err := s.ownMoney(ctx, a, personID, token)
	if err != nil {
		return Transfer{}, err
	}
	if pence < MinTransfer || pence%MinTransfer != 0 {
		return Transfer{}, ErrBadAmount
	}
	t, err := s.d.Chores.RequestTransfer(ctx, hh, personID, pence)
	if err != nil {
		return Transfer{}, err
	}
	s.done(a, hh)
	return *newTransfer(&t), nil
}

// CancelTransfer withdraws personID's waiting bank request, from their own My money on a display.
func (s *Service) CancelTransfer(ctx context.Context, a Actor, personID int64, token string, transferID int64) error {
	hh, err := s.ownMoney(ctx, a, personID, token)
	if err != nil {
		return err
	}
	if err := s.d.Chores.CancelTransfer(ctx, hh, personID, transferID); err != nil {
		return err
	}
	s.done(a, hh)
	return nil
}

// ApproveTransfer is an adult saying they've moved a requested amount to the bank: it comes off the balance.
func (s *Service) ApproveTransfer(ctx context.Context, a Actor, transferID int64) error {
	return s.review(ctx, a, modMoney, transferID, s.d.Chores.ApproveTransfer)
}

// DeclineTransfer turns down a bank request with a reason the child sees, freeing the money; a missing or long reason is FieldErrors.
func (s *Service) DeclineTransfer(ctx context.Context, a Actor, transferID int64, reason string) error {
	return s.review(ctx, a, modMoney, transferID, func(ctx context.Context, hh, id, adultID int64) error {
		return s.d.Chores.DeclineTransfer(ctx, hh, id, adultID, reason)
	})
}
