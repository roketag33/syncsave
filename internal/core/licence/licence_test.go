package licence_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func strp(s string) *string { return &s }

var issued = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func trialClaims() protocol.LicenceClaims {
	return protocol.LicenceClaims{
		PlayerID:     "player-1",
		DeviceID:     "device-1",
		LicenceState: protocol.LicenceTrial,
		IssuedAt:     licence.FormatTime(issued),
		ExpiresAt:    licence.FormatTime(issued.Add(licence.Validity)),
		Rights: protocol.LicenceRights{
			UploadUntil: strp(licence.FormatTime(issued.Add(14 * 24 * time.Hour))),
			DeviceSeat:  true,
		},
	}
}

func sign(t *testing.T, c protocol.LicenceClaims, priv ed25519.PrivateKey) string {
	t.Helper()
	token, _, err := licence.Sign(c, priv)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func wantInvalid(t *testing.T, name string, err error) {
	t.Helper()
	if got := licence.CodeOf(err); got != protocol.CodeLicenceInvalid {
		t.Errorf("%s: code %q (%v), want licence_invalid", name, got, err)
	}
}

// parts splits a token into its decoded payload and signature.
func parts(t *testing.T, token string) ([]byte, []byte) {
	t.Helper()
	rest := strings.TrimPrefix(token, licence.TokenPrefix)
	p := strings.Split(rest, ".")
	if len(p) != 2 {
		t.Fatalf("token %q has %d parts", token, len(p))
	}
	payload, err := base64.RawURLEncoding.DecodeString(p[0])
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(p[1])
	if err != nil {
		t.Fatal(err)
	}
	return payload, sig
}

func join(payload, sig []byte) string {
	return licence.TokenPrefix + base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// E07-REQ-23, E07-REQ-24: a signed token verifies with its public key and
// gives back its claims, format and key id set by Sign.
func TestSignVerifyRoundTrip(t *testing.T) {
	pub, priv := newKey(t)
	token, signed, err := licence.Sign(trialClaims(), priv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, "sslt1.") || len(token) > licence.MaxTokenBytes {
		t.Errorf("token %q", token)
	}
	if signed.Format != protocol.LicenceTokenFormat || signed.KeyID != licence.KeyID(pub) {
		t.Errorf("signed claims: format %q, key_id %q", signed.Format, signed.KeyID)
	}
	got, err := licence.Verify(token, licence.NewKeySet(pub))
	if err != nil {
		t.Fatal(err)
	}
	if got.PlayerID != "player-1" || got.DeviceID != "device-1" || got.LicenceState != protocol.LicenceTrial ||
		got.IssuedAt != "2026-12-01T10:00:00Z" || got.ExpiresAt != "2026-12-31T10:00:00Z" ||
		got.Rights.UploadUntil == nil || *got.Rights.UploadUntil != "2026-12-15T10:00:00Z" ||
		!got.Rights.DeviceSeat || got.Rights.HostingUntil != nil || got.KeyID != licence.KeyID(pub) {
		t.Errorf("verified claims = %+v", got)
	}
	// The payload is the JSON of the claims, in the order of the contract.
	payload, _ := parts(t, token)
	want, _ := json.Marshal(signed)
	if !bytes.Equal(payload, want) {
		t.Errorf("payload = %s, want %s", payload, want)
	}
	// Among several trusted keys, the one that signed is found.
	other, _ := newKey(t)
	if _, err := licence.Verify(token, licence.NewKeySet(other, pub)); err != nil {
		t.Errorf("verify among two keys: %v", err)
	}
}

// E07-REQ-26: a payload changed after signature is refused.
func TestVerifyRefusesTamperedPayload(t *testing.T) {
	pub, priv := newKey(t)
	token := sign(t, trialClaims(), priv)
	payload, sig := parts(t, token)
	changed := bytes.Replace(payload, []byte(`"licence_state":"trial"`), []byte(`"licence_state":"activ"`), 1)
	if bytes.Equal(changed, payload) {
		t.Fatal("the payload holds no trial state")
	}
	_, err := licence.Verify(join(changed, sig), licence.NewKeySet(pub))
	wantInvalid(t, "changed state", err)
	flipped := bytes.Clone(payload)
	flipped[len(flipped)/2] ^= 0x01
	_, err = licence.Verify(join(flipped, sig), licence.NewKeySet(pub))
	wantInvalid(t, "flipped byte", err)
}

// E07-REQ-26: a signature changed by one bit is refused.
func TestVerifyRefusesTamperedSignature(t *testing.T) {
	pub, priv := newKey(t)
	payload, sig := parts(t, sign(t, trialClaims(), priv))
	for _, i := range []int{0, 31, 63} {
		bad := bytes.Clone(sig)
		bad[i] ^= 0x80
		_, err := licence.Verify(join(payload, bad), licence.NewKeySet(pub))
		wantInvalid(t, "signature byte", err)
	}
}

// A token signed by a key that is not trusted, or checked against no key at
// all, is refused; a token whose claims name another key too.
func TestVerifyRefusesUnknownKey(t *testing.T) {
	_, priv := newKey(t)
	other, _ := newKey(t)
	token := sign(t, trialClaims(), priv)
	_, err := licence.Verify(token, licence.NewKeySet(other))
	wantInvalid(t, "untrusted key", err)
	_, err = licence.Verify(token, licence.NewKeySet())
	wantInvalid(t, "empty set", err)
	_, err = licence.Verify(token, nil)
	wantInvalid(t, "nil set", err)

	// Claims that name the key id of another trusted key.
	pub, priv := newKey(t)
	c := trialClaims()
	c.Format = protocol.LicenceTokenFormat
	c.KeyID = licence.KeyID(other)
	payload, _ := json.Marshal(c)
	forged, err := licence.SignBytes(payload, priv)
	if err != nil {
		t.Fatal(err)
	}
	_, err = licence.Verify(forged, licence.NewKeySet(pub, other))
	wantInvalid(t, "key id of another key", err)
}

// A well signed payload of another format, with an unknown field, an
// unknown state, unreadable times or an end of validity before the issue is
// refused; so are malformed tokens.
func TestVerifyRefusesOtherFormat(t *testing.T) {
	pub, priv := newKey(t)
	keys := licence.NewKeySet(pub)
	signRaw := func(edit func(m map[string]any)) string {
		c := trialClaims()
		c.Format = protocol.LicenceTokenFormat
		c.KeyID = licence.KeyID(pub)
		b, _ := json.Marshal(c)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		edit(m)
		b, _ = json.Marshal(m)
		token, err := licence.SignBytes(b, priv)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	refused := map[string]func(map[string]any){
		"other format":       func(m map[string]any) { m["format"] = "syncsave-licence-token-v2" },
		"unknown field":      func(m map[string]any) { m["lifetime"] = true },
		"unknown state":      func(m map[string]any) { m["licence_state"] = "lifetime" },
		"no device":          func(m map[string]any) { m["device_id"] = "" },
		"time with offset":   func(m map[string]any) { m["issued_at"] = "2026-12-01T11:00:00+01:00" },
		"time with fraction": func(m map[string]any) { m["issued_at"] = "2026-12-01T10:00:00.5Z" },
		"unreadable time":    func(m map[string]any) { m["expires_at"] = "tomorrow" },
		"expires at issue":   func(m map[string]any) { m["expires_at"] = m["issued_at"] },
		"bad upload_until": func(m map[string]any) {
			m["rights"].(map[string]any)["upload_until"] = "soon"
		},
	}
	for name, edit := range refused {
		_, err := licence.Verify(signRaw(edit), keys)
		wantInvalid(t, name, err)
	}
	token := sign(t, trialClaims(), priv)
	payload, sig := parts(t, token)
	malformed := map[string]string{
		"empty":          "",
		"no prefix":      strings.TrimPrefix(token, "sslt1."),
		"other prefix":   "sslt2." + strings.TrimPrefix(token, "sslt1."),
		"padding":        token + "=",
		"newline":        token[:20] + "\n" + token[20:],
		"three parts":    token + ".AAAA",
		"one part":       licence.TokenPrefix + base64.RawURLEncoding.EncodeToString(payload),
		"std base64":     licence.TokenPrefix + base64.RawStdEncoding.EncodeToString(append([]byte{0xfb, 0xff}, payload...)) + "." + base64.RawURLEncoding.EncodeToString(sig),
		"short sig":      licence.TokenPrefix + base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig[:63]),
		"empty payload":  licence.TokenPrefix + "." + base64.RawURLEncoding.EncodeToString(sig),
		"not json":       mustSignBytes(t, []byte("not json"), priv),
		"json array":     mustSignBytes(t, []byte(`[1]`), priv),
		"trailing data":  mustSignBytes(t, append(bytes.Clone(payload), []byte(` {}`)...), priv),
		"loose last bit": licence.TokenPrefix + "QR." + base64.RawURLEncoding.EncodeToString(sig),
	}
	for name, tok := range malformed {
		_, err := licence.Verify(tok, keys)
		wantInvalid(t, name, err)
	}
}

func mustSignBytes(t *testing.T, payload []byte, priv ed25519.PrivateKey) string {
	t.Helper()
	token, err := licence.SignBytes(payload, priv)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// A token is at most 4 096 bytes: a larger one is refused before anything
// else, and Sign refuses to issue one.
func TestVerifyRefusesOversized(t *testing.T) {
	pub, priv := newKey(t)
	big := strings.Repeat("A", licence.MaxTokenBytes)
	_, err := licence.Verify(licence.TokenPrefix+big, licence.NewKeySet(pub))
	wantInvalid(t, "oversized", err)
	c := trialClaims()
	c.PlayerID = strings.Repeat("p", licence.MaxTokenBytes)
	if _, _, err := licence.Sign(c, priv); err == nil {
		t.Error("Sign issued a token larger than the limit")
	}
}

// E07-REQ-27: the bounded time is the latest of the system time, the build
// time and the last Service time seen; a console started in 1970 does not
// pull it back.
func TestBoundedNowTakesTheLatest(t *testing.T) {
	epoch := time.Unix(0, 0).UTC()
	build := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	service := time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	cases := []struct {
		name                   string
		system, build, service time.Time
		want                   time.Time
	}{
		{"system in 1970", epoch, build, service, service},
		{"system ahead", service.Add(time.Hour), build, service, service.Add(time.Hour)},
		{"build ahead", epoch, build, time.Time{}, build},
		{"nothing seen", epoch, time.Time{}, time.Time{}, epoch},
		{"service ahead of build", build, build.Add(-time.Hour), service, service},
	}
	for _, c := range cases {
		if got := licence.BoundedNow(c.system, c.build, c.service); !got.Equal(c.want) {
			t.Errorf("%s: BoundedNow = %v, want %v", c.name, got, c.want)
		}
	}
}

// E07-REQ-26, E07-REQ-30: each cause of a suspended upload, in the order of
// the contract.
func TestDecisionCauses(t *testing.T) {
	inTrial := issued.Add(24 * time.Hour)
	expires := issued.Add(licence.Validity)
	active := trialClaims()
	active.LicenceState = protocol.LicenceActive
	active.Rights.UploadUntil = strp(active.ExpiresAt)
	cases := []struct {
		name   string
		claims func() protocol.LicenceClaims
		device string
		player string
		now    time.Time
		want   string
	}{
		{"trial, may upload", trialClaims, "device-1", "player-1", inTrial, ""},
		{"active, may upload", func() protocol.LicenceClaims { return active }, "device-1", "player-1", expires.Add(-time.Second), ""},
		{"other device", trialClaims, "device-2", "player-1", inTrial, protocol.CodeLicenceInvalid},
		{"other player", trialClaims, "device-1", "player-2", inTrial, protocol.CodeLicenceInvalid},
		{"at the end of validity", trialClaims, "device-1", "player-1", expires, protocol.CodeLicenceExpired},
		{"31 days later", func() protocol.LicenceClaims { return active }, "device-1", "player-1", expires.Add(31 * 24 * time.Hour), protocol.CodeLicenceExpired},
		{"no seat", func() protocol.LicenceClaims {
			c := active
			c.Rights.DeviceSeat = false
			c.Rights.UploadUntil = nil
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceDeviceLimit},
		// Follow-up review of 7.2: the bounded time judges expires_at only;
		// a past upload_until is left to the Service (its 403 suspends).
		{"past upload_until, left to the Service", trialClaims, "device-1", "player-1", issued.Add(14 * 24 * time.Hour), ""},
		{"past upload_until, active, left to the Service", func() protocol.LicenceClaims {
			c := active
			c.Rights.UploadUntil = strp(licence.FormatTime(inTrial))
			return c
		}, "device-1", "player-1", inTrial.Add(48 * time.Hour), ""},
		{"trial without upload_until", func() protocol.LicenceClaims {
			c := trialClaims()
			c.Rights.UploadUntil = nil
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceTrialEnded},
		{"unreadable upload_until", func() protocol.LicenceClaims {
			c := trialClaims()
			c.Rights.UploadUntil = strp("soon")
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceInvalid},
		{"trial_ended", func() protocol.LicenceClaims {
			c := trialClaims()
			c.LicenceState = protocol.LicenceTrialEnded
			c.Rights.UploadUntil = nil
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceTrialEnded},
		{"refunded", func() protocol.LicenceClaims {
			c := trialClaims()
			c.LicenceState = protocol.LicenceRefunded
			c.Rights.UploadUntil = nil
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceRefunded},
		// The state comes before the seat, as in store.Entitlement.Denial.
		{"refunded without seat", func() protocol.LicenceClaims {
			c := trialClaims()
			c.LicenceState = protocol.LicenceRefunded
			c.Rights.UploadUntil = nil
			c.Rights.DeviceSeat = false
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceRefunded},
		{"trial_ended without seat", func() protocol.LicenceClaims {
			c := trialClaims()
			c.LicenceState = protocol.LicenceTrialEnded
			c.Rights.UploadUntil = nil
			c.Rights.DeviceSeat = false
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceTrialEnded},
		{"preordered without upload", func() protocol.LicenceClaims {
			c := trialClaims()
			c.LicenceState = protocol.LicencePreordered
			c.Rights.UploadUntil = nil
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceNoUpload},
		{"unreadable expires_at", func() protocol.LicenceClaims {
			c := trialClaims()
			c.ExpiresAt = "later"
			return c
		}, "device-1", "player-1", inTrial, protocol.CodeLicenceInvalid},
	}
	for _, c := range cases {
		if got := licence.Decide(c.claims(), c.device, c.player, c.now); got != c.want {
			t.Errorf("%s: Decide = %q, want %q", c.name, got, c.want)
		}
	}
}

// The signing key round-trips through PKCS#8 PEM; another content is
// refused without quoting it.
func TestPrivateKeyRoundTrip(t *testing.T) {
	pub, priv := newKey(t)
	pemBytes, err := licence.MarshalPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pemBytes, []byte("-----BEGIN PRIVATE KEY-----")) {
		t.Errorf("PEM = %q", pemBytes[:30])
	}
	got, err := licence.LoadPrivateKey(pemBytes)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(priv) || !got.Public().(ed25519.PublicKey).Equal(pub) {
		t.Error("the loaded key differs")
	}
	bad := map[string][]byte{
		"empty":         nil,
		"not pem":       []byte("not a key"),
		"public key":    []byte("-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEA\n-----END PUBLIC KEY-----\n"),
		"garbage der":   []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"),
		"trailing data": append(bytes.Clone(pemBytes), []byte("more")...),
	}
	for name, data := range bad {
		_, err := licence.LoadPrivateKey(data)
		if err == nil {
			t.Errorf("%s: loaded", name)
			continue
		}
		if strings.Contains(err.Error(), "MCowBQ") || strings.Contains(err.Error(), "BEGIN") {
			t.Errorf("%s: the error quotes the key: %v", name, err)
		}
	}
	if _, err := licence.MarshalPrivateKey(ed25519.PrivateKey("short")); err == nil {
		t.Error("MarshalPrivateKey accepted a short key")
	}
}

// The binary embeds a valid list of trusted licence keys, empty until the
// key of production exists.
func TestEmbeddedKeysParse(t *testing.T) {
	keys, err := licence.EmbeddedKeys()
	if err != nil {
		t.Fatalf("keys.json: %v", err)
	}
	for _, id := range keys.IDs() {
		if len(id) != 16 {
			t.Errorf("embedded key id %q", id)
		}
	}
}

func TestParseKeys(t *testing.T) {
	pub, _ := newKey(t)
	b64 := base64.StdEncoding.EncodeToString(pub)
	encode := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	entry := func(id, key string) map[string]any {
		return map[string]any{"key_id": id, "public_key": key, "note": "test"}
	}
	good := encode(map[string]any{"format": licence.KeysFormat, "keys": []any{entry(licence.KeyID(pub), b64)}})
	keys, err := licence.ParseKeys(good)
	if err != nil || keys.Len() != 1 || keys.IDs()[0] != licence.KeyID(pub) {
		t.Fatalf("ParseKeys = %v, %v", keys.IDs(), err)
	}
	other, _ := newKey(t)
	bad := map[string][]byte{
		"wrong key id":     encode(map[string]any{"format": licence.KeysFormat, "keys": []any{entry(licence.KeyID(other), b64)}}),
		"short key":        encode(map[string]any{"format": licence.KeysFormat, "keys": []any{entry("0011223344556677", "c2hvcnQ=")}}),
		"listed twice":     encode(map[string]any{"format": licence.KeysFormat, "keys": []any{entry(licence.KeyID(pub), b64), entry(licence.KeyID(pub), b64)}}),
		"catalogue format": encode(map[string]any{"format": "syncsave-catalog-keys-v1", "keys": []any{}}),
		"unknown field":    encode(map[string]any{"format": licence.KeysFormat, "keys": []any{}, "private_key": "x"}),
		"not json":         []byte("keys"),
	}
	for name, data := range bad {
		if _, err := licence.ParseKeys(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	var none *licence.KeySet
	if none.Len() != 0 || len(none.IDs()) != 0 {
		t.Error("a nil key set must be empty")
	}
}

func TestParseTime(t *testing.T) {
	got, err := licence.ParseTime("2026-12-01T10:00:00Z")
	if err != nil || !got.Equal(issued) {
		t.Errorf("ParseTime = %v, %v", got, err)
	}
	for _, s := range []string{"", "2026-12-01", "2026-12-01T10:00:00.000Z", "2026-12-01T11:00:00+01:00", "2026-12-01t10:00:00z"} {
		if _, err := licence.ParseTime(s); err == nil {
			t.Errorf("ParseTime(%q) accepted", s)
		}
	}
}

// vectors is the JSON block of the contract.
type vectors struct {
	Seed   string `json:"seed"`
	KeyID  string `json:"key_id"`
	Tokens []struct {
		Name    string `json:"name"`
		Payload string `json:"payload"`
		Base    string `json:"base"`
		Alter   string `json:"alter"`
		Result  string `json:"result"`
		Token   string `json:"token"`
	} `json:"tokens"`
	Decisions []struct {
		Token    string `json:"token"`
		DeviceID string `json:"device_id"`
		PlayerID string `json:"player_id"`
		Now      string `json:"now"`
		Cause    string `json:"cause"`
	} `json:"decisions"`
}

const keyIDPlaceholder = "{key_id}"

// The vectors of contracts/licence/licence-token.md hold: each payload
// signed with the test seed gives the expected result, Ed25519 signs
// deterministically, Sign writes the payloads byte for byte, and the
// decisions match.
func TestContractVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "licence", "licence-token.md"))
	if err != nil {
		t.Fatal(err)
	}
	const open = "```json vectors\n"
	_, block, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), open)
	if !ok {
		t.Fatal("no ```json vectors block in the contract")
	}
	block, _, ok = strings.Cut(block, "\n```")
	if !ok {
		t.Fatal("the vectors block is not closed")
	}
	var v vectors
	dec := json.NewDecoder(strings.NewReader(block))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("vectors: %v", err)
	}
	seed, err := hex.DecodeString(v.Seed)
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatalf("seed %q", v.Seed)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	keyID := licence.KeyID(pub)
	t.Logf("vector key_id: %s", keyID)
	t.Logf("vector public_key: %s", base64.StdEncoding.EncodeToString(pub))
	if v.KeyID != keyIDPlaceholder && v.KeyID != keyID {
		t.Errorf("contract key_id %q, the seed gives %q", v.KeyID, keyID)
	}
	keys := licence.NewKeySet(pub)
	tokens := map[string]string{}
	claims := map[string]protocol.LicenceClaims{}
	for _, tv := range v.Tokens {
		var token string
		switch {
		case tv.Payload != "":
			payload := []byte(strings.ReplaceAll(tv.Payload, keyIDPlaceholder, keyID))
			token = mustSignBytes(t, payload, priv)
			if again := mustSignBytes(t, payload, priv); again != token {
				t.Errorf("%s: two signatures of the same payload differ", tv.Name)
			}
		case tv.Base != "":
			base, ok := tokens[tv.Base]
			if !ok {
				t.Fatalf("%s: unknown base %q", tv.Name, tv.Base)
			}
			payload, sig := parts(t, base)
			switch tv.Alter {
			case "payload":
				payload = bytes.Clone(payload)
				payload[len(payload)/2] ^= 0x01
				token = join(payload, sig)
			case "signature":
				sig = bytes.Clone(sig)
				sig[len(sig)/2] ^= 0x01
				token = join(payload, sig)
			case "prefix":
				token = "sslt2." + strings.TrimPrefix(base, licence.TokenPrefix)
			default:
				t.Fatalf("%s: unknown alteration %q", tv.Name, tv.Alter)
			}
		default:
			t.Fatalf("%s: neither payload nor base", tv.Name)
		}
		got, err := licence.Verify(token, keys)
		switch tv.Result {
		case "valid":
			if err != nil {
				t.Errorf("%s: %v", tv.Name, err)
				continue
			}
			t.Logf("vector %s: %s", tv.Name, token)
			tokens[tv.Name] = token
			claims[tv.Name] = got
			if tv.Token != "" && tv.Token != token {
				t.Errorf("%s: token differs from the contract:\n got  %s\n want %s", tv.Name, token, tv.Token)
			}
			// Sign writes the same bytes as the contract.
			c := got
			c.Format, c.KeyID = "", ""
			if again, _, err := licence.Sign(c, priv); err != nil || again != token {
				t.Errorf("%s: Sign gives %q (%v), want the vector token", tv.Name, again, err)
			}
		default:
			if code := licence.CodeOf(err); code != tv.Result {
				t.Errorf("%s: code %q (%v), want %q", tv.Name, code, err, tv.Result)
			}
		}
	}
	for _, d := range v.Decisions {
		c, ok := claims[d.Token]
		if !ok {
			t.Fatalf("decision on unknown token %q", d.Token)
		}
		now, err := licence.ParseTime(d.Now)
		if err != nil {
			t.Fatal(err)
		}
		if got := licence.Decide(c, d.DeviceID, d.PlayerID, now); got != d.Cause {
			t.Errorf("decision %s at %s for %s: %q, want %q", d.Token, d.Now, d.DeviceID, got, d.Cause)
		}
	}
}
