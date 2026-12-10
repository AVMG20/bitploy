-- +goose Up
-- Files and folders in a volume that backups leave out (a cache, generated
-- thumbnails). path is relative to the volume's root, like media/cache; a
-- folder is left out with everything in it. A restore leaves them as they are.
CREATE TABLE backup_excludes (
    app_id     TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    volume     TEXT NOT NULL,
    path       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (app_id, volume, path)
);

-- +goose Down
DROP TABLE backup_excludes;
