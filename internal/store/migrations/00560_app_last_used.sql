-- +goose Up
-- Project sleep: when an app last had a request that was not a crawler's (a
-- browser, an API call, a webhook), in unix seconds; 0 when never seen.
ALTER TABLE apps ADD COLUMN last_used_at INTEGER NOT NULL DEFAULT 0;
-- Until now only visitors counted, saved by the hour: the newest one may have
-- come up to that hour's end.
UPDATE apps SET last_used_at = COALESCE(
    (SELECT MAX(t.hour) + 3600 FROM traffic_hourly t WHERE t.app_id = apps.id AND t.visitors > 0), 0);

-- +goose Down
ALTER TABLE apps DROP COLUMN last_used_at;
