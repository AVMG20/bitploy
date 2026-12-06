-- +goose Up
-- Admins who hear that bitploy was updated also hear when an update failed.
UPDATE notification_channels SET events = json_insert(events, '$[#]', 'server.update_failed')
WHERE user_id IN (SELECT id FROM users WHERE role = 'admin')
  AND json_valid(events)
  AND EXISTS (SELECT 1 FROM json_each(notification_channels.events) WHERE value = 'server.updated')
  AND NOT EXISTS (SELECT 1 FROM json_each(notification_channels.events) WHERE value = 'server.update_failed');

-- +goose Down
UPDATE notification_channels SET events = COALESCE((SELECT json_group_array(value) FROM json_each(notification_channels.events)
    WHERE value != 'server.update_failed'), '[]')
WHERE json_valid(events);
