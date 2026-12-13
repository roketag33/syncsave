-- The list price of a paid preorder at the provider (follow-up review of
-- story 1.2): its amount before discount and tax, in the minor unit of its
-- currency, as the signed webhook gives it; NULL when the webhook does not.
-- Compared with price_cents, the price the buyer saw, it shows a price at
-- the provider that drifted from the price shown. No column holds a means
-- of payment (E01-REQ-20). Additive only: an older image of the Service
-- ignores both columns.
ALTER TABLE purchases
    ADD COLUMN list_cents integer NULL CHECK (list_cents IS NULL OR list_cents > 0),
    ADD COLUMN currency text NULL CHECK (currency IS NULL OR currency ~ '^[a-z]{3}$'),
    ADD CONSTRAINT purchases_list_price_check
        CHECK ((list_cents IS NULL) = (currency IS NULL));
