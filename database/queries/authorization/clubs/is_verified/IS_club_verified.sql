-- IS_club_verified.sql
-- Does: checks whether a club is verified. Only verified clubs can upload images.
-- Used by: POST /clubs/{clubId}/thumbnails and POST /clubs/{clubId}/thumbnails/confirm,
--   after the can-manage-club check (403 otherwise).
-- Params, in order:
--   1. club id
-- Returns: is_verified, 1 or 0. It's 0 for a club that doesn't exist.
SELECT EXISTS (
  SELECT 1
  FROM verified_clubs
  WHERE fk_club_id = ?
) AS is_verified;
