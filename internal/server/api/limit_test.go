package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/store"
)

// memoryStore is the part of the database the upload route needs, without
// Postgres: one Device, no archive recorded yet.
type memoryStore struct{}

const memoryPlayer = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

func (memoryStore) DeviceByToken(context.Context, []byte) (store.Device, error) {
	return store.Device{ID: "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a60", PlayerID: memoryPlayer, Name: "PC"}, nil
}

func (memoryStore) RecordBlob(context.Context, string, store.BlobRecord) (bool, error) {
	return true, nil
}

func (memoryStore) Blob(context.Context, string, string) (store.BlobRecord, error) {
	return store.BlobRecord{}, store.ErrBlobMissing
}

func (memoryStore) Commit(context.Context, store.CommitInput) (store.CommitResult, error) {
	return store.CommitResult{}, errors.New("not used")
}

func (memoryStore) Saves(context.Context, string) ([]protocol.SaveInfo, error) {
	return nil, errors.New("not used")
}

func (memoryStore) Resolve(context.Context, store.ResolveInput) (store.ResolveResult, error) {
	return store.ResolveResult{}, errors.New("not used")
}

func (memoryStore) Changes(context.Context, string, int64) (protocol.ChangesResponse, error) {
	return protocol.ChangesResponse{}, errors.New("not used")
}

func (memoryStore) History(context.Context, string, string) (protocol.HistoryResponse, error) {
	return protocol.HistoryResponse{}, errors.New("not used")
}

func (memoryStore) CreateAccount(context.Context, store.NewAccount) (store.Account, error) {
	return store.Account{}, errors.New("not used")
}

func (memoryStore) CreatePairing(context.Context, store.NewPairing) (store.Pairing, error) {
	return store.Pairing{}, errors.New("not used")
}

func (memoryStore) ApprovePairing(context.Context, []byte, store.Device, time.Duration) (store.PairingInfo, error) {
	return store.PairingInfo{}, errors.New("not used")
}

func (memoryStore) CollectPairing(context.Context, []byte, []byte) (store.Collected, error) {
	return store.Collected{}, errors.New("not used")
}

func (memoryStore) Devices(context.Context, string) ([]store.DeviceDetails, error) {
	return nil, errors.New("not used")
}

func (memoryStore) RenameDevice(context.Context, string, string, string) (store.DeviceDetails, error) {
	return store.DeviceDetails{}, errors.New("not used")
}

func (memoryStore) RemoveDevice(context.Context, string, string, string) (store.DeviceDetails, error) {
	return store.DeviceDetails{}, errors.New("not used")
}

// Entitlement grants the right to upload: the limits are tested here, not
// the licence.
func (memoryStore) Entitlement(context.Context, string, string) (store.Entitlement, error) {
	return store.Entitlement{State: protocol.LicenceActive, Seated: true, Now: time.Now()}, nil
}

// startedReader signals once that the upload route reads the body, which
// happens only after it took an upload slot.
type startedReader struct {
	r       io.Reader
	started chan<- struct{}
	sent    bool
}

func (s *startedReader) Read(p []byte) (int, error) {
	if !s.sent {
		s.sent = true
		s.started <- struct{}{}
	}
	return s.r.Read(p)
}

// At most 3 archives are checked and stored at once; a fourth upload waits
// while its request context lasts, then answers 503 too_many_uploads; the
// slots come back when the uploads end.
func TestConcurrentUploadsAreBounded(t *testing.T) {
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{Store: memoryStore{}, Blobs: blobs})
	if err != nil {
		t.Fatal(err)
	}
	token, _ := api.NewDeviceToken()
	put := func(ctx context.Context, id string, body io.Reader) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/v1/blobs/"+id, body).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	id := "sha256:" + strings.Repeat("a", 64)

	// Three uploads whose bodies never come hold the three slots.
	const slots = 3
	started := make(chan struct{}, slots)
	done := make(chan int, slots)
	var bodies []*io.PipeWriter
	for i := 0; i < slots; i++ {
		pr, pw := io.Pipe()
		bodies = append(bodies, pw)
		go func() { done <- put(context.Background(), id, &startedReader{r: pr, started: started}).Code }()
	}
	release := func() {
		for _, pw := range bodies {
			_ = pw.CloseWithError(errors.New("client gone"))
		}
	}
	defer release()
	for i := 0; i < slots; i++ {
		select {
		case <-started:
		case <-time.After(10 * time.Second):
			t.Fatal("the first uploads did not start")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	rec := put(ctx, id, strings.NewReader("x"))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Content-Type") != protocol.MediaTypeProblem {
		t.Fatalf("fourth upload: status %d, content type %q, body %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	var p protocol.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != protocol.CodeTooManyUploads || p.Status != http.StatusServiceUnavailable {
		t.Errorf("fourth upload: problem %+v, %v", p, err)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("fourth upload: no Retry-After")
	}

	release()
	for i := 0; i < slots; i++ {
		select {
		case code := <-done:
			if code != http.StatusBadRequest {
				t.Errorf("interrupted upload: status %d, want 400", code)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the interrupted uploads did not end")
		}
	}

	// The slots are free again.
	vid, valid := archive(t, map[string]string{"save.bin": "progress"})
	if rec := put(context.Background(), vid, bytes.NewReader(valid)); rec.Code != http.StatusCreated {
		t.Errorf("upload after the others ended: status %d, body %s", rec.Code, rec.Body.String())
	}
}
