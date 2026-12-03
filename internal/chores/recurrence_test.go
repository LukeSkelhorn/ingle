package chores

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lukeskelhorn/ingle/internal/store/dbq"
)

func TestRecurrenceRoundTrip(t *testing.T) {
	sat := []time.Weekday{time.Saturday}
	tests := []struct {
		rec  Recurrence
		want string
	}{
		{Recurrence{Kind: RepeatDaily}, "FREQ=DAILY"},
		{Recurrence{Kind: RepeatDaily, Interval: 3}, "FREQ=DAILY;INTERVAL=3"},
		{Recurrence{Kind: RepeatWeekdays}, "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"},
		{Recurrence{Kind: RepeatWeekly, Days: []time.Weekday{time.Sunday, time.Monday, time.Thursday}}, "FREQ=WEEKLY;BYDAY=MO,TH,SU"},
		{Recurrence{Kind: RepeatWeekly, Interval: 2, Days: sat}, "FREQ=WEEKLY;INTERVAL=2;BYDAY=SA"},
		{Recurrence{Kind: RepeatWeekly, Interval: 4, Days: sat}, "FREQ=WEEKLY;INTERVAL=4;BYDAY=SA"},
		{Recurrence{Kind: RepeatWeekly, Interval: 2, Days: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}}, "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR"},
		{Recurrence{Kind: RepeatMonthly, MonthDay: 15}, "FREQ=MONTHLY;BYMONTHDAY=15"},
		{Recurrence{Kind: RepeatMonthly, MonthDay: LastDayOfMonth}, "FREQ=MONTHLY;BYMONTHDAY=-1"},
		{Recurrence{Kind: RepeatMonthly, Interval: 3, MonthDay: 1}, "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=1"},
		{Recurrence{Kind: RepeatMonthly, Nth: 1, Weekday: time.Saturday}, "FREQ=MONTHLY;BYDAY=1SA"},
		{Recurrence{Kind: RepeatMonthly, Nth: LastWeek, Weekday: time.Sunday}, "FREQ=MONTHLY;BYDAY=-1SU"},
		{Recurrence{Kind: RepeatMonthly, Interval: 2, Nth: 2, Weekday: time.Monday}, "FREQ=MONTHLY;INTERVAL=2;BYDAY=2MO"},
	}
	for _, tt := range tests {
		rule, err := tt.rec.RRule()
		if err != nil || rule == nil || *rule != tt.want {
			t.Errorf("%+v.RRule() = %v, %v; want %s", tt.rec, rule, err, tt.want)
			continue
		}
		if err := ValidateRRule(*rule); err != nil {
			t.Errorf("generated %s is invalid: %v", *rule, err)
		}
		back := ParseRecurrence(rule)
		if back.Kind != tt.rec.Kind || back.Every() != tt.rec.Every() || back.MonthDay != tt.rec.MonthDay ||
			back.Nth != tt.rec.Nth || back.Weekday != tt.rec.Weekday {
			t.Errorf("ParseRecurrence(%s) = %+v, want %+v", *rule, back, tt.rec)
		}
		if tt.rec.Kind == RepeatWeekly {
			want := slices.Clone(tt.rec.Days)
			got := slices.Clone(back.Days)
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("days = %v, want %v", got, want)
			}
		}
	}

	if rule, err := (Recurrence{Kind: RepeatOnce}).RRule(); rule != nil || err != nil {
		t.Errorf("once = %v, %v", rule, err)
	}
	if got := ParseRecurrence(nil); got.Kind != RepeatOnce {
		t.Errorf("ParseRecurrence(nil) = %+v", got)
	}
}

func TestFortnightlyIsEveryTwoWeeks(t *testing.T) {
	rule, err := (Recurrence{Kind: RepeatFortnightly, Days: []time.Weekday{time.Saturday}}).RRule()
	if err != nil || *rule != "FREQ=WEEKLY;INTERVAL=2;BYDAY=SA" {
		t.Fatalf("fortnightly = %v, %v", rule, err)
	}
	if got := ParseRecurrence(rule); got.Kind != RepeatWeekly || got.Every() != 2 {
		t.Errorf("ParseRecurrence(%s) = %+v, want weekly every 2", *rule, got)
	}
}

