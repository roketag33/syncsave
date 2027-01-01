package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// handleDevice answers GET /v1/device: the Device of the token.
func (s *server) handleDevice(w http.ResponseWriter, _ *http.Request, dev store.Device) {
	writeJSON(w, http.StatusOK, protocol.DeviceInfo{DeviceID: dev.ID, PlayerID: dev.PlayerID, Name: dev.Name})
}

// handleSaves answers GET /v1/saves: the Saves of the Player.
func (s *server) handleSaves(w http.ResponseWriter, r *http.Request, dev store.Device) {
	saves, err := s.store.Saves(r.Context(), dev.PlayerID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.SavesResponse{Saves: saves})
}

// handleCommit answers POST /v1/commits (AD-06): 200 with the new Head, or
// 409 head_changed with the current Head and the open Conflict.
func (s *server) handleCommit(w http.ResponseWriter, r *http.Request, dev store.Device) {
	var req protocol.CommitRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON commit request") {
		return
	}
	if err := req.Key.Validate(); err != nil {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "key: "+err.Error())
		return
	}
	if !protocol.ValidVersionID(req.VersionID) || (req.BaseVersionID != nil && !protocol.ValidVersionID(*req.BaseVersionID)) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidVersionID, "version ids are sha256:<64 lower-case hex>")
		return
	}
	if req.SessionDurationMS != nil && *req.SessionDurationMS < 0 {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "session_duration_ms must not be negative")
		return
	}
	if req.ConflictID != nil {
		if _, err := uuid.Parse(*req.ConflictID); err != nil || len(*req.ConflictID) != 36 {
			s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "conflict_id must be a UUID")
			return
		}
	}
	// INV-15: without the right to upload, only a Version the Save already
	// keeps may become the Head again (a restoration).
	denyNew, ok := s.uploadDenial(w, r, dev)
	if !ok {
		return
	}
	// An archive written to the storage of the Player is recorded here,
	// unless the licence refuses new Versions: a refused commit records
	// nothing (follow-up review of story 8.1). Store.Commit stays the only
	// way to write a Head (AD-06).
	// A blob written to another storage than the one kept now is refused
	// before anything is recorded (story 8.4); under a licence refusal the
	// blob is not recorded, and the refusal is answered instead.
	if req.Blob != nil && denyNew == "" && !s.checkBlobStorage(w, r, dev, req.Blob) {
		return
	}
	if req.Blob != nil && denyNew == "" && !s.recordPlayerBlob(w, r, dev, req.VersionID, req.Blob) {
		return
	}
	res, err := s.store.Commit(r.Context(), store.CommitInput{
		PlayerID:          dev.PlayerID,
		DeviceID:          dev.ID,
		Key:               req.Key,
		VersionID:         req.VersionID,
		BaseVersionID:     req.BaseVersionID,
		SessionDurationMS: req.SessionDurationMS,
		ConflictID:        req.ConflictID,
		DenyNew:           denyNew,
	})
	var changed *store.HeadChangedError
	var denied *store.UploadDeniedError
	switch {
	case errors.As(err, &denied):
		s.licenceRefusal(w, r, denied.Code)
		return
	case errors.As(err, &changed):
		head := changed.Head
		s.writeProblem(w, r, protocol.Problem{
			Status:           http.StatusConflict,
			Code:             protocol.CodeHeadChanged,
			Detail:           "the head is not the expected base; both versions are kept in an open conflict",
			Head:             &head,
			SaveID:           changed.SaveID,
			ConflictID:       changed.ConflictID,
			ConflictVersions: changed.ConflictVersions,
		})
		return
	case errors.Is(err, store.ErrBlobMissing) && denyNew != "":
		// A Version the Service has no archive of is new: the licence
		// refuses it, whether its archive was not uploaded or, declared in
		// the storage of the Player, not recorded (follow-up review of
		// story 8.1). The Daemon tells this refusal from a missing archive.
		s.licenceRefusal(w, r, denyNew)
		return
	case errors.Is(err, store.ErrBlobMissing):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeBlobMissing, "upload the archive of this version first")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.CommitResponse{SaveID: res.SaveID, Head: res.Head, HeadInfo: res.HeadInfo})
}

// decodeJSON reads one JSON object of at most maxJSONBytes into v. Unknown
// fields are ignored; data after the object is refused. On failure it
// answers 413 request_too_large or 400 invalid_request (with detail as the
// explanation of a malformed body) and returns false.
func (s *server) decodeJSON(w http.ResponseWriter, r *http.Request, v any, detail string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, "the request body is too large")
			return false
		}
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, detail)
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "unexpected data after the JSON object")
		return false
	}
	return true
}

