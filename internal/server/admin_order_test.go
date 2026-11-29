package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func ids(vs ...int64) url.Values {
	v := url.Values{}
	for _, id := range vs {
		v.Add("id", itoa(id))
	}
	return v
}

func columnOrder(body string, names ...string) string {
	var marked []string
	for _, n := range names {
		marked = append(marked, `aria-label="`+n+`"`)
	}
	return strings.ReplaceAll(strings.ReplaceAll(orderOf(body, marked...), `aria-label="`, ""), `"`, "")
}

func orderOf(body string, marks ...string) string {
	var out []string
	for i := 0; i < len(body); {
		best, at := "", len(body)
		for _, m := range marks {
			if j := strings.Index(body[i:], m); j >= 0 && i+j < at {
				best, at = m, i+j
			}
		}
		if best == "" {
			break
		}
		out = append(out, best)
		i = at + len(best)
	}
	return strings.Join(out, ",")
}

func TestReorderInAdmin(t *testing.T) {
	h, wall, phone := boardHousehold(t)
	alfie, isla, mum := h.person("Alfie"), h.person("Isla"), h.person("Mum")

	r := phone.get("/admin/people")
	expect(t, r, http.StatusOK, `data-reorder="/admin/people/order"`, `aria-label="Move Alfie up"`, `aria-label="Move Isla down" title="Move down" disabled`,
		`aria-label="Move Mum up" title="Move up" disabled`, "/static/reorder.js")
	if got := order(r.body, "Mum", "Alfie", "Isla"); got != "Mum,Alfie,Isla" {
		t.Errorf("people at first: %s", got)
	}
	expectRedirect(t, phone.post("/admin/people/order", ids(isla.ID, alfie.ID)), "/admin/people")
	expectRedirect(t, phone.post("/admin/people/order", ids(isla.ID, mum.ID)), "/admin/people")
	if got := order(phone.get("/admin/people").body, "Mum", "Alfie", "Isla"); got != "Isla,Mum,Alfie" {
		t.Errorf("people after moving Isla up twice: %s", got)
	}
	if got := columnOrder(wall.get("/").body, "Mum", "Alfie", "Isla"); !strings.HasPrefix(got, "Isla,Mum,Alfie") {
		t.Errorf("board columns: %s", got)
	}

	for _, title := range []string{"Brush teeth", "Make bed"} {
		expectRedirect(t, phone.post("/admin/chores", url.Values{
			"title": {title}, "mode": {"assigned"}, "assignee_id": {itoa(alfie.ID)}, "repeat": {"daily"},
			"starts_on": {"2026-07-01"}, "suggest_offered": {"1"},
		}), "/admin/chores")
	}
	cat, teeth, bed := h.chore("Feed the cat"), h.chore("Brush teeth"), h.chore("Make bed")
	back := "/admin/chores?person=" + itoa(alfie.ID)
	r = phone.get(back)
	expect(t, r, http.StatusOK, `data-reorder="/admin/chores/order"`, `data-back="`+strings.ReplaceAll(back, "&", "&amp;")+`"`)
	if got := order(r.body, "Feed the cat", "Brush teeth", "Make bed"); got != "Feed the cat,Brush teeth,Make bed" {
		t.Errorf("Alfie's chores at first: %s", got)
	}
	form := ids(bed.ID, teeth.ID)
	form.Set("back", back)
	expectRedirect(t, phone.post("/admin/chores/order", form), back)
	if got := order(phone.get("/admin/chores").body, "Feed the cat", "Brush teeth", "Make bed", "Hoover the lounge"); got != "Feed the cat,Hoover the lounge,Make bed,Brush teeth" {
		t.Errorf("all chores: %s", got)
	}
	if got := orderOf(section(wall.get("/").body, "Alfie"), "Brush teeth", "Make bed"); got != "Make bed,Brush teeth" {
		t.Errorf("Alfie's column: %s", got)
	}
	expectRedirect(t, phone.post("/admin/chores/order", ids(teeth.ID, cat.ID)), "/admin/chores")
	if got := order(phone.get("/admin/chores").body, "Feed the cat", "Brush teeth", "Make bed", "Hoover the lounge"); got != "Brush teeth,Hoover the lounge,Make bed,Feed the cat" {
		t.Errorf("after swapping the first and last: %s", got)
	}
	if r := phone.get("/admin/chores?sort=points"); strings.Contains(r.body, "data-reorder") || strings.Contains(r.body, "Move Make bed up") {
		t.Error("move buttons shown while sorted by points")
	}

	for _, title := range []string{"Film night", "Comic"} {
		expectRedirect(t, phone.post("/admin/rewards", url.Values{"title": {title}, "cost_points": {"10"}}), "/admin/rewards")
	}
	rewards := must(h.st.Q.ListRewards(h.ctx(), h.hh))
	expectRedirect(t, phone.post("/admin/rewards/order", ids(rewards[1].ID, rewards[0].ID)), "/admin/rewards")
	if got := order(phone.get("/admin/rewards").body, "Film night", "Comic"); got != "Comic,Film night" {
		t.Errorf("rewards: %s", got)
	}

	expectRedirect(t, phone.post("/admin/people/order", ids(alfie.ID, 999999)), "/admin/people")
	expectRedirect(t, phone.post("/admin/people/order", ids(alfie.ID, alfie.ID)), "/admin/people")
	if got := order(phone.get("/admin/people").body, "Mum", "Alfie", "Isla"); got != "Isla,Mum,Alfie" {
		t.Errorf("people after refused orders: %s", got)
	}
	expect(t, phone.post("/admin/people/order", url.Values{"id": {"x"}}), http.StatusBadRequest)
	expectRedirect(t, h.device().post("/admin/people/order", ids(alfie.ID, isla.ID)), "/signin")

	h.srv.State = func(context.Context, int64) (HouseholdState, error) {
		return HouseholdState{ReadOnly: true, Notice: "Paused for now."}, nil
	}
	expect(t, phone.post("/admin/people/order", ids(alfie.ID, isla.ID)), http.StatusForbidden, "Paused for now.")
	if got := order(phone.get("/admin/people").body, "Mum", "Alfie", "Isla"); got != "Isla,Mum,Alfie" {
		t.Errorf("people after a read-only reorder: %s", got)
	}
}
