package blobtargets

import (
	"regexp"
	"strings"
)

// Every archive lies under syncsave/<player>/ (version.BlobKey), so a
// storage tells by itself which SyncSave accounts it serves (story 8.6). A
// connection test leaves the folder of its account, so that a storage
// without an archive yet tells it too.

// AccountsRoot is the first segment of every key.
const AccountsRoot = "syncsave"

var accountPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// AccountFolder is the name of the folder of the Player in a storage.
func AccountFolder(playerID string) string { return AccountsRoot + "/" + playerID }

// AccountOf is the Player whose key or folder name is, "" for any other
// name.
func AccountOf(name string) string {
	root, rest, ok := strings.Cut(name, "/")
	id, _, _ := strings.Cut(rest, "/")
	if !ok || root != AccountsRoot || !accountPattern.MatchString(id) {
		return ""
	}
	return id
}

// AccountCheck decides, from the accounts found in a storage, whether
// PlayerID may connect it. A storage that already holds something of this
// account is its own, whoever shares it: only an access to the storage could
// write there.
type AccountCheck struct {
	PlayerID   string
	own, other bool
}

// See counts one account found, "" for none; it reports whether the answer
// can no longer change.
func (c *AccountCheck) See(account string) bool {
	switch account {
	case "":
	case c.PlayerID:
		c.own = true
	default:
		c.other = true
	}
	return c.own
}

// Err is ErrOtherAccount for a storage that serves other accounts only.
func (c *AccountCheck) Err() error {
	if c.other && !c.own {
		return ErrOtherAccount
	}
	return nil
}
