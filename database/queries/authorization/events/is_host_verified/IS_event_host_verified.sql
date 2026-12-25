-- IS_event_host_verified.sql
-- Does: checks whether the club that owns an event, its host, is verified. Only then can
--   the event's images be uploaded. Its co-hosts don't count.
-- Used by: POST /auth/events/{eventId}/thumbnails and
--   POST /clubs/{clubId}/events/{eventId}/thumbnails/confirm, after the can-manage-event
--   check (403 otherwise). The event gallery's signer and confirm too, once they're built.
-- Params, in order:
--   1. event id
-- Returns: is_verified, 1 or 0. It's 0 for an event that doesn't exist or has no owning
--   club any more.
SELECT EXISTS (
  SELECT 1
  FROM events_to_clubs ec
  JOIN verified_clubs v
    ON v.fk_club_id = ec.fk_club_id
  WHERE ec.fk_event_id = ?
    AND ec.club_is_event_owner = TRUE
) AS is_verified;