// validUUID reports whether id is a UUID in its 36-character form.
func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	_, err := uuid.Parse(id)
	return err == nil
}

// handleGetBlob answers GET /v1/blobs/{version_id}: the archive of a
// Version of the Player, streamed as stored (AD-04). The Daemon checks it
// against its id before writing anything (E02-REQ-43). A Version whose
// archive is not recorded for this Player, or whose file is gone, answers
// 404 not_found: the archive of another Player is never served (E02-REQ-17).
func (s *server) handleGetBlob(w http.ResponseWriter, r *http.Request, dev store.Device) {
	id := r.PathValue("version_id")
	if !protocol.ValidVersionID(id) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidVersionID, "version ids are sha256:<64 lower-case hex>")
		return
	}
	rec, err := s.store.Blob(r.Context(), dev.PlayerID, id)
	if errors.Is(err, store.ErrBlobMissing) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeNotFound, "no archive of this version for this player")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if rec.Location == protocol.BlobLocationPlayer {
		s.problem(w, r, http.StatusConflict, protocol.CodeBlobInPlayerStorage, "the archive of this version is in the storage of the player")
		return
	}
	key, err := version.BlobKey(dev.PlayerID, id)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	body, err := s.blobs.Get(r.Context(), key)
	if errors.Is(err, blob.ErrNotFound) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeNotFound, "no archive of this version for this player")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer body.Close()
	extendDeadlines(w)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(rec.CompressedBytes, 10))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	// The status is sent: a failure now can only cut the body short, which
	// the Daemon detects by the length and by checking the archive.
	if n, err := io.CopyN(w, body, rec.CompressedBytes); err != nil {
		s.log.LogAttrs(r.Context(), slog.LevelWarn, "archive download cut short",
			slog.String("request_id", web.RequestID(r.Context())),
			slog.Int64("bytes", n),
			slog.Int64("compressed_bytes", rec.CompressedBytes),
			slog.String("error", errorWithoutPath(err)),
		)
	}
}

// handleChanges answers GET /v1/changes?since=<cursor> (AD-17): the Saves
// that changed after the cursor, or every Save when since is absent, 0, or
// beyond the cursor of the Service. since is a decimal integer of at most
// 63 bits, without sign; anything else answers 400 invalid_request.
func (s *server) handleChanges(w http.ResponseWriter, r *http.Request, dev store.Device) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "malformed query string")
		return
	}
	var since int64
	if values, ok := query["since"]; ok {
		n, ok := parseCursor(values)
		if !ok {
			s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "since must be an integer of 0 or more")
			return
		}
		since = n
	}
	changes, err := s.store.Changes(r.Context(), dev.PlayerID, since)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, changes)
}

// parseCursor reads the only value of since: decimal digits only (no sign,
// no space), within int64.
func parseCursor(values []string) (int64, bool) {
	if len(values) != 1 || values[0] == "" {
		return 0, false
	}
	for _, c := range []byte(values[0]) {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// handleResolve answers POST /v1/conflicts/{conflict_id}/resolution: the
// player chose one of the two Versions of an open Conflict (INV-5). The
// Conflict is closed, both Versions stay in the history (INV-4, INV-8) and
// the chosen one is the Head, unless the Head moved since the Daemon read
// it (409 head_changed, nothing changes).
func (s *server) handleResolve(w http.ResponseWriter, r *http.Request, dev store.Device) {
	conflictID := r.PathValue("conflict_id")
	if !validUUID(conflictID) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeConflictNotFound, "no such conflict")
		return
	}
	var req protocol.ResolveRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON resolution request") {
		return
	}
	if !protocol.ValidVersionID(req.VersionID) || (req.BaseVersionID != nil && !protocol.ValidVersionID(*req.BaseVersionID)) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidVersionID, "version ids are sha256:<64 lower-case hex>")
		return
	}
	res, err := s.store.Resolve(r.Context(), store.ResolveInput{
		PlayerID:      dev.PlayerID,
		DeviceID:      dev.ID,
		ConflictID:    conflictID,
		VersionID:     req.VersionID,
		BaseVersionID: req.BaseVersionID,
	})
	var changed *store.HeadChangedError
	switch {
	case errors.As(err, &changed):
		head := changed.Head
		s.writeProblem(w, r, protocol.Problem{
			Status:           http.StatusConflict,
			Code:             protocol.CodeHeadChanged,
			Detail:           "the head is not the expected base; the conflict stays open",
			Head:             &head,
			SaveID:           changed.SaveID,
			ConflictID:       changed.ConflictID,
			ConflictVersions: changed.ConflictVersions,
		})
		return
	case errors.Is(err, store.ErrConflictNotFound):
		s.problem(w, r, http.StatusNotFound, protocol.CodeConflictNotFound, "no such conflict")
		return
	case errors.Is(err, store.ErrConflictClosed):
		s.problem(w, r, http.StatusConflict, protocol.CodeConflictClosed, "the conflict is already resolved")
		return
	case errors.Is(err, store.ErrInvalidChoice):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeInvalidChoice, "choose one of the two versions of the conflict")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.ResolveResponse{SaveID: res.SaveID, ConflictID: res.ConflictID, Head: res.Head})
}

