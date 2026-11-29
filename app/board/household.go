package board

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Module IDs, as Household.Modules lists them.
const (
	ModuleRewards    = modRewards
	ModuleMoney      = modMoney
	ModulePhotos     = "photos"
	ModuleCalendar   = "calendar"
	ModuleCountdowns = "countdowns"
)

// HourCycle24 is a 24-hour clock from 00:00, the only one the board shows today.
const HourCycle24 = "h23"

// Household is the household's settings as the board and Admin use them.
// Currency is the server's, the same for every household for now. DateLayout is how the board writes
// a date, as a Go time layout, and HourCycle its clock, as in Intl.Locale. Today is the board day,
// which starts at DayStartsAt. On a locked display Name is empty, as the locked screen doesn't show it.
type Household struct {
	Name                   string
	TimeZone               string
	Currency               string
	DateLayout             string
	HourCycle              string
	WeekStart              time.Weekday
	DayStartsAt            string
	Today                  string
	ScreensaverIdleMinutes int64
	CalendarIdleMinutes    int64
	AdminIdleMinutes       int64
	CalendarChores         bool
	Modules                []Module
}

// Module is a feature switched on or off in Admin › Modules. It's only on while every module it Requires is.
type Module struct {
	ID          string
	Name        string
	Description string
	Requires    []string
	On          bool
}

// ModuleOn reports whether the module id is on. Without any modules listed, every module is on.
func (h Household) ModuleOn(id string) bool {
	if h.Modules == nil {
		return true
	}
	i := slices.IndexFunc(h.Modules, func(m Module) bool { return m.ID == id })
	return i >= 0 && h.Modules[i].On
}

// Household is the household's settings and modules. It works while the displays are locked.
func (s *Service) Household(ctx context.Context, a Actor) (Household, error) {
	hh, err := householdOf(ctx, a)
	if err != nil {
		return Household{}, err
	}
	set, err := s.d.Settings.Get(ctx, hh)
	if err != nil {
		return Household{}, err
	}
	out := Household{
		Name: set.HouseholdName, TimeZone: set.Location.String(), Currency: s.d.Locale.Currency,
		DateLayout: s.d.Locale.DateFormat, HourCycle: HourCycle24, WeekStart: s.d.Locale.WeekStart,
		DayStartsAt: set.DayStartsAt, Today: set.Today(s.now()),
		ScreensaverIdleMinutes: set.ScreensaverIdleMinutes, CalendarIdleMinutes: set.CalendarIdleMinutes,
		AdminIdleMinutes: set.AdminIdleMinutes, CalendarChores: set.CalendarChores,
	}
	switch err := s.unlocked(ctx, a, hh); {
	case errors.Is(err, ErrLocked):
		out.Name = ""
	case err != nil:
		return Household{}, err
	}
	if s.d.Modules == nil {
		return out, nil
	}
	st, err := s.d.Modules.State(ctx, hh)
	if err != nil {
		return Household{}, err
	}
	out.Modules = []Module{}
	for _, m := range s.d.Modules.Registry().All() {
		out.Modules = append(out.Modules, Module{
			ID: m.ID(), Name: m.Name(), Description: m.Description(),
			Requires: slices.Clone(m.Requires()), On: st.On[m.ID()],
		})
	}
	return out, nil
}
