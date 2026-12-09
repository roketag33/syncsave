package api_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/store"
)

// licenceEnv is an env whose API signs licence tokens with a key generated
// in memory; keys trusts its public key and logs collects the API logs.
type licenceEnv struct {
	*env
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
	keys *licence.KeySet
	logs *lockedBuffer
}

func newLicenceEnv(t *testing.T) *licenceEnv {
	t.Helper()
	e := newEnv(t, 0)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	le := &licenceEnv{env: e, pub: pub, priv: priv, keys: licence.NewKeySet(pub), logs: &lockedBuffer{}}
	le.serve(e.st)
	return le
}

// serve points the env at a new API on st, signing with the key of the env.
func (e *licenceEnv) serve(st api.Store) {
	e.t.Helper()
	h, err := api.New(api.Options{
		Store: st, Blobs: e.blobs, LicenceKey: e.priv,
		Logger: slog.New(slog.NewJSONHandler(e.logs, nil)),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	e.t.Cleanup(srv.Close)
	e.srv = srv
}

// licence fetches the licence of the Device of token and checks that its
// token verifies with the key of the env and carries the claims answered.
func (e *licenceEnv) licence(token string) protocol.LicenceResponse {
	e.t.Helper()
	r := e.do(http.MethodGet, "/v1/licence", token, nil)
	res := decode[protocol.LicenceResponse](e.t, r, http.StatusOK)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		e.t.Errorf("Content-Type = %q", ct)
	}
	if !strings.HasPrefix(res.Token, licence.TokenPrefix) {
		e.t.Fatalf("token %q does not start with %q", res.Token, licence.TokenPrefix)
	}
	claims, err := licence.Verify(res.Token, e.keys)
	if err != nil {
		e.t.Fatalf("the token does not verify: %v", err)
	}
	if !sameClaims(claims, res.Licence) {
		e.t.Errorf("the token carries %+v, the answer says %+v", claims, res.Licence)
	}
	if claims.Format != protocol.LicenceTokenFormat || claims.KeyID != licence.KeyID(e.pub) {
		e.t.Errorf("format %q, key id %q; want %q, %q", claims.Format, claims.KeyID, protocol.LicenceTokenFormat, licence.KeyID(e.pub))
	}
	return res
}

func sameClaims(a, b protocol.LicenceClaims) bool {
	same := func(x, y *string) bool { return (x == nil) == (y == nil) && (x == nil || *x == *y) }
	return a.Format == b.Format && a.KeyID == b.KeyID && a.PlayerID == b.PlayerID && a.DeviceID == b.DeviceID &&
		a.LicenceState == b.LicenceState && a.IssuedAt == b.IssuedAt && a.ExpiresAt == b.ExpiresAt &&
		a.Rights.DeviceSeat == b.Rights.DeviceSeat && same(a.Rights.UploadUntil, b.Rights.UploadUntil) &&
		same(a.Rights.HostingUntil, b.Rights.HostingUntil)
}

func parseTokenTime(t *testing.T, name, s string) time.Time {
	t.Helper()
	v, err := licence.ParseTime(s)
	if err != nil {
		t.Fatalf("%s %q: %v", name, s, err)
	}
	return v
}

// checkValidity checks that the claims were issued now by the Service clock
// and stay valid licence.Validity.
func checkValidity(t *testing.T, c protocol.LicenceClaims, before, after time.Time) time.Time {
	t.Helper()
	issued := parseTokenTime(t, "issued_at", c.IssuedAt)
	expires := parseTokenTime(t, "expires_at", c.ExpiresAt)
	if issued.Before(before.Truncate(time.Second)) || issued.After(after) {
		t.Errorf("issued_at %s, want between %s and %s", c.IssuedAt, before.UTC(), after.UTC())
	}
	if !expires.Equal(issued.Add(licence.Validity)) {
		t.Errorf("expires_at %s, want issued_at + %s", c.ExpiresAt, licence.Validity)
	}
	return issued
}

func setLicence(t *testing.T, st *store.Store, player string, ch store.LicenceChange) store.Licence {
	t.Helper()
	lic, err := st.SetLicence(context.Background(), player, ch)
	if err != nil {
		t.Fatalf("set licence: %v", err)
	}
	return lic
}

// E07-REQ-22 to E07-REQ-25: a Device in trial gets a token that verifies
// with the public key, issued at the Service time and valid 30 days, with
// the right to upload until the end of the trial; once the licence is
// active, until the end of validity. The token never reaches the logs.
func TestAPILicenceTokenTrialAndActive(t *testing.T) {
	e := newLicenceEnv(t)

	before := time.Now()
	res := e.licence(e.token)
	after := time.Now()
	c := res.Licence
	if c.PlayerID != e.player || c.DeviceID != e.device || c.LicenceState != protocol.LicenceTrial {
		t.Errorf("claims %+v, want player %s, device %s, trial", c, e.player, e.device)
	}
	checkValidity(t, c, before, after)
	var start time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT trial_started_at FROM players WHERE id = $1`, e.player).Scan(&start); err != nil {
		t.Fatalf("the trial has no start: %v", err)
	}
	wantUntil := licence.FormatTime(start.UTC().AddDate(0, 0, store.TrialDays))
	if !c.Rights.DeviceSeat || c.Rights.UploadUntil == nil || *c.Rights.UploadUntil != wantUntil || c.Rights.HostingUntil != nil {
		t.Errorf("trial rights %+v, want a seat, upload until %s, no hosting", c.Rights, wantUntil)
	}
	if cause := licence.Decide(c, e.device, e.player, time.Now()); cause != "" {
		t.Errorf("trial: decision %q, want the right to upload", cause)
	}

	active := protocol.LicenceActive
	setLicence(t, e.st, e.player, store.LicenceChange{State: &active})
	c = e.licence(e.token).Licence
	if c.LicenceState != protocol.LicenceActive || !c.Rights.DeviceSeat || c.Rights.UploadUntil == nil || *c.Rights.UploadUntil != c.ExpiresAt {
		t.Errorf("active claims %+v, want upload_until = expires_at", c)
	}

	problem(t, e.do(http.MethodGet, "/v1/licence", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, e.do(http.MethodPost, "/v1/licence", e.token, nil), http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)

	logs := e.logs.String()
	if !strings.Contains(logs, "/v1/licence") {
		t.Errorf("no access log of /v1/licence: %s", logs)
	}
	for _, secret := range []string{res.Token, strings.TrimPrefix(res.Token, licence.TokenPrefix)[:20], e.token} {
		if strings.Contains(logs, secret) {
			t.Errorf("the logs hold a secret: %s", logs)
		}
	}
}

// clockStore moves the Service time of the licence by shift, as the Service
// clock would a day later.
type clockStore struct {
	*store.Store
	shift time.Duration
}

func (s clockStore) Entitlement(ctx context.Context, playerID, deviceID string) (store.Entitlement, error) {
	ent, err := s.Store.Entitlement(ctx, playerID, deviceID)
	ent.Now = ent.Now.Add(s.shift)
	return ent, err
}

// E07-REQ-29: a second online synchronisation a day later by the Service
// clock issues a newer token, valid 30 days from then; both verify.
func TestAPILicenceRenewedLater(t *testing.T) {
	e := newLicenceEnv(t)
	first := e.licence(e.token).Licence

	// The same key signs a day later by the Service clock.
	e.serve(clockStore{Store: e.st, shift: 24 * time.Hour})
	second := e.licence(e.token).Licence

	issued1 := parseTokenTime(t, "first issued_at", first.IssuedAt)
	issued2 := parseTokenTime(t, "second issued_at", second.IssuedAt)
	if d := issued2.Sub(issued1); d < 24*time.Hour || d > 24*time.Hour+time.Minute {
		t.Errorf("the second token was issued %s after the first, want a day", d)
	}
	if exp := parseTokenTime(t, "second expires_at", second.ExpiresAt); !exp.Equal(issued2.Add(licence.Validity)) {
		t.Errorf("second expires_at %s, want issued_at + %s", second.ExpiresAt, licence.Validity)
	}
	if second.PlayerID != first.PlayerID || second.DeviceID != first.DeviceID {
		t.Errorf("the renewed token names %s/%s, want %s/%s", second.PlayerID, second.DeviceID, first.PlayerID, first.DeviceID)
	}
}

// E07-REQ-22: without a signing key the Service issues no token (503
// licence_unavailable); an invalid key is refused by New.
func TestAPILicenceUnavailableWithoutKey(t *testing.T) {
	e := newEnv(t, 0)
	problem(t, e.do(http.MethodGet, "/v1/licence", e.token, nil), http.StatusServiceUnavailable, protocol.CodeLicenceUnavailable)
	problem(t, e.do(http.MethodGet, "/v1/licence", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	if _, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, LicenceKey: ed25519.PrivateKey("short")}); err == nil {
		t.Error("New accepts a licence key that is not an Ed25519 private key")
	}
}

// E07-REQ-35, E07-REQ-36, INV-15: a refunded licence refuses the upload and
// the commit of a new Version with 403 licence_refunded, even without a
// signing key; the archives, the Saves, the changes, the history, the
// resolution of a Conflict and the restoration of a kept Version still
// work. Nothing is written by a refusal.
func TestAPIRefundedRefusesNewVersionsKeepsRecovery(t *testing.T) {
	e := newEnv(t, 0)
	tokenB, _, _ := e.enroll(e.player)
	v1 := e.pushVersion(e.token, "one", nil)
	v2 := e.pushVersion(e.token, "two", &v1)
	v3, _ := e.upload(tokenB, "three")
	conflict := problem(t, e.commit(tokenB, protocol.CommitRequest{Key: testKey, VersionID: v3, BaseVersionID: &v1}), http.StatusConflict, protocol.CodeHeadChanged)
	// Stored before the refund, never committed.
	v4, arc4 := e.upload(e.token, "four")

	refunded := protocol.LicenceRefunded
	setLicence(t, e.st, e.player, store.LicenceChange{State: &refunded})
	versions := e.countRows(`SELECT count(*) FROM versions`)

	v5, arc5 := archive(t, map[string]string{"save.bin": "five"})
	problem(t, e.putBlob(e.token, v5, arc5), http.StatusForbidden, protocol.CodeLicenceRefunded)
	e.nothingWritten(v5)
	problem(t, e.putBlob(e.token, v4, arc4), http.StatusForbidden, protocol.CodeLicenceRefunded)
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v4, BaseVersionID: &v2}), http.StatusForbidden, protocol.CodeLicenceRefunded)
	otherKey := testKey
	otherKey.Slot = "other"
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: otherKey, VersionID: v4}), http.StatusForbidden, protocol.CodeLicenceRefunded)
	if n := e.countRows(`SELECT count(*) FROM versions`); n != versions {
		t.Errorf("%d versions after the refusals, want %d", n, versions)
	}
	saves := e.saves(e.token)
	if len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v2 {
		t.Fatalf("saves after the refusals = %+v, want one Save at %s", saves, v2)
	}

	// Recovery.
	if r := e.download(e.token, v2); r.status != http.StatusOK {
		t.Errorf("GET /v1/blobs: status %d, body %s", r.status, r.body)
	}
	if r := e.do(http.MethodGet, "/v1/changes?since=0", e.token, nil); r.status != http.StatusOK {
		t.Errorf("GET /v1/changes: status %d, body %s", r.status, r.body)
	}
	if r := e.do(http.MethodGet, "/v1/saves/"+conflict.SaveID+"/versions", e.token, nil); r.status != http.StatusOK {
		t.Errorf("GET history: status %d, body %s", r.status, r.body)
	}
	res := decode[protocol.ResolveResponse](t, e.resolve(tokenB, conflict.ConflictID, protocol.ResolveRequest{VersionID: v3, BaseVersionID: &v2}), http.StatusOK)
	if res.Head != v3 {
		t.Errorf("resolution head %s, want %s", res.Head, v3)
	}
	restored := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, BaseVersionID: &v3}), http.StatusOK)
	if restored.Head != v1 || restored.SaveID != conflict.SaveID {
		t.Errorf("restoration = %+v, want head %s on %s", restored, v1, conflict.SaveID)
	}
	if saves := e.saves(e.token); len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v1 {
		t.Errorf("saves after the restoration = %+v", saves)
	}
}

// E07-REQ-37, E07-REQ-38: the three oldest active Devices hold the seats,
// a web session does not count; the fourth Device has no seat nor right to
// upload, its uploads and commits answer 403 licence_device_limit while it
// still recovers everything; once one of the three is removed, its next
// token carries the seat and it uploads again.
func TestAPIFourthDeviceHasNoSeat(t *testing.T) {
	e := newLicenceEnv(t)
	ctx := context.Background()
	tokens := []string{e.token}
	devices := []string{e.device}
	for range 3 {
		tok, _, dev := e.enroll(e.player)
		tokens = append(tokens, tok)
		devices = append(devices, dev)
	}
	// Enrolled a minute apart, in this order.
	enrolled := time.Now().Add(-time.Hour)
	for i, dev := range devices {
		if _, err := e.pool.Exec(ctx, `UPDATE devices SET created_at = $2 WHERE id = $1`, dev, enrolled.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	_, webDigest := api.NewDeviceToken()
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO devices (id, player_id, name, token_sha256, created_at, type)
		VALUES ($1, $2, 'Browser', $3, now() - interval '2 hours', 'web')`,
		uuid.Must(uuid.NewV7()).String(), e.player, webDigest[:]); err != nil {
		t.Fatalf("insert a web session: %v", err)
	}

	for i, tok := range tokens[:3] {
		if c := e.licence(tok).Licence; !c.Rights.DeviceSeat || c.Rights.UploadUntil == nil {
			t.Errorf("device %d: rights %+v, want a seat and the right to upload", i+1, c.Rights)
		}
	}
	fourth := e.licence(tokens[3]).Licence
	if fourth.Rights.DeviceSeat || fourth.Rights.UploadUntil != nil || fourth.DeviceID != devices[3] {
		t.Errorf("fourth device: claims %+v, want no seat and no upload_until", fourth)
	}
	if cause := licence.Decide(fourth, devices[3], e.player, time.Now()); cause != protocol.CodeLicenceDeviceLimit {
		t.Errorf("fourth device: decision %q, want %s", cause, protocol.CodeLicenceDeviceLimit)
	}

	v1 := e.pushVersion(e.token, "one", nil)
	v2, arc2 := e.upload(e.token, "two")
	problem(t, e.putBlob(tokens[3], v2, arc2), http.StatusForbidden, protocol.CodeLicenceDeviceLimit)
	v9, arc9 := archive(t, map[string]string{"save.bin": "nine"})
	problem(t, e.putBlob(tokens[3], v9, arc9), http.StatusForbidden, protocol.CodeLicenceDeviceLimit)
	e.nothingWritten(v9)
	problem(t, e.commit(tokens[3], protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1}), http.StatusForbidden, protocol.CodeLicenceDeviceLimit)
	if saves := e.saves(tokens[3]); len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != v1 {
		t.Errorf("the fourth device recovers %+v, want one Save at %s", saves, v1)
	}
	if r := e.download(tokens[3], v1); r.status != http.StatusOK {
		t.Errorf("the fourth device downloads with status %d", r.status)
	}

	if _, err := e.st.RemoveDevice(ctx, e.player, devices[1], e.device); err != nil {
		t.Fatalf("remove the second device: %v", err)
	}
	if c := e.licence(tokens[3]).Licence; !c.Rights.DeviceSeat || c.Rights.UploadUntil == nil {
		t.Errorf("after a removal the fourth device has rights %+v, want a seat", c.Rights)
	}
	decode[protocol.CommitResponse](t, e.commit(tokens[3], protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &v1}), http.StatusOK)
	if r := e.putBlob(tokens[3], v9, arc9); r.status != http.StatusCreated {
		t.Errorf("after a removal the fourth device uploads with status %d, body %s", r.status, r.body)
	}
}