// handleHistory answers GET /v1/saves/{save_id}/versions: every Version
// the Service keeps for a Save of the Player (AD-04). A Save of another
// Player answers 404 not_found, like an unknown one.
func (s *server) handleHistory(w http.ResponseWriter, r *http.Request, dev store.Device) {
	saveID := r.PathValue("save_id")
	if !validUUID(saveID) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeNotFound, "no such save")
		return
	}
	history, err := s.store.History(r.Context(), dev.PlayerID, saveID)
	if errors.Is(err, store.ErrSaveNotFound) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeNotFound, "no such save")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

// errorWithoutPath returns the text of err without the file path that an
// *fs.PathError or *os.LinkError carries: logs never hold a path (arch-spine
// conventions, "Journaux").
func errorWithoutPath(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Op + ": " + pathErr.Err.Error()
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		return linkErr.Op + ": " + linkErr.Err.Error()
	}
	return err.Error()
}

// handlePutBlob answers PUT /v1/blobs/{version_id}: the archive is checked
// while it streams to the blob store, and committed only if it is exactly
// the Version it claims to be (INV-1, INV-2, E02-REQ-13, E02-REQ-15).
func (s *server) handlePutBlob(w http.ResponseWriter, r *http.Request, dev store.Device) {
	id := r.PathValue("version_id")
	if !protocol.ValidVersionID(id) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidVersionID, "version ids are sha256:<64 lower-case hex>")
		return
	}
	// INV-15: without the right to upload, refuse before reading the body.
	denied, ok := s.uploadDenial(w, r, dev)
	if !ok {
		return
	}
	if denied != "" {
		s.licenceRefusal(w, r, denied)
		return
	}
	// A Player with a storage of their own keeps every new archive there
	// (E08-REQ-17): refused before the body is read.
	switch connected, err := s.playerStorage(r.Context(), dev.PlayerID); {
	case err != nil:
		s.internalError(w, r, err)
		return
	case connected:
		s.problem(w, r, http.StatusConflict, protocol.CodePlayerStorageConnected, "this player keeps their archives in their own storage")
		return
	}
	if r.ContentLength > s.max {
		s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge, "the archive is larger than the limit")
		return
	}
	key, err := version.BlobKey(dev.PlayerID, id)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	extendDeadlines(w)
	body := http.MaxBytesReader(w, r.Body, s.max)

	// Already stored for this Player: answer without storing it again. The
	// body is read anyway so that the client receives the answer cleanly.
	rec, err := s.store.Blob(r.Context(), dev.PlayerID, id)
	switch {
	case err == nil:
		_, statErr := s.blobs.Stat(r.Context(), key)
		if statErr == nil {
			if _, err := io.Copy(io.Discard, body); err != nil {
				s.uploadError(w, r, &bodyError{err})
				return
			}
			writeJSON(w, http.StatusOK, protocol.BlobInfo{VersionID: id, CompressedBytes: rec.CompressedBytes, SizeBytes: rec.SizeBytes, FileCount: rec.FileCount})
			return
		}
		if !errors.Is(statErr, blob.ErrNotFound) {
			s.internalError(w, r, statErr)
			return
		}
	case !errors.Is(err, store.ErrBlobMissing):
		s.internalError(w, r, err)
		return
	}

	release, ok := s.acquireUpload(r.Context())
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(uploadQueueWait/time.Second)))
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeTooManyUploads, "too many archives are being checked; retry later")
		return
	}
	info, n, err := func() (version.Info, int64, error) {
		defer release() // the database write below needs no slot
		return s.storeVerified(r.Context(), key, id, body)
	}()
	if err != nil {
		s.uploadError(w, r, err)
		return
	}
	created, err := s.store.RecordBlob(r.Context(), dev.PlayerID, store.BlobRecord{
		VersionID: id, CompressedBytes: n, SizeBytes: info.SizeBytes, FileCount: info.FileCount,
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, protocol.BlobInfo{VersionID: id, CompressedBytes: n, SizeBytes: info.SizeBytes, FileCount: info.FileCount})
}

