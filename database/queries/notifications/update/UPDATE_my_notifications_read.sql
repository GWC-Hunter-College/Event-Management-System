-- UPDATE_my_notifications_read.sql
-- Does: marks the caller's unread notifications read, up to and including an id, so one
--   that arrived after the page was loaded stays unread.
-- Used by: POST /me/notifications/read-all
-- Params, in order:
--   1. student id (the caller's sub)
--   2. the newest id to mark. The highest BIGINT for all of them
-- Returns: nothing. Affected rows: how many were marked. That can include ones the list
--   leaves out.
UPDATE notifications
SET read_at = CURRENT_TIMESTAMP
WHERE fk_recipient_id = ?
  AND read_at IS NULL
  AND id <= ?;