// E07-REQ-40: the hosted option bought for 365 days appears in the next
// token as the Service time plus 365 days; removed, it is null.
func TestAPIHostingInToken(t *testing.T) {
	e := newLicenceEnv(t)
	days := 365
	before := time.Now()
	lic := setLicence(t, e.st, e.player, store.LicenceChange{HostingDays: &days})
	if lic.HostingEndsAt == nil {
		t.Fatal("SetLicence records no end of hosting")
	}
	c := e.licence(e.token).Licence
	if c.Rights.HostingUntil == nil || *c.Rights.HostingUntil != licence.FormatTime(*lic.HostingEndsAt) {
		t.Fatalf("hosting_until %v, want %s", c.Rights.HostingUntil, licence.FormatTime(*lic.HostingEndsAt))
	}
	hosting := parseTokenTime(t, "hosting_until", *c.Rights.HostingUntil)
	if want := before.UTC().AddDate(0, 0, days).Truncate(time.Second); hosting.Before(want) || hosting.After(want.Add(time.Minute)) {
		t.Errorf("hosting_until %s, want about %s", *c.Rights.HostingUntil, want.UTC())
	}

	none := 0
	setLicence(t, e.st, e.player, store.LicenceChange{HostingDays: &none})
	if c := e.licence(e.token).Licence; c.Rights.HostingUntil != nil {
		t.Errorf("hosting_until %s after the option was removed, want null", *c.Rights.HostingUntil)
	}
}

