-- Licences (story 7.2, AD-15). Additive only: every new column has a default
-- or is nullable, so an older image of the Service keeps working after a
-- rollback. Every date comes from the Service clock (INV-16).

-- licence_state: one of the five states of the PRD. A new Player starts in
-- 'trial'; the Service ends a trial lazily, when it reads the licence of a
-- Player whose trial started 14 days ago or more. licence_changed_at: Service
-- time of the last change of state, NULL until the first one.
-- hosting_ends_at: end of the hosted option, NULL without one (E09 runs the
-- deletion 90 days after it).
ALTER TABLE players
    ADD COLUMN licence_state text NOT NULL DEFAULT 'trial'
        CHECK (licence_state IN ('trial', 'trial_ended', 'preordered', 'active', 'refunded')),
    ADD COLUMN licence_changed_at timestamptz NULL,
    ADD COLUMN hosting_ends_at timestamptz NULL;

-- E07-REQ-42: a Player created by "syncsave-server admin enroll" has no
-- trial start; its trial starts with this migration. A start already set
-- stays.
UPDATE players SET trial_started_at = now() WHERE trial_started_at IS NULL;
