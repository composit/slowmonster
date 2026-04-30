ALTER TABLE report_entries ADD COLUMN IF NOT EXISTS period TEXT CHECK (period IN ('day', 'week', 'month', 'year'));

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'report_entries' AND column_name = 'period_weeks'
    ) THEN
        UPDATE report_entries SET period = CASE
            WHEN period_weeks <= 1  THEN 'week'
            WHEN period_weeks <= 4  THEN 'month'
            ELSE                         'year'
        END
        WHERE period IS NULL;
    END IF;
END $$;

ALTER TABLE report_entries ALTER COLUMN period SET NOT NULL;
ALTER TABLE report_entries DROP COLUMN IF EXISTS period_weeks;
