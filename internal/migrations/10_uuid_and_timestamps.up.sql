-- Drop foreign key constraints
ALTER TABLE tickets DROP CONSTRAINT tickets_user_id_fkey;
ALTER TABLE tickets DROP CONSTRAINT tickets_parent_id_fkey;
ALTER TABLE times DROP CONSTRAINT times_user_id_fkey;
ALTER TABLE times DROP CONSTRAINT times_ticket_id_fkey;
ALTER TABLE amounts DROP CONSTRAINT amounts_user_id_fkey;
ALTER TABLE amounts DROP CONSTRAINT amounts_ticket_id_fkey;

-- Drop SERIAL defaults
ALTER TABLE users ALTER COLUMN id DROP DEFAULT;
ALTER TABLE tickets ALTER COLUMN id DROP DEFAULT;
ALTER TABLE times ALTER COLUMN id DROP DEFAULT;
ALTER TABLE amounts ALTER COLUMN id DROP DEFAULT;

-- Convert column types to UUID
ALTER TABLE users ALTER COLUMN id SET DATA TYPE UUID USING gen_random_uuid();

ALTER TABLE tickets ALTER COLUMN id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE tickets ALTER COLUMN user_id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE tickets ALTER COLUMN parent_id SET DATA TYPE UUID USING gen_random_uuid();

ALTER TABLE times ALTER COLUMN id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE times ALTER COLUMN user_id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE times ALTER COLUMN ticket_id SET DATA TYPE UUID USING gen_random_uuid();

ALTER TABLE amounts ALTER COLUMN id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE amounts ALTER COLUMN user_id SET DATA TYPE UUID USING gen_random_uuid();
ALTER TABLE amounts ALTER COLUMN ticket_id SET DATA TYPE UUID USING gen_random_uuid();

-- Drop orphaned sequences from SERIAL
DROP SEQUENCE IF EXISTS users_id_seq;
DROP SEQUENCE IF EXISTS tickets_id_seq;
DROP SEQUENCE IF EXISTS times_id_seq;
DROP SEQUENCE IF EXISTS amounts_id_seq;

-- Re-add foreign key constraints
ALTER TABLE tickets ADD CONSTRAINT tickets_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE tickets ADD CONSTRAINT tickets_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES tickets(id);
ALTER TABLE times ADD CONSTRAINT times_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE times ADD CONSTRAINT times_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES tickets(id);
ALTER TABLE amounts ADD CONSTRAINT amounts_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE amounts ADD CONSTRAINT amounts_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES tickets(id);

-- Add timestamp columns
ALTER TABLE users ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE users ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE tickets ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE tickets ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE times ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE times ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE amounts ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE amounts ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

-- Create trigger function for auto-updating updated_at
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create triggers on all tables
CREATE TRIGGER set_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON tickets FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON times FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER set_updated_at BEFORE UPDATE ON amounts FOR EACH ROW EXECUTE FUNCTION update_updated_at();
