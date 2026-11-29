-- +goose Up
ALTER TABLE chores ADD COLUMN sort_order bigint NOT NULL DEFAULT 0;
ALTER TABLE rewards ADD COLUMN sort_order bigint NOT NULL DEFAULT 0;

-- RLS is forced on these tables, so lift it or no household's rows match.
ALTER TABLE people NO FORCE ROW LEVEL SECURITY;
ALTER TABLE chores NO FORCE ROW LEVEL SECURITY;
ALTER TABLE rewards NO FORCE ROW LEVEL SECURITY;
UPDATE people SET sort_order = o.n FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY sort_order, name, id) - 1 AS n FROM people
) o WHERE o.id = people.id;
-- The board breaks ties between chores by comparing titles byte by byte, as SQLite does.
UPDATE chores SET sort_order = o.n FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY title COLLATE "C", id) - 1 AS n FROM chores
) o WHERE o.id = chores.id;
UPDATE rewards SET sort_order = o.n FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY cost_points, cost_pence, title, id) - 1 AS n FROM rewards
) o WHERE o.id = rewards.id;
ALTER TABLE people FORCE ROW LEVEL SECURITY;
ALTER TABLE chores FORCE ROW LEVEL SECURITY;
ALTER TABLE rewards FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE rewards DROP COLUMN sort_order;
ALTER TABLE chores DROP COLUMN sort_order;
