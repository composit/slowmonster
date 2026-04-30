ALTER TABLE report_entries ADD COLUMN IF NOT EXISTS period_weeks INTEGER CHECK (period_weeks > 0);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'report_entries' AND column_name = 'period'
    ) THEN
        UPDATE report_entries SET period_weeks = CASE period
            WHEN 'day'   THEN 1
            WHEN 'week'  THEN 1
            WHEN 'month' THEN 4
            WHEN 'year'  THEN 52
        END
        WHERE period_weeks IS NULL;
    END IF;
END $$;

ALTER TABLE report_entries ALTER COLUMN period_weeks SET NOT NULL;
ALTER TABLE report_entries DROP COLUMN IF EXISTS period;
