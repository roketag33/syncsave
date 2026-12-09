//go:build nextcloud

// Tests against a real Nextcloud, run by the nextcloud job of the CI:
//
//	go test -count=1 -tags nextcloud -run Nextcloud ./internal/client/blobtargets/webdav/
//
// SYNCSAVE_NEXTCLOUD_URL is the address of the server (such as
// http://localhost:8081), SYNCSAVE_NEXTCLOUD_USER and
// SYNCSAVE_NEXTCLOUD_PASSWORD its test account.
package webdav_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/blob/blobtest"
)

type nextcloud struct {
	origin, user, password string
}

func nextcloudEnv(t *testing.T) nextcloud {
	t.Helper()
	nc := nextcloud{
		origin:   strings.TrimRight(os.Getenv("SYNCSAVE_NEXTCLOUD_URL"), "/"),
		user:     os.Getenv("SYNCSAVE_NEXTCLOUD_USER"),
		password: os.Getenv("SYNCSAVE_NEXTCLOUD_PASSWORD"),
	}
	if nc.origin == "" || nc.user == "" || nc.password == "" {
		t.Fatal("SYNCSAVE_NEXTCLOUD_URL, SYNCSAVE_NEXTCLOUD_USER and SYNCSAVE_NEXTCLOUD_PASSWORD must be set")
	}
	return nc
}

// request sends one raw WebDAV request with the account and checks its
// status; failures name neither the address nor the password.
func (nc nextcloud) request(t *testing.T, method, target string, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		t.Errorf("%s: invalid request", method)
		return
	}
	req.SetBasicAuth(nc.user, nc.password)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		t.Errorf("%s: %v", method, err)
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != want {
		t.Errorf("%s: Nextcloud answered %d, want %d", method, resp.StatusCode, want)
	}
}

// E08-REQ-24: the WebDAV client passes the suite of blob.Store against the
// pinned Nextcloud, each subtest in a fresh folder.
func TestNextcloudConformance(t *testing.T) {
	nc := nextcloudEnv(t)
	base := nc.origin + "/remote.php/dav/files/" + url.PathEscape(nc.user) + "/"
	blobtest.Run(t, func(t *testing.T) blob.Store {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		folder := base + "syncsave-ci-" + hex.EncodeToString(b) + "/"
		nc.request(t, "MKCOL", folder, http.StatusCreated)
		if t.Failed() {
			t.FailNow()
		}
		t.Cleanup(func() { nc.request(t, http.MethodDelete, folder, http.StatusNoContent) })
		st, err := webdav.New(webdav.Config{URL: folder, Username: nc.user, Password: nc.password})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return st
	})
}

// E08-REQ-04: the Login Flow v2 starts on the real server and its poll
// waits; the approval needs a browser, simulated by the fake of
// webdavtest.
func TestNextcloudLoginFlowPending(t *testing.T) {
	nc := nextcloudEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, err := webdav.StartLogin(ctx, nil, nc.origin)
	if err != nil {
		t.Fatalf("StartLogin = %v", err)
	}
	if l.URL == "" {
		t.Fatal("StartLogin gave no login address")
	}
	cred, done, err := l.Poll(ctx, nil)
	if err != nil || done || cred != (webdav.Credentials{}) {
		t.Fatalf("Poll before approval = done %v, %v; want false, nil", done, err)
	}
}
