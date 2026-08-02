-- Preserve recurrence cadence for tickets anchored only on a due date by
-- promoting the due date to the start time before dropping the columns.
-- COALESCE guards rows whose due_date_anchor was never set (written outside the app).
UPDATE tickets
SET start_time = due_date,
    start_time_anchor = COALESCE(due_date_anchor, due_date)
WHERE recurrence_count IS NOT NULL
  AND start_time IS NULL
  AND due_date IS NOT NULL;

ALTER TABLE tickets
    DROP COLUMN days_in_week,
    DROP COLUMN due_date,
    DROP COLUMN due_date_anchor;
