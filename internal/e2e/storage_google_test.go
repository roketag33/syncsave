package e2e

// Verify of story 8.2 with the real Service, its web account space and a
// fake Google: the player connects Google Drive from the window of A by the
// web, B receives a save without any browser, two concurrent uploads open a
// Conflict, and a withdrawn access puts the storage in error until it is
// connected again. No token reaches a log, an answer nor the state of a
// Device but the short access token. Nothing reaches Google.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

const googlePublicURL = "https://syncsave.example"

type googleEnv struct {
	*storageEnv
	g *gdrivetest.Server
	w *webStorage

	mu sync.Mutex
	// answers are the bodies of the answers of /v1.
	answers []string
}

func newGoogleEnv(t *testing.T) *googleEnv {
	t.Helper()
	g := gdrivetest.New(t)
	drive := gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()}
	client, err := storageoauth.NewGoogle(storageoauth.GoogleConfig{
		ClientID: gdrivetest.ClientID, ClientSecret: gdrivetest.ClientSecret, PublicURL: googlePublicURL,
		HTTPClient: g.Client(), Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		Endpoints: storageoauth.Endpoints{AuthURL: g.AuthURL(), TokenURL: g.TokenURL(), Drive: drive},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := newWebStorageEnvWith(t, client, func(c *daemon.Config) { c.GoogleDrive = drive }, webdavtest.New(t))
	ge := &googleEnv{storageEnv: e, g: g, w: newWebStorage(t, e)}
	h := e.svc.h
	e.svc.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/storage") {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		ge.mu.Lock()
		ge.answers = append(ge.answers, rec.Body.String())
		ge.mu.Unlock()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
	return ge
}

var (
	e2eGoogleLink = regexp.MustCompile(`(?s)data-storage="google-login".*?<a href="([^"]+)"`)
	e2eHidden     = regexp.MustCompile(`<input type="hidden" name="(state|code|error)" value="([^"]*)">`)
)

// approve connects Google Drive in the browser b, already in the account
// space: the start, the consent, the return without a cookie, then the step
// of the session.
func (e *googleEnv) approve(t *testing.T, b *browser) {
	t.Helper()
	b.submit("en", "/storage/google", url.Values{"own_account": {"yes"}})
	m := e2eGoogleLink.FindStringSubmatch(e.w.board(b, "en"))
	if m == nil {
		t.Fatal("no link to Google in the Storage panel")
	}
	back := e.g.Approve(t, strings.ReplaceAll(m[1], "&amp;", "&"), gdrivetest.Consent{})
	resp, err := http.Get(e.svc.url + strings.TrimPrefix(back, googlePublicURL))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	page, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("return page: %d %v", resp.StatusCode, err)
	}
	form := url.Values{}
	for _, h := range e2eHidden.FindAllStringSubmatch(string(page), -1) {
		form.Set(h[1], h[2])
	}
	status, h, body := b.do(http.MethodPost, "/en/account/storage/google/finish", form)
	e.w.pages = append(e.w.pages, body)
	if status != http.StatusSeeOther || h.Get("Location") != "/en/account?done=storage_connected" {
		t.Fatalf("finish: %d %q\n%s", status, h.Get("Location"), body)
	}
}

// connect connects Google Drive from the window of A (E08-REQ-62).
func (e *googleEnv) connect(t *testing.T) *browser {
	t.Helper()
	ctx := context.Background()
	st, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{Kind: protocol.StorageKindGoogleDrive})
	if err != nil || st.State != daemon.StorageWaitingLogin || st.LoginURL == "" {
		t.Fatalf("connection from A: %+v, %v", st, err)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageWaitingLogin {
		t.Fatalf("before the approval: %+v, %v", st, err)
	}
	b := newBrowser(t, e.svc)
	e.w.pages = append(e.w.pages, b.follow(st.LoginURL, "en"))
	e.approve(t, b)
	st, err = e.a.ops.StorageStatus(ctx)
	if err != nil || st.State != daemon.StorageConnected || st.Kind != protocol.StorageKindGoogleDrive || st.AccountLabel != e.g.Account().Email || st.URL != "" {
		t.Fatalf("after the approval: %+v, %v", st, err)
	}
	return b
}

