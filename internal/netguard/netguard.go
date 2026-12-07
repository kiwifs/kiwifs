// Package netguard keeps server-side fetches of user-supplied URLs away from
// loopback, private, link-local and other internal addresses.
package netguard

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"
)

var ErrNonPublicAddress = errors.New("refusing to connect to a loopback, private or link-local address")

var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
}

// IsPublicAddr reports whether ip is a globally routable unicast address.
func IsPublicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return false
	}
	for _, p := range nonPublicPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// PublicOnlyDial resolves the host itself and connects only when every
// address is public, dialing the checked IP so a second DNS answer cannot
// swap in an internal one. Connections to a configured proxy are let through:
// the proxy is the operator's choice, and it does its own resolving.
func PublicOnlyDial(d *net.Dialer, proxies map[string]bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if proxies[addr] {
			return d.DialContext(ctx, network, addr)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := resolvePublic(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, ip := range ips {
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
}

func resolvePublic(ctx context.Context, host string) ([]netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, &net.DNSError{Err: "no addresses", Name: host, IsNotFound: true}
	}
	for _, ip := range ips {
		if !IsPublicAddr(ip) {
			return nil, ErrNonPublicAddress
		}
	}
	return ips, nil
}

// ProxyAddrsFromEnv returns the host:port of every proxy http.ProxyFromEnvironment
// could pick, in the form the transport dials them.
func ProxyAddrsFromEnv() map[string]bool {
	out := map[string]bool{}
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		raw := strings.TrimSpace(os.Getenv(name))
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			continue
		}
		port := u.Port()
		if port == "" {
			switch u.Scheme {
			case "https":
				port = "443"
			case "socks5", "socks5h":
				port = "1080"
			default:
				port = "80"
			}
		}
		out[net.JoinHostPort(u.Hostname(), port)] = true
	}
	return out
}

// NewClient returns an HTTP client that only reaches public addresses, on
// every redirect hop too. It honours the environment's proxy settings.
func NewClient(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: timeout}
	proxyFor := httpproxy.FromEnvironment().ProxyFunc()
	t := &http.Transport{
		Proxy:               func(req *http.Request) (*url.URL, error) { return proxyFor(req.URL) },
		DialContext:         PublicOnlyDial(d, ProxyAddrsFromEnv()),
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: timeout,
		ForceAttemptHTTP2:   true,
	}
	return &http.Client{Timeout: timeout, Transport: proxiedTargetCheck{t}}
}

// proxiedTargetCheck covers requests sent through a proxy, where the dial
// guard only sees the proxy's address: the target host is resolved locally
// and must be public before the proxy is asked to fetch it.
type proxiedTargetCheck struct{ *http.Transport }

func (p proxiedTargetCheck) RoundTrip(req *http.Request) (*http.Response, error) {
	if proxy, err := p.Proxy(req); err == nil && proxy != nil {
		if _, err := resolvePublic(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
	}
	return p.Transport.RoundTrip(req)
}
