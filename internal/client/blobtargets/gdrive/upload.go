package gdrive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
)

// send writes the content of r to a new file named key in the folder
// SyncSave, by a resumable session: Google makes the file only once the
// last byte arrived, so an interrupted upload leaves no file. The size and
// the SHA-256 Google computed are compared with what was sent (E08-REQ-55).
func (s *Store) send(ctx context.Context, key string, r io.Reader) (*file, int64, error) {
	session, err := s.openSession(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	mine, sent, sum, err := s.sendContent(ctx, session, r)
	if err != nil {
		s.dropSession(ctx, session)
		return nil, 0, err
	}
	if mine.ID == "" {
		return nil, 0, fmt.Errorf("gdrive put: the answer names no file: %w", blobtargets.ErrUnavailable)
	}
	if n, err := mine.size(); err != nil || n != sent || !strings.EqualFold(mine.SHA256, sum) {
		_ = s.cleanupFile(ctx, mine.ID)
		return nil, 0, fmt.Errorf("gdrive put: the file kept differs from the content sent: %w", blobtargets.ErrTestFailed)
	}
	return mine, sent, nil
}

// openSession starts an upload session and returns its address. A folder
// SyncSave deleted meanwhile is made again, once.
func (s *Store) openSession(ctx context.Context, key string) (string, error) {
	for again := false; ; again = true {
		folder, err := s.folderID(ctx)
		if err != nil {
			return "", err
		}
		body, _ := json.Marshal(map[string]any{"name": key, "parents": []string{folder}})
		q := url.Values{"uploadType": {"resumable"}, "fields": {fileFields}}
		resp, err := s.do(ctx, "put", http.MethodPost, s.upload+"/files?"+q.Encode(), http.Header{
			"Content-Type":          {"application/json; charset=UTF-8"},
			"X-Upload-Content-Type": {"application/octet-stream"},
		}, body)
		if err != nil {
			return "", err
		}
		if resp.StatusCode == http.StatusNotFound && !again {
			drain(resp)
			s.setFolder("")
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return "", failure("put", resp)
		}
		drain(resp)
		return s.checkSession(resp.Header.Get("Location"))
	}
}

// checkSession accepts a session only at the address of the API: the token
// and the archive go nowhere else.
func (s *Store) checkSession(address string) (string, error) {
	u, err := url.Parse(address)
	base, berr := url.Parse(s.upload)
	if err != nil || berr != nil || address == "" || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil {
		return "", fmt.Errorf("gdrive put: the answer names no usable session: %w", blobtargets.ErrUnavailable)
	}
	return address, nil
}

// dropSession gives an unfinished session up, even when ctx is canceled;
// any failure is ignored: Google forgets it within a week, and no file
// exists.
func (s *Store) dropSession(ctx context.Context, session string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	token, err := s.token(ctx, "")
	if err != nil {
		return
	}
	if resp, err := s.once(ctx, "put", http.MethodDelete, session, nil, nil, token); err == nil {
		drain(resp)
	}
}

// sendContent sends r in chunks of chunkSize and returns the file Google
// made, the number of bytes and their SHA-256. One chunk is read ahead, so
// that the last request gives the whole size.
func (s *Store) sendContent(ctx context.Context, session string, r io.Reader) (*file, int64, string, error) {
	h := sha256.New()
	read := func(buf []byte) (int, bool, error) {
		n, err := io.ReadFull(r, buf)
		switch {
		case err == nil:
			return n, false, nil
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return n, true, nil
		}
		return n, false, fmt.Errorf("gdrive put: read the content: %w", err)
	}
	cur, next := make([]byte, s.chunkSize), make([]byte, s.chunkSize)
	n, last, err := read(cur)
	if err != nil {
		return nil, 0, "", err
	}
	var offset int64
	for {
		m := 0
		if !last {
			var end bool
			if m, end, err = read(next); err != nil {
				return nil, 0, "", err
			}
			if end && m == 0 {
				last = true
			}
			// end with bytes read: next is the last chunk, found by the
			// next read.
		}
		h.Write(cur[:n])
		made, err := s.sendChunk(ctx, session, cur[:n], offset, last)
		if err != nil {
			return nil, 0, "", err
		}
		offset += int64(n)
		if last {
			return made, offset, hex.EncodeToString(h.Sum(nil)), nil
		}
		cur, next, n = next, cur, m
		last = m < s.chunkSize
	}
}

// sendChunk sends chunk, which starts at offset, and returns the file when
// it is the last one. An interruption (a refused token, a rate limit, a 5xx
// or a broken connection) asks Google how much arrived and goes on from
// there, maxAttempts tries in all.
func (s *Store) sendChunk(ctx context.Context, session string, chunk []byte, offset int64, last bool) (*file, error) {
	end := offset + int64(len(chunk))
	total := "*"
	if last {
		total = strconv.FormatInt(end, 10)
	}
	from := offset
	query := false
	renewed := false
	token, err := s.token(ctx, "")
	if err != nil {
		return nil, tokenError("put", err)
	}
	for try := 1; ; {
		var body []byte
		crange := "bytes */" + total
		if !query {
			body = chunk[from-offset:]
			if len(body) > 0 {
				crange = fmt.Sprintf("bytes %d-%d/%s", from, end-1, total)
			}
		}
		if body == nil {
			body = []byte{}
		}
		resp, err := s.sendRange(ctx, session, body, crange, token)
		if err != nil {
			if ctx.Err() != nil || try >= maxAttempts {
				return nil, err
			}
			if err := s.pause(ctx, "put", try); err != nil {
				return nil, err
			}
			try++
			query = true
			continue
		}
		switch {
		case resp.StatusCode == http.StatusOK, resp.StatusCode == http.StatusCreated:
			if !last {
				drain(resp)
				return nil, fmt.Errorf("gdrive put: the upload ended too early: %w", blobtargets.ErrUnavailable)
			}
			var made file
			if err := decode("put", resp, &made); err != nil {
				return nil, err
			}
			return &made, nil
		case resp.StatusCode == http.StatusPermanentRedirect:
			// 308: Google holds the content up to the end of Range.
			got, ok := received(resp.Header.Get("Range"))
			drain(resp)
			if !ok || got < from || got > end {
				return nil, fmt.Errorf("gdrive put: the session lost a part of the content: %w", blobtargets.ErrUnavailable)
			}
			if got == end && !last {
				return nil, nil
			}
			if got == from && !query {
				// Nothing more was taken: do not turn round for ever.
				if try >= maxAttempts {
					return nil, fmt.Errorf("gdrive put: the session takes no more content: %w", blobtargets.ErrUnavailable)
				}
				if err := s.pause(ctx, "put", try); err != nil {
					return nil, err
				}
				try++
			}
			from, query = got, false
			continue
		case resp.StatusCode == http.StatusUnauthorized:
			drain(resp)
			if renewed {
				return nil, fmt.Errorf("gdrive put: storage answered 401: %w", blobtargets.ErrUnauthorized)
			}
			renewed = true
			if token, err = s.token(ctx, token); err != nil {
				return nil, tokenError("put", err)
			}
			query = true
			continue
		case resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusGone:
			// The session expired: the next try starts another one.
			drain(resp)
			return nil, fmt.Errorf("gdrive put: the session expired: %w", blobtargets.ErrUnavailable)
		}
		passing, perr := passingFailure("put", resp)
		if !passing {
			return nil, failure("put", resp)
		}
		if try >= maxAttempts {
			return nil, perr
		}
		if err := s.pause(ctx, "put", try); err != nil {
			return nil, err
		}
		try++
		query = true
	}
}

// sendRange sends one request of a session, its answer read whole within
// requestTimeout.
func (s *Store) sendRange(ctx context.Context, session string, body []byte, crange, token string) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	resp, err := s.once(ctx, "put", http.MethodPut, session, http.Header{"Content-Range": {crange}}, body, token)
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// cancelBody releases the time limit of a request once its answer is read.
type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// received is the number of bytes of a session Google holds, from the Range
// header of a 308 ("bytes=0-N"); no header means none.
func received(header string) (int64, bool) {
	if header == "" {
		return 0, true
	}
	end, ok := strings.CutPrefix(header, "bytes=0-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(end, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n + 1, true
}
