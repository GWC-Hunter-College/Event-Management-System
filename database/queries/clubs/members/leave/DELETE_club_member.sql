-- DELETE_club_member.sql
-- Does: removes the caller's membership. An owner can leave only while the club
--   has another owner, so a club's last owner can't leave.
-- Used by: DELETE /clubs/{clubId}/members/me, after
--   clubs/members/update_role/SELECT_club_owners_for_update.sql in the same transaction.
-- Params, in order:
--   1. student id (the caller's sub)
--   2. club id
-- Locking: counts only this club's owners. Counting every club's would lock them all,
--   and two changes in different clubs could deadlock.
-- Returns: affected rows. 0 means not a member (404, check with IS_club_member.sql)
--   or the club's last owner (403).
DELETE cm
FROM club_members cm
JOIN LATERAL (
  SELECT COUNT(*) AS owner_count
  FROM club_members owners
  WHERE owners.fk_club_id = cm.fk_club_id
    AND owners.role = 'owner'
) o
WHERE cm.fk_student_id = ?
  AND cm.fk_club_id = ?
  AND (cm.role <> 'owner' OR o.owner_count > 1);
