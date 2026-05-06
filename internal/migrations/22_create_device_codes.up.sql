CREATE TABLE device_codes (
    id                    UUID PRIMARY KEY,
    device_code_hash      BYTEA NOT NULL UNIQUE,
    user_code             TEXT NOT NULL UNIQUE,
    client_name           TEXT,
    expires_at            TIMESTAMPTZ NOT NULL,
    approved_at           TIMESTAMPTZ,
    approved_user_id      UUID REFERENCES users(id),
    approved_token_name   TEXT,
    denied_at             TIMESTAMPTZ
);

CREATE INDEX idx_device_codes_user_code ON device_codes (user_code);
CREATE INDEX idx_device_codes_expires_at ON device_codes (expires_at);
