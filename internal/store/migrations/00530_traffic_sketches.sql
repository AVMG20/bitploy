-- +goose Up
-- The visitors of each app and hour as a HyperLogLog sketch
-- (internal/traffic/sketch.go): no visitor hashes, only what lets the
-- visitors of several apps add up without counting a person twice. Kept two
-- days: enough for the last 24 hours and the 24 before.
CREATE TABLE traffic_visitor_sketches (
    app_id TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    hour   INTEGER NOT NULL,
    sketch BLOB NOT NULL,
    PRIMARY KEY (app_id, hour)
) WITHOUT ROWID;
CREATE INDEX traffic_visitor_sketches_hour ON traffic_visitor_sketches(hour);

-- +goose Down
DROP TABLE traffic_visitor_sketches;
