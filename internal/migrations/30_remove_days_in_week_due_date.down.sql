-- Columns are restored with their original shapes (migrations 2/8/15:
-- nullable, no defaults). Dropped data is not recoverable.
ALTER TABLE tickets
    ADD COLUMN days_in_week DECIMAL(10, 2),
    ADD COLUMN due_date TIMESTAMPTZ,
    ADD COLUMN due_date_anchor TIMESTAMPTZ;
