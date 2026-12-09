// Package catalog publishes the signed catalogues of Adapters on the Service
// (E03-REQ-05, E03-REQ-06, AD-09). The Service checks an envelope with the
// same Core as the Daemon (internal/core/catalogsign) and the public keys
// embedded in its binary before it keeps it: a badly signed catalogue, one
// of an unknown format or one that reaches protected content (INV-2) is
// never served. The Service never reads a private key.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Store keeps the published catalogues.
type Store interface {
	PublishCatalog(ctx context.Context, rec store.CatalogRecord) (bool, error)
}

// Published describes a publication.
type Published struct {
	// Version is the catalog_version of the catalogue.
	Version int
	// KeyID is the key_id of the key that signed it.
	KeyID string
	// Stored is false when the same envelope was already published and is
	// still the highest one.
	Stored bool
}

// Refusal is a refused envelope: an RFC 9457 problem with a stable code.
type Refusal struct {
	Status int
	Code   string
	Detail string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("catalogue refused: %s: %s", r.Code, r.Detail)
}

// Problem returns the refusal as a problem detail.
func (r *Refusal) Problem() protocol.Problem {
	return protocol.Problem{
		Type:   "about:blank",
		Title:  http.StatusText(r.Status),
		Status: r.Status,
		Code:   r.Code,
		Detail: r.Detail,
	}
}

// Publish checks a signed envelope with keys, then keeps it. A refused
// envelope is a *Refusal and nothing is kept; other errors come from the
// store.
func Publish(ctx context.Context, st Store, keys *catalogsign.KeySet, env []byte) (Published, error) {
	// No Daemon version: the Service serves catalogues for every Daemon, each
	// one compares min_daemon_version with its own.
	checked, err := catalogsign.Check(env, keys, "")
	if err != nil {
		var e *catalogsign.Error
		if !errors.As(err, &e) {
			return Published{}, err
		}
		status := http.StatusUnprocessableEntity
		if e.Code == catalogsign.CodeInvalidEnvelope {
			status = http.StatusBadRequest
		}
		return Published{}, &Refusal{Status: status, Code: e.Code, Detail: e.Detail}
	}
	version := checked.Catalog.CatalogVersion
	if version > math.MaxInt32 {
		// The column is a Postgres integer.
		return Published{}, &Refusal{
			Status: http.StatusUnprocessableEntity,
			Code:   catalogsign.CodeInvalidCatalog,
			Detail: fmt.Sprintf("catalog_version %d is above %d", version, math.MaxInt32),
		}
	}
	stored, err := st.PublishCatalog(ctx, store.CatalogRecord{Version: version, KeyID: checked.KeyID, Envelope: env})
	if errors.Is(err, store.ErrCatalogNotNewer) {
		detail := fmt.Sprintf("catalogue %d is not newer than the published one: sign its content again under a higher catalog_version, then publish it", version)
		var nn *store.CatalogNotNewerError
		if errors.As(err, &nn) {
			detail = fmt.Sprintf("catalogue %d is not newer than the published catalogue %d: sign its content again under a catalog_version above %d, then publish it",
				version, nn.Highest, nn.Highest)
		}
		return Published{}, &Refusal{Status: http.StatusConflict, Code: protocol.CodeCatalogNotNewer, Detail: detail}
	}
	if err != nil {
		return Published{}, err
	}
	return Published{Version: version, KeyID: checked.KeyID, Stored: stored}, nil
}
