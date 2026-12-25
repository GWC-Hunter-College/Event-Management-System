-- UPDATE_notification_read.sql
-- Does: marks one of the caller's notifications read or unread. One that was read already
--   keeps the time it was first read.
-- Used by: PATCH /me/notifications/{notificationId}
-- Params, in order:
--   1. TRUE for read, FALSE for unread
--   2. notification id
--   3. student id (the caller's sub)
-- Returns: nothing. Affected rows: 0 when it was like that already, or isn't the
--   caller's. EXISTS_my_notification.sql tells which.
UPDATE notifications
SET read_at = IF(?, COALESCE(read_at, CURRENT_TIMESTAMP), NULL)
WHERE id = ?
  AND fk_recipient_id = ?;
