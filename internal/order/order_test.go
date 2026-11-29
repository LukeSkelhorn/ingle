package order

import (
	"errors"
	"slices"
	"testing"
)

func items(orders ...int64) []Item {
	out := make([]Item, len(orders))
	for i, n := range orders {
		out[i] = Item{ID: int64(i + 1), SortOrder: n}
	}
	return out
}

func apply(t *testing.T, current []Item, ids []int64) ([]int64, map[int64]int64) {
	t.Helper()
	set := map[int64]int64{}
	if err := Reorder(current, ids, func(id, n int64) error { set[id] = n; return nil }); err != nil {
		t.Fatal(err)
	}
	out := make([]int64, len(current))
	for _, it := range current {
		n, ok := set[it.ID]
		if !ok {
			n = it.SortOrder
		}
		out[n] = it.ID
	}
	return out, set
}

func TestReorder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current []Item
		ids     []int64
		want    []int64
		writes  int
	}{
		{"all", items(0, 1, 2, 3), []int64{4, 2, 1, 3}, []int64{4, 2, 1, 3}, 3},
		{"swap two", items(0, 1, 2, 3), []int64{3, 2}, []int64{1, 3, 2, 4}, 2},
		{"some, spread out", items(0, 1, 2, 3), []int64{4, 1}, []int64{4, 2, 3, 1}, 2},
		{"same order", items(0, 1, 2), []int64{1, 2, 3}, []int64{1, 2, 3}, 0},
		{"nothing", items(0, 1, 2), nil, []int64{1, 2, 3}, 0},
		{"gaps and ties close up", items(0, 5, 5, 9), []int64{2, 1}, []int64{2, 1, 3, 4}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, set := apply(t, tc.current, tc.ids)
			if !slices.Equal(got, tc.want) {
				t.Errorf("order = %v, want %v", got, tc.want)
			}
			if len(set) != tc.writes {
				t.Errorf("%d writes (%v), want %d", len(set), set, tc.writes)
			}
		})
	}
}

func TestReorderRefuses(t *testing.T) {
	none := func(int64, int64) error { t.Error("wrote something"); return nil }
	if err := Reorder(items(0, 1), []int64{1, 9}, none); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	if err := Reorder(items(0, 1), []int64{2, 2}, none); !errors.Is(err, ErrRepeated) {
		t.Errorf("repeated: %v", err)
	}
}
