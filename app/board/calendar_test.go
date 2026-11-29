package board_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/app/board"
	"github.com/lukeskelhorn/ingle/internal/chores"
)

func icsServer(t *testing.T, feeds map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := feeds[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n" + body + "END:VCALENDAR\r\n"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestUpcoming(t *testing.T) {
	f := newFixture(t)
	srv := icsServer(t, map[string]string{
		"/family.ics": "BEGIN:VEVENT\r\nUID:1\r\nDTSTART;VALUE=DATE:20261103\r\nSUMMARY:Sports day\r\nEND:VEVENT\r\n",
		"/alfie.ics": "BEGIN:VEVENT\r\nUID:2\r\nDTSTART;TZID=Europe/London:20261102T160000\r\nDTEND;TZID=Europe/London:20261102T170000\r\nLOCATION:Pool\r\nSUMMARY:Swimming\r\nEND:VEVENT\r\n" +
			"BEGIN:VEVENT\r\nUID:3\r\nDTSTART;TZID=Europe/London:20261120T160000\r\nSUMMARY:Too far\r\nEND:VEVENT\r\n",
		"/next-door.ics": "BEGIN:VEVENT\r\nUID:4\r\nDTSTART;TZID=Europe/London:20261102T120000\r\nSUMMARY:Next door's\r\nEND:VEVENT\r\n",
	})
	family, err := f.cal.AddFeed(f.ctx, f.hh(), f.mum.ID, "Family", srv.URL+"/family.ics", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.cal.AddFeed(f.ctx, f.hh(), f.mum.ID, "Alfie", srv.URL+"/alfie.ics", &f.alfie.ID); err != nil {
		t.Fatal(err)
	}
	o := f.otherHousehold()
	if _, err := f.cal.AddFeed(o.ctx, o.hh, o.adult.AdultID, "Ours", srv.URL+"/next-door.ics", nil); err != nil {
		t.Fatal(err)
	}

	from := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 2)
	for _, a := range []board.Actor{f.adult, f.display} {
		evs, err := f.svc.Upcoming(f.ctx, a, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if len(evs) != 2 {
			t.Fatalf("events = %+v", evs)
		}
		swim, sports := evs[0], evs[1]
		if swim.Title != "Swimming" || swim.PersonID != f.alfie.ID || swim.Colour != "#46A758" || swim.Location != "Pool" ||
			swim.AllDay || swim.Start.Hour() != 16 || swim.End.Sub(swim.Start) != time.Hour {
			t.Fatalf("swimming = %+v", swim)
		}
		if sports.Title != "Sports day" || !sports.AllDay || sports.PersonID != 0 || sports.Calendar != "Family" ||
			sports.CalendarID != family.ID || sports.Colour != family.Colour {
			t.Fatalf("sports day = %+v", sports)
		}
	}
	if evs, err := f.svc.Upcoming(o.ctx, o.display, from, to); err != nil || len(evs) != 1 || evs[0].Title != "Next door's" {
		t.Fatalf("next door's events = %+v, %v", evs, err)
	}

	if err := f.svc.ClearPIN(f.ctx, f.adult, f.alfie.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ArchivePerson(f.ctx, f.adult, f.alfie.ID); err != nil {
		t.Fatal(err)
	}
	if evs, _ := f.svc.Upcoming(f.ctx, f.adult, from, to); evs[0].PersonID != 0 {
		t.Fatalf("archived person's event = %+v", evs[0])
	}

	if err := f.svc.Lock(f.ctx, f.adult); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Upcoming(f.ctx, f.display, from, to); !errors.Is(err, board.ErrLocked) {
		t.Fatalf("locked display: err = %v", err)
	}
	if _, err := f.svc.Upcoming(f.ctx, f.adult, from, to); err != nil {
		t.Fatalf("adult while locked: %v", err)
	}
	f.setModules(map[string]bool{board.ModuleCalendar: false})
	if _, err := f.svc.Upcoming(f.ctx, f.adult, from, to); !errors.Is(err, board.ErrModuleOff) {
		t.Fatalf("module off: err = %v", err)
	}
}

func TestCountdowns(t *testing.T) {
	f := newFixture(t)
	day := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	for _, in := range []chores.CountdownInput{
		{Title: "Holiday", Emoji: "🏖️", OnDate: "2026-11-05", PeopleIDs: []int64{f.alfie.ID, f.mum.ID}},
		{Title: "Christmas", Emoji: "🎄", OnDate: "2026-12-25", Yearly: true},
	} {
		if _, err := f.chores.AddCountdown(f.ctx, f.hh(), f.mum.ID, in, day); err != nil {
			t.Fatal(err)
		}
	}
	o := f.otherHousehold()
	if _, err := f.chores.AddCountdown(o.ctx, o.hh, o.adult.AdultID, chores.CountdownInput{Title: "Theirs", OnDate: "2026-11-03"}, day); err != nil {
		t.Fatal(err)
	}

	for _, a := range []board.Actor{f.adult, f.display} {
		cs, err := f.svc.Countdowns(f.ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		if len(cs) != 2 {
			t.Fatalf("countdowns = %+v", cs)
		}
		hol, xmas := cs[0], cs[1]
		if hol.Title != "Holiday" || hol.Days != 3 || hol.Date != "2026-11-05" || hol.Label != "3 days" ||
			hol.Sentence != "Holiday in 3 days" || len(hol.People) != 2 || hol.People[0] != f.mum.ID ||
			hol.Colour != "#E5484D" || hol.AddedBy != f.mum.ID || hol.Yearly || hol.Birthday {
			t.Fatalf("holiday = %+v", hol)
		}
		if xmas.Title != "Christmas" || !xmas.Yearly || len(xmas.People) != 0 || xmas.Colour != "" || xmas.Days != 53 {
			t.Fatalf("christmas = %+v", xmas)
		}
	}
	if cs, err := f.svc.Countdowns(o.ctx, o.display); err != nil || len(cs) != 1 || cs[0].Title != "Theirs" {
		t.Fatalf("next door's countdowns = %+v, %v", cs, err)
	}

	if err := f.svc.Lock(f.ctx, f.adult); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Countdowns(f.ctx, f.display); !errors.Is(err, board.ErrLocked) {
		t.Fatalf("locked display: err = %v", err)
	}
	f.setModules(map[string]bool{board.ModuleCountdowns: false})
	if _, err := f.svc.Countdowns(f.ctx, f.adult); !errors.Is(err, board.ErrModuleOff) {
		t.Fatalf("module off: err = %v", err)
	}
}
