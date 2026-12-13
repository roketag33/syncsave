package billing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// WebhookPath is the address of the webhooks of the provider, outside /v1,
// which stays the API of the clients (AD-23).
const WebhookPath = "/webhooks/billing"

// MaxWebhookBytes caps the body of a webhook: 256 KiB.
const MaxWebhookBytes = 256 << 10

// EventStore applies a normalised event, once: a replay answers replayed
// true and changes nothing (E07-REQ-52).
type EventStore interface {
	ApplyBillingEvent(ctx context.Context, provider string, ev Event) (replayed bool, err error)
}

// NewWebhookHandler returns the handler of POST /webhooks/billing. now is
// the Service clock that bounds the timestamp of a signature; nil means
// time.Now. Answers: 400 webhook_signature_invalid without any write; 400
// invalid_request for a signed body that cannot be read; 500 without any
// write for a paid order whose products the configuration does not know, so
// that the provider tries again once the ids are fixed; 200 for an event
// applied or replayed; 500 on a database error, so that the provider tries
// again. The log never holds the body, a header nor a secret.
func NewWebhookHandler(p Provider, st EventStore, now func() time.Time, log *slog.Logger) http.Handler {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	log = log.With("component", "billing", "provider", p.Name())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeProblem(w, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed, "allowed: POST")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxWebhookBytes))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeProblem(w, http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, "the webhook is too large")
				return
			}
			writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "the webhook cannot be read")
			return
		}
		ev, err := p.ParseWebhook(r.Header, body, now())
		if errors.Is(err, ErrInvalidSignature) {
			log.LogAttrs(r.Context(), slog.LevelWarn, "webhook refused: invalid signature")
			writeProblem(w, http.StatusBadRequest, protocol.CodeWebhookSignatureInvalid, "the webhook signature is invalid or too old")
			return
		}
		if err != nil {
			log.LogAttrs(r.Context(), slog.LevelWarn, "webhook refused: malformed event")
			writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "the webhook event cannot be read")
			return
		}
		if ev.Kind == KindPaid && len(ev.Products) == 0 {
			// Nothing is recorded and the provider tries again: once the
			// product ids are fixed, the purchase is applied, never lost.
			log.LogAttrs(r.Context(), slog.LevelError, "paid order with no product the configuration knows: check the product ids",
				slog.String("event_id", ev.ID), slog.String("order_id", ev.OrderID))
			writeProblem(w, http.StatusInternalServerError, protocol.CodeInternalError, "")
			return
		}
		if ev.Kind == KindPaid && ev.LicenceKey == "" && hasLicence(ev.Products) {
			log.LogAttrs(r.Context(), slog.LevelWarn, "paid licence without a licence key: kept without its digest",
				slog.String("event_id", ev.ID))
		}
		if ev.PriceMismatch() {
			// The order is still recorded: the buyer paid. The founder
			// aligns the prices or refunds; admin counters counts them.
			log.LogAttrs(r.Context(), slog.LevelWarn, "preorder paid at a list price other than the price shown: check the prices at the provider",
				slog.String("event_id", ev.ID), slog.String("order_id", ev.OrderID),
				slog.Int("price_shown_cents", ev.PriceCents), slog.Int("list_cents", ev.ListCents), slog.String("currency", ev.Currency))
		}
		replayed, err := st.ApplyBillingEvent(r.Context(), p.Name(), ev)
		if err != nil {
			log.LogAttrs(r.Context(), slog.LevelError, "webhook not applied", slog.String("event_id", ev.ID), slog.String("error", err.Error()))
			writeProblem(w, http.StatusInternalServerError, protocol.CodeInternalError, "")
			return
		}
		log.LogAttrs(r.Context(), slog.LevelInfo, "webhook applied",
			slog.String("event_id", ev.ID), slog.String("kind", string(ev.Kind)), slog.Bool("replayed", replayed))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"received\":true}\n"))
	})
}

func hasLicence(products []Product) bool {
	for _, p := range products {
		if p == ProductLicence || p == ProductPreorder {
			return true
		}
	}
	return false
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	h := w.Header()
	h.Set("Content-Type", protocol.MediaTypeProblem)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(protocol.Problem{
		Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code, Detail: detail,
	})
}
