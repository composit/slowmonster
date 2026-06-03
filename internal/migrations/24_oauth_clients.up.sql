CREATE TABLE oauth_clients (
    id                          UUID PRIMARY KEY,
    client_id                   TEXT NOT NULL UNIQUE,
    client_secret_hash          BYTEA,
    name                        TEXT NOT NULL,
    redirect_uris               TEXT[] NOT NULL,
    token_endpoint_auth_method  TEXT NOT NULL CHECK (
        token_endpoint_auth_method IN ('none', 'client_secret_basic', 'client_secret_post')
    ),
    grant_types                 TEXT[] NOT NULL,
    scope                       TEXT NOT NULL,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_oauth_clients_client_id ON oauth_clients (client_id);
