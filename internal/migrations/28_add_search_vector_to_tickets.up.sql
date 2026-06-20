ALTER TABLE tickets ADD COLUMN search_vector tsvector
  GENERATED ALWAYS AS (
    setweight(to_tsvector('english', description), 'A') ||
    setweight(to_tsvector('english', coalesce(notes, '')), 'B')
  ) STORED;

CREATE INDEX tickets_search_vector_idx ON tickets USING GIN (search_vector);
