-- Purchases of a licence or of the hosted option at the payment provider
-- (story 7.4, AD-15). Additive only: three new tables, nothing changed in the
-- existing ones. Every date comes from the Service clock (INV-16), never
-- from the provider nor from a Device. No column holds a card number nor any
-- means of payment (E07-REQ-50): the provider keeps them.

-- purchase_refs: single-use purchase references issued to a linked Device
-- (POST /v1/purchases). Only the SHA-256 digest of the reference is kept;
-- the reference itself names no Player and holds no personal data.
-- consumed_at: Service time of the confirmed purchase that used it.
CREATE TABLE purchase_refs (
    ref_sha256  bytea       PRIMARY KEY CHECK (octet_length(ref_sha256) = 32),
    player_id   uuid        NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz NULL
);

CREATE INDEX purchase_refs_player ON purchase_refs (player_id);

-- purchases: one row per product of a confirmed order. player_id is NULL
-- for a purchase that could not be attached to an account (no usable
-- reference, or a preorder): the digest of its licence key finds it later.
-- licence_key_sha256: SHA-256 of the normalised licence key (no spaces, no
-- dashes, upper case), NULL when the provider sent none.
-- subscription_id: subscription of the hosted option at the provider, which
-- attaches its renewals.
CREATE TABLE purchases (
    provider           text        NOT NULL,
    order_id           text        NOT NULL,
    product            text        NOT NULL CHECK (product IN ('licence', 'preorder', 'hosting')),
    player_id          uuid        NULL REFERENCES players (id) ON DELETE SET NULL,
    state              text        NOT NULL CHECK (state IN ('active', 'preordered', 'refunded')),
    licence_key_sha256 bytea       NULL CHECK (licence_key_sha256 IS NULL OR octet_length(licence_key_sha256) = 32),
    subscription_id    text        NULL,
    created_at         timestamptz NOT NULL,
    refunded_at        timestamptz NULL,
    PRIMARY KEY (provider, order_id, product)
);

CREATE INDEX purchases_subscription ON purchases (provider, subscription_id) WHERE subscription_id IS NOT NULL;
CREATE INDEX purchases_player ON purchases (player_id) WHERE player_id IS NOT NULL;
CREATE INDEX purchases_licence_key ON purchases (licence_key_sha256) WHERE licence_key_sha256 IS NOT NULL;

-- billing_events: every webhook event applied, once (E07-REQ-52). A replay
-- of the same event stops at its insertion. kind: paid, refund or ignored.
CREATE TABLE billing_events (
    provider    text        NOT NULL,
    event_id    text        NOT NULL,
    received_at timestamptz NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('paid', 'refund', 'ignored')),
    PRIMARY KEY (provider, event_id)
);
