ALTER TABLE tickets ADD COLUMN parent_id INTEGER REFERENCES tickets(id);
CREATE INDEX idx_tickets_parent_id ON tickets(parent_id);