// acquireUpload takes one of the maxConcurrentUploads slots for checking
// and storing an archive. It waits while ctx lasts, at most
// uploadQueueWait, and reports false when no slot came free.
func (s *server) acquireUpload(ctx context.Context) (release func(), ok bool) {
	release = func() { <-s.uploads }
	select {
	case s.uploads <- struct{}{}:
		return release, true
	default:
	}
	timer := time.NewTimer(uploadQueueWait)
	defer timer.Stop()
	select {
	case s.uploads <- struct{}{}:
		return release, true
	case <-ctx.Done():
	case <-timer.C:
	}
	return nil, false
}

// extendDeadlines gives an upload more time than the server timeouts.
func extendDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(uploadTimeout)
	_ = rc.SetReadDeadline(deadline)  // not supported by every writer (tests)
	_ = rc.SetWriteDeadline(deadline) // idem
}

func (s *server) uploadError(w http.ResponseWriter, r *http.Request, err error) {
	var maxErr *http.MaxBytesError
	var bodyErr *bodyError
	switch {
	case errors.As(err, &maxErr), errors.Is(err, version.ErrTooLarge):
		s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge, "the version is larger than the limit")
	case errors.Is(err, version.ErrForbidden):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeForbiddenFile, err.Error())
	case errors.Is(err, version.ErrEmpty):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeEmptyVersion, "a version holds at least one file")
	case errors.Is(err, version.ErrNotPortable):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeNonPortablePath, err.Error())
	case errors.Is(err, version.ErrMismatch):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeVersionMismatch, err.Error())
	case errors.Is(err, version.ErrInvalidID):
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidVersionID, "")
	case errors.As(err, &bodyErr):
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "the upload was interrupted")
	default:
		s.internalError(w, r, err)
	}
}

type verdict struct {
	info version.Info
	err  error
}

var errUploadEnded = errors.New("upload ended")

// storeVerified streams body into the blob store while VerifyArchive reads
// the same bytes through a pipe. At the end of the body the reader waits
// for the verdict and returns its error instead of io.EOF, so the store
// commits nothing unless the archive is valid.
func (s *server) storeVerified(ctx context.Context, key, id string, body io.Reader) (version.Info, int64, error) {
	pr, pw := io.Pipe()
	done := make(chan verdict, 1)
	go func() {
		info, err := version.VerifyArchive(pr, id, s.max)
		if err != nil {
			_ = pr.CloseWithError(err)
		} else {
			_, _ = io.Copy(io.Discard, pr)
		}
		done <- verdict{info: info, err: err}
	}()
	vr := &verifyingReader{body: body, pw: pw, done: done}
	n, err := s.blobs.Put(ctx, key, vr)
	_ = pw.CloseWithError(errUploadEnded) // unblocks the verifier if Put stopped early
	v := vr.wait()
	if err != nil {
		return version.Info{}, 0, err
	}
	if v.err != nil {
		return version.Info{}, 0, v.err
	}
	return v.info, n, nil
}

// bodyError marks a failure to read the request body.
type bodyError struct{ err error }

func (e *bodyError) Error() string { return "read request body: " + e.err.Error() }
func (e *bodyError) Unwrap() error { return e.err }

type verifyingReader struct {
	body io.Reader
	pw   *io.PipeWriter
	done <-chan verdict
	got  bool
	v    verdict
}

func (vr *verifyingReader) wait() verdict {
	if !vr.got {
		vr.v = <-vr.done
		vr.got = true
	}
	return vr.v
}

func (vr *verifyingReader) Read(p []byte) (int, error) {
	n, err := vr.body.Read(p)
	if n > 0 {
		if _, werr := vr.pw.Write(p[:n]); werr != nil {
			// The verifier stopped early: the archive is invalid.
			if v := vr.wait(); v.err != nil {
				return 0, v.err
			}
			return 0, werr
		}
	}
	switch {
	case errors.Is(err, io.EOF):
		_ = vr.pw.Close()
		if v := vr.wait(); v.err != nil {
			return 0, v.err
		}
		return n, io.EOF
	case err != nil:
		_ = vr.pw.CloseWithError(err)
		return n, &bodyError{err: err}
	}
	return n, nil
}
