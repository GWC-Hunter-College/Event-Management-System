-- SELECT_club_owners_for_update.sql
-- Does: locks a club and its owner rows until the transaction ends, so two owners
--   can't demote each other, or both leave, at the same time and leave the club with
--   none. The club's row comes first, so a second transaction waits there. Waiting on
--   the owner rows instead would deadlock with the first one's role change.
-- Used by: PUT /clubs/{clubId}/members/roles and DELETE /clubs/{clubId}/members/me,
--   first statement of their transactions.
-- Params, in order:
--   1. club id
-- Returns: fk_student_id of each owner.
SELECT cm.fk_student_id
FROM clubs c
JOIN club_members cm
  ON cm.fk_club_id = c.id
  AND cm.role = 'owner'
WHERE c.id = ?
FOR UPDATE;
