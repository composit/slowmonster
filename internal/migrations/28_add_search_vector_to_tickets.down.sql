DROP INDEX IF EXISTS tickets_search_vector_idx;
ALTER TABLE tickets DROP COLUMN IF EXISTS search_vector;
