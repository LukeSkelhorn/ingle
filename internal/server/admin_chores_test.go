package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lukeskelhorn/ingle/internal/chores"
)

func order(body string, titles ...string) string {
	type at struct {
		i int
		t string
	}
	var found []at
	for _, t := range titles {
		if i := strings.Index(body, "<strong>"+t+"</strong>"); i >= 0 {
			found = append(found, at{i, t})
		}
	}
	for i := range found {
		for j := i + 1; j < len(found); j++ {
			if found[j].i < found[i].i {
				found[i], found[j] = found[j], found[i]
			}
		}
	}
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.t
	}
	return strings.Join(out, ",")
}

func TestChoresListFilterAndSort(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	phone := h.phone()
	for _, n := range []string{"Alfie", "Isla"} {
		expectPersonCreated(t, phone.post("/admin/people", url.Values{"name": {n}, "kind": {"child"}, "colour": {"#46A758"}, "avatar_mode": {"none"}}))
	}
	alfie, isla := h.person("Alfie"), h.person("Isla")
	for _, c := range []url.Values{
		{"title": {"Bins"}, "points": {"10"}, "money": {"0.50"}},
		{"title": {"Teeth"}, "points": {"10"}},
		{"title": {"Zoo trip"}, "money": {"1.00"}},
		{"title": {"Aardvark"}},
		{"title": {"Dishes"}, "points": {"5"}, "mode": {"pool"}},
	} {
		if c.Get("mode") == "" {
			c.Set("mode", "assigned")
			c.Set("assignee_id", itoa(alfie.ID))
		}
		c.Set("repeat", "daily")
		c.Set("starts_on", "2026-07-01")
		c.Set("suggest_offered", "1")
		expectRedirect(t, phone.post("/admin/chores", c), "/admin/chores")
	}
	all := []string{"Aardvark", "Bins", "Dishes", "Teeth", "Zoo trip"}

	r := phone.get("/admin/chores")
	expect(t, r, http.StatusOK, "<h1>Chores</h1>", `aria-current="true">Everyone`, "✋ Up for grabs", "Isla")
	if got := order(r.body, all...); got != "Bins,Teeth,Zoo trip,Aardvark,Dishes" {
		t.Errorf("in board order: %s", got)
	}

	r = phone.get("/admin/chores?person=" + itoa(alfie.ID))
	expect(t, r, http.StatusOK, "Chores · 4 for Alfie", `href="/admin/chores/new?assignee=`+itoa(alfie.ID)+`&amp;back=`)
	if got := order(r.body, all...); got != "Bins,Teeth,Zoo trip,Aardvark" {
		t.Errorf("Alfie's: %s", got)
	}
	r = phone.get("/admin/chores?person=pool")
	expect(t, r, http.StatusOK, "Chores · 1 up for grabs")
	if got := order(r.body, all...); got != "Dishes" {
		t.Errorf("pool: %s", got)
	}
	r = phone.get("/admin/chores?person=" + itoa(isla.ID))
	expect(t, r, http.StatusOK, "Chores · 0 for Isla", "No chores for Isla yet.", "Add a chore for Isla", "/admin/chores/new?assignee="+itoa(isla.ID))

	r = phone.get("/admin/chores?sort=points")
	if got := order(r.body, all...); got != "Bins,Teeth,Dishes,Zoo trip,Aardvark" {
		t.Errorf("by points: %s", got)
	}
	r = phone.get("/admin/chores?sort=money&person=" + itoa(alfie.ID))
	if got := order(r.body, all...); got != "Zoo trip,Bins,Teeth,Aardvark" {
		t.Errorf("Alfie's by money: %s", got)
	}
	expect(t, r, http.StatusOK, `href="/admin/chores?person=pool&amp;sort=money"`, `href="/admin/chores?sort=money"`,
		`<input type="hidden" name="person" value="`+itoa(alfie.ID)+`">`, `<option value="money" selected>`)

	for _, q := range []string{"person=999", "person=abc", "sort=evil", "person=" + itoa(alfie.ID) + "x"} {
		r = phone.get("/admin/chores?" + q)
		expect(t, r, http.StatusOK, "<h1>Chores</h1>")
		if got := order(r.body, all...); got != "Bins,Teeth,Zoo trip,Aardvark,Dishes" {
			t.Errorf("%s: %s", q, got)
		}
	}
}

