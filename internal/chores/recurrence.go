package chores

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Repeat presets; RepeatCustom is an RRULE that matches none of them.
const (
	RepeatOnce        = "once"
	RepeatDaily       = "daily"
	RepeatWeekdays    = "weekdays"
	RepeatWeekly      = "weekly"
	RepeatFortnightly = "fortnightly"
	RepeatMonthly     = "monthly"
	RepeatCustom      = "custom"
)

// LastDayOfMonth is the MonthDay value meaning "the last day of the month".
const LastDayOfMonth = -1

// LastWeek is the Nth value meaning "the last one in the month", as in the last Sunday.
const LastWeek = -1

// Errors from Recurrence.RRule.
var (
	ErrNoDays      = errors.New("choose at least one day")
	ErrBadMonthly  = errors.New("choose a day of the month from 1 to 28, or the last day")
	ErrBadNth      = errors.New("choose the first, second, third, fourth or last one")
	ErrBadRepeat   = errors.New("choose how often it repeats")
	ErrBadInterval = errors.New("choose how often it repeats")
)

// IntervalError is an Interval out of range for its kind; it matches ErrBadInterval.
type IntervalError struct {
	Max  int
	Unit string
}

func (e IntervalError) Error() string {
	return fmt.Sprintf("choose every 1 to %d %s", e.Max, e.Unit)
}

// Is makes errors.Is(err, ErrBadInterval) true.
func (e IntervalError) Is(target error) bool { return target == ErrBadInterval }

// Recurrence is the friendly form of a chore's schedule.
type Recurrence struct {
	Kind     string
	Interval int
	Days     []time.Weekday
	MonthDay int
	Nth      int
	Weekday  time.Weekday
	Raw      string
}

// Every is the repeat's interval, 1 when unset.
func (r Recurrence) Every() int { return max(r.Interval, 1) }

// MaxInterval is the largest Interval for a kind, or 0 when it can't have one.
func MaxInterval(kind string) int {
	switch kind {
	case RepeatDaily:
		return 365
	case RepeatWeekly:
		return 52
	case RepeatMonthly:
		return 12
	}
	return 0
}

func intervalUnit(kind string) string {
	switch kind {
	case RepeatDaily:
		return "days"
	case RepeatWeekly:
		return "weeks"
	}
	return "months"
}

// WeekOrder lists weekdays Monday first, the UK convention.
var WeekOrder = []time.Weekday{
	time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday,
}

var weekdayCodes = map[time.Weekday]string{
	time.Monday: "MO", time.Tuesday: "TU", time.Wednesday: "WE", time.Thursday: "TH",
	time.Friday: "FR", time.Saturday: "SA", time.Sunday: "SU",
}

const weekdaysRule = "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"

// RRule returns the RRULE for r, or nil for a one-off chore.
func (r Recurrence) RRule() (*string, error) {
	if r.Kind == RepeatFortnightly {
		r.Kind, r.Interval = RepeatWeekly, 2
	}
	if m := MaxInterval(r.Kind); m > 0 && (r.Interval < 0 || r.Interval > m) {
		return nil, IntervalError{Max: m, Unit: intervalUnit(r.Kind)}
	}
	freq := func(f string) string {
		if r.Every() > 1 {
			return "FREQ=" + f + ";INTERVAL=" + strconv.Itoa(r.Every())
		}
		return "FREQ=" + f
	}
	var rule string
	switch r.Kind {
	case RepeatOnce:
		return nil, nil
	case RepeatDaily:
		rule = freq("DAILY")
	case RepeatWeekdays:
		rule = weekdaysRule
	case RepeatWeekly:
		days := byDay(r.Days)
		if days == "" {
			return nil, ErrNoDays
		}
		rule = freq("WEEKLY") + ";BYDAY=" + days
	case RepeatMonthly:
		if r.Nth != 0 {
			if r.Nth != LastWeek && (r.Nth < 1 || r.Nth > 4) {
				return nil, ErrBadNth
			}
			code, ok := weekdayCodes[r.Weekday]
			if !ok {
				return nil, ErrBadNth
			}
			rule = freq("MONTHLY") + ";BYDAY=" + strconv.Itoa(r.Nth) + code
			break
		}
		if r.MonthDay != LastDayOfMonth && (r.MonthDay < 1 || r.MonthDay > 28) {
			return nil, ErrBadMonthly
		}
		rule = freq("MONTHLY") + ";BYMONTHDAY=" + strconv.Itoa(r.MonthDay)
	case RepeatCustom:
		if err := ValidateRRule(r.Raw); err != nil {
			return nil, err
		}
		rule = r.Raw
	default:
		return nil, ErrBadRepeat
	}
	return &rule, nil
}

