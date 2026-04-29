DROP TRIGGER IF EXISTS set_updated_at ON report_entries;
DROP TRIGGER IF EXISTS set_updated_at ON reports;
DROP INDEX IF EXISTS idx_report_entries_ticket_id;
DROP INDEX IF EXISTS idx_report_entries_report_id;
DROP TABLE IF EXISTS report_entries;
DROP TABLE IF EXISTS reports;
