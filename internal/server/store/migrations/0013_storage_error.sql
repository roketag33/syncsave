-- The error of the storage of a Player, as the web account space shows it
-- (story 8.4, E08-REQ-36). The Service learns of it only when a Device
-- reports that the storage refused the credential it keeps (POST
-- /v1/storage/refusal), or when its pruning meets the same refusal; a new
-- credential clears it. error_at comes from the Service clock (INV-16).
-- Additive only: an older image of the Service ignores both columns.
ALTER TABLE storage_connections
    ADD COLUMN error_code text NULL CHECK (error_code IN ('storage_auth_failed')),
    ADD COLUMN error_at timestamptz NULL;
