-- Seed data for local development
-- User password: "password"

INSERT INTO users (id, username, hashed_password) VALUES
    (gen_random_uuid(), 'dev', '$2a$10$n7YyMJ/z4aTCLelhKbHOyupl1fCJiW/.zCFQ088tbH42YVUdCAOam')
ON CONFLICT (username) DO NOTHING;

INSERT INTO tickets (id, user_id, description, days_in_week, priority) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Project Alpha', 5, 1),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Bug fixes', 3, 2),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Documentation', 2, 3)
ON CONFLICT DO NOTHING;

INSERT INTO tickets (id, user_id, description, days_in_week, priority, parent_id) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Alpha subtask', 2, 1,
     (SELECT id FROM tickets WHERE description = 'Project Alpha'))
ON CONFLICT DO NOTHING;
