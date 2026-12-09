-- Confirmed game bindings of a Player (story 3.3, AD-08). Additive only: a
-- new table, which an older image of the Service ignores after a rollback.

-- One row per Save reference of a Player: the Game the player confirmed for
-- it and the name the player gave it ('' when none), shared by the Devices
-- of the Player. The last write wins in the order of the Service; updated_at
-- comes from the Service clock and is informative only, no Device date is
-- stored or compared (INV-6, INV-16). device_id is the Device that wrote the
-- binding last. "Ignore" stays on its Device and never reaches this table.
CREATE TABLE game_bindings (
    player_id  uuid        NOT NULL REFERENCES players (id),
    system     text        NOT NULL CHECK (system ~ '^[a-z0-9]{1,32}$'),
    ref        text        NOT NULL CHECK (char_length(ref) BETWEEN 1 AND 64),
    game_id    text        NOT NULL CHECK (char_length(game_id) BETWEEN 1 AND 64),
    name       text        NOT NULL DEFAULT '' CHECK (char_length(name) <= 128),
    device_id  uuid        NOT NULL REFERENCES devices (id),
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (player_id, system, ref)
);
