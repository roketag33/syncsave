-- Proof of consent (E01-REQ-49): each signup keeps the version of the
-- consent text the visitor accepted, next to consent_at (Service clock).
-- Signups recorded before this migration get 'unversioned'; new signups must
-- give a version, so the default is removed once the column is filled.

ALTER TABLE waitlist_signups
    ADD COLUMN consent_version text NOT NULL DEFAULT 'unversioned'
        CHECK (consent_version ~ '^[a-z0-9-]{1,64}$');
ALTER TABLE waitlist_signups ALTER COLUMN consent_version DROP DEFAULT;
