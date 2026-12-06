-- +goose Up
-- A project can go to sleep by itself: when none of its apps had a visitor
-- for sleep_after_hours (0: never), bitploy stops all of them, and the first
-- request to one of them starts them all again. awake_since is when the
-- project last woke up or the setting was changed: the idle time counts from
-- there at the earliest.
ALTER TABLE projects ADD COLUMN sleep_after_hours INTEGER NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN awake_since INTEGER NOT NULL DEFAULT 0;
-- asleep: 1 for an app the project's sleep stopped (desired_state stopped),
-- which a request wakes. Any other start or stop clears it.
ALTER TABLE apps ADD COLUMN asleep INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE apps DROP COLUMN asleep;
ALTER TABLE projects DROP COLUMN awake_since;
ALTER TABLE projects DROP COLUMN sleep_after_hours;
