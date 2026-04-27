ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_both_or_neither;

ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_unit_valid;

ALTER TABLE tickets
    DROP CONSTRAINT IF EXISTS recurrence_count_positive;

ALTER TABLE tickets
    DROP COLUMN IF EXISTS due_date_anchor,
    DROP COLUMN IF EXISTS start_time_anchor,
    DROP COLUMN IF EXISTS recurrence_unit,
    DROP COLUMN IF EXISTS recurrence_count;
