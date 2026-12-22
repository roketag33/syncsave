// Package keys embeds the public keys of the distribution of the client
// binaries (AD-24, story 4.1): distribution.json lists the Ed25519 keys
// whose signature of the manifest of the binaries the Daemon trusts
// (internal/core/releasesign). The list is empty until the founder adds
// the key of production made by `release-tool keygen`: without a key, the
// Daemon asks the Service nothing and refuses every remote update
// (E04-REQ-34). While the list is empty, the CI writes a test key here,
// thrown away, before it builds the packages (ci-keys.sh, E04-REQ-126);
// once it is not, the packages embed exactly this list (E04-REQ-125).
//
// Only public keys go here; the private key is a secret of the GitHub
// environment "release", opened by an approval of the founder for each
// version (AD-24): never in the repository, on roketlab nor in the ci. The
// key of the catalogue (catalog/keys.json) is another key: release-tool
// refuses to sign with it.
package keys

import (
	"bytes"
	_ "embed"
)

//go:embed distribution.json
var distribution []byte

// Distribution returns a copy of the embedded list of trusted public keys
// of the distribution (format syncsave-release-keys-v1, see
// contracts/distribution/manifest.md).
func Distribution() []byte { return bytes.Clone(distribution) }
