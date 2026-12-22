package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Story 8.6: a storage that already keeps the saves of a SyncSave account is
// not connected to another one by the web.

// account creates an account whose first Device is name.
func (e *storageEnv) account(name string) store.Device {
	e.t.Helper()
	digest := sha256.Sum256([]byte("ssd_" + name))
	acc, err := e.st.CreateAccount(context.Background(), store.NewAccount{Name: name, Type: "pc", TokenSHA256: digest[:]})
	if err != nil {
		e.t.Fatal(err)
	}
	return acc.Device
}

// as makes the environment act for the account of dev, by a new session.
func (e *storageEnv) as(dev store.Device) {
	e.t.Helper()
	e.desk, e.player = dev, dev.PlayerID
	e.sess = e.open("en")
}

func archiveKey(t *testing.T, player, digit string) string {
	t.Helper()
	key, err := version.BlobKey(player, "sha256:"+strings.Repeat(digit, 64))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// putArchive writes an archive of player in the Google Drive signed in, as
// a Device does.
func (e *googleEnv) putArchive(player, digit string) string {
	e.t.Helper()
	s, err := gdrive.New(gdrive.Config{Token: gdrive.StaticToken(e.g.NewAccessToken()), HTTPClient: e.g.Client(),
		Endpoints: gdrive.Endpoints{APIURL: e.g.APIURL(), UploadURL: e.g.UploadURL()}})
	if err != nil {
		e.t.Fatal(err)
	}
	key := archiveKey(e.t, player, digit)
	if _, err := s.Put(context.Background(), key, strings.NewReader("save")); err != nil {
		e.t.Fatal(err)
	}
	return key
}

func (e *storageEnv) refusedAs(what, lang string, rec *httptest.ResponseRecorder, key string) {
	e.t.Helper()
	if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T(lang, key)) {
		e.t.Errorf("%s in %s: %d, want 409 with %s\n%s", what, lang, rec.Code, key, rec.Body.String())
	}
}

