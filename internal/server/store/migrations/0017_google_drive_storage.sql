-- Google Drive as the storage of a Player (story 8.2, AD-13). Additive only:
-- a wider check and a nullable column, so an older image of the Service
-- keeps working after a rollback.
--
-- For the kind 'google_drive': url is always https://drive.google.com/,
-- username is the stable identifier of the Google account, and
-- password_sealed is the OAuth refresh token sealed with AES-256-GCM, its
-- additional data distinct from those of a password: an older image cannot
-- open it, so it never sends it to a Device. account_label is the email
-- address of the account, for display only; it identifies nothing (INV-20).
ALTER TABLE storage_connections
    DROP CONSTRAINT storage_connections_kind_check,
    ADD CONSTRAINT storage_connections_kind_check CHECK (kind IN ('webdav', 'google_drive')),
    ADD COLUMN account_label text NULL CHECK (char_length(account_label) BETWEEN 1 AND 320);