// ParseRecurrence maps a stored RRULE back to a preset so the edit form can be prefilled.
func ParseRecurrence(rule *string) Recurrence {
	if rule == nil {
		return Recurrence{Kind: RepeatOnce}
	}
	custom := Recurrence{Kind: RepeatCustom, Raw: *rule}
	parts := map[string]string{}
	for p := range strings.SplitSeq(*rule, ";") {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			return custom
		}
		if _, dup := parts[k]; dup {
			return custom
		}
		parts[k] = v
	}
	interval := 1
	if v, ok := parts["INTERVAL"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || strconv.Itoa(n) != v {
			return custom
		}
		interval = n
		delete(parts, "INTERVAL")
	}
	only := func(keys ...string) bool {
		if len(parts) != len(keys) {
			return false
		}
		for _, k := range keys {
			if _, ok := parts[k]; !ok {
				return false
			}
		}
		return true
	}

	var rec Recurrence
	switch {
	case only("FREQ") && parts["FREQ"] == "DAILY":
		rec = Recurrence{Kind: RepeatDaily}
	case only("FREQ", "BYDAY") && parts["FREQ"] == "WEEKLY":
		days, ok := parseByDay(parts["BYDAY"])
		if !ok {
			return custom
		}
		rec = Recurrence{Kind: RepeatWeekly, Days: days}
		if interval == 1 && parts["BYDAY"] == "MO,TU,WE,TH,FR" {
			rec.Kind = RepeatWeekdays
		}
	case only("FREQ", "BYMONTHDAY") && parts["FREQ"] == "MONTHLY":
		n, err := strconv.Atoi(parts["BYMONTHDAY"])
		if err != nil || (n != LastDayOfMonth && (n < 1 || n > 28)) {
			return custom
		}
		rec = Recurrence{Kind: RepeatMonthly, MonthDay: n}
	case only("FREQ", "BYDAY") && parts["FREQ"] == "MONTHLY":
		nth, day, ok := parseNthDay(parts["BYDAY"])
		if !ok {
			return custom
		}
		rec = Recurrence{Kind: RepeatMonthly, Nth: nth, Weekday: day}
	default:
		return custom
	}
	if interval > 1 {
		if interval > MaxInterval(rec.Kind) {
			return custom
		}
		rec.Interval = interval
	}
	return rec
}

func byDay(days []time.Weekday) string {
	var codes []string
	for _, d := range WeekOrder {
		if slices.Contains(days, d) {
			codes = append(codes, weekdayCodes[d])
		}
	}
	return strings.Join(codes, ",")
}

func parseByDay(s string) ([]time.Weekday, bool) {
	var days []time.Weekday
	for c := range strings.SplitSeq(s, ",") {
		found := false
		for d, code := range weekdayCodes {
			if code == c {
				days = append(days, d)
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	if byDay(days) != s {
		return nil, false
	}
	return days, true
}

func parseNthDay(s string) (int, time.Weekday, bool) {
	if len(s) < 3 {
		return 0, 0, false
	}
	n, err := strconv.Atoi(s[:len(s)-2])
	if err != nil || (n != LastWeek && (n < 1 || n > 4)) || strconv.Itoa(n) != s[:len(s)-2] {
		return 0, 0, false
	}
	for d, code := range weekdayCodes {
		if code == s[len(s)-2:] {
			return n, d, true
		}
	}
	return 0, 0, false
}
