-- History, changes feed and resolution of Conflicts (story 2.3). Additive
-- only: every column is new and nullable or has a default, so an older
-- image of the Service keeps working after a rollback.

-- Changes feed (AD-17). players.change_seq counts the changes of the Player:
-- every transaction that writes a Head, opens a Conflict, attaches a Version
-- to one or resolves one increments it, under the row lock of the Player, and
-- stamps the Save it touched with the new value. GET /v1/changes?since=N
-- lists the Saves whose change_seq is above N.
ALTER TABLE players ADD COLUMN change_seq bigint NOT NULL DEFAULT 0;

ALTER TABLE saves ADD COLUMN change_seq bigint NOT NULL DEFAULT 0;

CREATE INDEX saves_player_change_seq_idx ON saves (player_id, change_seq);

-- Resolution of a Conflict (INV-5): only an explicit choice of the player
-- closes it; both Versions stay in the history (INV-4, INV-8). Dates come
-- from the Service clock (INV-16).
ALTER TABLE conflicts
    ADD COLUMN resolved_at timestamptz NULL,
    ADD COLUMN resolved_by_device_id uuid NULL REFERENCES devices (id),
    ADD COLUMN resolved_version_id text NULL;

-- Pruning (AD-04, AD-20): when pruning removes the last Version row that
-- names an archive, the archive is marked with the Service time; its file is
-- deleted one day later at the earliest, so that every Version of a database
-- dump has its archive in the same copy.
ALTER TABLE blobs ADD COLUMN unreferenced_since timestamptz NULL;

-- Pruning keeps a Version that became the Head in the last 30 days (AD-04,
-- INV-8), such as a restored or chosen old Version: last_head_at is the
-- Service time at which the Version last became the Head, set with the one
-- statement that writes a Head. NULL for a Version that was never the Head.
-- The history stays ordered by received_at.
ALTER TABLE versions ADD COLUMN last_head_at timestamptz NULL;

-- History of a Save, newest reception first.
CREATE INDEX versions_save_received_idx ON versions (save_id, received_at DESC);
