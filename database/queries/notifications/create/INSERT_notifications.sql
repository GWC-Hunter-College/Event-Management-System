-- INSERT_notifications.sql
-- Does: notifies the members of some clubs. Someone in several of them gets one
--   notification, and whoever caused it gets none.
-- Used by: every endpoint that notifies people, inside the transaction that makes the
--   change (see "Transactions" in database/README.md).
-- Params, in order:
--   1. type: a key the API knows, such as 'announcement.posted'
--   2. id of the club it's from
--   3. actor id: the student who caused it
--   4. id of the announcement it's about
--   5. the clubs whose members are told, a JSON array of ids
--   6. actor id again
-- Returns: nothing. Affected rows: how many people were told.
-- An INSERT ... SELECT locks the rows it reads until the transaction ends. Going from the
--   list of clubs to their members keeps that to those clubs. With fk_club_id MEMBER OF
--   (...), MySQL would read, and lock, the members of every club.
-- It adds the rows in order of student, which is the order that marking notifications read
--   goes through them in. In any other order, the two often deadlock.
INSERT INTO notifications (fk_recipient_id, type, fk_club_id, fk_actor_id, fk_announcement_id)
SELECT DISTINCT cm.fk_student_id, ?, ?, ?, ?
FROM JSON_TABLE(?, '$[*]' COLUMNS (id INT PATH '$')) told
STRAIGHT_JOIN clubs c ON c.id = told.id
STRAIGHT_JOIN club_members cm ON cm.fk_club_id = c.id
WHERE cm.fk_student_id <> ?
ORDER BY cm.fk_student_id;
