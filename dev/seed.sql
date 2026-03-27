-- Seed data for local development
-- User password: "password"

INSERT INTO users (username, hashed_password) VALUES
    ('dev', '$2a$10$n7YyMJ/z4aTCLelhKbHOyupl1fCJiW/.zCFQ088tbH42YVUdCAOam')
ON CONFLICT (username) DO NOTHING;

INSERT INTO tickets (user_id, description, days_in_week, priority) VALUES
    ((SELECT id FROM users WHERE username = 'dev'), 'Project Alpha', 5, 1),
    ((SELECT id FROM users WHERE username = 'dev'), 'Bug fixes', 3, 2),
    ((SELECT id FROM users WHERE username = 'dev'), 'Documentation', 2, 3)
ON CONFLICT DO NOTHING;

INSERT INTO tickets (user_id, description, days_in_week, priority, parent_id) VALUES
    ((SELECT id FROM users WHERE username = 'dev'), 'Alpha subtask', 2, 1,
     (SELECT id FROM tickets WHERE description = 'Project Alpha'))
ON CONFLICT DO NOTHING;
