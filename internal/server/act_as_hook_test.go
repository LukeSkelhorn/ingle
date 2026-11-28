package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/store"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

type actingAs struct {
	*twoHouseholds
	mumID, dadID int64
	readOnly     atomic.Bool
	restrictedBy atomic.Int64
}

// newActingAs serves /as, which acts as ?hh's adult ?person, as an app's API
// would after checking a token, and answers who it is and who it sees.
func newActingAs(t *testing.T) *actingAs {
	t.Helper()
	x := &actingAs{twoHouseholds: newTwoHouseholds(t)}
	x.mumID = x.personIn(x.a, "Mum").ID
	x.dadID = x.personIn(x.b, "Dad").ID

	srv := x.h.srv
	srv.State = func(context.Context, int64) (HouseholdState, error) {
		return HouseholdState{ReadOnly: x.readOnly.Load(), Notice: "Paused."}, nil
	}
	srv.Restrict = func(r *http.Request, action string, target int64) string {
		me, _ := AdultOf(r)
		x.restrictedBy.Store(me)
		if action == ActionArchivePerson && target == me {
			return "Not yourself."
		}
		return ""
	}
	srv.Routes = func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("/as", func(w http.ResponseWriter, r *http.Request) {
			hh, _ := strconv.ParseInt(r.URL.Query().Get("hh"), 10, 64)
			pid, _ := strconv.ParseInt(r.URL.Query().Get("person"), 10, 64)
			r, err := s.ActAs(r, hh, pid)
			if err != nil {
				http.Error(w, err.Error(), http.StatusForbidden)
				return
			}
			a := s.ActorOf(r)
			if r.Method == http.MethodPost {
				err := s.Board().ArchivePerson(r.Context(), a, pid)
				var ro *board.ReadOnlyError
				if errors.As(err, &ro) {
					http.Error(w, "read-only: "+ro.Notice, http.StatusConflict)
					return
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusForbidden)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			people, err := s.Board().People(r.Context(), a)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var names []string
			for _, p := range people {
				names = append(names, p.Name)
			}
			adult, _ := AdultOf(r)
			fmt.Fprintf(w, "household=%d adult=%d actor=%d display=%t people=%s", HouseholdOf(r), adult, a.AdultID, a.IsDisplay(), strings.Join(names, ","))
		})
	}
	x.h.ts = httptest.NewServer(srv.Handler())
	t.Cleanup(x.h.ts.Close)
	return x
}

func (x *actingAs) path(hh, personID int64) string {
	return "/as?hh=" + itoa(hh) + "&person=" + itoa(personID)
}

func TestActAsIsThatAdult(t *testing.T) {
	x := newActingAs(t)

	r := x.on("").get(x.path(x.a, x.mumID))
	want := fmt.Sprintf("household=%d adult=%d actor=%d display=false people=", x.a, x.mumID, x.mumID)
	expect(t, r, http.StatusOK, want, "Alfie", "Mum")
	expectNot(t, r, "Bea", "Dad")

	expect(t, x.on("b.test").get(x.path(x.b, x.dadID)), http.StatusOK, fmt.Sprintf("household=%d adult=%d", x.b, x.dadID), "Bea")
}

func TestActAsReplacesCookies(t *testing.T) {
	x := newActingAs(t)
	display := x.bW
	expect(t, display.get("/"), http.StatusOK, "Bea")

	display.host = ""
	r := display.get(x.path(x.a, x.mumID))
	expect(t, r, http.StatusOK, fmt.Sprintf("household=%d adult=%d actor=%d display=false", x.a, x.mumID, x.mumID), "Alfie")
	expectNot(t, r, "Bea")
	display.host = "b.test"
	expect(t, display.get("/"), http.StatusOK, "Bea")
}

func TestActAsRefusesOthers(t *testing.T) {
	x := newActingAs(t)
	tests := []struct {
		name   string
		host   string
		hh, id int64
	}{
		{"person of another household", "", x.a, x.dadID},
		{"address of another household", "a.test", x.b, x.dadID},
		{"a child", "", x.a, x.alfieID},
		{"nobody", "", x.a, 0},
		{"no household", "", 0, x.mumID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, x.on(tt.host).get(x.path(tt.hh, tt.id)), http.StatusForbidden, ErrNotAdult.Error())
		})
	}

	ctx := store.WithHousehold(t.Context(), x.b)
	if err := x.h.st.Q.ArchivePerson(ctx, dbq.ArchivePersonParams{ArchivedAt: &[]int64{x.h.clock().Unix()}[0], HouseholdID: x.b, ID: x.dadID}); err != nil {
		t.Fatal(err)
	}
	expect(t, x.on("").get(x.path(x.b, x.dadID)), http.StatusForbidden, ErrNotAdult.Error())
}

func TestActAsFollowsStateAndRestrict(t *testing.T) {
	x := newActingAs(t)
	d := x.on("")

	x.readOnly.Store(true)
	expect(t, d.get(x.path(x.a, x.mumID)), http.StatusOK, "Alfie")
	expect(t, d.post(x.path(x.a, x.mumID), url.Values{}), http.StatusConflict, "read-only: Paused.")

	x.readOnly.Store(false)
	expect(t, d.post(x.path(x.a, x.mumID), url.Values{}), http.StatusForbidden, "Not yourself.")
	if got := x.restrictedBy.Load(); got != x.mumID {
		t.Errorf("Restrict saw adult %d, want %d", got, x.mumID)
	}
}
