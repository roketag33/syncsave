-- Proof of consent (E01-REQ-49): each signup keeps the version of the
-- consent text the visitor accepted, next to consent_at (Service clock).
-- Signups recorded before this migration get 'unversioned'. The default stays:
-- an older image of the Service, which does not know the column, can still
-- record signups after a rollback; the current Service always sends a version.

ALTER TABLE waitlist_signups
    ADD COLUMN consent_version text NOT NULL DEFAULT 'unversioned'
        CHECK (consent_version ~ '^[a-z0-9-]{1,64}$');
