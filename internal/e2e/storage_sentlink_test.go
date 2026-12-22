package e2e

// Story 8.6, the attack: the owner of account A sends their own access link
// to someone else, who opens it and connects their own storage. That
// storage already keeps the saves of the account of that person. The Devices
// of A must get no access to it. Synthetic data, fake servers only.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

var victimSave = []byte("a save of someone else")

// victimKey creates another account and returns the key of one of its
// archives.
func victimKey(t *testing.T, e *storageEnv) string {
	t.Helper()
	digest := sha256.Sum256([]byte("ssd_victim_token"))
	acc, err := e.svc.st.CreateAccount(context.Background(), store.NewAccount{Name: "Other PC", Type: "pc", TokenSHA256: digest[:]})
	if err != nil {
		t.Fatal(err)
	}
	key, err := version.BlobKey(acc.Device.PlayerID, "sha256:"+strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// credentialOf is what the Service gives to the Device d; ok is false when
// its account has no storage.
func credentialOf(t *testing.T, e *storageEnv, d *device) (protocol.StorageCredential, bool) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.svc.url+"/v1/storage", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var c protocol.StorageCredential
	switch resp.StatusCode {
	case http.StatusNotFound:
		return c, false
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
			t.Fatal(err)
		}
		return c, true
	}
	t.Fatalf("GET /v1/storage: %d", resp.StatusCode)
	return c, false
}

// readsVictim reports whether s opens the save of the victim.
func readsVictim(t *testing.T, s blobtargets.Store, key string) bool {
	t.Helper()
	rc, err := s.Get(context.Background(), key)
	if err != nil {
		return false
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	return err == nil && bytes.Equal(got, victimSave)
}

func TestE2ESentLinkGoogleDrive(t *testing.T) {
	e := newGoogleEnv(t)
	key := victimKey(t, e.storageEnv)
	drive := gdrive.Endpoints{APIURL: e.g.APIURL(), UploadURL: e.g.UploadURL()}
	open := func(token string) *gdrive.Store {
		s, err := gdrive.New(gdrive.Config{Token: gdrive.StaticToken(token), HTTPClient: e.g.Client(), Endpoints: drive})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := open(e.g.NewAccessToken()).Put(context.Background(), key, bytes.NewReader(victimSave)); err != nil {
		t.Fatal(err)
	}

	// The victim opens the link of A, then approves SyncSave in their own
	// Google account.
	victim := e.w.open("en")
	victim.submit("en", "/storage/google", url.Values{"own_account": {"yes"}})
	m := e2eGoogleLink.FindStringSubmatch(e.w.board(victim, "en"))
	if m == nil {
		t.Fatal("no link to Google in the Storage panel")
	}
	back, err := url.Parse(e.g.Approve(t, strings.ReplaceAll(m[1], "&amp;", "&"), gdrivetest.Consent{}))
	if err != nil {
		t.Fatal(err)
	}
	status, _, page := victim.do(http.MethodPost, "/en/account/storage/google/finish",
		url.Values{"state": {back.Query().Get("state")}, "code": {back.Query().Get("code")}})

	if c, ok := credentialOf(t, e.storageEnv, e.a); ok {
		t.Errorf("the Devices of the sender got an access to the storage of the victim; reads their saves: %v",
			readsVictim(t, open(c.AccessToken), key))
	}
	checkSentLinkRefused(t, e.w, status, page)
	if n := len(e.g.Named(key)); n != 1 || len(e.g.Files()) != 1 {
		t.Errorf("the files of the victim changed: %d of 1, %d in all", n, len(e.g.Files()))
	}
}

func TestE2ESentLinkNextcloud(t *testing.T) {
	wd := webdavtest.New(t)
	e := newWebStorageEnv(t, wd)
	w := newWebStorage(t, e)
	key := victimKey(t, e)
	wd.Place(key, victimSave)
	wd.LoginFlow(wd.User, wd.Password)

	victim := w.open("en")
	if status, _, page := w.post(victim, "en", "/nextcloud", url.Values{"server_url": {wd.Origin}, "own_account": {"yes"}}); status != http.StatusSeeOther {
		t.Fatalf("start: %d\n%s", status, page)
	}
	wd.ApproveLogin()
	status, _, page := w.post(victim, "en", "/nextcloud/continue", url.Values{})

	if c, ok := credentialOf(t, e, e.a); ok {
		s, err := webdav.New(webdav.Config{URL: c.URL, Username: c.Username, Password: c.Password, HTTPClient: wd.Client()})
		if err != nil {
			t.Fatal(err)
		}
		t.Errorf("the Devices of the sender got an access to the storage of the victim; reads their saves: %v", readsVictim(t, s, key))
	}
	checkSentLinkRefused(t, w, status, page)
	if files := wd.Files(); len(files) != 1 || !bytes.Equal(files[key], victimSave) {
		t.Errorf("the files of the victim changed: %v", keysOf(files))
	}
}

var storageErrorRe = regexp.MustCompile(`data-storage="error"`)

// checkSentLinkRefused checks the answer to the victim: a refusal with its
// cause.
func checkSentLinkRefused(t *testing.T, w *webStorage, status int, page string) {
	t.Helper()
	w.pages = append(w.pages, page)
	if status != http.StatusConflict || !storageErrorRe.MatchString(page) {
		t.Errorf("the connection by the link of someone else: %d, want 409 with its cause", status)
	}
}
