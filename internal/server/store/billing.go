package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
)

// PurchaseRefTTL is the validity of a purchase reference, by the Service
// clock. Assumption, to be confirmed by the user: 24 hours, and only a
// confirmed purchase consumes it, so that an abandoned payment can be taken
// up again with the same link.
const PurchaseRefTTL = 24 * time.Hour

// hostingYear is how far a paid year of the hosted option pushes its end.
func hostingYear(t time.Time) time.Time { return t.AddDate(1, 0, 0) }

// CreatePurchaseRef records the digest of a new purchase reference of the
// Player, valid PurchaseRefTTL from the Service time, and returns its expiry
// in UTC. An unknown or malformed Player answers ErrPlayerNotFound.
func (s *Store) CreatePurchaseRef(ctx context.Context, playerID string, digest [32]byte) (time.Time, error) {
	parsed, err := uuid.Parse(playerID)
	if err != nil {
		return time.Time{}, ErrPlayerNotFound
	}
	now := s.now().UTC()
	expires := now.Add(PurchaseRefTTL)
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO purchase_refs (ref_sha256, player_id, created_at, expires_at)
		SELECT $1, id, $3, $4 FROM players WHERE id = $2`,
		digest[:], parsed.String(), now, expires)
	if err != nil {
		return time.Time{}, fmt.Errorf("create purchase reference: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return time.Time{}, ErrPlayerNotFound
	}
	return expires, nil
}

// PurchaseRefUsable reports whether the purchase reference whose digest is
// digest exists, has not expired by the Service clock and was not consumed
// by a confirmed purchase.
func (s *Store) PurchaseRefUsable(ctx context.Context, digest [32]byte) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM purchase_refs
			WHERE ref_sha256 = $1 AND consumed_at IS NULL AND expires_at > $2)`,
		digest[:], s.now().UTC()).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("read purchase reference: %w", err)
	}
	return ok, nil
}

