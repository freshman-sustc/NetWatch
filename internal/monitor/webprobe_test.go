package monitor

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLayerSettings(t *testing.T) {
	c := Defaults().Layers
	if !c.LAN || c.Direct || c.ViaProxy || c.validate() != nil {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	c.Direct, c.ViaProxy = true, true
	for _, addr := range []string{"", "https://127.0.0.1/", "https://10.1.1.1", "https://198.18.0.1", "https://224.1.1.1", "https://192.0.2.1", "https://[::1]", "https://localhost", "https://printer.local", "https://a.com:8000", "https://a.com:", "http://a.com", "https://x:y@a.com", "https://a.com/?token", "https://a.com/#secret", "https://123.999", "https://a.b\\test"} {
		c.URL = addr
		if c.validate() == nil {
			t.Errorf("accepted target %q", addr)
		}
	}
	for _, target := range []string{"https://1.1.1.1/", "https://example.org:443/test", "https://example.org"} {
		c.URL = target
		if err := c.validate(); err != nil {
			t.Errorf("rejected %q: %v", target, err)
		}
	}
	for _, addr := range []string{"", "127.0.0.1:7890", "https://127.0.0.1:7890", "http://127.0.0.1:0", "http://localhost:65536", "http://user:password@localhost:1234", "http://192.168.1.2:1234", "socks5://example.org:1080", "http://localhost:1234/path", "http://localhost:1234#data"} {
		c.Proxy = addr
		if c.validate() == nil {
			t.Errorf("accepted endpoint %q", addr)
		}
	}
	for _, addr := range []string{"socks5://127.0.0.1:1080", "http://LOCALHOST:7890", "http://[::1]:8888"} {
		c.Proxy = addr
		if err := c.validate(); err != nil {
			t.Errorf("rejected %q: %v", addr, err)
		}
	}
	c.Label = "test\nsuffix"
	if c.validate() == nil {
		t.Error("accepted multiline label")
	}
	c.Label = strings.Repeat("测", 33)
	if c.validate() == nil {
		t.Error("accepted long label")
	}
	c.Label = "家庭网络"
	for _, n := range []int{0, 14, 301} {
		c.Interval = n
		if c.validate() == nil {
			t.Error("accepted invalid interval")
		}
	}
}

func TestLayerIsolation(t *testing.T) {
	c := Defaults()
	p := layerProbes{discover: func(string) (PhysicalLink, string) { return PhysicalLink{WiFi: Skipped}, "virtual" }}
	r := p.run(t.Context(), c)
	if r.LAN != Unavailable || r.Route != "virtual" || r.Direct.State != checkOff || r.Proxied.State != checkOff || r.URL != "" || r.Proxy != "" {
		t.Fatal(r)
	}
	c.Layers.Direct = true
	p.web = probeWeb
	if r = p.run(t.Context(), c); r.Direct.State != checkUnknown || r.Direct.Phase != "route" {
		t.Fatal(r)
	}
	p.discover = func(string) (PhysicalLink, string) {
		return PhysicalLink{index: 1, source: netip.MustParseAddr("192.0.2.23"), Gateway: "192.0.2.1", WiFi: 71}, "virtual"
	}
	p.echo = func(l PhysicalLink, _ int) int {
		if l.Gateway != "192.0.2.1" {
			t.Error(l)
		}
		return 4
	}
	p.web = func(_ context.Context, _ LayerConfig, _ PhysicalLink, proxy bool) WebResult {
		if proxy {
			return emptyWeb().problem(checkFailed, "connect", "failed")
		}
		return WebResult{State: checkOK, TTFB: 127}
	}
	c.Layers.ViaProxy = true
	if r = p.run(t.Context(), c); r.LAN != 4 || r.Direct.TTFB != 127 || r.Proxied.Phase != "connect" || r.Link.WiFi != 71 {
		t.Fatal(r)
	}
}

// Minimal fixture accepts one connection to exactly the local TLS test
// server. No names are resolved and no external destinations are dialed.
func fixedTunnel(t *testing.T, scheme string, origin *httptest.Server) *url.URL {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	address := origin.Listener.Addr().String()
	go func() {
		client, err := ln.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		reader := bufio.NewReader(client)
		switch scheme {
		case "http":
			req, err := http.ReadRequest(reader)
			if err != nil || req.Method != http.MethodConnect || req.Host != address {
				return
			}
			io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
		case "socks5":
			var hello [3]byte
			if _, err = io.ReadFull(reader, hello[:]); err != nil || hello != [3]byte{5, 1, 0} {
				return
			}
			client.Write([]byte{5, 0})
			var conn [10]byte
			if _, err = io.ReadFull(reader, conn[:]); err != nil || string(conn[:8]) != "\x05\x01\x00\x01\x7f\x00\x00\x01" || int(binary.BigEndian.Uint16(conn[8:])) != origin.Listener.Addr().(*net.TCPAddr).Port {
				return
			}
			client.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
		}
		dest, err := net.DialTimeout("tcp4", address, time.Second)
		if err != nil {
			return
		}
		defer dest.Close()
		_ = dest.SetDeadline(time.Now().Add(5 * time.Second))
		go io.Copy(dest, reader)
		io.Copy(client, dest)
	}()
	return &url.URL{Scheme: scheme, Host: ln.Addr().String()}
}

func TestHTTPSRealHandshakes(t *testing.T) {
	var hits atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "HEAD" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request")
		}
		switch r.URL.Path {
		case "/redirect":
			w.Header().Set("Location", "/unwanted")
			w.WriteHeader(302)
		case "/rejected":
			w.WriteHeader(503)
		case "/":
			w.WriteHeader(204)
		default:
			t.Error("followed a redirect")
		}
	}))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	normal := (&net.Dialer{}).DialContext
	for _, scheme := range []string{"", "http", "socks5"} {
		var endpoint *url.URL
		if scheme != "" {
			endpoint = fixedTunnel(t, scheme, origin)
		}
		v := measureHTTPS(ctx, time.Now(), origin.URL, endpoint, normal, roots, emptyWeb())
		if v.State != checkOK || v.Code != 204 || v.TTFB < 0 || v.Connect < 0 || v.TLS < 0 || (v.Tunnel >= 0) != (scheme != "") {
			t.Fatalf("route %s: %+v", scheme, v)
		}
	}
	if v := measureHTTPS(ctx, time.Now(), origin.URL+"/redirect", nil, normal, roots, emptyWeb()); v.State != checkOK || v.Code != 302 {
		t.Fatal(v)
	}
	if v := measureHTTPS(ctx, time.Now(), origin.URL+"/rejected", nil, normal, roots, emptyWeb()); v.State != checkFailed || v.Phase != "http" || v.Code != 503 {
		t.Fatal(v)
	}
	if v := measureHTTPS(ctx, time.Now(), origin.URL, nil, normal, x509.NewCertPool(), emptyWeb()); v.State != checkFailed || v.Phase != "tls" || v.TTFB >= 0 {
		t.Fatal(v)
	}
	unbound := func(context.Context, string, string) (net.Conn, error) { return nil, errUnbound }
	if v := measureHTTPS(ctx, time.Now(), origin.URL, nil, unbound, roots, emptyWeb()); v.State != checkUnknown || v.Phase != "route" {
		t.Fatal(v)
	}
	refuse := func(_ context.Context, _, address string) (net.Conn, error) {
		if address != "127.0.0.1:12345" {
			t.Error("tried direct on proxy failure")
		}
		return nil, errors.New("refused")
	}
	if v := measureHTTPS(ctx, time.Now(), origin.URL, &url.URL{Scheme: "http", Host: "127.0.0.1:12345"}, refuse, roots, emptyWeb()); v.State != checkFailed || v.Phase != "connect" {
		t.Fatal(v)
	}
	reject := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(407) }))
	defer reject.Close()
	endpoint, _ := url.Parse(reject.URL)
	if v := measureHTTPS(ctx, time.Now(), origin.URL, endpoint, normal, roots, emptyWeb()); v.State != checkFailed || v.Phase != "tunnel" {
		t.Fatal(v)
	}
	if hits.Load() != 5 {
		t.Errorf("unexpected origin requests: %d", hits.Load())
	}
}

