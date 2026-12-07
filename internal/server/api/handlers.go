package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/store"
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
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
	var req protocol.CommitRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, "the request body is too large")
			return
		}
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "the body must be a JSON commit request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "unexpected data after the JSON object")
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

	res, err := s.store.Commit(r.Context(), store.CommitInput{
		PlayerID:          dev.PlayerID,
		DeviceID:          dev.ID,
		Key:               req.Key,
		VersionID:         req.VersionID,
		BaseVersionID:     req.BaseVersionID,
		SessionDurationMS: req.SessionDurationMS,
		ConflictID:        req.ConflictID,
	})
	var changed *store.HeadChangedError
	switch {
	case errors.As(err, &changed):
		head := changed.Head
		s.writeProblem(w, r, protocol.Problem{
			Status:     http.StatusConflict,
			Code:       protocol.CodeHeadChanged,
			Detail:     "the head is not the expected base; both versions are kept in an open conflict",
			Head:       &head,
			SaveID:     changed.SaveID,
			ConflictID: changed.ConflictID,
		})
		return
	case errors.Is(err, store.ErrBlobMissing):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeBlobMissing, "upload the archive of this version first")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.CommitResponse{SaveID: res.SaveID, Head: res.Head})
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
