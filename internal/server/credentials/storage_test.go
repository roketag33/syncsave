package credentials_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/credentials"
)

// E08-REQ-06, story 8.4: the Service rule of a storage credential, the same
// for /v1 and the web account space. An https address is normalised with a
// single trailing slash; plain http is refused, towards a loopback address
// too; the user name and the password keep their bounds. No error text
// holds the address, the user name or the password.
func TestCheckStorageCredential(t *testing.T) {
	const (
		host     = "secret-host.example"
		username = "alice-unique-name"
		password = "app-password-unique"
	)
	longURL := "https://" + host + "/" + strings.Repeat("a", credentials.MaxStorageURLChars)
	control := "ali" + string(rune(0x07)) + "ce"
	tests := []struct {
		name            string
		url, user, pass string
		want            string
		errs            []error
		notErrs         []error
	}{
		{name: "https", url: "https://" + host + "/remote.php/dav/files/alice", user: username, pass: password,
			want: "https://" + host + "/remote.php/dav/files/alice/"},
		{name: "https trailing slashes", url: "https://" + host + "/dav///", user: username, pass: password,
			want: "https://" + host + "/dav/"},
		{name: "https upper scheme", url: "HTTPS://" + host + "/dav/", user: username, pass: password,
			want: "https://" + host + "/dav/"},
		{name: "http remote", url: "http://" + host + "/dav/", user: username, pass: password,
			errs: []error{credentials.ErrStorageNotHTTPS, protocol.ErrStorageURLInsecure}},
		{name: "http loopback", url: "http://127.0.0.1/", user: username, pass: password,
			errs: []error{credentials.ErrStorageNotHTTPS}, notErrs: []error{protocol.ErrStorageURLInsecure, credentials.ErrStorageURLInvalid}},
		{name: "http localhost", url: "http://localhost:8080/dav", user: username, pass: password,
			errs: []error{credentials.ErrStorageNotHTTPS}, notErrs: []error{protocol.ErrStorageURLInsecure}},
		{name: "ftp", url: "ftp://" + host + "/dav/", user: username, pass: password,
			errs: []error{credentials.ErrStorageURLInvalid}, notErrs: []error{credentials.ErrStorageNotHTTPS, credentials.ErrStorageURLTooLong}},
		{name: "garbage", url: "not a url at all " + host, user: username, pass: password,
			errs: []error{credentials.ErrStorageURLInvalid}, notErrs: []error{credentials.ErrStorageURLTooLong}},
		{name: "query", url: "https://" + host + "/dav/?" + password, user: username, pass: password,
			errs: []error{credentials.ErrStorageURLInvalid}},
		{name: "too long", url: longURL, user: username, pass: password,
			errs: []error{credentials.ErrStorageURLTooLong, credentials.ErrStorageURLInvalid}},
		{name: "empty username", url: "https://" + host + "/", user: "", pass: password,
			errs: []error{credentials.ErrStorageUsernameInvalid, credentials.ErrStorageFieldsInvalid}, notErrs: []error{credentials.ErrStoragePasswordInvalid}},
		{name: "long username", url: "https://" + host + "/", user: strings.Repeat("é", credentials.MaxStorageUsernameChars+1), pass: password,
			errs: []error{credentials.ErrStorageUsernameInvalid, credentials.ErrStorageFieldsInvalid}},
		{name: "control username", url: "https://" + host + "/", user: control, pass: password,
			errs: []error{credentials.ErrStorageUsernameInvalid, credentials.ErrStorageFieldsInvalid}},
		{name: "longest username", url: "https://" + host + "/", user: strings.Repeat("é", credentials.MaxStorageUsernameChars), pass: password,
			want: "https://" + host + "/"},
		{name: "empty password", url: "https://" + host + "/", user: username, pass: "",
			errs: []error{credentials.ErrStoragePasswordInvalid, credentials.ErrStorageFieldsInvalid}, notErrs: []error{credentials.ErrStorageUsernameInvalid}},
		{name: "long password", url: "https://" + host + "/", user: username, pass: strings.Repeat("é", credentials.MaxStoragePasswordChars+1),
			errs: []error{credentials.ErrStoragePasswordInvalid, credentials.ErrStorageFieldsInvalid}},
		{name: "longest password", url: "https://" + host + "/", user: username, pass: strings.Repeat("é", credentials.MaxStoragePasswordChars),
			want: "https://" + host + "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := credentials.CheckStorageCredential(tt.url, tt.user, tt.pass)
			if len(tt.errs) == 0 {
				if err != nil || got != tt.want {
					t.Fatalf("CheckStorageCredential = %q, %v; want %q", got, err, tt.want)
				}
				return
			}
			if err == nil || got != "" {
				t.Fatalf("CheckStorageCredential = %q, %v; want a refusal", got, err)
			}
			for _, want := range tt.errs {
				if !errors.Is(err, want) {
					t.Errorf("err = %v, want errors.Is %v", err, want)
				}
			}
			for _, not := range tt.notErrs {
				if errors.Is(err, not) {
					t.Errorf("err = %v, must not be %v", err, not)
				}
			}
			msg := err.Error()
			for _, secret := range []string{host, username, password} {
				if strings.Contains(msg, secret) {
					t.Errorf("error text %q holds %q", msg, secret)
				}
			}
		})
	}
}

