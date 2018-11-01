CREATE TABLE tickets (
    id SERIAL PRIMARY KEY,
    description TEXT NOT NULL,
    closed_at TIMESTAMP,
    days_in_week DECIMAL(10, 2),
    priority INTEGER
)

