-- Accounts, pairing and Devices (story 7.1). Additive only: every new
-- column is nullable or has a default, so an older image of the Service
-- keeps working after a rollback. No password and no email address is
-- stored anywhere (INV-20); tokens, pairing codes and wait tokens are kept
-- as SHA-256 digests only (E07-REQ-13). Dates come from the Service clock
-- only (INV-16).

-- Start of the trial of a Player, set when a Device creates the account.
-- NULL for a Player created by "syncsave-server admin enroll". The end of
-- the trial (start + 14 days) is computed, not stored.
ALTER TABLE players ADD COLUMN trial_started_at timestamptz NULL;

-- type: kind of Device; 'web' is reserved for the web session of story 7.3
-- and refused by the API for now. last_seen_at: Service time of the last
-- authenticated request of the Device, written at most once a minute; NULL
-- when the Device never called the Service. removed_at: the Device was
-- removed by its Player; its token is refused, but its row and digest stay,
-- since its Versions name it (E07-REQ-17, E07-REQ-18).
ALTER TABLE devices
    ADD COLUMN type text NOT NULL DEFAULT 'pc'
        CHECK (type IN ('pc', 'steam_deck', 'handheld', 'android', 'web')),
    ADD COLUMN last_seen_at timestamptz NULL,
    ADD COLUMN removed_at timestamptz NULL;

-- Pairing codes (RFC 8628 style). The joining Device asks for a code and
-- keeps a wait token; a linked Device approves the code (player_id,
-- approved_by_device_id, approved_at); the joining Device then collects its
-- device token once with the wait token: only then is its Device created
-- (device_id, delivered_at). A code lives 10 minutes (expires_at); rows
-- expired for more than a day are deleted when a new code is asked.
CREATE TABLE pairing_codes (
    id                    uuid        PRIMARY KEY,
    code_sha256           bytea       NOT NULL CHECK (octet_length(code_sha256) = 32),
    wait_sha256           bytea       NOT NULL CHECK (octet_length(wait_sha256) = 32),
    device_name           text        NOT NULL CHECK (char_length(device_name) BETWEEN 1 AND 64),
    device_type           text        NOT NULL
        CHECK (device_type IN ('pc', 'steam_deck', 'handheld', 'android', 'web')),
    created_at            timestamptz NOT NULL,
    expires_at            timestamptz NOT NULL,
    player_id             uuid        NULL REFERENCES players (id),
    approved_by_device_id uuid        NULL REFERENCES devices (id),
    approved_at           timestamptz NULL,
    device_id             uuid        NULL REFERENCES devices (id),
    delivered_at          timestamptz NULL,
    CONSTRAINT pairing_codes_code_sha256_key UNIQUE (code_sha256),
    CONSTRAINT pairing_codes_wait_sha256_key UNIQUE (wait_sha256)
);

CREATE INDEX pairing_codes_expires_at_idx ON pairing_codes (expires_at);
