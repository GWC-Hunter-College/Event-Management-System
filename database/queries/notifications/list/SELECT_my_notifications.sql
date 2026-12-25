-- SELECT_my_notifications.sql
-- Does: lists the caller's notifications, newest first, with what their text needs. It
--   leaves out the ones about something that has been deleted. Restoring that brings
--   them back.
-- Used by: GET /me/notifications
-- Params, in order:
--   1. student id (the caller's sub)
--   2. only notifications older than this id. The highest BIGINT for all of them
--   3. unread only: TRUE, or FALSE for read ones too
--   4. limit: 1 to 50, default 20, enforced by the API
-- Returns: id, type, created_at, read_at (NULL while unread), club_id, club_name,
--   club_logo_object_key (or NULL), announcement_id, announcement_title.
-- Without FORCE INDEX, MySQL may go through everyone's notifications, newest first, until
--   it has found enough of the caller's.
SELECT
  n.id,
  n.type,
  n.created_at,
  n.read_at,
  c.id AS club_id,
  c.name AS club_name,
  logo.object_key AS club_logo_object_key,
  a.id AS announcement_id,
  a.title AS announcement_title
FROM notifications n FORCE INDEX (idx_notifications_recipient)
JOIN announcements a ON a.id = n.fk_announcement_id AND a.deleted_at IS NULL
JOIN clubs c ON c.id = n.fk_club_id
LEFT JOIN images logo ON logo.id = c.fk_logo_id
WHERE n.fk_recipient_id = ?
  AND n.id < ?
  AND (? = FALSE OR n.read_at IS NULL)
ORDER BY n.id DESC
LIMIT ?;
