package server

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lukeskelhorn/ingle/internal/chores"
	"github.com/lukeskelhorn/ingle/internal/emoji"
	"github.com/lukeskelhorn/ingle/internal/store/dbq"
	"github.com/lukeskelhorn/ingle/internal/valid"
)

type choreRow struct {
	Chore    dbq.Chore
	Assignee *dbq.Person
	People   []dbq.Person
	Each     string
	Schedule string
	Times    string
	Shows    string
}

const (
	sortPoints = "points"
	sortMoney  = "money"
	personPool = "pool"
)

type choresQuery struct {
	Person string
	Sort   string
}

func parseChoresQuery(q url.Values, people []dbq.Person) choresQuery {
	var out choresQuery
	switch p := q.Get("person"); p {
	case personPool:
		out.Person = p
	default:
		if id, err := strconv.ParseInt(p, 10, 64); err == nil {
			for _, pp := range people {
				if pp.ID == id {
					out.Person = p
				}
			}
		}
	}
	if v := q.Get("sort"); v == sortPoints || v == sortMoney {
		out.Sort = v
	}
	return out
}

// Encode is the query string, without the empty parts.
func (q choresQuery) Encode() string {
	v := url.Values{}
	if q.Person != "" {
		v.Set("person", q.Person)
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	return v.Encode()
}

// Path is the list's URL for q.
func (q choresQuery) Path() string {
	if e := q.Encode(); e != "" {
		return "/admin/chores?" + e
	}
	return "/admin/chores"
}

func choreBack(back string, people []dbq.Person) string {
	u, err := url.Parse(back)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Path != "/admin/chores" {
		return "/admin/chores"
	}
	return parseChoresQuery(u.Query(), people).Path()
}

type choresPage struct {
	Rows   []choreRow
	Order  []orderMove
	People []dbq.Person
	Q      choresQuery
	Person *dbq.Person
	Pool   bool
	Total  int
}

// Heading is "Chores", "Chores · 6 for Alfie" or "Chores · 3 up for grabs".
func (p choresPage) Heading() string {
	switch {
	case p.Person != nil:
		return fmt.Sprintf("Chores · %d for %s", len(p.Rows), p.Person.Name)
	case p.Pool:
		return fmt.Sprintf("Chores · %d up for grabs", len(p.Rows))
	}
	return "Chores"
}

// ChipURL is the list filtered to person ("" for everyone), keeping the sort.
func (p choresPage) ChipURL(person string) string {
	return choresQuery{Person: person, Sort: p.Q.Sort}.Path()
}

// Back is this list, for the chore pages to come back to.
func (p choresPage) Back() string { return p.Q.Path() }

// NewURL is "Add a chore", for the filtered person if there is one.
func (p choresPage) NewURL() string {
	v := url.Values{"back": {p.Back()}}
	if p.Person != nil {
		v.Set("assignee", strconv.FormatInt(p.Person.ID, 10))
	}
	return "/admin/chores/new?" + v.Encode()
}

// EditURL is a chore's page, coming back to this list.
func (p choresPage) EditURL(id int64) string {
	u := "/admin/chores/" + strconv.FormatInt(id, 10)
	if b := p.Back(); b != "/admin/chores" {
		u += "?" + url.Values{"back": {b}}.Encode()
	}
	return u
}

func (s *Server) handleChores(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.Chores.Chores(ctx, hhOf(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	people, err := s.Household.People(ctx, hhOf(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	byID := map[int64]*dbq.Person{}
	for i := range people {
		byID[people[i].ID] = &people[i]
	}
	page := choresPage{People: people, Q: parseChoresQuery(r.URL.Query(), people), Total: len(list)}
	page.Pool = page.Q.Person == personPool
	if id, err := strconv.ParseInt(page.Q.Person, 10, 64); err == nil {
		page.Person = byID[id]
	}
	shared, err := s.Chores.SharedPeople(ctx, hhOf(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	page.Rows = make([]choreRow, 0, len(list))
	for _, c := range list {
		row := choreRow{Chore: c, Schedule: describeSchedule(chores.ParseRecurrence(c.Rrule), c.DayMode, c.StartsOn)}
		if ts := chores.Times(c); ts != nil {
			row.Times = joinWords(ts, "and")
			if c.ShowBefore != nil {
				row.Shows = showBeforeLabel(*c.ShowBefore) + " before"
			}
		}
		if c.AssigneeID != nil {
			row.Assignee = byID[*c.AssigneeID]
		}
		for _, id := range shared[c.ID] {
			if p := byID[id]; p != nil {
				row.People = append(row.People, *p)
			}
		}
		everyone := c.Mode == chores.ModeEach && c.ForEveryone == 1
		if everyone {
			row.People = people
		}
		if c.Mode == chores.ModeEach {
			row.Each = "Everyone"
			if !everyone {
				row.Each = "Each: " + joinNames(row.People, "and")
				if len(row.People) == 0 {
					row.Each = "Each: nobody yet"
				}
			}
		}
		mine := func(id int64) bool {
			return (c.AssigneeID != nil && *c.AssigneeID == id) || slices.Contains(shared[c.ID], id) || everyone
		}
		switch {
		case page.Pool && c.Mode != chores.ModePool,
			page.Person != nil && !mine(page.Person.ID):
			continue
		}
		page.Rows = append(page.Rows, row)
	}
	sortChoreRows(page.Rows, page.Q.Sort)
	if page.Q.Sort == "" {
		ids, names := make([]int64, len(page.Rows)), make([]string, len(page.Rows))
		for i, row := range page.Rows {
			ids[i], names[i] = row.Chore.ID, row.Chore.Title
		}
		page.Order = orderMoves("/admin/chores/order", page.Back(), ids, names)
	}
	v := s.view(r, "Chores", page)
	v.Nav = "chores"
	s.render(w, r, http.StatusOK, "admin_chores", v)
}

func sortChoreRows(rows []choreRow, sort string) {
	if sort != sortPoints && sort != sortMoney {
		return
	}
	slices.SortStableFunc(rows, func(a, b choreRow) int {
		first, second := func(r choreRow) int64 { return r.Chore.Points }, func(r choreRow) int64 { return r.Chore.Pence }
		if sort == sortMoney {
			first, second = second, first
		}
		if d := cmp.Compare(first(b), first(a)); d != 0 {
			return d
		}
		if d := cmp.Compare(second(b), second(a)); d != 0 {
			return d
		}
		return cmp.Compare(a.Chore.Title, b.Chore.Title)
	})
}

type choreForm struct {
	ID               int64
	Title            string
	Emoji            emojiField
	Description      string
	Mode             string
	AssigneeID       int64
	PeopleIDs        []int64
	Everyone         bool
	AdultPoints      int64
	Repeat           string
	Days             []time.Weekday
	DayMode          string
	Interval         int
	MonthDay         int
	MonthBy          string
	MonthNth         int
	MonthWeekday     time.Weekday
	Custom           string
	StartsOn         string
	DueTimes         []string
	ShowBefore       string
	Points           int64
	Money            string
	RequiresApproval bool
	OnTheDay         bool
	Back             string

	People    []dbq.Person
	WeekOrder []time.Weekday
	MonthDays []int
}

// TimeInputs are the Done by inputs to show, plus a blank one while there's room.
func (f choreForm) TimeInputs() []string {
	out := slices.Clone(f.DueTimes)
	if len(out) < chores.MaxTimes {
		out = append(out, "")
	}
	return out
}

// MaxTimes is how many Done by inputs the form allows.
func (choreForm) MaxTimes() int { return chores.MaxTimes }

// ShowBeforeOptions are the "Show it on the board" choices after All day.
func (choreForm) ShowBeforeOptions() []showBeforeOption {
	out := make([]showBeforeOption, len(chores.ShowBeforeOptions))
	for i, m := range chores.ShowBeforeOptions {
		out[i] = showBeforeOption{Value: strconv.FormatInt(m, 10), Label: showBeforeLabel(m) + " before"}
	}
	return out
}

type showBeforeOption struct{ Value, Label string }

func showBeforeLabel(m int64) string {
	switch {
	case m == 60:
		return "1 hour"
	case m%60 == 0:
		return strconv.FormatInt(m/60, 10) + " hours"
	}
	return strconv.FormatInt(m, 10) + " minutes"
}

// HasDay is used by the template's day checkboxes.
func (f choreForm) HasDay(d time.Weekday) bool { return slices.Contains(f.Days, d) }

// NthOptions are the "On the first … last" choices for a monthly chore.
func (choreForm) NthOptions() []nthOption {
	return []nthOption{{1, "first"}, {2, "second"}, {3, "third"}, {4, "fourth"}, {chores.LastWeek, "last"}}
}

type nthOption struct {
	Value int
	Label string
}

func (f choreForm) recurrence() chores.Recurrence {
	rec := chores.Recurrence{Kind: f.Repeat, Interval: f.Interval, Days: f.Days, MonthDay: f.MonthDay}
	if f.Repeat == chores.RepeatMonthly && f.MonthBy == "weekday" {
		rec.Nth, rec.Weekday = f.MonthNth, f.MonthWeekday
	}
	return rec
}

func nthOf(t time.Time) int {
	if n := (t.Day()-1)/7 + 1; n <= 4 {
		return n
	}
	return chores.LastWeek
}

func nthWord(n int) string {
	for _, o := range (choreForm{}).NthOptions() {
		if o.Value == n {
			return o.Label
		}
	}
	return ""
}

func (s *Server) newChoreForm(r *http.Request) (choreForm, error) {
	people, err := s.Household.People(r.Context(), hhOf(r))
	if err != nil {
		return choreForm{}, err
	}
	set, err := s.Settings.Get(r.Context(), hhOf(r))
	if err != nil {
		return choreForm{}, err
	}
	today := set.BoardDay(s.now())
	monthDays := make([]int, 28)
	for i := range monthDays {
		monthDays[i] = i + 1
	}
	return choreForm{
		Back: choreBack(r.URL.Query().Get("back"), people),
		Mode: chores.ModeAssigned, Repeat: chores.RepeatWeekly, DayMode: chores.DayEach,
		Days: []time.Weekday{today.Weekday()}, MonthDay: today.Day(),
		Interval: 1, MonthBy: "day", MonthNth: nthOf(today), MonthWeekday: today.Weekday(),
		StartsOn: today.Format(chores.DateLayout), Money: "0.00", Emoji: newEmojiField(emoji.Chore, ""),
		ShowBefore: strconv.FormatInt(chores.DefaultShowBefore, 10),
		Everyone:   true,
		People:     people, WeekOrder: chores.WeekOrder, MonthDays: monthDays,
	}, nil
}

func (s *Server) choreFormFor(r *http.Request, c dbq.Chore) (choreForm, error) {
	f, err := s.newChoreForm(r)
	if err != nil {
		return f, err
	}
	rec := chores.ParseRecurrence(c.Rrule)
	f.ID, f.Title, f.Description, f.Mode = c.ID, c.Title, c.Description, c.Mode
	f.Emoji.Value = c.Emoji
	if c.AssigneeID != nil {
		f.AssigneeID = *c.AssigneeID
	}
	if c.Mode == chores.ModeShared || c.Mode == chores.ModeEach {
		if f.PeopleIDs, err = s.Chores.ChorePeople(r.Context(), hhOf(r), c.ID); err != nil {
			return f, err
		}
	}
	f.Everyone, f.AdultPoints = c.ForEveryone == 1, c.AdultPoints
	f.Repeat, f.Days, f.Custom, f.DayMode = rec.Kind, rec.Days, rec.Raw, c.DayMode
	f.Interval = rec.Every()
	if rec.Kind == chores.RepeatMonthly {
		if rec.Nth != 0 {
			f.MonthBy, f.MonthNth, f.MonthWeekday = "weekday", rec.Nth, rec.Weekday
		} else {
			f.MonthDay = rec.MonthDay
		}
	}
	f.StartsOn, f.Points, f.Money = c.StartsOn, c.Points, formatMoneyInput(c.Pence)
	f.DueTimes = chores.Times(c)
	f.ShowBefore = ""
	if c.ShowBefore != nil {
		f.ShowBefore = strconv.FormatInt(*c.ShowBefore, 10)
	}
	f.RequiresApproval = c.RequiresApproval == 1
	f.OnTheDay = c.OnTheDay == 1
	return f, nil
}

func (s *Server) renderChore(w http.ResponseWriter, r *http.Request, status int, f choreForm, errs valid.Errors, flash string) {
	title := "Add a chore"
	if f.ID != 0 {
		title = f.Title
	}
	v := s.view(r, title, f)
	v.Nav = "chores"
	v.Errors = errs
	v.Flash = flash
	s.render(w, r, status, "admin_chore", v)
}

func (s *Server) handleChoreNew(w http.ResponseWriter, r *http.Request) {
	f, err := s.newChoreForm(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if id, err := strconv.ParseInt(r.URL.Query().Get("assignee"), 10, 64); err == nil {
		for _, p := range f.People {
			if p.ID == id {
				f.Mode, f.AssigneeID = chores.ModeAssigned, id
			}
		}
	}
	s.renderChore(w, r, http.StatusOK, f, nil, "")
}

func (s *Server) loadChore(w http.ResponseWriter, r *http.Request) (dbq.Chore, bool) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return dbq.Chore{}, false
	}
	c, err := s.Chores.Chore(r.Context(), hhOf(r), id)
	if errors.Is(err, chores.ErrNotFound) || (err == nil && c.ArchivedAt != nil) {
		http.NotFound(w, r)
		return dbq.Chore{}, false
	}
	if err != nil {
		s.serverError(w, r, err)
		return dbq.Chore{}, false
	}
	return c, true
}

func (s *Server) handleChoreEdit(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadChore(w, r)
	if !ok {
		return
	}
	f, err := s.choreFormFor(r, c)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.renderChore(w, r, http.StatusOK, f, nil, "")
}

// readChoreForm only takes a custom RRULE from existing, never from the form.
func (s *Server) readChoreForm(w http.ResponseWriter, r *http.Request, f *choreForm, existing *dbq.Chore) (chores.Input, *form, error) {
	if err := parseForm(w, r); err != nil {
		return chores.Input{}, nil, err
	}
	fm := newForm(r)
	f.Title = fm.str("title")
	f.Emoji.read(fm)
	f.Description = fm.str("description")
	f.Mode = fm.str("mode")
	f.Repeat = fm.str("repeat")
	f.DayMode = fm.str("day_mode")
	if f.DayMode == "" {
		f.DayMode = chores.DayEach
	}
	f.StartsOn = fm.str("starts_on")
	f.DueTimes = nil
	for _, v := range r.Form["due_time"] {
		if v = strings.TrimSpace(v); v != "" {
			f.DueTimes = append(f.DueTimes, v)
		}
	}
	f.ShowBefore = fm.str("show_before")
	var showBefore *int64
	if f.ShowBefore != "" {
		n, err := strconv.ParseInt(f.ShowBefore, 10, 64)
		if err != nil {
			fm.errs.Add("show_before", "Choose when it shows on the board.")
		}
		showBefore = &n
	}
	f.Points = fm.int("points", "Enter a whole number of points.")
	f.Money = fm.str("money")
	f.RequiresApproval = fm.checked("requires_approval")
	f.OnTheDay = fm.checked("on_the_day")
	f.Days = nil
	for _, v := range r.Form["days"] {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 6 {
			f.Days = append(f.Days, time.Weekday(n))
		}
	}
	if n, err := strconv.Atoi(fm.str("month_day")); err == nil {
		f.MonthDay = n
	}
	f.Interval = 1
	if v := fm.str("interval"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			fm.errs.Add("interval", "Enter a whole number.")
		}
		f.Interval = n
	}
	f.MonthBy = fm.str("month_by")
	if n, err := strconv.Atoi(fm.str("month_nth")); err == nil {
		f.MonthNth = n
	}
	if n, err := strconv.Atoi(fm.str("month_weekday")); err == nil && n >= 0 && n <= 6 {
		f.MonthWeekday = time.Weekday(n)
	}
	f.Back = choreBack(fm.str("back"), f.People)
	pick := "people_ids"
	if f.Mode == chores.ModeEach {
		pick = "each_ids"
	}
	f.Everyone = fm.str("each_who") == "everyone"
	// An older page's form has no adult_points: adults get the kids' points.
	f.AdultPoints = f.Points
	if fm.str("adult_points") != "" {
		f.AdultPoints = fm.int("adult_points", "Enter a whole number of points.")
	}
	f.PeopleIDs = fm.ids(pick)
	f.AssigneeID = 0
	if id := fm.optID("assignee_id"); id != nil {
		f.AssigneeID = *id
	}

	pence, err := s.Locale.ParseMoney(f.Money)
	if err != nil {
		fm.errs.Add("money", "Enter an amount like 0.50.")
	}
	in := chores.Input{
		Title: f.Title, Emoji: f.Emoji.Value, Description: f.Description, Mode: f.Mode,
		Repeat:   f.recurrence(),
		DayMode:  f.DayMode,
		StartsOn: f.StartsOn, DueTimes: f.DueTimes, ShowBefore: showBefore,
		Points: f.Points, Pence: pence, RequiresApproval: f.RequiresApproval, OnTheDay: f.OnTheDay,
	}
	if f.Mode == chores.ModeShared || f.Mode == chores.ModeEach {
		in.PeopleIDs = f.PeopleIDs
	}
	in.AdultPoints = f.AdultPoints
	if f.Mode == chores.ModeEach {
		in.Everyone = f.Everyone
	}
	if f.Mode == chores.ModeAssigned && f.AssigneeID != 0 {
		id := f.AssigneeID
		in.AssigneeID = &id
	}
	if f.Repeat == chores.RepeatCustom {
		if existing == nil || existing.Rrule == nil {
			fm.errs.Add("repeat", "Choose how often it repeats.")
		} else {
			in.Repeat.Raw = *existing.Rrule
			f.Custom = *existing.Rrule
		}
	}
	return in, fm, nil
}

func (s *Server) handleChoreCreate(w http.ResponseWriter, r *http.Request) {
	f, err := s.newChoreForm(r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	in, fm, err := s.readChoreForm(w, r, &f, nil)
	if err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if !fm.ok() {
		s.renderChore(w, r, http.StatusUnprocessableEntity, f, fm.errs, "")
		return
	}
	if e, ok := f.Emoji.offerSuggestion(f.Title); ok {
		s.renderChore(w, r, http.StatusOK, f, nil, suggestionFlash(e, "chore"))
		return
	}
	_, err = s.board.CreateChore(r.Context(), s.ActorOf(r), in)
	if errs, ok := validationErrors(err); ok {
		s.renderChore(w, r, http.StatusUnprocessableEntity, f, errs, "")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirect(w, r, f.Back)
}

func (s *Server) handleChoreUpdate(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.loadChore(w, r)
	if !ok {
		return
	}
	f, err := s.choreFormFor(r, cur)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	in, fm, err := s.readChoreForm(w, r, &f, &cur)
	if err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if !fm.ok() {
		s.renderChore(w, r, http.StatusUnprocessableEntity, f, fm.errs, "")
		return
	}
	if e, ok := f.Emoji.offerSuggestion(f.Title); ok {
		s.renderChore(w, r, http.StatusOK, f, nil, suggestionFlash(e, "chore"))
		return
	}
	if _, err := s.board.UpdateChore(r.Context(), s.ActorOf(r), cur.ID, in); err != nil {
		if errs, ok := validationErrors(err); ok {
			s.renderChore(w, r, http.StatusUnprocessableEntity, f, errs, "")
			return
		}
		s.serverError(w, r, err)
		return
	}
	c, err := s.Chores.Chore(r.Context(), hhOf(r), cur.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	back := f.Back
	f, err = s.choreFormFor(r, c)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	f.Back = back
	s.renderChore(w, r, http.StatusOK, f, nil, "Saved. Upcoming days have been updated.")
}

func (s *Server) handleChoreArchive(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadChore(w, r)
	if !ok {
		return
	}
	if err := parseForm(w, r); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if err := s.board.ArchiveChore(r.Context(), s.ActorOf(r), c.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	people, err := s.Household.People(r.Context(), hhOf(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	redirect(w, r, choreBack(r.PostFormValue("back"), people))
}

func (s *Server) boardDay(r *http.Request) time.Time {
	set, err := s.Settings.Get(r.Context(), hhOf(r))
	if err != nil {
		return s.now()
	}
	return set.BoardDay(s.now())
}

func describeSchedule(rec chores.Recurrence, dayMode, startsOn string) string {
	anyDay := dayMode == chores.DayAny && chores.AnyDayAllowed(rec.Kind)
	days := func() string {
		var names []string
		for _, d := range chores.WeekOrder {
			if slices.Contains(rec.Days, d) {
				names = append(names, d.String()[:3])
			}
		}
		if anyDay && len(names) > 1 {
			return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
		}
		return strings.Join(names, ", ")
	}
	switch rec.Kind {
	case chores.RepeatOnce:
		if t, err := time.Parse(chores.DateLayout, startsOn); err == nil {
			return "Once, " + t.Format("02/01/2006")
		}
		return "Once"
	case chores.RepeatDaily:
		return every(rec, "Every day", "days")
	case chores.RepeatWeekdays:
		if anyDay {
			return "Once on a weekday"
		}
		return "Weekdays"
	case chores.RepeatWeekly:
		return every(rec, "Weekly", "weeks") + ": " + days()
	case chores.RepeatFortnightly:
		return "Every 2 weeks: " + days()
	case chores.RepeatMonthly:
		on := "day " + strconv.Itoa(rec.MonthDay)
		switch {
		case rec.Nth != 0:
			on = nthWord(rec.Nth) + " " + rec.Weekday.String()
		case rec.MonthDay == chores.LastDayOfMonth:
			on = "last day"
		}
		return every(rec, "Monthly", "months") + ", " + on
	}
	return "Custom"
}

func every(rec chores.Recurrence, one, units string) string {
	if rec.Every() == 1 {
		return one
	}
	return "Every " + strconv.Itoa(rec.Every()) + " " + units
}
