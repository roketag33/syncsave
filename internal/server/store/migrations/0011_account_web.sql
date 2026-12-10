-- The web account space and the licence key (story 7.3, AD-14). Additive
-- only: one new table and two nullable columns, so an older image of the
-- Service keeps working after a rollback. No password and no email address
-- is stored anywhere (INV-20). Every date comes from the Service clock
-- (INV-16).

-- account_links: single-use access links to the web account space, issued
-- to a linked Device (POST /v1/account-links). Only the SHA-256 digest of
-- the link token is kept; the token names no Player and holds no personal
-- data. A link lives 10 minutes (expires_at); used_at is the Service time of
-- the web session it opened. A web session is a row of devices of type
-- 'web', outside the three seats.
CREATE TABLE account_links (
    link_sha256 bytea       PRIMARY KEY CHECK (octet_length(link_sha256) = 32),
    player_id   uuid        NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    device_id   uuid        NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz NULL
);

CREATE INDEX account_links_expires_at_idx ON account_links (expires_at);

-- attached_at: Service time a licence key attached an unattached purchase
-- to an account. converted_at: Service time a preorder was converted into
-- an active licence by its key (OKR-2).
ALTER TABLE purchases
    ADD COLUMN attached_at timestamptz NULL,
    ADD COLUMN converted_at timestamptz NULL;
