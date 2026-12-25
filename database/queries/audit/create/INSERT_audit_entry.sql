-- INSERT_audit_entry.sql
-- Does: adds one entry to the edit history. created_at takes its default.
-- Used by: every endpoint that changes a club or an event, as the last write of its
--   transaction (see "Transactions" in database/README.md).
-- Params, in order:
--   1. entity type: 'club', 'event' or 'announcement'
--   2. entity id
--   3. entity label: its name or title after the change
--   4. action: 'created', 'updated', 'posted', 'cancelled', 'deleted' or 'restored'
--   5. actor id (the caller's sub)
--   6. actor role, from SELECT_actor_role.sql, or NULL
--   7. the clubs whose e-board may read the entry, a JSON array of ids
--   8. the changed fields as they were, a JSON object, or NULL
--   9. the changed fields as they are now, a JSON object, or NULL
-- Returns: nothing.
INSERT INTO audit_log
  (entity_type, entity_id, entity_label, action, fk_actor_id, actor_role, club_ids, old_values, new_values)
VALUES
  (?, ?, ?, ?, ?, ?, ?, ?, ?);
