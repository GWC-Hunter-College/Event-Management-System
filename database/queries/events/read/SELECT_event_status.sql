-- SELECT_event_status.sql
-- Does: reads an event's status, as an existence and visibility check.
-- Used by: every /auth/events/{eventId} route but restore, and the event image signers and
--   confirms, before IS_student_authorized_event.sql (no row is 404).
--   GET /events/{eventId}/images and GET /clubs/{clubId}/events/{eventId}/images
--   (404 unless posted or cancelled).
-- Params, in order:
--   1. event id
-- Returns: one row (status), or no row when the event doesn't exist or is soft-deleted.
SELECT status
FROM events
WHERE id = ?
  AND deleted_at IS NULL;