// E08-REQ-73: the panel names the Devices of the account, a removed one left
// out; without the box, no form starts anything.
func TestStorageAsksWhoseAccount(t *testing.T) {
	e := newGoogleEnv(t)
	digest := sha256.Sum256([]byte("ssd_old_token"))
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO devices (id, player_id, name, type, token_sha256, created_at, removed_at)
		VALUES (gen_random_uuid(), $1, 'Old phone', 'pc', $2, now(), now())`, e.player, digest[:]); err != nil {
		t.Fatal(err)
	}
	for _, lang := range i18n.Languages {
		page := text(e.get("/"+lang+"/account", e.sess))
		_, block, _ := strings.Cut(page, `data-storage="owner"`)
		block, _, _ = strings.Cut(block, "</div>")
		if !strings.Contains(block, "<li>Desk</li>") || strings.Contains(block, "Old phone") || !strings.Contains(block, e.cat.T(lang, "account.storage_owner_title")) {
			t.Errorf("%s: the panel does not name the Devices of the account: %s", lang, block)
		}
		if n := strings.Count(page, `name="own_account" value="yes" required`); n != 3 {
			t.Errorf("%s: %d boxes, want one per form", lang, n)
		}
		before := e.wd.Requests("")
		for path, f := range map[string]url.Values{
			"google":    {},
			"nextcloud": {"server_url": {e.wd.Origin}},
			"webdav":    {"url": {e.wd.URL}, "username": {e.wd.User}, "password": {e.wd.Password}},
		} {
			f.Set(ownAccountField, "")
			e.refusedAs(path+" without the box", lang, e.form("/"+lang+"/account/storage/"+path, e.sess, f), ownAccountKey)
		}
		if e.wd.Requests("") != before || len(e.panel.flows) != 0 || e.waitingLogins() != 0 || e.rows() != 0 {
			t.Errorf("%s: a form without the box started a connection", lang)
		}
	}
}

// E08-REQ-71, E08-REQ-72, E08-REQ-74: a Google Drive that serves an account
// is refused to another one, with archives or right after its connection,
// and nothing changes there; its own account reconnects it.
func TestGoogleServesAnotherAccount(t *testing.T) {
	e := newGoogleEnv(t)
	first, other := e.desk, e.account("Laptop")
	e.mustConnect(false)

	e.as(other)
	for _, lang := range i18n.Languages {
		e.refusedAs("no archive yet", lang, e.connect(lang, e.sess, false, gdrivetest.Consent{}), storageUsedKey)
	}
	key := e.putArchive(first.PlayerID, "a")

	// A storage connected before story 8.6: archives, and no folder of the
	// account.
	e.g.Trash(blobtargets.AccountFolder(first.PlayerID))
	uploads, folders := e.g.Requests("POST /upload/"), e.g.Requests("POST /drive/v3/files")
	e.refusedAs("archives without the folder", "en", e.connect("en", e.sess, false, gdrivetest.Consent{}), storageUsedKey)
	if n := e.rows(); n != 1 {
		t.Errorf("%d storage rows, want the one of the first account", n)
	}
	if len(e.g.Named(key)) != 1 || len(e.g.Files()) != 1 || e.g.Requests("DELETE /drive/v3/files/") != 1 {
		t.Error("a refused connection changed the files of the player")
	}
	if e.g.Requests("POST /upload/") != uploads || e.g.Requests("POST /drive/v3/files") != folders {
		t.Error("a refused connection wrote to the storage of the player")
	}
	e.as(first)
	e.mustConnect(false)

	// A connection cut before it is recorded is simply done again.
	e.exec(`DELETE FROM storage_connections`)
	e.mustConnect(false)
	e.noToken()
}

// E08-REQ-75: the player who lost their Devices takes their storage back
// from their account, opened by its licence key; without a key, only by
// emptying the storage themselves.
func TestGoogleStorageTakenBack(t *testing.T) {
	e := newGoogleEnv(t)
	first := e.player
	e.sell("ord_back", billing.ProductLicence, "BACK-0001", "")
	if _, err := e.st.RedeemLicenceKey(context.Background(), first, "BACK-0001"); err != nil {
		t.Fatal(err)
	}
	e.mustConnect(false)
	key := e.putArchive(first, "a")

	// Their new Device made a new account.
	e.as(e.account("Laptop"))
	e.refusedAs("from the new account", "en", e.connect("en", e.sess, false, gdrivetest.Consent{}), storageUsedKey)

	entry := e.get("/en/account")
	csrf := cookieOf(entry, csrfCookie)
	sess := cookieOf(e.post("/en/account/login", url.Values{"csrf": {csrfOf(t, entry)}, "licence_key": {"BACK-0001"}}, csrf), sessionCookie)
	if sess == nil {
		t.Fatal("no session by the licence key")
	}
	if rec := e.connect("en", sess, false, gdrivetest.Consent{}); rec.Code != http.StatusSeeOther {
		t.Errorf("from the account of the key: %d\n%s", rec.Code, rec.Body.String())
	}
	if n := len(e.g.Named(key)); n != 1 {
		t.Errorf("%d archives, want 1", n)
	}

	// The player threw the files away in their Google Drive.
	e.g.Trash(key)
	e.g.Trash(blobtargets.AccountFolder(first))
	e.mustConnect(false)
}

// E08-REQ-74: two accounts of a family that already share a Google Drive
// both reconnect it; a third one is refused.
func TestGoogleSharedByAFamily(t *testing.T) {
	e := newGoogleEnv(t)
	first, second := e.desk, e.account("Laptop")
	e.putArchive(first.PlayerID, "a")
	e.putArchive(second.PlayerID, "b")
	e.mustConnect(false)
	e.as(second)
	e.mustConnect(false)
	if n := e.rows(); n != 2 {
		t.Errorf("%d storage rows, want 2", n)
	}
	e.as(e.account("Tablet"))
	e.refusedAs("a third account", "en", e.connect("en", e.sess, false, gdrivetest.Consent{}), storageUsedKey)
}

// E08-REQ-71 to E08-REQ-74 for a WebDAV; a row an account wrote by /v1 with
// the address and the user name of someone else opens nothing.
func TestWebDAVServesAnotherAccount(t *testing.T) {
	e := newStorageEnv(t, true)
	key := archiveKey(t, e.player, "a")
	e.wd.Place(key, []byte("save"))
	connect := func(lang string) *httptest.ResponseRecorder {
		return e.webdavForm(lang, e.wd.URL, e.wd.User, e.wd.Password, false)
	}

	first := e.desk
	e.as(e.account("Laptop"))
	if _, err := e.st.PutStorageConnection(context.Background(), store.StorageConnection{
		PlayerID: e.player, Kind: "webdav", URL: e.wd.URL, Username: e.wd.User, PasswordSealed: []byte("guess")}); err != nil {
		t.Fatal(err)
	}
	for _, lang := range i18n.Languages {
		e.refusedAs("WebDAV", lang, connect(lang), storageUsedKey)
	}
	if c := e.kept(); !bytes.Equal(c.PasswordSealed, []byte("guess")) {
		t.Error("a refused connection was kept")
	}
	if files := e.wd.Files(); len(files) != 1 || string(files[key]) != "save" || e.wd.Requests("MKCOL") != 0 {
		t.Error("a refused connection changed the storage")
	}
	e.as(first)
	for range 2 { // connected before story 8.6, then again
		if rec := connect("en"); rec.Code != http.StatusSeeOther {
			t.Fatalf("its own account: %d\n%s", rec.Code, rec.Body.String())
		}
	}
}