// ApplyBillingEvent applies a normalised webhook event of provider, once
// (E07-REQ-52): the event is recorded and applied in one transaction, and a
// replay of the same event id stops at its insertion and answers replayed
// true. Every date is the Service time (INV-16).
//
// A paid licence attached by a usable reference makes the licence of its
// Player active (E07-REQ-53); without a usable reference it is kept
// unattached, active, with the digest of its licence key (E07-REQ-54). A
// paid preorder is always kept unattached, preordered (E07-REQ-55), with
// its formula and the price the buyer saw (E01-REQ-21). A paid
// year of the hosted option pushes the end of the option of its Player one
// year from the current end, or from now when it has passed (E07-REQ-56);
// its renewals find the Player by the subscription id. A full refund marks
// the purchases of the order refunded, the licence of the Player refunded
// and takes the refunded year off the end of the option, closing it now at
// the latest (E07-REQ-57); it deletes nothing
// (INV-15). An order already recorded is not applied twice, whatever the
// event id.
func (s *Store) ApplyBillingEvent(ctx context.Context, provider string, ev billing.Event) (replayed bool, err error) {
	if provider == "" || ev.ID == "" {
		return false, errors.New("store: billing event without provider or id")
	}
	switch ev.Kind {
	case billing.KindPaid, billing.KindRefund, billing.KindIgnored:
	default:
		return false, fmt.Errorf("store: unknown billing event kind %q", ev.Kind)
	}
	now := s.now().UTC()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO billing_events (provider, event_id, received_at, kind)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (provider, event_id) DO NOTHING`,
			provider, ev.ID, now, string(ev.Kind))
		if err != nil {
			return fmt.Errorf("record billing event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			replayed = true
			return nil
		}
		switch ev.Kind {
		case billing.KindPaid:
			return applyPaid(ctx, tx, provider, ev, now)
		case billing.KindRefund:
			return applyRefund(ctx, tx, provider, ev.OrderID, now)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return replayed, nil
}

// referencePlayer returns the Player of a purchase reference that has not
// expired, locked, or "" when ref is empty, malformed, unknown or expired.
// A reference already consumed still attaches: it is a secret of its
// Player, and a second order of the same link (two tabs, the licence then
// the option, a renewal that carries it again) must not be left unattached.
func referencePlayer(ctx context.Context, tx pgx.Tx, ref string, now time.Time) (string, error) {
	if !billing.WellFormedReference(ref) {
		return "", nil
	}
	digest := billing.HashReference(ref)
	var player string
	err := tx.QueryRow(ctx, `
		SELECT player_id::text FROM purchase_refs
		WHERE ref_sha256 = $1 AND expires_at > $2
		FOR UPDATE`, digest[:], now).Scan(&player)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read purchase reference: %w", err)
	}
	return player, nil
}

func applyPaid(ctx context.Context, tx pgx.Tx, provider string, ev billing.Event, now time.Time) error {
	if ev.OrderID == "" || len(ev.Products) == 0 {
		return nil
	}
	refPlayer, err := referencePlayer(ctx, tx, ev.Reference, now)
	if err != nil {
		return err
	}
	var keyDigest []byte
	if ev.LicenceKey != "" && billing.NormalizeKey(ev.LicenceKey) != "" {
		d := billing.HashKey(ev.LicenceKey)
		keyDigest = d[:]
	}
	var subscription *string
	if ev.SubscriptionID != "" {
		subscription = &ev.SubscriptionID
	}
	consumed := false
	for _, product := range ev.Products {
		var player string
		state := protocol.LicenceActive
		key := keyDigest
		var formula, currency *string
		var priceCents, listCents *int
		switch product {
		case billing.ProductLicence:
			player = refPlayer
		case billing.ProductPreorder:
			// A preorder always stays unattached: its conversion into an
			// account belongs to story 7.3. Its formula and the price the
			// buyer saw come from the signed order (story 1.2); the hosted
			// formula adds no year of the hosted option here.
			state = protocol.LicencePreordered
			if ev.Formula.Valid() {
				f := string(ev.Formula)
				formula = &f
			}
			if ev.PriceCents > 0 {
				p := ev.PriceCents
				priceCents = &p
			}
			// The list price at the provider, kept beside the price seen so
			// that admin counters shows a drift (follow-up review of 1.2).
			if ev.ListCents > 0 && ev.Currency != "" {
				l, c := ev.ListCents, ev.Currency
				listCents, currency = &l, &c
			}
		case billing.ProductHosting:
			player = refPlayer
			if player == "" && subscription != nil {
				if player, err = subscriptionPlayer(ctx, tx, provider, *subscription); err != nil {
					return err
				}
			}
			// The licence key belongs to the licence, not to the option.
			key = nil
		default:
			continue
		}
		var playerArg *string
		if player != "" {
			playerArg = &player
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO purchases (provider, order_id, product, player_id, state, licence_key_sha256, subscription_id, created_at, formula, price_cents, list_cents, currency)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (provider, order_id, product) DO NOTHING`,
			provider, ev.OrderID, string(product), playerArg, state, key, subscription, now, formula, priceCents, listCents, currency)
		if err != nil {
			return fmt.Errorf("record purchase: %w", err)
		}
		if tag.RowsAffected() == 0 || player == "" {
			// The order was already applied, under another event id, or
			// the purchase stays unattached.
			continue
		}
		switch product {
		case billing.ProductLicence:
			if _, err := tx.Exec(ctx, `
				UPDATE players SET licence_state = $2, licence_changed_at = $3
				WHERE id = $1 AND licence_state <> $2`, player, protocol.LicenceActive, now); err != nil {
				return fmt.Errorf("activate licence: %w", err)
			}
		case billing.ProductHosting:
			var ends *time.Time
			if err := tx.QueryRow(ctx, `SELECT hosting_ends_at FROM players WHERE id = $1 FOR UPDATE`, player).Scan(&ends); err != nil {
				return fmt.Errorf("read hosting: %w", err)
			}
			from := now
			if ends != nil && ends.After(now) {
				from = ends.UTC()
			}
			if _, err := tx.Exec(ctx, `UPDATE players SET hosting_ends_at = $2 WHERE id = $1`, player, hostingYear(from)); err != nil {
				return fmt.Errorf("extend hosting: %w", err)
			}
		}
		if player == refPlayer {
			consumed = true
		}
	}
	if consumed {
		digest := billing.HashReference(ev.Reference)
		if _, err := tx.Exec(ctx, `UPDATE purchase_refs SET consumed_at = $2 WHERE ref_sha256 = $1 AND consumed_at IS NULL`, digest[:], now); err != nil {
			return fmt.Errorf("consume purchase reference: %w", err)
		}
	}
	return nil
}