// checkNoLeak (E08-REQ-63, E08-REQ-45): none of the secrets of the OAuth
// path is in a log nor a page; no refresh token, code nor client secret is
// in an answer of /v1 nor in the state of a Device.
func (e *googleEnv) checkNoLeak(t *testing.T) {
	t.Helper()
	logs := e.log.String()
	states := string(stateFile(t, e.a)) + string(stateFile(t, e.b))
	e.mu.Lock()
	answers := strings.Join(e.answers, "\n")
	e.mu.Unlock()
	if answers == "" || logs == "" {
		t.Error("nothing was captured")
	}
	for _, s := range e.g.Secrets() {
		if strings.Contains(logs, s) {
			t.Error("a log holds a secret of the OAuth path")
		}
		for _, p := range e.w.pages {
			if strings.Contains(p, s) {
				t.Error("a page holds a secret of the OAuth path")
			}
		}
		if !strings.HasPrefix(s, "ya29.") && (strings.Contains(answers, s) || strings.Contains(states, s)) {
			t.Error("a Device received another secret than a short access token")
		}
	}
}

// changeOn changes game A on the device d, synchronises it, and returns
// its item and the Version now in its folder.
func (e *googleEnv) changeOn(t *testing.T, d *device, text string) (daemon.SyncItem, string) {
	t.Helper()
	// Padded: a save much smaller than before would wait for the player.
	text += strings.Repeat(".", 400)
	synthtest.SwitchSave(t, d.appdata, "eden", d.profile, synthtest.TitleA, map[string]string{"save.bin": text})
	res, err := d.ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := content(t, d.folderA("eden"))
	return itemA(t, res, "eden"), id
}

