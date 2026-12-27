package monitor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Millisecond values are -2 when a phase was not reached. TTFB is a
// cumulative measurement from the start, not a sum of rounded phases.
type WebResult struct {
	State   string `json:"state"`
	Phase   string `json:"phase"`
	Reason  string `json:"reason"`
	DNS     int    `json:"dns"`
	Connect int    `json:"connect"`
	Tunnel  int    `json:"tunnel"`
	TLS     int    `json:"tls"`
	TTFB    int    `json:"ttfb"`
	Code    int    `json:"code"`
}

func emptyWeb() WebResult {
	return WebResult{State: checkOff, DNS: Skipped, Connect: Skipped, Tunnel: Skipped, TLS: Skipped, TTFB: Skipped}
}
func (v WebResult) problem(state, phase, reason string) WebResult {
	v.State, v.Phase, v.Reason = state, phase, reason
	return v
}

type tcpDial func(context.Context, string, string) (net.Conn, error)

var errUnbound = errors.New("physical interface unavailable")

func (link PhysicalLink) dial(ctx context.Context, _ string, addr string) (net.Conn, error) {
	if !link.usable() {
		return nil, errUnbound
	}
	d := net.Dialer{
		LocalAddr: &net.TCPAddr{IP: net.IP(link.source.AsSlice())},
		Control: func(_, _ string, raw syscall.RawConn) error {
			var bindErr error
			if err := raw.Control(func(fd uintptr) { bindErr = bindDevice(fd, link) }); err != nil || bindErr != nil {
				return errUnbound
			}
			return nil
		},
	}
	conn, err := d.DialContext(ctx, "tcp4", addr)
	if err != nil {
		return nil, err
	}
	local, ok := conn.LocalAddr().(*net.TCPAddr)
	if !ok || !local.IP.Equal(net.IP(link.source.AsSlice())) {
		conn.Close()
		return nil, errUnbound
	}
	return conn, nil
}

func probeWeb(ctx context.Context, c LayerConfig, link PhysicalLink, proxy bool) WebResult {
	v := emptyWeb()
	if c.validate() != nil {
		return v.problem(checkUnknown, "config", "请检查三层监测设置")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	t0 := time.Now()
	var endpoint *url.URL
	var dial tcpDial
	if proxy {
		if !c.ViaProxy || c.Proxy == "" {
			return v
		}
		endpoint, _ = url.Parse(c.Proxy)
		if strings.EqualFold(endpoint.Hostname(), "localhost") {
			endpoint.Host = net.JoinHostPort("127.0.0.1", endpoint.Port())
		}
		// Always use the explicit proxy; no environment, PAC or direct fallback.
		dial = (&net.Dialer{}).DialContext
	} else {
		if !c.Direct {
			return v
		}
		if !link.usable() {
			return v.problem(checkUnknown, "route", "未确认可用的实体 IPv4 出口")
		}
		target, _ := url.Parse(c.URL)
		ip, err := netip.ParseAddr(target.Hostname())
		if err != nil {
			addrs, lookupErr := net.DefaultResolver.LookupNetIP(ctx, "ip4", target.Hostname())
			v.DNS = elapsed(t0)
			if lookupErr != nil || len(addrs) == 0 {
				return v.problem(checkFailed, "dns", "测试域名解析失败")
			}
			for _, addr := range addrs {
				if publicV4(addr.Unmap()) {
					ip = addr.Unmap()
					break
				}
			}
		}
		if !publicV4(ip) {
			return v.problem(checkUnknown, "dns", "没有真实公网 IPv4，可能为代理合成地址")
		}
		// Dial exactly the address just validated. Preserve the URL and normal
		// certificate checks, including the original host name for TLS.
		dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return link.dial(ctx, network, net.JoinHostPort(ip.String(), "443"))
		}
	}
	return measureHTTPS(ctx, t0, c.URL, endpoint, dial, nil, v)
}

func elapsed(t time.Time) int { return int(time.Since(t).Milliseconds()) }

// One new connection per route and round. Only read the response headers.
// No credentials, cookies, redirects, proxy auto-discovery or response bodies.
func measureHTTPS(ctx context.Context, t0 time.Time, target string, proxy *url.URL, dial tcpDial, roots *x509.CertPool, initial WebResult) WebResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	v := initial
	phase := "connect"
	var connected, handshake time.Time
	trace := &httptrace.ClientTrace{
		TLSHandshakeStart: func() {
			mu.Lock()
			defer mu.Unlock()
			handshake = time.Now()
			if proxy != nil && !connected.IsZero() {
				v.Tunnel = int(handshake.Sub(connected).Milliseconds())
			}
			phase = "tls"
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			mu.Lock()
			defer mu.Unlock()
			if !handshake.IsZero() {
				v.TLS = elapsed(handshake)
			}
			if err == nil {
				phase = "response"
			}
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			defer mu.Unlock()
			if phase == "response" && v.TTFB == Skipped {
				v.TTFB = elapsed(t0)
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodHead, target, nil)
	if err != nil {
		return initial.problem(checkUnknown, "config", "测试网址无效")
	}
	req.Header.Set("User-Agent", "NetWatch/1.2")
	req.Header.Set("Cache-Control", "no-cache")
	transport := &http.Transport{
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		DialContext: func(_ context.Context, network, addr string) (net.Conn, error) {
			t := time.Now()
			// Keep our own deadline even when net/http detaches dials.
			conn, err := dial(ctx, network, addr)
			if err == nil {
				// CONNECT and SOCKS negotiation happen before RoundTrip owns
				// the new connection. Close a stalled handshake on pause/exit.
				context.AfterFunc(ctx, func() { conn.Close() })
			}
			mu.Lock()
			v.Connect = elapsed(t)
			if err == nil {
				connected = time.Now()
				if proxy != nil {
					phase = "tunnel"
				}
			}
			mu.Unlock()
			return conn, err
		},
	}
	if proxy != nil {
		transport.Proxy = http.ProxyURL(proxy)
	}
	defer transport.CloseIdleConnections()
	resp, requestErr := transport.RoundTrip(req)
	if resp != nil {
		resp.Body.Close()
	}
	mu.Lock()
	defer mu.Unlock()
	if requestErr != nil {
		if errors.Is(requestErr, errUnbound) || errors.Is(requestErr, syscall.EADDRNOTAVAIL) && proxy == nil {
			return v.problem(checkUnknown, "route", "无法绑定实体网卡，已跳过直连")
		}
		msg := map[string]string{"connect": "目标连接失败", "tunnel": "代理协商失败", "tls": "TLS 握手或证书校验失败", "response": "未收到有效 HTTP 响应"}[phase]
		if proxy != nil && phase == "connect" {
			msg = "代理端口连接失败"
		}
		if errors.Is(requestErr, context.DeadlineExceeded) {
			msg = "请求超时"
		}
		return v.problem(checkFailed, phase, msg)
	}
	v.Code = resp.StatusCode
	if v.Code < 200 || v.Code >= 400 {
		return v.problem(checkFailed, "http", "目标返回非成功状态")
	}
	if v.TTFB < 0 {
		return v.problem(checkUnknown, "response", "未取得首字节时间")
	}
	v.State = checkOK
	return v
}