// E07-REQ-20, E07-REQ-21, INV-15: 14 days after its start by the Service
// clock the trial ends; the token says trial_ended without the right to
// upload, uploads and new commits answer 403 licence_trial_ended, recovery
// still works.
func TestAPITrialEndedRefusesUpload(t *testing.T) {
	e := newLicenceEnv(t)
	ctx := context.Background()
	v1 := e.pushVersion(e.token, "one", nil)
	head := e.pushVersion(e.token, "one, later", &v1)
	v2, arc2 := e.upload(e.token, "two")

	if _, err := e.pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '15 days' WHERE id = $1`, e.player); err != nil {
		t.Fatal(err)
	}
	c := e.licence(e.token).Licence
	if c.LicenceState != protocol.LicenceTrialEnded || c.Rights.UploadUntil != nil || !c.Rights.DeviceSeat {
		t.Errorf("claims %+v, want trial_ended with a seat and no upload_until", c)
	}
	if cause := licence.Decide(c, e.device, e.player, time.Now()); cause != protocol.CodeLicenceTrialEnded {
		t.Errorf("decision %q, want %s", cause, protocol.CodeLicenceTrialEnded)
	}
	var state string
	var changed *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT licence_state, licence_changed_at FROM players WHERE id = $1`, e.player).Scan(&state, &changed); err != nil {
		t.Fatal(err)
	}
	if state != protocol.LicenceTrialEnded || changed == nil {
		t.Errorf("recorded licence %s changed at %v, want trial_ended with its time of change", state, changed)
	}

	v3, arc3 := archive(t, map[string]string{"save.bin": "three"})
	problem(t, e.putBlob(e.token, v3, arc3), http.StatusForbidden, protocol.CodeLicenceTrialEnded)
	e.nothingWritten(v3)
	problem(t, e.putBlob(e.token, v2, arc2), http.StatusForbidden, protocol.CodeLicenceTrialEnded)
	problem(t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v2, BaseVersionID: &head}), http.StatusForbidden, protocol.CodeLicenceTrialEnded)
	if saves := e.saves(e.token); len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != head {
		t.Errorf("saves after the refusals = %+v, want one Save at %s", saves, head)
	}
	if r := e.download(e.token, v1); r.status != http.StatusOK {
		t.Errorf("GET /v1/blobs: status %d", r.status)
	}
	// The restoration of a kept Version is still accepted.
	restored := decode[protocol.CommitResponse](t, e.commit(e.token, protocol.CommitRequest{Key: testKey, VersionID: v1, BaseVersionID: &head}), http.StatusOK)
	if restored.Head != v1 {
		t.Errorf("restoration head %s, want %s", restored.Head, v1)
	}
}
