-- SELECT_my_unread_count.sql
-- Does: counts the caller's unread notifications, for the badge. It leaves out the same
--   ones as SELECT_my_notifications.sql, so the badge never counts one that the list
--   doesn't show.
-- Used by: every /me/notifications endpoint
-- Params, in order:
--   1. student id (the caller's sub)
-- Returns: unread_count.
SELECT COUNT(*) AS unread_count
FROM notifications n
JOIN announcements a ON a.id = n.fk_announcement_id AND a.deleted_at IS NULL
WHERE n.fk_recipient_id = ?
  AND n.read_at IS NULL;