func TestEveryFourWeeksOnSaturday(t *testing.T) {
	rule, err := (Recurrence{Kind: RepeatWeekly, Interval: 4, Days: []time.Weekday{time.Saturday}}).RRule()
	if err != nil {
		t.Fatal(err)
	}
	c := dbqChore(rule, "2026-12-02")
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, london)
	got, err := occurrenceDates(c, from, from.AddDate(0, 4, 0), london)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-12-05", "2027-01-02", "2027-01-30", "2027-02-27", "2027-03-27"}
	if !slices.Equal(got, want) {
		t.Errorf("dates = %v, want %v", got, want)
	}
}

func TestFirstSaturdayOfTheMonth(t *testing.T) {
	rule, err := (Recurrence{Kind: RepeatMonthly, Nth: 1, Weekday: time.Saturday}).RRule()
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, london)
	got, err := occurrenceDates(dbqChore(rule, "2026-12-01"), from, from.AddDate(0, 3, 0), london)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-12-05", "2027-01-02", "2027-02-06"}
	if !slices.Equal(got, want) {
		t.Errorf("dates = %v, want %v", got, want)
	}

	last, _ := (Recurrence{Kind: RepeatMonthly, Nth: LastWeek, Weekday: time.Sunday}).RRule()
	got, _ = occurrenceDates(dbqChore(last, "2026-12-01"), from, from.AddDate(0, 2, 0), london)
	if want := []string{"2026-12-27", "2027-01-31"}; !slices.Equal(got, want) {
		t.Errorf("last Sunday = %v, want %v", got, want)
	}
}

func dbqChore(rule *string, startsOn string) dbq.Chore {
	return dbq.Chore{Rrule: rule, StartsOn: startsOn}
}

func TestRecurrenceErrors(t *testing.T) {
	if _, err := (Recurrence{Kind: RepeatWeekly}).RRule(); !errors.Is(err, ErrNoDays) {
		t.Errorf("weekly no days: %v", err)
	}
	for _, d := range []int{0, 29, -2} {
		if _, err := (Recurrence{Kind: RepeatMonthly, MonthDay: d}).RRule(); !errors.Is(err, ErrBadMonthly) {
			t.Errorf("monthly %d: %v", d, err)
		}
	}
	for _, n := range []int{5, -2} {
		if _, err := (Recurrence{Kind: RepeatMonthly, Nth: n, Weekday: time.Monday}).RRule(); !errors.Is(err, ErrBadNth) {
			t.Errorf("nth %d: %v", n, err)
		}
	}
	for _, r := range []Recurrence{
		{Kind: RepeatDaily, Interval: 366},
		{Kind: RepeatWeekly, Interval: 53, Days: []time.Weekday{time.Monday}},
		{Kind: RepeatMonthly, Interval: 13, MonthDay: 1},
		{Kind: RepeatWeekly, Interval: -1, Days: []time.Weekday{time.Monday}},
	} {
		if _, err := r.RRule(); !errors.Is(err, ErrBadInterval) {
			t.Errorf("%+v: %v", r, err)
		}
	}
	var ie IntervalError
	if _, err := (Recurrence{Kind: RepeatWeekly, Interval: 60, Days: []time.Weekday{time.Monday}}).RRule(); !errors.As(err, &ie) || err.Error() != "choose every 1 to 52 weeks" {
		t.Errorf("interval error = %v", err)
	}
	if _, err := (Recurrence{Kind: "hourly"}).RRule(); !errors.Is(err, ErrBadRepeat) {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestParseCustomRecurrence(t *testing.T) {
	for _, rule := range []string{
		"FREQ=WEEKLY;BYDAY=TH,MO",
		"FREQ=DAILY;COUNT=5",
		"FREQ=WEEKLY;INTERVAL=0;BYDAY=MO",
		"FREQ=WEEKLY;INTERVAL=53;BYDAY=MO",
		"FREQ=WEEKLY;INTERVAL=02;BYDAY=MO",
		"FREQ=MONTHLY;BYDAY=5MO",
		"FREQ=MONTHLY;BYDAY=1MO,3MO",
		"FREQ=MONTHLY;BYDAY=MO",
		"FREQ=YEARLY",
		"FREQ=MONTHLY;BYMONTHDAY=31",
		"garbage",
	} {
		got := ParseRecurrence(&rule)
		if got.Kind != RepeatCustom || got.Raw != rule {
			t.Errorf("ParseRecurrence(%q) = %+v, want custom", rule, got)
		}
	}
}