// E08-REQ-43, E08-REQ-45, E08-REQ-52, E08-REQ-62, E08-REQ-63, INV-3.
func TestE2EGoogleDrive(t *testing.T) {
	ctx := context.Background()
	e := newGoogleEnv(t)
	b := e.connect(t)

	it, first := e.changeOn(t, e.a, "progress of game A, kept in Google Drive")
	if it.State != daemon.StateUpToDate || it.Head != first {
		t.Fatalf("sync of A: %+v", it)
	}
	files := e.g.Named(e.key(t, first))
	if len(files) != 1 || e.location(t, first) != protocol.BlobLocationPlayer || e.svc.blobExists(t, e.player, first) {
		t.Fatalf("%d files under the key, at %s", len(files), e.location(t, first))
	}
	if len(files[0].Parents) != 1 || e.g.FolderName(files[0].Parents[0]) != "SyncSave" {
		t.Error("the archive is not in the folder SyncSave")
	}

	// B, without any browser nor input.
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != first {
		t.Fatalf("prepare of B: %+v", it)
	}

	// Withdrawn: the Version waits, whole, and the web shows the error.
	e.g.Withdraw()
	it, waiting := e.changeOn(t, e.a, "A plays after the access was withdrawn")
	if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageAuthFailed {
		t.Fatalf("sync without the access: %+v", it)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != waiting {
		t.Fatalf("queue of A: %+v", q)
	}
	if id, _ := content(t, e.a.folderA("eden")); id != waiting {
		t.Error("the save of A changed")
	}
	if row, ok := rowOf(t, e.storageEnv); !ok || row.errorCode != store.StorageErrorAuthFailed {
		t.Fatalf("storage at the Service: %v %q", ok, row.errorCode)
	}
	if ps, _ := panelOf(t, e.w.board(b, "en")); ps != "error" {
		t.Errorf("Storage panel after the withdrawal: %s", ps)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageAuthFailed || len(st.OfferedKinds) != 2 {
		t.Errorf("storage of A: %+v, %v", st, err)
	}

	e.approve(t, b)
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of A once connected again: %+v, %v", st, err)
	}
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 || e.serviceHead(t) != waiting {
		t.Errorf("after the reconnection: queue %+v, Head %s, want %s", q, e.serviceHead(t), waiting)
	}

	// Two uploads from the same Version: the Service opens a Conflict.
	if _, err := e.b.ops.Prepare(ctx, "eden"); err != nil {
		t.Fatal(err)
	}
	if it, _ := e.changeOn(t, e.a, "A plays on"); it.State != daemon.StateUpToDate {
		t.Fatalf("second sync of A: %+v", it)
	}
	it, mine := e.changeOn(t, e.b, "B plays on from the same save")
	if it.State != daemon.StateConflict {
		t.Fatalf("sync of B: %+v, want a Conflict", it)
	}
	if len(e.g.Named(e.key(t, mine))) != 1 {
		t.Error("the Version of B is not kept with the Conflict")
	}
	e.checkNoLeak(t)
}

// E08-REQ-54, E08-REQ-53: a token refused in the middle of an upload is
// asked again, and one that ends within 5 minutes before any refusal; a
// single Version is validated each time. A failing provider leaves the
// Version in the queue and marks nothing at the Service.
func TestE2EGoogleTokenRenewed(t *testing.T) {
	ctx := context.Background()
	e := newGoogleEnv(t)
	e.connect(t)
	asked := func() int { return len(e.svc.requests.of(e.a.token, http.MethodGet, "/v1/storage")) }

	e.g.ExpireOnChunk(1)
	before := asked()
	it, id := e.changeOn(t, e.a, "sent across two access tokens")
	if it.State != daemon.StateUpToDate || len(e.g.Named(e.key(t, id))) != 1 {
		t.Fatalf("sync across two tokens: %+v, %d files", it, len(e.g.Named(e.key(t, id))))
	}
	if n := asked() - before; n != 1 {
		t.Errorf("%d tokens asked, want 1", n)
	}
	var commits int
	if err := e.svc.pool.QueryRow(ctx, `SELECT count(*) FROM versions WHERE player_id::text = $1 AND version_id = $2`, e.player, id).Scan(&commits); err != nil || commits != 1 {
		t.Errorf("%d Versions validated, want 1 (%v)", commits, err)
	}

	// Still valid for a while: nothing is asked; under 5 minutes: renewed.
	before = asked()
	if it, _ := e.changeOn(t, e.a, "with the same token"); it.State != daemon.StateUpToDate || asked() != before {
		t.Errorf("a valid token was asked again: %+v, %d", it, asked()-before)
	}
	e.a.clock.advance(56 * time.Minute)
	if it, _ := e.changeOn(t, e.a, "with a token renewed in time"); it.State != daemon.StateUpToDate || asked() != before+1 {
		t.Errorf("a token about to end was not asked again: %+v, %d", it, asked()-before)
	}

	for i, f := range []struct {
		status int
		code   string
	}{{http.StatusServiceUnavailable, ""}, {http.StatusUnauthorized, "invalid_client"}} {
		e.a.clock.advance(2 * time.Hour)
		e.g.FailTokens(f.status, f.code)
		it, id := e.changeOn(t, e.a, strings.Repeat("while the provider fails ", i+1))
		if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageUnavailable {
			t.Errorf("sync while the provider answers %d: %+v", f.status, it)
		}
		if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != id {
			t.Errorf("queue of A: %+v", q)
		}
		if row, _ := rowOf(t, e.storageEnv); row.errorCode != "" {
			t.Errorf("the storage is marked %q at the Service", row.errorCode)
		}
		e.g.FailTokens(0, "")
		if _, err := e.a.ops.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		if q := queue(t, e.a); len(q) != 0 || e.serviceHead(t) != id {
			t.Errorf("once the provider answers: queue %+v", q)
		}
	}
	e.checkNoLeak(t)
}

// E08-REQ-60, INV-15, INV-16: without the Service, a valid token exports
// everything; an expired one names the missing Saves and the folder.
func TestE2EGoogleExportOffline(t *testing.T) {
	ctx := context.Background()
	e := newGoogleEnv(t)
	e.connect(t)
	_, versionA := e.changeOn(t, e.a, "progress of game A to export")
	versionB := e.changeB(t, "progress of game B to export")
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.stop()
	res, err := e.a.ops.Export(ctx, filepath.Join(t.TempDir(), "valid"))
	if err != nil || !res.Offline || len(res.Missing) != 0 {
		t.Fatalf("export with a valid token: %+v, %v", res, err)
	}
	checkExported(t, res, synthtest.TitleA, versionA)
	checkExported(t, res, synthtest.TitleB, versionB)

	e.a.clock.advance(2 * time.Hour)
	res, err = e.a.ops.Export(ctx, filepath.Join(t.TempDir(), "expired"))
	if err != nil || !res.Offline || len(res.Saves) != 0 || len(res.Missing) != 2 {
		t.Fatalf("export with an expired token: %+v, %v", res, err)
	}
	for _, m := range res.Missing {
		if m.Code != daemon.CodeStorageAccessExpired || !strings.Contains(m.Message, "folder SyncSave of your Google Drive") || !strings.Contains(m.Message, e.key(t, m.VersionID)) {
			t.Errorf("missing Save: %+v", m)
		}
	}
	e.checkNoLeak(t)
}

// E08-REQ-61, INV-3: a kind of storage this Daemon does not know: the
// Version stays in the folder and in the queue, with a stable code, and no
// storage is contacted.
func TestE2EUnknownStorageKind(t *testing.T) {
	ctx := context.Background()
	e := newGoogleEnv(t)
	b := newBrowser(t, e.svc)
	b.open(e.a.ops, "en")
	e.approve(t, b)
	e.svc.requests.setBefore(func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/storage" {
			return false
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "from_the_future", "url": "https://future.example/", "username": "x", "secret": "y"})
		return true
	})
	calls := e.g.Requests("")
	it, id := e.changeOn(t, e.a, "progress kept on this device")
	if it.State != daemon.StateFailed || it.Cause != daemon.CodeStorageKindUnsupported {
		t.Errorf("sync with an unknown storage: %+v", it)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != id {
		t.Errorf("queue of A: %+v", q)
	}
	if now, _ := content(t, e.a.folderA("eden")); now != id {
		t.Error("the save of A changed")
	}
	if n := e.g.Requests("") - calls; n != 0 || e.wd.Requests("") != 0 {
		t.Errorf("%d requests to a storage, want none", n)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageKindUnsupported {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
	e.svc.requests.setBefore(nil)
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 || e.serviceHead(t) != id {
		t.Errorf("once the kind is known: queue %+v", q)
	}
}

// E08-REQ-47: a Service without the OAuth application offers no Google
// Drive, and the Daemon refuses it before any link.
func TestE2EGoogleNotOffered(t *testing.T) {
	ctx := context.Background()
	e := newWebStorageEnv(t, webdavtest.New(t))
	_, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{Kind: protocol.StorageKindGoogleDrive})
	if codeOf(err) != daemon.CodeStorageNotOffered {
		t.Errorf("connection: %v, want %s", err, daemon.CodeStorageNotOffered)
	}
	st, err := e.a.ops.StorageStatus(ctx)
	if err != nil || st.State != daemon.StorageNotConnected || len(st.OfferedKinds) != 1 || st.OfferedKinds[0] != protocol.StorageKindWebDAV {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
}

// After a restart, the end of the token of state.json is unknown: another
// one is asked, and nothing but the short token was kept, in a file only its
// owner reads.
func TestE2EGoogleStateOfDevice(t *testing.T) {
	e := newGoogleEnv(t)
	e.connect(t)
	raw, err := os.ReadFile(filepath.Join(e.a.stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	sto := storageOf(t, e.a)
	if sto == nil || sto.Password != "" || !bytes.Contains(raw, []byte(sto.AccessToken)) || bytes.Contains(raw, []byte("expires")) {
		t.Error("state.json does not hold the short token alone, without a date")
	}

	// Restarted while the provider fails: the token kept still serves.
	e.g.FailTokens(http.StatusServiceUnavailable, "")
	ops, _, _ := newStorageDaemon(t, e.a.appdata, e.g.Client(), e.log, func(c *daemon.Config) {
		c.StateDir = e.a.stateDir
		c.GoogleDrive = gdrive.Endpoints{APIURL: e.g.APIURL(), UploadURL: e.g.UploadURL()}
	})
	restarted := &device{ops: ops, appdata: e.a.appdata, profile: e.a.profile, stateDir: e.a.stateDir, token: e.a.token}
	if it, id := e.changeOn(t, restarted, "after a restart"); it.State != daemon.StateUpToDate || len(e.g.Named(e.key(t, id))) != 1 {
		t.Errorf("sync after a restart while the provider fails: %+v", it)
	}
	// Refused as well: the Version waits.
	e.g.ExpireAccessTokens()
	it, id := e.changeOn(t, restarted, "after a restart, the token refused")
	if q := queue(t, restarted); it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageUnavailable || len(q) != 1 || q[0].VersionID != id {
		t.Errorf("sync with a refused token while the provider fails: %+v, queue %+v", it, q)
	}
	e.g.FailTokens(0, "")
	if _, err := ops.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, restarted); len(q) != 0 || e.serviceHead(t) != id {
		t.Errorf("once the provider answers: queue %+v", q)
	}
	e.checkNoLeak(t)
}

// INV-8, follow-up review of story 8.2: while the searches of Google lag, an
// archive is sent once only; and when the pruning deletes it just before the
// commit while a search still lists it, the Daemon sees it is gone and writes
// it again: the Head never names a missing file.
func TestE2EGoogleSearchBehind(t *testing.T) {
	e := newGoogleEnv(t)
	e.connect(t)
	e.g.SetLag(true)
	it, id := e.changeOn(t, e.a, "sent while the searches lag")
	if n := len(e.g.Named(e.key(t, id))); it.State != daemon.StateUpToDate || n != 1 {
		t.Errorf("sync while the searches lag: %+v, %d files, want 1", it, n)
	}
	e.g.SetLag(false)

	e.g.SetStale(true)
	removed := false
	e.svc.requests.setBefore(func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/commits" || removed {
			return false
		}
		raw, err := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(raw))
		var req protocol.CommitRequest
		if err != nil || json.Unmarshal(raw, &req) != nil || req.Blob == nil {
			return false
		}
		if key, err := version.BlobKey(e.player, req.VersionID); err == nil && len(e.g.Named(key)) == 1 {
			e.g.Remove(key)
			removed = true
		}
		return false
	})
	it, id = e.changeOn(t, e.a, "deleted while it is committed")
	e.svc.requests.setBefore(nil)
	if !removed {
		t.Fatal("the archive was not removed while the commit was answered")
	}
	if n := len(e.g.Named(e.key(t, id))); it.State != daemon.StateUpToDate || e.serviceHead(t) != id || n != 1 {
		t.Errorf("the Head names an archive missing from Google Drive: %+v, %d files", it, n)
	}
}

