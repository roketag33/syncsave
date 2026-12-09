-- Signed catalogues of Adapters (story 3.1, AD-09). Additive only: a new
-- table, which an older image of the Service ignores after a rollback.

-- One row per published catalogue. The envelope is kept as published, byte
-- for byte: Daemons verify its Ed25519 signature themselves, so the Service
-- never rewrites it. Catalogues are ordered by catalog_version only, never by
-- a date (INV-16); published_at comes from the Service clock and is for the
-- operator only. The private key never reaches the Service: it only checks
-- signatures with the public keys embedded in its binary.
CREATE TABLE catalogs (
    catalog_version integer PRIMARY KEY CHECK (catalog_version >= 1),
    key_id text NOT NULL,
    envelope bytea NOT NULL,
    published_at timestamptz NOT NULL
);
