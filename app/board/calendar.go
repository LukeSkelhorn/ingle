package board

import (
	"context"
	"time"

	"github.com/lukeskelhorn/ingle/internal/chores"
)

// Event is an event from one of the household's calendars, as the board calendar and screensaver show it.
// PersonID is whose calendar it's from, 0 for the family's; Colour is that person's, or else the calendar's.
type Event struct {
	Title      string
	Start      time.Time
	End        time.Time
	AllDay     bool
	Location   string
	Colour     string
	Calendar   string
	CalendarID int64
	PersonID   int64
}

// Upcoming is the calendar events between from and to, and any overlapping either end, soonest first. The screensaver shows the first six
// of today's and tomorrow's. Calendars are fetched every few minutes, and only a few months either side are kept.
func (s *Service) Upcoming(ctx context.Context, a Actor, from, to time.Time) ([]Event, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return nil, err
	}
	if !s.moduleOn(ctx, hh, ModuleCalendar) {
		return nil, ErrModuleOff
	}
	if s.d.Calendars == nil || !to.After(from) {
		return []Event{}, nil
	}
	people, err := s.d.Household.People(ctx, hh)
	if err != nil {
		return nil, err
	}
	colours := make(map[int64]string, len(people))
	for _, p := range people {
		colours[p.ID] = p.Colour
	}
	out := []Event{}
	for _, e := range s.d.Calendars.Upcoming(hh, from, to) {
		ev := Event{
			Title: e.Title, Start: e.Start, End: e.End, AllDay: e.AllDay, Location: e.Location,
			Colour: e.Colour, Calendar: e.Feed, CalendarID: e.FeedID,
		}
		if e.PersonID != nil {
			if c, ok := colours[*e.PersonID]; ok {
				ev.PersonID, ev.Colour = *e.PersonID, c
			}
		}
		out = append(out, ev)
	}
	return out, nil
}

// Countdown is a countdown to a big day, or someone's birthday, worked out for the board day.
// People is who it's for, none for everyone, and Colour the first one's. Date is the day it
// counts to and Days how many to go; Turns is how old a birthday makes them, when their year is known.
// ID is 0 for a birthday. Label ("3 days") and Sentence ("Holiday in 3 days") are the board's wording.
type Countdown struct {
	ID       int64
	Title    string
	Emoji    string
	People   []int64
	Colour   string
	Date     string
	Days     int
	Yearly   bool
	Birthday bool
	Turns    int
	AddedBy  int64
	Label    string
	Sentence string
}

// Countdowns is the countdowns still to come, soonest first. The board's strip shows the first three and the screensaver the first.
func (s *Service) Countdowns(ctx context.Context, a Actor) ([]Countdown, error) {
	hh, err := s.viewer(ctx, a)
	if err != nil {
		return nil, err
	}
	if !s.moduleOn(ctx, hh, ModuleCountdowns) {
		return nil, ErrModuleOff
	}
	cs, err := s.d.Chores.Countdowns(ctx, hh, s.boardDay(ctx, hh), false)
	if err != nil {
		return nil, err
	}
	out := make([]Countdown, len(cs))
	for i, c := range cs {
		out[i] = newCountdown(c)
	}
	return out, nil
}

func newCountdown(c chores.Countdown) Countdown {
	out := Countdown{
		ID: c.ID, Title: c.Title, Emoji: c.Emoji, People: []int64{}, Date: c.Next, Days: c.Days,
		Yearly: c.Yearly, Birthday: c.Birthday, Turns: c.Turns, AddedBy: c.AddedBy,
		Label: c.Label(), Sentence: c.Sentence(),
	}
	for _, p := range c.People {
		out.People = append(out.People, p.ID)
	}
	if p := c.Person(); p != nil {
		out.Colour = p.Colour
	}
	return out
}
