-- +goose Up
ALTER TABLE chores ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
ALTER TABLE rewards ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;

CREATE TEMP TABLE new_order AS
SELECT 'people' AS tbl, id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY sort_order, name, id) - 1 AS n FROM people
UNION ALL
SELECT 'chores', id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY title, id) - 1 FROM chores
UNION ALL
SELECT 'rewards', id, ROW_NUMBER() OVER (PARTITION BY household_id ORDER BY cost_points, cost_pence, title, id) - 1 FROM rewards;
UPDATE people SET sort_order = (SELECT n FROM new_order WHERE tbl = 'people' AND new_order.id = people.id);
UPDATE chores SET sort_order = (SELECT n FROM new_order WHERE tbl = 'chores' AND new_order.id = chores.id);
UPDATE rewards SET sort_order = (SELECT n FROM new_order WHERE tbl = 'rewards' AND new_order.id = rewards.id);
DROP TABLE new_order;

-- +goose Down
ALTER TABLE rewards DROP COLUMN sort_order;
ALTER TABLE chores DROP COLUMN sort_order;
