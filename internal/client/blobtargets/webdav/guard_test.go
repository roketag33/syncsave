package webdav_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// fakeResolver answers the addresses of its table and counts its lookups.
type fakeResolver struct {
	ips   map[string][]string
	calls atomic.Int32
}

func (r *fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	r.calls.Add(1)
	list, ok := r.ips[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	var out []net.IPAddr
	for _, s := range list {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	return out, nil
}

// portOf is the port of the test server.
func portOf(t *testing.T, s *webdavtest.Server) string {
	t.Helper()
	u, err := url.Parse(s.Origin)
	if err != nil {
		t.Fatal(err)
	}
	return u.Port()
}

// tlsOf is the TLS configuration that trusts the test server.
func tlsOf(s *webdavtest.Server) *http.Transport {
	return s.Client().Transport.(*http.Transport)
}

func TestForbiddenIP(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"127.1.2.3", true},
		{"::1", true},
		{"10.0.0.5", true},
		{"172.16.0.1", true},
		{"192.168.1.10", true},
		{"fd00::1", true},
		{"169.254.169.254", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"::", true},
		{"224.0.0.1", true},
		{"ff02::1", true},
		{"::ffff:10.0.0.5", true},
		{"::ffff:127.0.0.1", true},
		{"93.184.216.34", false},
		{"2606:2800:220:1:248:1893:25c8:1946", false},
		// Follow-up review of story 8.3: special-purpose ranges that name
		// no public host, and IPv4 addresses embedded in IPv6.
		{"100.64.0.1", true},
		{"100.127.255.254", true},
		{"::ffff:100.64.0.1", true},
		{"100.63.255.255", false},
		{"100.128.0.0", false},
		{"0.1.2.3", true},
		{"192.0.0.8", true},
		{"198.18.0.1", true},
		{"198.19.255.255", true},
		{"198.20.0.0", false},
		{"240.0.0.1", true},
		{"255.255.255.255", true},
		{"fec0::1", true},
		{"100::1", true},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", true},
		{"64:ff9b:1::a00:5", true},
		{"64:ff9b::a00:5", true},
		{"64:ff9b::7f00:1", true},
		{"64:ff9b::5db8:d822", false},
		{"2002:a00:5::1", true},
		{"2002:a9fe:a9fe::1", true},
		{"2002:5db8:d822::1", false},
		{"::a00:5", true},
		{"::7f00:1", true},
		{"2001:db8::1", false},
	} {
		if got := webdav.ForbiddenIP(net.ParseIP(tc.ip)); got != tc.want {
			t.Errorf("ForbiddenIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
	if !webdav.ForbiddenIP(nil) {
		t.Error("ForbiddenIP(nil) = false, want true")
	}
}

// E08-REQ-31: a storage whose host resolves to a loopback, private or
// link-local address, or is such an IP itself, is refused before any
// connection, with ErrAddressForbidden and storage_address_forbidden; one
// forbidden address among several is enough. The error names neither the
// host nor the address. With AllowLoopback (tests only), the WebDAV test
// server on 127.0.0.1 is reached, and a private address is still refused.
func TestGuardedClientRefusesInternalAddresses(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	wd := webdavtest.New(t)
	port := portOf(t, wd)
	res := &fakeResolver{ips: map[string][]string{
		"example.com":          {"127.0.0.1"},
		"private.example":      {"10.0.0.5"},
		"metadata.example":     {"169.254.169.254"},
		"mixed.example":        {"93.184.216.34", "10.0.0.5"},
		"loopback-v6.example":  {"::1"},
		"mapped.example":       {"::ffff:192.168.0.1"},
		"unspecified.example":  {"0.0.0.0"},
		"link-local-6.example": {"fe80::1"},
		"cgnat.example":        {"100.64.0.1"},
		"nat64.example":        {"64:ff9b::a00:5"},
	}}
	tlsConf := tlsOf(wd).TLSClientConfig
	guarded := webdav.NewGuardedHTTPClient(webdav.GuardOptions{Resolver: res, TLSConfig: tlsConf})
	if tr := guarded.Transport.(*http.Transport); tr.Proxy != nil {
		t.Error("the guarded client follows a proxy of the environment")
	}
	if guarded.CheckRedirect == nil {
		t.Error("the guarded client follows redirects")
	}

	hosts := []string{"example.com", "private.example", "metadata.example", "mixed.example",
		"loopback-v6.example", "mapped.example", "unspecified.example", "link-local-6.example",
		"cgnat.example", "nat64.example",
		"127.0.0.1", "10.0.0.5", "169.254.169.254", "192.168.1.10", "[::1]", "[fd00::1]", "100.100.100.100"}
	for _, host := range hosts {
		base := "https://" + host + ":" + port + "/remote.php/dav/files/" + wd.User + "/"
		s, err := webdav.New(webdav.Config{URL: base, Username: wd.User, Password: wd.Password, HTTPClient: guarded})
		if err != nil {
			t.Fatalf("New for %s: %v", host, err)
		}
		_, err = s.Stat(ctx, key)
		if !errors.Is(err, webdav.ErrAddressForbidden) || webdav.Code(err) != webdav.CodeAddressForbidden {
			t.Errorf("%s: Stat = %v (code %q), want %s", host, err, webdav.Code(err), webdav.CodeAddressForbidden)
			continue
		}
		msg := err.Error()
		for _, leak := range []string{strings.Trim(host, "[]"), port, wd.User, wd.Password} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: the error holds %q: %s", host, leak, msg)
			}
		}
		if err := s.Delete(ctx, key); webdav.Code(err) != webdav.CodeAddressForbidden {
			t.Errorf("%s: Delete = %v, want %s", host, err, webdav.CodeAddressForbidden)
		}
	}
	if n := wd.Requests(""); n != 0 {
		t.Errorf("the server received %d requests from a refused client", n)
	}
	if res.calls.Load() == 0 {
		t.Error("the injected resolver was never asked")
	}

	// Tests only: AllowLoopback reaches the server on loopback, by its IP
	// and by a name that resolves to it, and still refuses 10.0.0.5.
	loop := webdav.NewGuardedHTTPClient(webdav.GuardOptions{Resolver: res, AllowLoopback: true, TLSConfig: tlsConf})
	for _, host := range []string{"127.0.0.1", "example.com"} {
		base := "https://" + host + ":" + port + "/remote.php/dav/files/" + wd.User + "/"
		s, err := webdav.New(webdav.Config{URL: base, Username: wd.User, Password: wd.Password, HTTPClient: loop})
		if err != nil {
			t.Fatalf("New for %s: %v", host, err)
		}
		if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("%s with AllowLoopback: Stat = %v, want not found", host, err)
		}
	}
	if wd.Requests("") == 0 {
		t.Error("AllowLoopback did not reach the test server")
	}
	for _, host := range []string{"private.example", "10.0.0.5", "metadata.example"} {
		base := "https://" + host + ":" + port + "/remote.php/dav/files/" + wd.User + "/"
		s, err := webdav.New(webdav.Config{URL: base, Username: wd.User, Password: wd.Password, HTTPClient: loop})
		if err != nil {
			t.Fatalf("New for %s: %v", host, err)
		}
		if _, err := s.Stat(ctx, key); webdav.Code(err) != webdav.CodeAddressForbidden {
			t.Errorf("%s with AllowLoopback: Stat = %v, want %s", host, err, webdav.CodeAddressForbidden)
		}
	}

	// A host that cannot be resolved is a storage out of reach, not a
	// forbidden address.
	s, err := webdav.New(webdav.Config{URL: "https://unknown.example/dav/", Username: "u", Password: "p", HTTPClient: guarded})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat(ctx, key); !errors.Is(err, webdav.ErrUnavailable) || errors.Is(err, webdav.ErrAddressForbidden) {
		t.Errorf("unknown host: Stat = %v, want unavailable", err)
	}
}

// E08-REQ-31: the guarded client with AllowLoopback runs the whole
// connection test against the WebDAV test server.
func TestGuardedClientConnectionTest(t *testing.T) {
	t.Parallel()
	wd := webdavtest.New(t)
	hc := webdav.NewGuardedHTTPClient(webdav.GuardOptions{AllowLoopback: true, TLSConfig: tlsOf(wd).TLSClientConfig})
	s, err := webdav.New(webdav.Config{URL: wd.URL, Username: wd.User, Password: wd.Password, HTTPClient: hc})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Test(context.Background(), player); err != nil {
		t.Fatalf("connection test through the guarded client: %v", err)
	}
	// Without AllowLoopback, the same server is refused.
	strict := webdav.NewGuardedHTTPClient(webdav.GuardOptions{TLSConfig: tlsOf(wd).TLSClientConfig})
	s, err = webdav.New(webdav.Config{URL: wd.URL, Username: wd.User, Password: wd.Password, HTTPClient: strict})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Test(context.Background(), player); webdav.Code(err) != webdav.CodeAddressForbidden {
		t.Errorf("connection test without AllowLoopback: %v, want %s", err, webdav.CodeAddressForbidden)
	}
}
