package webdav

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// CodeAddressForbidden: the address of the storage resolves to a loopback,
// private or link-local address, which the Service refuses to reach
// (E08-REQ-31).
const CodeAddressForbidden = "storage_address_forbidden"

// ErrAddressForbidden: the guarded client refused to connect because the
// host of the storage resolves to an internal address. Its text holds
// neither the host nor the address.
var ErrAddressForbidden = errors.New("storage address resolves to an internal address")

// Resolver resolves a host name; *net.Resolver implements it.
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// GuardOptions configures NewGuardedHTTPClient.
type GuardOptions struct {
	// Resolver resolves the host of the storage; nil means
	// net.DefaultResolver.
	Resolver Resolver
	// AllowLoopback lets the client reach a loopback address, for tests
	// only: the WebDAV test server listens on 127.0.0.1. Private and
	// link-local addresses stay refused.
	AllowLoopback bool
	// TLSConfig is the TLS configuration of the client; nil means the
	// system roots.
	TLSConfig *tls.Config
}

// NewGuardedHTTPClient returns the client the Service uses to reach the
// storage of a Player (E08-REQ-31): before every connection it resolves the
// host and refuses, with ErrAddressForbidden, a host of which a single
// address is forbidden (ForbiddenIP); it then connects to the address it
// resolved, without a second lookup, so a name cannot resolve to another
// address in between. It follows no proxy of the environment and no
// redirect, with the time limits of the default client of this package.
func NewGuardedHTTPClient(opts GuardOptions) *http.Client {
	resolver := opts.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	g := &guard{resolver: resolver, allowLoopback: opts.AllowLoopback,
		dialer: &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = g.dialContext
	t.TLSHandshakeTimeout = tlsTimeout
	t.ResponseHeaderTimeout = responseHeaderTimeout
	if opts.TLSConfig != nil {
		t.TLSClientConfig = opts.TLSConfig.Clone()
	}
	return &http.Client{
		Transport: t,
		// A redirect could lead the credential elsewhere, or to plain http.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// ForbiddenIP reports whether the Service must not connect to ip: a
// loopback, private, link-local (unicast or multicast), unspecified or
// multicast address. An IPv4 address mapped in IPv6 is judged as IPv4.
func ForbiddenIP(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

type guard struct {
	resolver      Resolver
	allowLoopback bool
	dialer        *net.Dialer
}

func (g *guard) forbidden(ip net.IP) bool {
	if g.allowLoopback && ip.IsLoopback() {
		return false
	}
	return ForbiddenIP(ip)
}

// dialContext resolves the host of addr, refuses it if one of its
// addresses is forbidden, then connects to the resolved addresses in
// order. Its errors hold neither the host nor an address.
func (g *guard) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errors.New("webdav: invalid storage address")
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		addrs, err := g.resolver.LookupIPAddr(ctx, host)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("webdav: the storage host cannot be resolved")
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("webdav: the storage host cannot be resolved")
	}
	for _, ip := range ips {
		if g.forbidden(ip) {
			return nil, fmt.Errorf("webdav: %w", ErrAddressForbidden)
		}
	}
	var last error
	for _, ip := range ips {
		c, err := g.dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return stallConn{c}, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		last = err
	}
	var ne net.Error
	if errors.As(last, &ne) && ne.Timeout() {
		return nil, errors.New("webdav: connection to the storage timed out")
	}
	return nil, errors.New("webdav: connection to the storage failed")
}