func TestCancelStalledProxy(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client, server := net.Pipe()
	defer server.Close()
	defer client.Close()
	_ = server.SetDeadline(time.Now().Add(2 * time.Second))
	done := make(chan WebResult, 1)
	go func() {
		done <- measureHTTPS(ctx, time.Now(), "https://example.org/", &url.URL{Scheme: "socks5", Host: "127.0.0.1:1080"},
			func(context.Context, string, string) (net.Conn, error) { return client, nil }, nil, emptyWeb())
	}()
	var greeting [3]byte
	if _, err := io.ReadFull(server, greeting[:]); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := server.Read(greeting[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("stalled connection not closed: %v", err)
	}
	select {
	case result := <-done:
		if result.State != checkFailed || result.Phase != "tunnel" {
			t.Fatal(result)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled proxy blocked sampler")
	}
}

func TestBoundSocketLoopback(t *testing.T) {
	nics, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, nic := range nics {
		if nic.Flags&(net.FlagLoopback|net.FlagUp) != net.FlagLoopback|net.FlagUp {
			continue
		}
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		l := PhysicalLink{index: nic.Index, Name: nic.Name, source: netip.MustParseAddr("127.0.0.1"), Gateway: "127.0.0.1"}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		conn, err := l.dial(ctx, "tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("bind %s: %v", nic.Name, err)
		}
		conn.Close()
		return
	}
	t.Fatal("missing loopback")
}
