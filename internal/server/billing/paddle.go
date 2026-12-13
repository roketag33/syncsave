package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Paddle API addresses (Paddle Billing).
const (
	PaddleAPI        = "https://api.paddle.com"
	PaddleSandboxAPI = "https://sandbox-api.paddle.com"
)

// PaddleSignatureHeader carries the signature of a Paddle webhook:
// "ts=<unix seconds>;h1=<hex HMAC-SHA256 of ts:body>", several h1 during a
// rotation of the secret.
const PaddleSignatureHeader = "Paddle-Signature"

// maxAPIAnswer caps an answer of the API of a provider.
const maxAPIAnswer = 1 << 20

// Paddle is the adapter of Paddle Billing, the main provider.
type Paddle struct{ cfg Config }

// NewPaddle returns the Paddle adapter. The API key, the webhook secret and
// the ids of the licence and of the hosted option are required.
func NewPaddle(cfg Config) (*Paddle, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = PaddleAPI
		if cfg.Sandbox {
			cfg.BaseURL = PaddleSandboxAPI
		}
	}
	return &Paddle{cfg: cfg}, nil
}

func (c Config) check() error {
	if c.APIKey == "" || c.WebhookSecret == "" {
		return errors.New("billing: the API key and the webhook secret are required")
	}
	if c.Prices.Licence == "" || c.Prices.Hosting == "" {
		return errors.New("billing: the ids of the licence and of the hosted option are required")
	}
	if !c.Prices.distinct() {
		return errors.New("billing: two products share one id")
	}
	return nil
}

// Name implements Provider.
func (p *Paddle) Name() string { return "paddle" }

// Checkout creates a transaction (POST /transactions) and returns its
// checkout address. The reference (custom_data.purchase_ref) and the
// metadata travel in custom_data and come back in the webhooks; the success
// address, the embedding origin and the locale are not sent: Paddle is the
// fallback, without an embedded checkout.
func (p *Paddle) Checkout(ctx context.Context, in CheckoutRequest) (string, error) {
	id := p.cfg.Prices.ID(in.Product)
	if id == "" {
		return "", fmt.Errorf("billing: no Paddle price for %s", in.Product)
	}
	req := map[string]any{
		"items": []map[string]any{{"price_id": id, "quantity": 1}},
	}
	if meta := in.metadata(); meta != nil {
		req["custom_data"] = meta
	}
	var out struct {
		Data struct {
			Checkout struct {
				URL string `json:"url"`
			} `json:"checkout"`
		} `json:"data"`
	}
	if err := postJSON(ctx, p.cfg, p.cfg.BaseURL+"/transactions", req, &out); err != nil {
		return "", err
	}
	return checkoutURL(out.Data.Checkout.URL)
}

// ParseWebhook implements Provider. It reads transaction.completed (paid)
// and adjustment.created or adjustment.updated (a refund when the action is
// refund, the status approved and the type full); every other event,
// partial refunds included, is ignored. occurred_at is never read.
func (p *Paddle) ParseWebhook(header http.Header, body []byte, now time.Time) (Event, error) {
	if !p.validSignature(header.Get(PaddleSignatureHeader), body, now) {
		return Event{}, ErrInvalidSignature
	}
	var msg struct {
		EventID   string          `json:"event_id"`
		EventType string          `json:"event_type"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &msg); err != nil || msg.EventID == "" {
		return Event{}, ErrMalformedEvent
	}
	ev := Event{ID: msg.EventID, Kind: KindIgnored}
	switch msg.EventType {
	case "transaction.completed":
		var txn struct {
			ID             string         `json:"id"`
			SubscriptionID *string        `json:"subscription_id"`
			CustomData     map[string]any `json:"custom_data"`
			Items          []struct {
				PriceID string `json:"price_id"`
				Price   struct {
					ID string `json:"id"`
				} `json:"price"`
			} `json:"items"`
			// Details.Totals.Subtotal is the list price, before discount
			// and tax, in the minor unit, written as a string.
			Details struct {
				Totals struct {
					Subtotal string `json:"subtotal"`
				} `json:"totals"`
			} `json:"details"`
			CurrencyCode string `json:"currency_code"`
		}
		if err := json.Unmarshal(msg.Data, &txn); err != nil || txn.ID == "" {
			return Event{}, ErrMalformedEvent
		}
		ev.Kind, ev.OrderID = KindPaid, txn.ID
		if txn.SubscriptionID != nil {
			ev.SubscriptionID = *txn.SubscriptionID
		}
		ev.Reference = metadataString(txn.CustomData, MetadataPurchaseRef)
		ev.LicenceKey = metadataString(txn.CustomData, "licence_key")
		for _, it := range txn.Items {
			id := it.PriceID
			if id == "" {
				id = it.Price.ID
			}
			if product, formula, ok := p.cfg.Prices.Product(id); ok {
				ev.AddPaid(product, formula, txn.CustomData)
			}
		}
		if n, err := strconv.ParseInt(txn.Details.Totals.Subtotal, 10, 64); err == nil {
			ev.SetList(n, txn.CurrencyCode)
		}
	case "adjustment.created", "adjustment.updated":
		var adj struct {
			Action        string `json:"action"`
			Status        string `json:"status"`
			Type          string `json:"type"`
			TransactionID string `json:"transaction_id"`
		}
		if err := json.Unmarshal(msg.Data, &adj); err != nil {
			return Event{}, ErrMalformedEvent
		}
		if adj.Action == "refund" && adj.Status == "approved" && adj.Type == "full" && adj.TransactionID != "" {
			ev.Kind, ev.OrderID = KindRefund, adj.TransactionID
		}
	}
	return ev, nil
}

func (p *Paddle) validSignature(header string, body []byte, now time.Time) bool {
	var ts string
	var sigs [][]byte
	for _, part := range strings.Split(header, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "ts":
			ts = v
		case "h1":
			if b, err := hex.DecodeString(v); err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || len(sigs) == 0 || !WithinTolerance(time.Unix(sec, 0), now) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(p.cfg.WebhookSecret))
	mac.Write([]byte(ts + ":"))
	mac.Write(body)
	want := mac.Sum(nil)
	ok := false
	for _, s := range sigs {
		// Every candidate is compared, in constant time.
		if hmac.Equal(s, want) {
			ok = true
		}
	}
	return ok
}

// postJSON posts v to url with the API key of cfg and decodes the answer
// into out. Its errors never quote the key nor the answer.
func postJSON(ctx context.Context, cfg Config, url string, v, out any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("billing: build the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := cfg.client().Do(req)
	if err != nil {
		return errors.New("billing: the provider cannot be reached")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIAnswer))
	if err != nil {
		return errors.New("billing: the answer of the provider cannot be read")
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("billing: the provider answered %d", resp.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("billing: the answer of the provider is not JSON")
	}
	return nil
}
