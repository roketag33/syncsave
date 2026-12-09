-- Storage of the Player (story 8.1, E08). Additive only: a new table and a
-- new column with a default, so an older image of the Service keeps working
-- after a rollback.

-- The storage a Player connected once for all their Devices (E08-REQ-08):
-- one row per Player. Only the WebDAV kind exists in this version
-- (Nextcloud included). The URL and the user name stay in clear, for
-- display. The application password is kept only sealed with AES-256-GCM
-- under the key of SYNCSAVE_STORAGE_KEY_FILE, with the Player id as
-- additional data: a 12-byte random nonce, then the ciphertext and its tag.
-- It serves only the storage, never the Service (INV-20). connected_at is
-- the first connection, updated_at the last change of the credential; both
-- come from the Service clock only (INV-16).
CREATE TABLE storage_connections (
    player_id       uuid        PRIMARY KEY REFERENCES players (id) ON DELETE CASCADE,
    kind            text        NOT NULL CHECK (kind IN ('webdav')),
    url             text        NOT NULL CHECK (char_length(url) BETWEEN 1 AND 2048),
    username        text        NOT NULL CHECK (char_length(username) BETWEEN 1 AND 256),
    password_sealed bytea       NOT NULL,
    connected_at    timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL
);

-- Where the archive of a Version is kept (E08-REQ-18): 'service' under the
-- BlobStore of the Service, 'player' in the storage of the Player, which
-- the Service never reads, writes nor deletes. The sweep of unreferenced
-- archives only takes 'service' rows. Every archive recorded before this
-- migration is at the Service.
ALTER TABLE blobs ADD COLUMN location text NOT NULL DEFAULT 'service'
    CHECK (location IN ('service', 'player'));