// E08-REQ-61: the kind this Daemon does not know is told as well to a Device
// that only receives, and to one whose former storage is in error: an update
// helps, neither a new try nor a reconnection.
func TestE2EUnknownStorageKindElsewhere(t *testing.T) {
	ctx := context.Background()
	e := newGoogleEnv(t)
	e.connect(t)
	if it, _ := e.changeOn(t, e.a, "progress of game A in Google Drive"); it.State != daemon.StateUpToDate {
		t.Fatalf("sync of A: %+v", it)
	}
	e.g.Withdraw()
	if it, _ := e.changeOn(t, e.a, "A plays after the access was withdrawn"); it.Cause != daemon.CauseStorageAuthFailed {
		t.Fatalf("sync without the access: %+v", it)
	}
	e.svc.requests.setBefore(func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/storage" {
			return false
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "from_the_future", "url": "https://future.example/", "username": "x"})
		return true
	})
	calls := e.g.Requests("")
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageKindUnsupported {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
	it, id := e.changeOn(t, e.a, "A plays on, the storage was replaced")
	if it.State != daemon.StateFailed || it.Cause != daemon.CodeStorageKindUnsupported {
		t.Errorf("sync of A: %+v", it)
	}
	if now, _ := content(t, e.a.folderA("eden")); now != id || len(queue(t, e.a)) == 0 {
		t.Error("the Version of A does not wait on this device")
	}
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateBehind || it.Cause != daemon.CodeStorageKindUnsupported || it.Written {
		t.Errorf("prepare of B: %+v", it)
	}
	if n := e.g.Requests("") - calls; n != 0 {
		t.Errorf("%d requests to a storage, want none", n)
	}
}
