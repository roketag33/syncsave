package webdav

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
)

// CodeAddressForbidden: the address of the storage resolves to a loopback,
// private or link-local address, which the Service refuses to reach
// (E08-REQ-31).
const CodeAddressForbidden = blobtargets.CodeAddressForbidden

// ErrAddressForbidden: the guarded client refused to connect because the
// host of the storage resolves to an internal address. Its text holds
// neither the host nor the address.
var ErrAddressForbidden = blobtargets.ErrAddressForbidden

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
// multicast address, and the special-purpose ranges that do not name a
// public host (follow-up review of story 8.3): 0.0.0.0/8, the shared
// address space of carrier-grade NAT 100.64.0.0/10, 192.0.0.0/24,
// 198.18.0.0/15, 240.0.0.0/4 (broadcast included), the deprecated IPv6
// site-local fec0::/10, the discard prefix 100::/64 and Teredo 2001::/32.
// An IPv4 address mapped in IPv6 is judged as IPv4; one embedded in an IPv6
// address by NAT64 (64:ff9b::/96), 6to4 (2002::/16) or the deprecated
// IPv4-compatible form (::a.b.c.d) is judged as that IPv4 address, and the
// local-use NAT64 prefix 64:ff9b:1::/48 is refused whole.
func ForbiddenIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return forbiddenIPv4(v4)
	}
	if len(ip) != net.IPv6len {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	for _, n := range forbiddenIPv6Nets {
		if n.Contains(ip) {
			return true
		}
	}
	if v4 := embeddedIPv4(ip); v4 != nil {
		return forbiddenIPv4(v4)
	}
	return false
}

// forbiddenIPv4 judges a 4-byte IPv4 address.
func forbiddenIPv4(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	for _, n := range forbiddenIPv4Nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// embeddedIPv4 returns the IPv4 address an IPv6 address carries by NAT64
// (64:ff9b::/96), 6to4 (2002::/16) or the IPv4-compatible form (::/96), or
// nil.
func embeddedIPv4(ip net.IP) net.IP {
	switch {
	case nat64.Contains(ip):
		return net.IP(slices.Clone(ip[12:16]))
	case sixToFour.Contains(ip):
		return net.IP(slices.Clone(ip[2:6]))
	case ipv4Compatible.Contains(ip):
		return net.IP(slices.Clone(ip[12:16]))
	}
	return nil
}

var (
	forbiddenIPv4Nets = mustCIDRs(
		"0.0.0.0/8",     // "this network"
		"100.64.0.0/10", // shared address space (carrier-grade NAT)
		"192.0.0.0/24",  // IETF protocol assignments
		"198.18.0.0/15", // benchmarking
		"240.0.0.0/4",   // reserved, 255.255.255.255 included
	)
	forbiddenIPv6Nets = mustCIDRs(
		"fec0::/10",      // site-local, deprecated
		"100::/64",       // discard
		"2001::/32",      // Teredo
		"64:ff9b:1::/48", // local-use NAT64
	)
	nat64          = mustCIDRs("64:ff9b::/96")[0]
	sixToFour      = mustCIDRs("2002::/16")[0]
	ipv4Compatible = mustCIDRs("::/96")[0]
)

func mustCIDRs(list ...string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(list))
	for _, s := range list {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			panic(err)
		}
		nets = append(nets, n)
	}
	return nets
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
