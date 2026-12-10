package protocol

// Stable codes of the purchase of a licence or of the hosted option (story
// 7.4).
const (
	// CodePurchaseUnavailable: the Service has no payment provider
	// configured; nothing can be bought from it.
	CodePurchaseUnavailable = "purchase_unavailable"
	// CodeWebhookSignatureInvalid: a webhook of the payment provider does
	// not carry a valid signature, or its timestamp is more than five
	// minutes away from the Service clock. Nothing was written.
	CodeWebhookSignatureInvalid = "webhook_signature_invalid"
)

// PurchaseResponse answers POST /v1/purchases: the purchase link of the
// Device, to open in a browser. Path is the path of the purchase page on
// the Service, with the single-use purchase reference in its query
// ("/buy?ref=spr_…"); the Daemon joins it to the address of the Service it
// knows. ExpiresAt is RFC 3339 in UTC, by the Service clock (INV-16): the
// reference is refused after it, or once a confirmed purchase used it.
type PurchaseResponse struct {
	Path      string `json:"path"`
	ExpiresAt string `json:"expires_at"`
}
