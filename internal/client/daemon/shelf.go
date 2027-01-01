package daemon

import "context"

// The shelf (E04, asked by the user on 2027-01-01): the player takes a game
// among theirs, then a playthrough, and "Play" opens that very game.

// CodeUnknownImage: this device has no picture of that id (any more).
const CodeUnknownImage = "unknown_image"

// Outcomes of OpenGame. Nothing opened but with the first two.
const (
	// OpenedGame: the game starts on the playthrough asked.
	OpenedGame = "opened_game"
	// OpenedEmulator: the playthrough is in place, and the emulator starts on
	// its list of games: no recipe is proven for it, or nothing tells for sure
	// which file is the game.
	OpenedEmulator = "opened_emulator"
	// OpenEmulatorOpen: the emulator runs already.
	OpenEmulatorOpen = "emulator_open"
	// OpenOffline: the Service does not answer, and the folder holds another
	// playthrough.
	OpenOffline = "offline"
	// OpenNotSent: the last progress did not leave: nothing replaces it.
	OpenNotSent = "not_sent"
	// OpenConflict: the player has a choice to make first.
	OpenConflict = "conflict"
	// OpenNoProgram: this device never saw the emulator run.
	OpenNoProgram = "no_program"
	// OpenFailed: anything else.
	OpenFailed = "failed"
)

// ShelfExecutor serves the shelf. It stands apart from Executor, as
// PlayExecutor: an executor without it answers 404 not_found.
type ShelfExecutor interface {
	// GameImage gives a picture of the library, a PNG, by its id.
	GameImage(ctx context.Context, id string) (GameImage, error)
	// OpenGame puts a playthrough in place, then opens its game.
	OpenGame(ctx context.Context, req OpenGameRequest) (OpenGameResult, error)
}

// GameImage is the answer of GET /v1/game-images; PNG travels in base64.
type GameImage struct {
	PNG []byte `json:"png"`
}

// OpenGameRequest names a game of the library, and its playthrough: the active
// one when empty.
type OpenGameRequest struct {
	Adapter     string `json:"adapter"`
	TitleID     string `json:"title_id"`
	Playthrough string `json:"playthrough,omitempty"`
}

// OpenGameResult is the answer of POST /v1/games/open; Emulator is the name of
// the emulator as the player knows it.
type OpenGameResult struct {
	Outcome  string `json:"outcome"`
	Emulator string `json:"emulator"`
}
