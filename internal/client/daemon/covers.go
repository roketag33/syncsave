package daemon

import "context"

// The covers of the games (E04, asked by the user on 2027-01-01): downloaded
// with the agreement of the player, from the device straight to the sites that
// allow it. Package covers asks for them and keeps them.

// CoversExecutor serves the covers. It stands apart from Executor, as
// ShelfExecutor: an executor without it answers 404 not_found.
type CoversExecutor interface {
	Covers(ctx context.Context) (CoversResult, error)
	// SetCovers keeps the answer of the player, or what the shelf shows.
	SetCovers(ctx context.Context, req CoversRequest) (CoversResult, error)
	// RemoveCover removes the downloaded cover of a game, for good.
	RemoveCover(ctx context.Context, req CoverRef) (LibraryResult, error)
}

// CoversResult is the answer of GET and POST /v1/covers.
type CoversResult struct {
	// Available: a source is in the signed catalogue in use.
	Available bool `json:"available"`
	// Allowed: the player agreed; Answered: they said yes or no once.
	Allowed  bool `json:"allowed"`
	Answered bool `json:"answered"`
	// Shown: the shelf shows covers, and not the cartridges.
	Shown   bool          `json:"shown"`
	Sources []CoverSource `json:"sources"`
}

// CoverSource is a site covers come from; URL is its home page.
type CoverSource struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// CoversRequest is the body of POST /v1/covers; an absent field stays.
type CoversRequest struct {
	Allowed *bool `json:"allowed,omitempty"`
	Shown   *bool `json:"shown,omitempty"`
}

// CoverRef names a game of the library.
type CoverRef struct {
	Adapter string `json:"adapter"`
	TitleID string `json:"title_id"`
}
