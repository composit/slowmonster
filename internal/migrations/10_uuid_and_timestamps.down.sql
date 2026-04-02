-- Drop triggers
DROP TRIGGER IF EXISTS set_updated_at ON users;
DROP TRIGGER IF EXISTS set_updated_at ON tickets;
DROP TRIGGER IF EXISTS set_updated_at ON times;
DROP TRIGGER IF EXISTS set_updated_at ON amounts;

-- Drop trigger function
DROP FUNCTION IF EXISTS update_updated_at();

-- Drop timestamp columns
ALTER TABLE users DROP COLUMN created_at;
ALTER TABLE users DROP COLUMN updated_at;
ALTER TABLE tickets DROP COLUMN created_at;
ALTER TABLE tickets DROP COLUMN updated_at;
ALTER TABLE times DROP COLUMN created_at;
ALTER TABLE times DROP COLUMN updated_at;
ALTER TABLE amounts DROP COLUMN created_at;
ALTER TABLE amounts DROP COLUMN updated_at;

-- Drop foreign key constraints
ALTER TABLE tickets DROP CONSTRAINT tickets_user_id_fkey;
ALTER TABLE tickets DROP CONSTRAINT tickets_parent_id_fkey;
ALTER TABLE times DROP CONSTRAINT times_user_id_fkey;
ALTER TABLE times DROP CONSTRAINT times_ticket_id_fkey;
ALTER TABLE amounts DROP CONSTRAINT amounts_user_id_fkey;
ALTER TABLE amounts DROP CONSTRAINT amounts_ticket_id_fkey;

-- Convert columns back to INTEGER
ALTER TABLE users ALTER COLUMN id SET DATA TYPE INTEGER USING 0;
ALTER TABLE tickets ALTER COLUMN id SET DATA TYPE INTEGER USING 0;
ALTER TABLE tickets ALTER COLUMN user_id SET DATA TYPE INTEGER USING 0;
ALTER TABLE tickets ALTER COLUMN parent_id SET DATA TYPE INTEGER USING 0;
ALTER TABLE times ALTER COLUMN id SET DATA TYPE INTEGER USING 0;
ALTER TABLE times ALTER COLUMN user_id SET DATA TYPE INTEGER USING 0;
ALTER TABLE times ALTER COLUMN ticket_id SET DATA TYPE INTEGER USING 0;
ALTER TABLE amounts ALTER COLUMN id SET DATA TYPE INTEGER USING 0;
ALTER TABLE amounts ALTER COLUMN user_id SET DATA TYPE INTEGER USING 0;
ALTER TABLE amounts ALTER COLUMN ticket_id SET DATA TYPE INTEGER USING 0;

-- Re-add SERIAL sequences and defaults
CREATE SEQUENCE users_id_seq OWNED BY users.id;
ALTER TABLE users ALTER COLUMN id SET DEFAULT nextval('users_id_seq');
CREATE SEQUENCE tickets_id_seq OWNED BY tickets.id;
ALTER TABLE tickets ALTER COLUMN id SET DEFAULT nextval('tickets_id_seq');
CREATE SEQUENCE times_id_seq OWNED BY times.id;
ALTER TABLE times ALTER COLUMN id SET DEFAULT nextval('times_id_seq');
CREATE SEQUENCE amounts_id_seq OWNED BY amounts.id;
ALTER TABLE amounts ALTER COLUMN id SET DEFAULT nextval('amounts_id_seq');

-- Re-add foreign key constraints
ALTER TABLE tickets ADD CONSTRAINT tickets_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE tickets ADD CONSTRAINT tickets_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES tickets(id);
ALTER TABLE times ADD CONSTRAINT times_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE times ADD CONSTRAINT times_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES tickets(id);
ALTER TABLE amounts ADD CONSTRAINT amounts_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id);
ALTER TABLE amounts ADD CONSTRAINT amounts_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES tickets(id);
