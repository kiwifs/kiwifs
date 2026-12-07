package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestIsPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8":         true,
		"2606:4700::1111": true,
		"127.0.0.1":       false,
		"10.1.2.3":        false,
		"172.16.0.1":      false,
		"192.168.1.1":     false,
		"169.254.169.254": false,
		"100.100.1.1":     false,
		"0.0.0.0":         false,
		"::1":             false,
		"fd00::1":         false,
		"fe80::1":         false,
		"::ffff:10.0.0.1": false,
		"::ffff:8.8.8.8":  true,
	} {
		if got := IsPublicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublicAddr(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestPublicOnlyDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	d := &net.Dialer{Timeout: time.Second}
	addr := ln.Addr().String()

	if _, err := PublicOnlyDial(d, nil)(context.Background(), "tcp", addr); !errors.Is(err, ErrNonPublicAddress) {
		t.Fatalf("dial %s: err = %v, want ErrNonPublicAddress", addr, err)
	}
	if _, err := PublicOnlyDial(d, nil)(context.Background(), "tcp", "localhost:"+strings.Split(addr, ":")[1]); !errors.Is(err, ErrNonPublicAddress) {
		t.Fatalf("a hostname resolving to loopback must be refused, got %v", err)
	}
	conn, err := PublicOnlyDial(d, map[string]bool{addr: true})(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("a configured proxy must be reachable: %v", err)
	}
	conn.Close()
}

func TestProxyAddrsFromEnv(t *testing.T) {
	t.Setenv("HTTP_PROXY", "proxy.internal:3128")
	t.Setenv("http_proxy", "")
	t.Setenv("HTTPS_PROXY", "https://secure.internal")
	t.Setenv("https_proxy", "")
	got := ProxyAddrsFromEnv()
	if !got["proxy.internal:3128"] || !got["secure.internal:443"] || len(got) != 2 {
		t.Fatalf("ProxyAddrsFromEnv() = %v", got)
	}
}

func TestNewClientRefusesInternalTargets(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("secret"))
	}))
	defer srv.Close()

	_, err := NewClient(time.Second).Get(srv.URL)
	if !errors.Is(err, ErrNonPublicAddress) {
		t.Fatalf("direct fetch of %s: err = %v, want ErrNonPublicAddress", srv.URL, err)
	}
}

func TestNewClientChecksTargetBehindProxy(t *testing.T) {
	var proxied bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied = true
		w.Write([]byte("secret"))
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("http_proxy", "")
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	_, err := NewClient(time.Second).Get("http://169.254.169.254/latest/meta-data/")
	if !errors.Is(err, ErrNonPublicAddress) {
		t.Fatalf("proxied fetch of metadata address: err = %v, want ErrNonPublicAddress", err)
	}
	if proxied {
		t.Fatal("the proxy must not be asked to fetch an internal target")
	}
}
