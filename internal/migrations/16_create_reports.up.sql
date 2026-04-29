CREATE TABLE reports (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id),
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, name),
    CHECK (name ~ '^[a-z0-9][a-z0-9-]*$')
);

CREATE TABLE report_entries (
    id          UUID PRIMARY KEY,
    report_id   UUID NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    ticket_id   UUID NOT NULL REFERENCES tickets(id),
    "order"     DOUBLE PRECISION NOT NULL,
    metric      TEXT NOT NULL CHECK (metric IN ('time', 'amount')),
    style       TEXT NOT NULL CHECK (style IN ('total', 'average')),
    period      TEXT NOT NULL CHECK (period IN ('day', 'week', 'month', 'year')),
    goal        DOUBLE PRECISION NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_report_entries_report_id ON report_entries(report_id);
CREATE INDEX idx_report_entries_ticket_id ON report_entries(ticket_id);

CREATE TRIGGER set_updated_at BEFORE UPDATE ON reports
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();

CREATE TRIGGER set_updated_at BEFORE UPDATE ON report_entries
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
