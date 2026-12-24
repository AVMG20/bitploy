-- +goose Up
-- Two queries that read a whole table that keeps growing.
--
-- ListAfterDeployBusy runs every minute and read every deployment ever made,
-- log tails included (after_deploy is stored behind them). Almost no row
-- matches, so a partial index is a few pages at most.
CREATE INDEX deployments_after_deploy ON deployments(after_deploy) WHERE after_deploy IN ('pending', 'running');
-- OpsRunningSecondsSince (usage of a user this month): one row per app and day, kept as long as the app.
CREATE INDEX usage_daily_user ON usage_daily(user_id, day);

-- +goose Down
DROP INDEX usage_daily_user;
DROP INDEX deployments_after_deploy;
