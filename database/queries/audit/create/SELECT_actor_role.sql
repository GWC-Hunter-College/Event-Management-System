-- SELECT_actor_role.sql
-- Does: reads the highest role a student has in any of some clubs, so the edit history
--   can say what they were when they made a change.
-- Used by: every write that ends with INSERT_audit_entry.sql, just before it.
-- Params, in order:
--   1. student id
--   2. the change's clubs, a JSON array of ids
-- Returns: one row (role, 'owner' or 'eboard'), or no row when they manage none of them.
SELECT role
FROM club_members
WHERE fk_student_id = ?
  AND fk_club_id MEMBER OF (CAST(? AS JSON))
  AND role IN ('eboard', 'owner')
ORDER BY role = 'owner' DESC
LIMIT 1;
