package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/lukeskelhorn/ingle/app/board"
)

type orderMove struct {
	Action, Back, Name string
	ID, Above, Below   int64
}

func orderMoves(action, back string, ids []int64, names []string) []orderMove {
	out := make([]orderMove, len(ids))
	for i, id := range ids {
		out[i] = orderMove{Action: action, Back: back, Name: names[i], ID: id}
		if i > 0 {
			out[i].Above = ids[i-1]
		}
		if i < len(ids)-1 {
			out[i].Below = ids[i+1]
		}
	}
	return out
}

func (s *Server) handleReorder(reorder func(context.Context, board.Actor, []int64) error, back func(*http.Request) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := parseForm(w, r); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		ids := make([]int64, 0, len(r.PostForm["id"]))
		for _, v := range r.PostForm["id"] {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			ids = append(ids, id)
		}
		err := reorder(r.Context(), s.ActorOf(r), ids)
		// A list that changed meanwhile is shown as it is now.
		if err != nil && !errors.Is(err, board.ErrNotFound) && !errors.Is(err, board.ErrRepeated) {
			s.serverError(w, r, err)
			return
		}
		to, err := back(r)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		redirect(w, r, to)
	}
}

func (s *Server) handlePeopleOrder(w http.ResponseWriter, r *http.Request) {
	s.handleReorder(s.board.ReorderPeople, func(*http.Request) (string, error) { return "/admin/people", nil })(w, r)
}

func (s *Server) handleRewardsOrder(w http.ResponseWriter, r *http.Request) {
	s.handleReorder(s.board.ReorderRewards, func(*http.Request) (string, error) { return "/admin/rewards", nil })(w, r)
}

func (s *Server) handleChoresOrder(w http.ResponseWriter, r *http.Request) {
	s.handleReorder(s.board.ReorderChores, func(r *http.Request) (string, error) {
		people, err := s.Household.People(r.Context(), hhOf(r))
		if err != nil {
			return "", err
		}
		return choreBack(r.PostFormValue("back"), people), nil
	})(w, r)
}