func TestChoresListBack(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	phone := h.phone()
	expectPersonCreated(t, phone.post("/admin/people", url.Values{"name": {"Alfie"}, "kind": {"child"}, "colour": {"#46A758"}, "avatar_mode": {"none"}}))
	alfie := h.person("Alfie")
	back := "/admin/chores?person=" + itoa(alfie.ID) + "&sort=money"

	r := phone.get("/admin/chores/new?" + url.Values{"assignee": {itoa(alfie.ID)}, "back": {back}}.Encode())
	expect(t, r, http.StatusOK, `value="assigned" checked`, `name="assignee_id" value="`+itoa(alfie.ID)+`" data-kind="child" checked`,
		`<a href="/admin/chores?person=`+itoa(alfie.ID)+`&amp;sort=money">‹ Chores</a>`,
		`name="back" value="/admin/chores?person=`+itoa(alfie.ID)+`&amp;sort=money"`)
	chore := url.Values{
		"title": {"Bins"}, "mode": {"assigned"}, "assignee_id": {itoa(alfie.ID)}, "repeat": {"daily"},
		"starts_on": {"2026-07-01"}, "suggest_offered": {"1"}, "back": {back},
	}
	expectRedirect(t, phone.post("/admin/chores", chore), back)
	bins := h.chore("Bins")

	expect(t, phone.get(back), http.StatusOK, `href="/admin/chores/`+itoa(bins.ID)+`?back=%2Fadmin%2Fchores%3Fperson%3D`+itoa(alfie.ID)+`%26sort%3Dmoney"`)
	expect(t, phone.get("/admin/chores/"+itoa(bins.ID)+"?"+url.Values{"back": {back}}.Encode()), http.StatusOK,
		`‹ Chores`, `/admin/chores?person=`+itoa(alfie.ID)+`&amp;sort=money">‹ Chores`)
	chore.Set("title", "Bins out")
	expect(t, phone.post("/admin/chores/"+itoa(bins.ID), chore), http.StatusOK, "Saved.", `&amp;sort=money">‹ Chores`)

	for _, bad := range []string{"https://evil.example/admin/chores", "//evil.example/admin/chores", "/admin/people", "/admin/chores?person=999"} {
		chore.Set("title", "Teeth "+bad)
		chore.Set("back", bad)
		expectRedirect(t, phone.post("/admin/chores", chore), "/admin/chores")
	}
	if r := phone.get("/admin/chores/new?assignee=999"); strings.Contains(r.body, `value="999" checked`) {
		t.Error("unknown assignee pre-filled")
	}

	expectRedirect(t, phone.post("/admin/chores/"+itoa(bins.ID)+"/archive", url.Values{"back": {back}}), back)
}

func TestChoreFormDayMode(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	phone := h.phone()

	expect(t, phone.get("/admin/chores/new"), http.StatusOK,
		`data-show-when="repeat=weekly,fortnightly,weekdays"`,
		`name="day_mode" value="each" checked`, `name="day_mode" value="any">`)

	chore := url.Values{
		"title": {"Stairs"}, "mode": {"pool"}, "repeat": {"weekly"}, "days": {"2", "4"},
		"day_mode": {"any"}, "starts_on": {"2026-07-01"}, "suggest_offered": {"1"},
	}
	expectRedirect(t, phone.post("/admin/chores", chore), "/admin/chores")
	stairs := h.chore("Stairs")
	if stairs.DayMode != chores.DayAny {
		t.Fatalf("day mode = %q, want any", stairs.DayMode)
	}
	expect(t, phone.get("/admin/chores/"+itoa(stairs.ID)), http.StatusOK, `name="day_mode" value="any" checked`)

	chore = url.Values{
		"title": {"Tidy"}, "mode": {"pool"}, "repeat": {"weekdays"},
		"day_mode": {"any"}, "starts_on": {"2026-07-01"}, "suggest_offered": {"1"},
	}
	expectRedirect(t, phone.post("/admin/chores", chore), "/admin/chores")
	expect(t, phone.get("/admin/chores"), http.StatusOK, "Weekly: Tue or Thu", "Once on a weekday")
}

