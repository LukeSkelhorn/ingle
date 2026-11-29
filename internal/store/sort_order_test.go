package store_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/lukeskelhorn/ingle/internal/store/storetest"
)

func TestSortOrderMigrationKeepsTodaysOrder(t *testing.T) {
	ctx := t.Context()
	dir, dialect, driver, dsn := "migrations/sqlite", goose.DialectSQLite3, "sqlite",
		"file:"+filepath.Join(t.TempDir(), "ingle.db")+"?_pragma=foreign_keys(1)"
	if base := os.Getenv(storetest.EnvPG); base != "" {
		dir, dialect, driver, dsn = "migrations/postgres", goose.DialectPostgres, "pgx", storetest.Schema(t, base)
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	p, err := goose.NewProvider(dialect, db, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 30); err != nil {
		t.Fatalf("UpTo(30): %v", err)
	}
	for _, q := range []string{
		`INSERT INTO households (id, name, created_at) VALUES (1, 'Home', 1), (2, 'Next door', 1)`,
		`INSERT INTO people (id, household_id, name, kind, colour, sort_order, created_at) VALUES
		   (1, 1, 'Zed', 'child', '#46A758', 0, 1),
		   (2, 1, 'Amy', 'child', '#46A758', 2, 1),
		   (3, 1, 'Bob', 'adult', '#46A758', 0, 1),
		   (4, 1, 'Cat', 'child', '#46A758', 1, 1),
		   (5, 2, 'Dan', 'adult', '#46A758', 7, 1),
		   (6, 2, 'Eve', 'adult', '#46A758', 3, 1)`,
		`INSERT INTO chores (id, household_id, title, mode, starts_on, created_at, updated_at, archived_at) VALUES
		   (1, 1, 'Windows', 'pool', '2026-11-02', 1, 1, NULL),
		   (2, 1, 'Bins', 'pool', '2026-11-02', 1, 1, NULL),
		   (3, 1, 'apples', 'pool', '2026-11-02', 1, 1, NULL),
		   (4, 1, 'Dishes', 'pool', '2026-11-02', 1, 1, 5),
		   (5, 1, 'Bins', 'pool', '2026-11-02', 1, 1, NULL),
		   (6, 2, 'Zoo', 'pool', '2026-11-02', 1, 1, NULL),
		   (7, 2, 'Yard', 'pool', '2026-11-02', 1, 1, NULL)`,
		`INSERT INTO rewards (id, household_id, title, cost_points, cost_pence, created_at) VALUES
		   (1, 1, 'Comic', 20, 0, 1),
		   (2, 1, 'Sweets', 5, 0, 1),
		   (3, 1, 'Badge', 5, 0, 1),
		   (4, 1, 'Pound', 5, 100, 1),
		   (5, 2, 'Film', 9, 0, 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	for table, want := range map[string]string{
		"people":  "1:3=0 1=1 4=2 2=3 2:6=0 5=1",
		"chores":  "1:2=0 5=1 4=2 1=3 3=4 2:7=0 6=1",
		"rewards": "1:3=0 2=1 4=2 1=3 2:5=0",
	} {
		rows, err := db.QueryContext(ctx, "SELECT household_id, id, sort_order FROM "+table+" ORDER BY household_id, sort_order, id")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		last := int64(0)
		for rows.Next() {
			var hh, id, n int64
			if err := rows.Scan(&hh, &id, &n); err != nil {
				t.Fatal(err)
			}
			s := fmt.Sprintf("%d=%d", id, n)
			if hh != last {
				s = fmt.Sprintf("%d:%s", hh, s)
				last = hh
			}
			got = append(got, s)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		if g := strings.Join(got, " "); g != want {
			t.Errorf("%s: %s, want %s", table, g, want)
		}
	}
	if _, err := p.DownTo(ctx, 30); err != nil {
		t.Fatalf("DownTo(30): %v", err)
	}
}
