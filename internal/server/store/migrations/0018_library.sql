-- The library of a Player (AD-25): Profiles, Playthroughs and the active
-- Playthrough of each Game. Additive only: three new tables and a column
-- with a default, so an older image of the Service keeps working after a
-- rollback. No Version is stored here: a Playthrough is a Save of its own,
-- told apart by the slot of its key.

-- library_revision grows by one at each change of the library, and only
-- then; it alone orders the writes, no Device date is stored or compared
-- (INV-16).
ALTER TABLE players
    ADD COLUMN library_revision bigint NOT NULL DEFAULT 0 CHECK (library_revision >= 0);

-- One row per Profile the player created, or main once it was named. Main
-- exists without a row and is never archived. created_revision is the
-- revision that added the row: the order of creation.
CREATE TABLE library_profiles (
    player_id        uuid    NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    id               text    NOT NULL CHECK (id ~ '^([a-z2-7]{8}|main)$'),
    name             text    NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
    archived         boolean NOT NULL DEFAULT false,
    created_revision bigint  NOT NULL,
    PRIMARY KEY (player_id, id),
    CHECK (id <> 'main' OR NOT archived)
);

-- One row per Playthrough the player created, or the main one of a Game in
-- a Profile once it was named or archived. The key is the one of the Save of
-- the main Profile and Playthrough: its slot is the one of the Adapter,
-- without '_'. profile_id has no foreign key: main may have no row. An id
-- other than main is unique in the account; that it names no Profile either
-- is checked by the Service, under the lock of the Player.
CREATE TABLE library_playthroughs (
    player_id        uuid    NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    profile_id       text    NOT NULL CHECK (profile_id ~ '^([a-z2-7]{8}|main)$'),
    system           text    NOT NULL CHECK (system ~ '^[a-z0-9]{1,32}$'),
    title_id         text    NOT NULL CHECK (title_id ~ '^[0-9A-Za-z._-]{1,64}$'),
    format_family    text    NOT NULL CHECK (format_family ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    slot             text    NOT NULL CHECK (slot ~ '^[a-z0-9-]{1,23}$'),
    id               text    NOT NULL CHECK (id ~ '^([a-z2-7]{8}|main)$'),
    name             text    NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
    archived         boolean NOT NULL DEFAULT false,
    created_revision bigint  NOT NULL,
    PRIMARY KEY (player_id, profile_id, system, title_id, format_family, slot, id)
);

CREATE UNIQUE INDEX library_playthroughs_id_key
    ON library_playthroughs (player_id, id)
    WHERE id <> 'main';

-- The Playthrough every Device on a Profile opens for a Game. Without a
-- row, it is main.
CREATE TABLE library_active (
    player_id      uuid NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    profile_id     text NOT NULL CHECK (profile_id ~ '^([a-z2-7]{8}|main)$'),
    system         text NOT NULL CHECK (system ~ '^[a-z0-9]{1,32}$'),
    title_id       text NOT NULL CHECK (title_id ~ '^[0-9A-Za-z._-]{1,64}$'),
    format_family  text NOT NULL CHECK (format_family ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    slot           text NOT NULL CHECK (slot ~ '^[a-z0-9-]{1,23}$'),
    playthrough_id text NOT NULL CHECK (playthrough_id ~ '^([a-z2-7]{8}|main)$'),
    PRIMARY KEY (player_id, profile_id, system, title_id, format_family, slot)
);
