-- The formula and the price seen of a preorder (story 1.2, E01-REQ-21).
-- formula: the plan of a preorder, the licence alone or the licence with one
-- year of the hosted option; only a preorder has one, NULL when unknown.
-- price_cents: the price the buyer saw, put by the Service in the metadata
-- of the payment session and copied to the order by the provider; NULL for
-- a payment link made elsewhere. No column holds a means of payment
-- (E01-REQ-20). Additive only: an older image of the Service ignores both
-- columns.
ALTER TABLE purchases
    ADD COLUMN formula text NULL,
    ADD COLUMN price_cents integer NULL CHECK (price_cents IS NULL OR price_cents > 0),
    ADD CONSTRAINT purchases_formula_check
        CHECK (formula IS NULL OR (product = 'preorder' AND formula IN ('licence', 'hosted')));
