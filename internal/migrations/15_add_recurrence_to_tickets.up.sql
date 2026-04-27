ALTER TABLE tickets
    ADD COLUMN recurrence_count INTEGER,
    ADD COLUMN recurrence_unit TEXT,
    ADD COLUMN start_time_anchor TIMESTAMPTZ,
    ADD COLUMN due_date_anchor TIMESTAMPTZ;

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_count_positive
        CHECK (recurrence_count IS NULL OR recurrence_count > 0);

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_unit_valid
        CHECK (recurrence_unit IS NULL OR recurrence_unit IN ('day', 'week', 'month', 'year'));

ALTER TABLE tickets
    ADD CONSTRAINT recurrence_both_or_neither
        CHECK ((recurrence_count IS NULL) = (recurrence_unit IS NULL));