// subscriptionPlayer returns the Player an earlier attached purchase of the
// subscription named, or "".
func subscriptionPlayer(ctx context.Context, tx pgx.Tx, provider, subscription string) (string, error) {
	var player string
	err := tx.QueryRow(ctx, `
		SELECT player_id::text FROM purchases
		WHERE provider = $1 AND subscription_id = $2 AND product = 'hosting' AND player_id IS NOT NULL
		ORDER BY created_at
		LIMIT 1`, provider, subscription).Scan(&player)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read subscription: %w", err)
	}
	return player, nil
}

func applyRefund(ctx context.Context, tx pgx.Tx, provider, orderID string, now time.Time) error {
	if orderID == "" {
		return nil
	}
	rows, err := tx.Query(ctx, `
		UPDATE purchases SET state = 'refunded', refunded_at = $3
		WHERE provider = $1 AND order_id = $2 AND state <> 'refunded'
		RETURNING product, player_id::text`, provider, orderID, now)
	if err != nil {
		return fmt.Errorf("refund purchases: %w", err)
	}
	type refunded struct {
		product string
		player  *string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (refunded, error) {
		var x refunded
		err := r.Scan(&x.product, &x.player)
		return x, err
	})
	if err != nil {
		return fmt.Errorf("refund purchases: %w", err)
	}
	for _, x := range list {
		if x.player == nil {
			continue
		}
		switch billing.Product(x.product) {
		case billing.ProductLicence, billing.ProductPreorder:
			// An attached preorder is the licence of the Player too (story
			// 7.3). The licence stays while another attached licence or
			// preorder of the Player is not refunded.
			if _, err := tx.Exec(ctx, `
				UPDATE players SET licence_state = $2, licence_changed_at = $3
				WHERE id = $1 AND licence_state <> $2
				  AND NOT EXISTS (
					SELECT 1 FROM purchases
					WHERE player_id = $1 AND product IN ('licence', 'preorder') AND state = 'active')`,
				*x.player, protocol.LicenceRefunded, now); err != nil {
				return fmt.Errorf("refund licence: %w", err)
			}
		case billing.ProductHosting:
			// The refunded year comes off the end of the option, which
			// closes now at the latest; no Save nor Version is deleted
			// (INV-15).
			if _, err := tx.Exec(ctx, `
				UPDATE players SET hosting_ends_at = GREATEST($2, hosting_ends_at - interval '1 year')
				WHERE id = $1 AND hosting_ends_at > $2`, *x.player, now); err != nil {
				return fmt.Errorf("close hosting: %w", err)
			}
		}
	}
	return nil
}

// SalesCounters counts the purchases recorded (E07-REQ-58, OKR-7). Each
// purchase counts once, refunded or not; Refunds counts those refunded.
type SalesCounters struct {
	// Licences are the licences paid at the launch price.
	Licences int64
	// Preorders are the licences paid before the launch.
	Preorders int64
	// HostingYears are the years of the hosted option paid, renewals
	// included.
	HostingYears int64
	// Refunds are the purchases refunded, of any product.
	Refunds int64
	// Conversions are the preorders converted into an active licence by
	// their licence key (E07-REQ-78, OKR-2).
	Conversions int64
}

// SalesCounters reads the counters of the purchases.
func (s *Store) SalesCounters(ctx context.Context) (SalesCounters, error) {
	var c SalesCounters
	err := s.pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE product = 'licence'),
			count(*) FILTER (WHERE product = 'preorder'),
			count(*) FILTER (WHERE product = 'hosting'),
			count(*) FILTER (WHERE state = 'refunded'),
			count(*) FILTER (WHERE product = 'preorder' AND converted_at IS NOT NULL)
		FROM purchases`).Scan(&c.Licences, &c.Preorders, &c.HostingYears, &c.Refunds, &c.Conversions)
	if err != nil {
		return SalesCounters{}, fmt.Errorf("read sales counters: %w", err)
	}
	return c, nil
}
