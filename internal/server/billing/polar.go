package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Polar API addresses.
const (
	PolarAPI        = "https://api.polar.sh"
	PolarSandboxAPI = "https://sandbox-api.polar.sh"
)

// Standard Webhooks headers, used by Polar.
const (
	WebhookIDHeader        = "webhook-id"
	WebhookTimestampHeader = "webhook-timestamp"
	WebhookSignatureHeader = "webhook-signature"
)

// Polar is the adapter of Polar, the fallback provider.
type Polar struct {
	cfg Config
	// keys are the candidate signing keys: the secret as it is, and its
	// base64 decoding for a secret written "whsec_<base64>".
	keys [][]byte
}

// NewPolar returns the Polar adapter. The API key, the webhook secret and
// the ids of the licence and of the hosted option are required. Both keys
// Polar documents are tried (docs read on 2026-12-12, "webhook delivery"):
// the UTF-8 bytes of the whole secret, for an endpoint created before
// 2026-09-08, and the base64 decoding of what follows "whsec_" (Standard
// Webhooks), for a newer one. Polar's own SDKs try both too.
func NewPolar(cfg Config) (*Polar, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = PolarAPI
		if cfg.Sandbox {
			cfg.BaseURL = PolarSandboxAPI
		}
	}
	keys := [][]byte{[]byte(cfg.WebhookSecret)}
	if rest, ok := strings.CutPrefix(cfg.WebhookSecret, "whsec_"); ok {
		if b, err := base64.StdEncoding.DecodeString(rest); err == nil && len(b) > 0 {
			keys = append(keys, b)
		}
	}
	return &Polar{cfg: cfg, keys: keys}, nil
}

// Name implements Provider.
func (p *Polar) Name() string { return "polar" }

// Checkout creates a checkout session (POST /v1/checkouts/) and returns its
// address. The reference (metadata.purchase_ref) and the metadata travel in
// metadata, which Polar copies to the order; success_url, embed_origin and
// locale are sent when set.
func (p *Polar) Checkout(ctx context.Context, in CheckoutRequest) (string, error) {
	id := p.cfg.Prices.ID(in.Product)
	if id == "" {
		return "", fmt.Errorf("billing: no Polar product for %s", in.Product)
	}
	req := map[string]any{"products": []string{id}}
	if meta := in.metadata(); meta != nil {
		req["metadata"] = meta
	}
	if in.SuccessURL != "" {
		req["success_url"] = in.SuccessURL
	}
	if in.EmbedOrigin != "" {
		req["embed_origin"] = in.EmbedOrigin
	}
	if in.Locale != "" {
		req["locale"] = in.Locale
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := postJSON(ctx, p.cfg, p.cfg.BaseURL+"/v1/checkouts/", req, &out); err != nil {
		return "", err
	}
	return checkoutURL(out.URL)
}

// ParseWebhook implements Provider. It reads order.paid (paid) and
// order.refunded (a refund when the status of the order is refunded, not
// partially_refunded); every other event is ignored. The id of the event is
// the webhook-id header; no date of the payload is read.
func (p *Polar) ParseWebhook(header http.Header, body []byte, now time.Time) (Event, error) {
	id := header.Get(WebhookIDHeader)
	if id == "" || !p.validSignature(id, header.Get(WebhookTimestampHeader), header.Get(WebhookSignatureHeader), body, now) {
		return Event{}, ErrInvalidSignature
	}
	var msg struct {
		Type string `json:"type"`
		Data struct {
			ID             string  `json:"id"`
			Status         string  `json:"status"`
			SubscriptionID *string `json:"subscription_id"`
			ProductID      string  `json:"product_id"`
			Product        struct {
				ID string `json:"id"`
			} `json:"product"`
			Metadata map[string]any `json:"metadata"`
			// SubtotalAmount is the list price, before discount and tax,
			// in cents.
			SubtotalAmount int64  `json:"subtotal_amount"`
			Currency       string `json:"currency"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		return Event{}, ErrMalformedEvent
	}
	ev := Event{ID: id, Kind: KindIgnored}
	switch msg.Type {
	case "order.paid":
		if msg.Data.ID == "" {
			return Event{}, ErrMalformedEvent
		}
		ev.Kind, ev.OrderID = KindPaid, msg.Data.ID
		if msg.Data.SubscriptionID != nil {
			ev.SubscriptionID = *msg.Data.SubscriptionID
		}
		ev.Reference = metadataString(msg.Data.Metadata, MetadataPurchaseRef)
		ev.LicenceKey = metadataString(msg.Data.Metadata, "licence_key")
		pid := msg.Data.ProductID
		if pid == "" {
			pid = msg.Data.Product.ID
		}
		if product, formula, ok := p.cfg.Prices.Product(pid); ok {
			ev.AddPaid(product, formula, msg.Data.Metadata)
		}
		ev.SetList(msg.Data.SubtotalAmount, msg.Data.Currency)
	case "order.refunded":
		if msg.Data.Status == "refunded" && msg.Data.ID != "" {
			ev.Kind, ev.OrderID = KindRefund, msg.Data.ID
		}
	}
	return ev, nil
}

func metadataString(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// validSignature checks a Standard Webhooks signature: base64 HMAC-SHA256 of
// "id.timestamp.body", among the space-separated "v1,<sig>" of the header.
func (p *Polar) validSignature(id, ts, header string, body []byte, now time.Time) bool {
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || !WithinTolerance(time.Unix(sec, 0), now) {
		return false
	}
	wants := make([][]byte, 0, len(p.keys))
	for _, key := range p.keys {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(id + "." + ts + "."))
		mac.Write(body)
		wants = append(wants, mac.Sum(nil))
	}
	ok := false
	for _, part := range strings.Fields(header) {
		version, sig, found := strings.Cut(part, ",")
		if !found || version != "v1" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(sig)
		if err != nil {
			continue
		}
		for _, want := range wants {
			if hmac.Equal(b, want) {
				ok = true
			}
		}
	}
	return ok
}
