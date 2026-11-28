package server

import (
	"errors"
	"net/http"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

type doForView struct {
	OccurrenceID int64
	Title, Emoji string
	Child, Adult dbq.Person
	Adults       []dbq.Person
	Points       int64
	NeedPIN      bool
}

func (s *Server) handleDoForSheet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	adult := boardAdult(r)
	needPIN := adult == nil
	if needPIN && identityFrom(r.Context()).Device == nil {
		s.sheetFailed(w, r, chores.ErrNotAdult)
		return
	}
	childID := newForm(r).optID("person")
	if childID == nil {
		s.sheetFailed(w, r, chores.ErrNotFound)
		return
	}
	ctx, hh := r.Context(), hhOf(r)
	child, err := s.Store.Q.GetPerson(ctx, dbq.GetPersonParams{HouseholdID: hh, ID: *childID})
	if err != nil || child.ArchivedAt != nil {
		s.sheetFailed(w, r, chores.ErrNotFound)
		return
	}
	if child.Kind != "child" {
		s.sheetFailed(w, r, chores.ErrNotChild)
		return
	}
	occ, err := s.Store.Q.GetOccurrence(ctx, dbq.GetOccurrenceParams{HouseholdID: hh, ID: id})
	if err != nil {
		s.sheetFailed(w, r, chores.ErrNotFound)
		return
	}
	if occ.Status == chores.StatusDone {
		s.sheetFailed(w, r, chores.ErrNotOpen)
		return
	}
	ch, err := s.Store.Q.GetChore(ctx, dbq.GetChoreParams{HouseholdID: hh, ID: occ.ChoreID})
	if err != nil {
		s.sheetFailed(w, r, chores.ErrNotFound)
		return
	}
	people, err := s.Store.Q.ListPeople(ctx, hh)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var adults []dbq.Person
	for _, p := range people {
		if p.Kind == "adult" && (!needPIN || p.PinHash != nil) {
			adults = append(adults, p)
		}
	}
	v := doForView{
		OccurrenceID: id, Title: ch.Title, Emoji: ch.Emoji,
		Child: child, Adults: adults, NeedPIN: needPIN,
	}
	if adult != nil {
		v.Adult = *adult
	}
	v.Points, _ = chores.Earns("adult", ch.Points, ch.Pence, ch.AdultPoints)
	s.renderPartial(w, r, "do_for", v)
}

func (s *Server) handleDoFor(w http.ResponseWriter, r *http.Request) {
	id, child, ok := s.boardAction(w, r)
	if !ok {
		return
	}
	by := board.DoForAdult{PIN: r.PostFormValue("pin")}
	if chosen := newForm(r).optID("by"); chosen != nil {
		by.AdultID = *chosen
	}
	var childID int64
	if child != nil {
		childID = *child
	}
	d, err := s.board.DoFor(r.Context(), s.ActorOf(r), id, childID, by)
	switch {
	case errors.Is(err, board.ErrNoAdult):
		keypadError(w, http.StatusBadRequest, "Choose who did it.")
		return
	case errors.Is(err, board.ErrTooManyPINs):
		keypadError(w, http.StatusTooManyRequests, "Too many tries. Try again in 5 minutes.")
		return
	case errors.Is(err, board.ErrBadPIN):
		keypadError(w, http.StatusUnauthorized, "Wrong PIN. Try again.")
		return
	case errors.Is(err, board.ErrNoPerson):
		s.boardFailed(w, r, "Choose whose chore it is.")
		return
	case err != nil:
		s.boardError(w, r, err)
		return
	}
	s.boardDone(w, r, toast{
		Message: "Thanks, " + nameOr(d.By) + "! Done for " + nameOr(d.Person) + ".",
		Undo:    "/board/completions/" + itoa(d.CompletionID) + "/undo",
	})
}

func (s *Server) sheetFailed(w http.ResponseWriter, r *http.Request, err error) {
	msg, ok := boardErrorText(err)
	if !ok {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("HX-Retarget", "#board")
	w.Header().Set("HX-Reswap", "outerHTML")
	s.boardFailed(w, r, msg)
}
