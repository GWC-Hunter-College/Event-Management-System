-- EXISTS_my_notification.sql
-- Does: checks whether a notification is the caller's. It's 0 for someone else's too, so
--   the API can answer 404 to both and give nothing away.
-- Used by: PATCH /me/notifications/{notificationId}, before the update
-- Params, in order:
--   1. notification id
--   2. student id (the caller's sub)
-- Returns: is_mine, 1 or 0.
SELECT EXISTS (
  SELECT 1
  FROM notifications
  WHERE id = ?
    AND fk_recipient_id = ?
) AS is_mine;
