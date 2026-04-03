-- priority was already nullable at the schema level, but the Go model
-- treated it as non-nullable (int64 zero-value). This migration updates
-- existing zero-value rows to NULL so they sort correctly for reorder.
UPDATE tickets SET priority = NULL WHERE priority = 0;
