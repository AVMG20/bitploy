-- Backups of an app's /data folder (internal/app/backups*.go).

-- name: InsertBackup :exec
INSERT INTO app_backups (id, app_id, kind, status, size_bytes, error, created_at, finished_at, volume, format)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetBackup :one
SELECT * FROM app_backups WHERE id = ? AND app_id = ?;

-- name: ListBackupsByApp :many
SELECT * FROM app_backups WHERE app_id = ? ORDER BY created_at DESC, id DESC;

-- name: FinishBackup :exec
UPDATE app_backups SET status = ?, size_bytes = ?, error = ?, interrupted = ?, finished_at = ? WHERE id = ?;

-- name: SetBackupTool :exec
UPDATE app_backups SET tool = ? WHERE id = ?;

-- name: DeleteBackup :exec
DELETE FROM app_backups WHERE id = ?;

-- name: DeleteBackupsByApp :exec
DELETE FROM app_backups WHERE app_id = ?;

-- name: SumBackupBytesByUser :one
SELECT CAST(COALESCE(SUM(b.size_bytes), 0) AS INTEGER) FROM app_backups b
JOIN apps a ON a.id = b.app_id WHERE a.user_id = ?;

-- name: SumScheduledBackupBytesByUser :one
-- Automatic backups only: they do not block a build (checkStorageRoom).
SELECT CAST(COALESCE(SUM(b.size_bytes), 0) AS INTEGER) FROM app_backups b
JOIN apps a ON a.id = b.app_id WHERE a.user_id = ? AND b.kind = 'scheduled';

-- name: SumBackupBytesByApp :one
SELECT CAST(COALESCE(SUM(size_bytes), 0) AS INTEGER) FROM app_backups WHERE app_id = ?;

-- name: LatestScheduledBackupAt :one
-- The newest automatic attempt, successful or not: a failed night is not retried every few minutes.
-- Attempts cut short by a restart do not count.
SELECT CAST(COALESCE(MAX(created_at), 0) AS INTEGER) FROM app_backups WHERE app_id = ? AND kind = 'scheduled' AND interrupted = 0;

-- name: FailRunningBackups :exec
UPDATE app_backups SET status = 'failed', error = ?, interrupted = 1, finished_at = ? WHERE status = 'running';

-- name: UpdateAppBackupSettings :exec
-- The user's own settings: the schedule counts as set from now on.
UPDATE apps SET backup_schedule = ?, backup_keep_mode = ?, backup_keep = ?, backup_schedule_set = 1, backup_default_at = ?, updated_at = ? WHERE id = ?;

-- name: SetDefaultBackupSchedule :execrows
-- Turns on the default automatic backups of an app whose schedule was never set.
UPDATE apps SET backup_schedule = ?, backup_keep_mode = ?, backup_keep = ?, backup_schedule_set = 1, backup_default_at = ?, updated_at = ?
WHERE id = ? AND backup_schedule_set = 0;

-- name: SetRestoreMarker :exec
UPDATE apps SET restore_backup_id = ?, restore_safe_id = ?, restore_resume = ? WHERE id = ?;

-- name: ListRestoringApps :many
SELECT * FROM apps WHERE restore_backup_id != '';

-- name: ListBackupExcludes :many
-- What backups of an app leave out (internal/app/backups_exclude.go).
SELECT * FROM backup_excludes WHERE app_id = ? ORDER BY volume, path;

-- name: AddBackupExclude :exec
INSERT INTO backup_excludes (app_id, volume, path, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (app_id, volume, path) DO NOTHING;

-- name: DeleteBackupExclude :execrows
DELETE FROM backup_excludes WHERE app_id = ? AND volume = ? AND path = ?;

-- name: CountBackupExcludes :one
SELECT COUNT(*) FROM backup_excludes WHERE app_id = ? AND volume = ?;

-- name: DeleteBackupExcludesByApp :exec
-- The volume is gone (/data turned off): a new one starts without excludes.
DELETE FROM backup_excludes WHERE app_id = ?;

-- name: RenameBackupExcludeVolume :exec
-- The Docker volume is kept under another name (a single-service app that
-- becomes a compose app): its excludes go with it.
UPDATE OR IGNORE backup_excludes SET volume = ? WHERE app_id = ? AND volume = ?;