// CheckStorageURL applies the same address rule alone.
func TestCheckStorageURL(t *testing.T) {
	if got, err := credentials.CheckStorageURL("  https://cloud.example/dav  "); err != nil || got != "https://cloud.example/dav/" {
		t.Errorf("CheckStorageURL = %q, %v; want https://cloud.example/dav/", got, err)
	}
	if _, err := credentials.CheckStorageURL("http://cloud.example/"); !errors.Is(err, credentials.ErrStorageNotHTTPS) || !errors.Is(err, protocol.ErrStorageURLInsecure) {
		t.Errorf("http remote: err = %v", err)
	}
	if _, err := credentials.CheckStorageURL("http://[::1]/"); !errors.Is(err, credentials.ErrStorageNotHTTPS) || errors.Is(err, protocol.ErrStorageURLInsecure) {
		t.Errorf("http loopback: err = %v", err)
	}
	if _, err := credentials.CheckStorageURL("https://user:pw@cloud.example/"); !errors.Is(err, credentials.ErrStorageURLInvalid) {
		t.Errorf("credentials in the URL: err = %v", err)
	}
	// Exactly the limit, counted on the normalised address, passes.
	base := "https://cloud.example/"
	exact := base + strings.Repeat("a", credentials.MaxStorageURLChars-len(base)-1)
	if got, err := credentials.CheckStorageURL(exact); err != nil || len(got) != credentials.MaxStorageURLChars {
		t.Errorf("address of %d characters once normalised: %d, %v", credentials.MaxStorageURLChars, len(got), err)
	}
	if _, err := credentials.CheckStorageURL(exact + "a"); !errors.Is(err, credentials.ErrStorageURLTooLong) {
		t.Errorf("address of %d characters once normalised: err = %v", credentials.MaxStorageURLChars+1, err)
	}
}

// StorageAAD binds a sealed password to player_id|kind|url|username.
func TestStorageAAD(t *testing.T) {
	got := string(credentials.StorageAAD(playerA, protocol.StorageKindWebDAV, "https://cloud.example/dav/", "alice"))
	want := playerA + "|webdav|https://cloud.example/dav/|alice"
	if got != want {
		t.Errorf("StorageAAD = %q, want %q", got, want)
	}
	if string(credentials.StorageAAD(playerB, protocol.StorageKindWebDAV, "https://cloud.example/dav/", "alice")) == got {
		t.Error("two Players share the same additional data")
	}
}