func TestChoreFormEveryN(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	phone := h.phone()
	base := func(title string, extra url.Values) url.Values {
		v := url.Values{"title": {title}, "mode": {"pool"}, "starts_on": {"2026-07-01"}, "suggest_offered": {"1"}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}

	expect(t, phone.get("/admin/chores/new"), http.StatusOK, `name="interval" value="1"`, `name="month_by" value="day" checked`,
		`<option value="-1">last</option>`)
	notContains(t, phone.get("/admin/chores/new"), `value="fortnightly"`)

	expectRedirect(t, phone.post("/admin/chores", base("Big clean", url.Values{
		"repeat": {"weekly"}, "interval": {"4"}, "days": {"6"},
	})), "/admin/chores")
	big := h.chore("Big clean")
	if big.Rrule == nil || *big.Rrule != "FREQ=WEEKLY;INTERVAL=4;BYDAY=SA" {
		t.Fatalf("rrule = %v", big.Rrule)
	}
	expect(t, phone.get("/admin/chores/"+itoa(big.ID)), http.StatusOK, `name="interval" value="4"`, `<option value="weekly" selected>`)

	expectRedirect(t, phone.post("/admin/chores", base("Car wash", url.Values{
		"repeat": {"monthly"}, "interval": {"1"}, "month_by": {"weekday"}, "month_nth": {"1"}, "month_weekday": {"6"}, "month_day": {"15"},
	})), "/admin/chores")
	car := h.chore("Car wash")
	if car.Rrule == nil || *car.Rrule != "FREQ=MONTHLY;BYDAY=1SA" {
		t.Fatalf("rrule = %v", car.Rrule)
	}
	expect(t, phone.get("/admin/chores/"+itoa(car.ID)), http.StatusOK,
		`name="month_by" value="weekday" checked`, `<option value="1" selected>first</option>`, `<option value="6" selected>Saturday</option>`)

	expectRedirect(t, phone.post("/admin/chores", base("Gutters", url.Values{
		"repeat": {"monthly"}, "interval": {"3"}, "month_by": {"day"}, "month_day": {"-1"},
	})), "/admin/chores")
	expectRedirect(t, phone.post("/admin/chores", base("Plants", url.Values{"repeat": {"daily"}, "interval": {"2"}})), "/admin/chores")
	expectRedirect(t, phone.post("/admin/chores", base("Bins", url.Values{"repeat": {"fortnightly"}, "days": {"1"}})), "/admin/chores")

	expect(t, phone.get("/admin/chores"), http.StatusOK,
		"Every 4 weeks: Sat", "Monthly, first Saturday", "Every 3 months, last day", "Every 2 days", "Every 2 weeks: Mon")

	expect(t, phone.post("/admin/chores", base("Too far", url.Values{"repeat": {"weekly"}, "interval": {"60"}, "days": {"1"}})),
		http.StatusUnprocessableEntity, "Choose every 1 to 52 weeks.")
	expect(t, phone.post("/admin/chores", base("Not a number", url.Values{"repeat": {"daily"}, "interval": {"two"}})),
		http.StatusUnprocessableEntity, "Enter a whole number.")
}

func TestChoreFormShared(t *testing.T) {
	h := newHarness(t)
	h.setUp()
	phone := h.phone()
	for _, n := range []string{"Alfie", "Isla"} {
		expectPersonCreated(t, phone.post("/admin/people", url.Values{"name": {n}, "kind": {"child"}, "colour": {"#46A758"}, "avatar_mode": {"none"}}))
	}
	alfie, isla := h.person("Alfie"), h.person("Isla")

	expect(t, phone.get("/admin/chores/new"), http.StatusOK,
		`name="mode" value="shared"`, "Any of these people", `data-show-when="mode=shared"`,
		`type="checkbox" name="people_ids" value="`+itoa(isla.ID)+`"`)

	chore := url.Values{
		"title": {"Feed the cat"}, "mode": {"shared"}, "people_ids": {itoa(alfie.ID), itoa(isla.ID)},
		"repeat": {"daily"}, "starts_on": {"2026-07-01"}, "suggest_offered": {"1"},
	}
	expectRedirect(t, phone.post("/admin/chores", chore), "/admin/chores")
	cat := h.chore("Feed the cat")
	if cat.Mode != chores.ModeShared {
		t.Fatalf("mode = %q", cat.Mode)
	}
	expect(t, phone.get("/admin/chores/"+itoa(cat.ID)), http.StatusOK,
		`name="mode" value="shared" checked`,
		`name="people_ids" value="`+itoa(alfie.ID)+`" data-kind="child" checked`, `name="people_ids" value="`+itoa(isla.ID)+`" data-kind="child" checked`)

	chore.Del("people_ids")
	chore.Set("title", "Nobody's")
	expect(t, phone.post("/admin/chores", chore), http.StatusUnprocessableEntity, "Choose at least two people.")

	expectRedirect(t, phone.post("/admin/chores", url.Values{
		"title": {"Hoover"}, "mode": {"pool"}, "repeat": {"daily"}, "starts_on": {"2026-07-01"}, "suggest_offered": {"1"},
	}), "/admin/chores")

	expect(t, phone.get("/admin/chores"), http.StatusOK, "Alfie or Isla", `class="avatar-stack"`)
	r := phone.get("/admin/chores?person=" + itoa(isla.ID))
	expect(t, r, http.StatusOK, "Feed the cat", "Chores · 1 for Isla")
	r = phone.get("/admin/chores?person=pool")
	if strings.Contains(r.body, "Feed the cat") || !strings.Contains(r.body, "Hoover") {
		t.Error("Up for grabs list wrong: want Hoover only")
	}
}
