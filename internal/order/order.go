// Package order puts a household's chores, people or rewards in the order an adult chose.
package order

import (
	"errors"
	"fmt"
)

// Errors returned by Reorder.
var (
	ErrUnknown  = errors.New("not on the list")
	ErrRepeated = errors.New("listed more than once")
)

// Item is one row in its current order.
type Item struct {
	ID        int64
	SortOrder int64
}

// Reorder puts ids, in the order given, into the places those same items hold in current, which is in its
// present order. Items not in ids keep their places. Each item's index becomes its sort order, and set is
// called for every item whose sort order changes.
func Reorder(current []Item, ids []int64, set func(id, sortOrder int64) error) error {
	at := make(map[int64]int, len(current))
	for i, it := range current {
		at[it.ID] = i
	}
	seen := make(map[int64]bool, len(ids))
	slots := make([]bool, len(current))
	for _, id := range ids {
		i, ok := at[id]
		if !ok {
			return fmt.Errorf("%d: %w", id, ErrUnknown)
		}
		if seen[id] {
			return fmt.Errorf("%d: %w", id, ErrRepeated)
		}
		seen[id] = true
		slots[i] = true
	}
	next := 0
	for i, it := range current {
		id := it.ID
		if slots[i] {
			id = ids[next]
			next++
		}
		if n := int64(i); current[at[id]].SortOrder != n {
			if err := set(id, n); err != nil {
				return err
			}
		}
	}
	return nil
}
