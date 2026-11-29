package board

import (
	"errors"

	"github.com/lukeskelhorn/ingle/internal/auth"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/household"
	"github.com/lukeskelhorn/ingle/internal/order"
)

// Who may act.
var (
	ErrForbidden   = errors.New("not allowed")
	ErrPINRequired = errors.New("an adult needs to unlock admin")
	ErrReadOnly    = errors.New("changes are turned off")
	ErrLocked      = errors.New("the displays are locked")
	ErrNotDisplay  = auth.ErrNotDisplay
	ErrBadPIN      = auth.ErrBadCredentials
	ErrTooManyPINs = auth.ErrLockedOut
	ErrNoPerson    = errors.New("choose who")
	ErrNoAdult     = errors.New("choose which adult")
	ErrNoUnlock    = errors.New("set a household unlock code or an adult PIN first")
	ErrModuleOff   = errors.New("that module is off")
)

// What the board refuses.
var (
	ErrNotFound            = chores.ErrNotFound
	ErrAlreadyClaimed      = chores.ErrAlreadyClaimed
	ErrNotClaimable        = chores.ErrNotClaimable
	ErrNotClaimedByYou     = chores.ErrNotClaimedByYou
	ErrNotOpen             = chores.ErrNotOpen
	ErrNotYours            = chores.ErrNotYours
	ErrNotPending          = chores.ErrNotPending
	ErrNotAdult            = chores.ErrNotAdult
	ErrNotChild            = chores.ErrNotChild
	ErrInsufficientBalance = chores.ErrInsufficientBalance
	ErrTooLate             = chores.ErrTooLate
	ErrNotMissed           = chores.ErrNotMissed
	ErrTransferPending     = chores.ErrTransferPending
	ErrUndoExpired         = chores.ErrUndoExpired
	ErrTooOld              = chores.ErrTooOld
	ErrNotCounted          = chores.ErrNotCounted
	ErrHasAssignedChores   = household.ErrHasAssignedChores
	ErrLastAdmin           = household.ErrLastAdmin
	ErrNoSignIn            = household.ErrNotAdult
	ErrRepeated            = order.ErrRepeated
)

// ReadOnlyError is ErrReadOnly with the notice the program running Ingle gave.
type ReadOnlyError struct{ Notice string }

func (e *ReadOnlyError) Error() string {
	if e.Notice == "" {
		return ErrReadOnly.Error()
	}
	return e.Notice
}

// Is makes errors.Is(err, ErrReadOnly) true.
func (e *ReadOnlyError) Is(target error) bool { return target == ErrReadOnly }

// RestrictedError is ErrForbidden with the reason the program running Ingle gave.
type RestrictedError struct{ Reason string }

func (e *RestrictedError) Error() string { return e.Reason }

// Is makes errors.Is(err, ErrForbidden) true.
func (e *RestrictedError) Is(target error) bool { return target == ErrForbidden }

// NeedAdult is what to tell someone who needs an adult for that.
const NeedAdult = "Ask a grown-up to unlock admin."

// Message is the board's wording for err, if it's one a person should see.
func Message(err error) (string, bool) {
	var ro *ReadOnlyError
	var re *RestrictedError
	switch {
	case errors.As(err, &ro):
		if ro.Notice == "" {
			return "Changes are turned off for now.", true
		}
		return ro.Notice, true
	case errors.As(err, &re):
		return re.Reason, true
	case errors.Is(err, ErrPINRequired), errors.Is(err, ErrForbidden):
		return NeedAdult, true
	case errors.Is(err, ErrLocked):
		return "The displays are locked.", true
	case errors.Is(err, ErrBadPIN):
		return "Wrong PIN. Try again.", true
	case errors.Is(err, ErrTooManyPINs):
		return "Too many tries. Try again in 5 minutes.", true
	case errors.Is(err, ErrNoUnlock):
		return "Set a household unlock code or an adult PIN first, so the display can be unlocked again.", true
	case errors.Is(err, ErrAlreadyClaimed):
		return "Someone's already on that one.", true
	case errors.Is(err, ErrNotOpen):
		return "That's already done.", true
	case errors.Is(err, ErrTooLate):
		return "Too late for that one.", true
	case errors.Is(err, ErrNotMissed):
		return "That one's not on the missed list any more.", true
	case errors.Is(err, ErrNotYours):
		return "That's someone else's chore.", true
	case errors.Is(err, ErrNotClaimable):
		return "That chore isn't up for grabs.", true
	case errors.Is(err, ErrNotClaimedByYou):
		return "That's not claimed any more.", true
	case errors.Is(err, ErrTransferPending):
		return "You've already asked. Wait for a grown-up.", true
	case errors.Is(err, ErrUndoExpired):
		return "Too late to undo. Ask a grown-up.", true
	case errors.Is(err, ErrTooOld):
		return "That was over a week ago, so it can't be reversed.", true
	case errors.Is(err, ErrNotCounted):
		return "That's already not counted.", true
	case errors.Is(err, ErrNotPending):
		return "Someone has already checked that one.", true
	case errors.Is(err, ErrNotAdult):
		return NeedAdult, true
	case errors.Is(err, ErrNotChild):
		return "Only a child's chore can be done for them.", true
	case errors.Is(err, ErrInsufficientBalance):
		return "Not enough for that yet.", true
	case errors.Is(err, ErrHasAssignedChores):
		return "They still have chores assigned. Reassign or archive those chores first.", true
	case errors.Is(err, ErrLastAdmin):
		return "At least one adult must be able to sign in, so this can't be done for the last one.", true
	case errors.Is(err, ErrNoSignIn):
		return "Only adults can have a sign-in.", true
	case errors.Is(err, ErrKidPINOff):
		return "A child's PIN opens My money. Turn My money on in Admin › Modules first.", true
	case errors.Is(err, ErrNotFound), errors.Is(err, household.ErrNotFound), errors.Is(err, ErrModuleOff):
		return "That's gone.", true
	}
	return "", false
}

func notFound(err error) error {
	if errors.Is(err, household.ErrNotFound) {
		return errors.Join(ErrNotFound, err)
	}
	return err
}
