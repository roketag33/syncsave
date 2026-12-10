-- The Device whose access link opened a web session (story 7.3, follow-up
-- review). Removing that Device closes the web sessions it opened, so that
-- a session opened from a lost or stolen Device does not outlive its
-- removal. NULL for a session opened by a licence key, and for every other
-- Device. Additive only: an older image of the Service ignores the column.
ALTER TABLE devices
    ADD COLUMN issuer_device_id uuid NULL REFERENCES devices (id);

CREATE INDEX devices_issuer_device_id_idx ON devices (issuer_device_id)
    WHERE issuer_device_id IS NOT NULL;
