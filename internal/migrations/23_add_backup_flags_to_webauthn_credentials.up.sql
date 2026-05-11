ALTER TABLE webauthn_credentials
    ADD COLUMN backup_eligible BOOL NOT NULL DEFAULT FALSE,
    ADD COLUMN backup_state    BOOL NOT NULL DEFAULT FALSE;
