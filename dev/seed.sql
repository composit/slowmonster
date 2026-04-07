-- Seed data for local development
-- User password: "password"
-- This script is idempotent: it clears existing dev data before inserting.

INSERT INTO users (id, username, hashed_password) VALUES
    (gen_random_uuid(), 'dev', '$2a$10$n7YyMJ/z4aTCLelhKbHOyupl1fCJiW/.zCFQ088tbH42YVUdCAOam')
ON CONFLICT (username) DO NOTHING;

-- Clear previous seed data for the dev user (order matters for foreign keys)
DELETE FROM times WHERE user_id = (SELECT id FROM users WHERE username = 'dev');
DELETE FROM amounts WHERE user_id = (SELECT id FROM users WHERE username = 'dev');
DELETE FROM tickets WHERE user_id = (SELECT id FROM users WHERE username = 'dev');

-- Top-level tickets
INSERT INTO tickets (id, user_id, description, days_in_week, priority) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Project Alpha', 5, 1),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Bug fixes', 3, 2),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Documentation', 2, 3);

-- Level 1 children
INSERT INTO tickets (id, user_id, description, days_in_week, priority, parent_id) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Alpha: backend API', 5, 1,
     (SELECT id FROM tickets WHERE description = 'Project Alpha')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Alpha: frontend UI', 4, 2,
     (SELECT id FROM tickets WHERE description = 'Project Alpha')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Fix: login timeout', 3, 1,
     (SELECT id FROM tickets WHERE description = 'Bug fixes')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Fix: data export crash', 2, 2,
     (SELECT id FROM tickets WHERE description = 'Bug fixes'));

-- Level 2 children (grandchildren)
INSERT INTO tickets (id, user_id, description, days_in_week, priority, parent_id) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'API: auth endpoints', 5, 1,
     (SELECT id FROM tickets WHERE description = 'Alpha: backend API')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'API: data endpoints', 5, 2,
     (SELECT id FROM tickets WHERE description = 'Alpha: backend API')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'UI: dashboard page', 4, 1,
     (SELECT id FROM tickets WHERE description = 'Alpha: frontend UI'));

-- Level 3 children (great-grandchildren)
INSERT INTO tickets (id, user_id, description, days_in_week, priority, parent_id) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Auth: JWT token refresh', 5, 1,
     (SELECT id FROM tickets WHERE description = 'API: auth endpoints')),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'), 'Auth: password reset flow', 3, 2,
     (SELECT id FROM tickets WHERE description = 'API: auth endpoints'));

-- Times: spread across several tickets and dates
INSERT INTO times (id, user_id, ticket_id, started_at, ended_at) VALUES
    -- Project Alpha direct work
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Project Alpha'),
     NOW() - INTERVAL '7 days' + INTERVAL '9 hours',
     NOW() - INTERVAL '7 days' + INTERVAL '11 hours'),
    -- Backend API work
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Alpha: backend API'),
     NOW() - INTERVAL '6 days' + INTERVAL '9 hours',
     NOW() - INTERVAL '6 days' + INTERVAL '12 hours'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Alpha: backend API'),
     NOW() - INTERVAL '6 days' + INTERVAL '13 hours',
     NOW() - INTERVAL '6 days' + INTERVAL '17 hours'),
    -- Auth endpoints
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'API: auth endpoints'),
     NOW() - INTERVAL '5 days' + INTERVAL '10 hours',
     NOW() - INTERVAL '5 days' + INTERVAL '14 hours'),
    -- JWT token refresh
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Auth: JWT token refresh'),
     NOW() - INTERVAL '4 days' + INTERVAL '9 hours',
     NOW() - INTERVAL '4 days' + INTERVAL '11 hours 30 minutes'),
    -- Frontend UI work
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Alpha: frontend UI'),
     NOW() - INTERVAL '3 days' + INTERVAL '9 hours',
     NOW() - INTERVAL '3 days' + INTERVAL '16 hours'),
    -- Dashboard page
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'UI: dashboard page'),
     NOW() - INTERVAL '2 days' + INTERVAL '10 hours',
     NOW() - INTERVAL '2 days' + INTERVAL '15 hours'),
    -- Bug fix work
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Fix: login timeout'),
     NOW() - INTERVAL '1 day' + INTERVAL '9 hours',
     NOW() - INTERVAL '1 day' + INTERVAL '12 hours'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Fix: data export crash'),
     NOW() - INTERVAL '1 day' + INTERVAL '13 hours',
     NOW() - INTERVAL '1 day' + INTERVAL '15 hours'),
    -- Documentation
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Documentation'),
     NOW() - INTERVAL '3 days' + INTERVAL '16 hours',
     NOW() - INTERVAL '3 days' + INTERVAL '17 hours 30 minutes'),
    -- Currently running timer (no end time)
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Auth: password reset flow'),
     NOW() - INTERVAL '45 minutes',
     NULL);

-- Amounts: across several tickets
INSERT INTO amounts (id, user_id, ticket_id, amount, amounted_at) VALUES
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Project Alpha'),
     1500.00, NOW() - INTERVAL '7 days'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Alpha: backend API'),
     250.00, NOW() - INTERVAL '6 days'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Alpha: frontend UI'),
     400.00, NOW() - INTERVAL '5 days'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'API: auth endpoints'),
     175.50, NOW() - INTERVAL '4 days'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Fix: login timeout'),
     50.00, NOW() - INTERVAL '2 days'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'UI: dashboard page'),
     325.00, NOW() - INTERVAL '1 day'),
    (gen_random_uuid(), (SELECT id FROM users WHERE username = 'dev'),
     (SELECT id FROM tickets WHERE description = 'Documentation'),
     75.00, NOW() - INTERVAL '3 days');
