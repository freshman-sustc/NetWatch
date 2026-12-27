package monitor

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// New HTTPS paths are opt-in. A disabled proxy never turns into a direct probe.
type LayerConfig struct {
	LAN      bool   `json:"lan"`
	Direct   bool   `json:"direct"`
	ViaProxy bool   `json:"viaProxy"`
	Proxy    string `json:"proxy"`
	Label    string `json:"label"`
	URL      string `json:"url"`
	Interval int    `json:"interval"`
}

func (c LayerConfig) enabled() bool { return c.LAN || c.Direct || c.ViaProxy }

func (c LayerConfig) validate() error {
	if c.Interval < 15 || c.Interval > 300 {
		return fmt.Errorf("三层监测的间隔应在 15 至 300 秒之间")
	}
	if utf8.RuneCountInString(c.Label) > 32 || strings.IndexFunc(c.Label, unicode.IsControl) >= 0 {
		return fmt.Errorf("线路备注最多 32 个字符，不能包含控制字符")
	}
	if c.URL != "" || c.Direct || c.ViaProxy {
		u, err := url.Parse(c.URL)
		if err != nil || len(c.URL) > 400 || u.Scheme != "https" || u.User != nil || u.Opaque != "" ||
			strings.ContainsAny(c.URL, "?#\\ \t\r\n") || (u.Port() != "" && u.Port() != "443") || strings.HasSuffix(u.Host, ":") || !validHost(u.Hostname()) {
			return fmt.Errorf("请使用公开的 HTTPS 测试地址，仅支持 443 端口，不含账号、查询参数或片段")
		}
	}
	if c.Proxy != "" || c.ViaProxy {
		u, err := url.Parse(c.Proxy)
		if err != nil || (u.Scheme != "http" && u.Scheme != "socks5") || u.User != nil || u.Path != "" ||
			strings.ContainsAny(c.Proxy, "?#\\ \t\r\n") || len(c.Proxy) > 80 || !localHost(u.Hostname()) {
			return fmt.Errorf("请填写本机代理地址，例如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080，不含账号密码")
		}
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return fmt.Errorf("代理端口应在 1 至 65535 之间")
		}
	}
	return nil
}

func localHost(name string) bool {
	ip, err := netip.ParseAddr(name)
	return strings.EqualFold(name, "localhost") || (err == nil && ip.IsLoopback() && ip.Zone() == "")
}

func validHost(host string) bool {
	if addr, err := netip.ParseAddr(host); err == nil {
		return publicV4(addr)
	}
	name := strings.ToLower(host)
	if !strings.Contains(name, ".") || len(name) > 253 || strings.HasSuffix(name, ".localhost") || strings.HasSuffix(name, ".local") {
		return false
	}
	labels := strings.Split(name, ".")
	for _, label := range labels {
		if !labelPattern.MatchString(label) {
			return false
		}
	}
	return strings.IndexFunc(labels[len(labels)-1], unicode.IsLetter) >= 0
}

// A TUN resolver may hand out synthetic benchmark-range addresses. Do not
// send those over a physical connection or count them as failed Internet.
var reservedV4 = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
}

func publicV4(ip netip.Addr) bool {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range reservedV4 {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

const (
	checkOff     = "off"
	checkOK      = "ok"
	checkFailed  = "failed"
	checkUnknown = "unavailable"
)

type PhysicalLink struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Gateway string `json:"gateway"`
	WiFi    int    `json:"wifi"`
	// OS-local data for binding, never persisted or exported.
	index  int
	source netip.Addr
}

func (l PhysicalLink) usable() bool { return l.index > 0 && l.source.Is4() && l.Gateway != "" }

func physicalSource(index int, gw string) netip.Addr {
	gateway, err := netip.ParseAddr(gw)
	if err != nil || !gateway.Is4() || !gateway.IsGlobalUnicast() {
		return netip.Addr{}
	}
	iface, err := net.InterfaceByIndex(index)
	if err != nil || iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
		return netip.Addr{}
	}
	ips, err := iface.Addrs()
	if err != nil {
		return netip.Addr{}
	}
	for _, addr := range ips {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil && prefix.Addr().Is4() && prefix.Addr().IsGlobalUnicast() && prefix.Contains(gateway) && prefix.Addr() != gateway {
			return prefix.Addr()
		}
	}
	return netip.Addr{}
}

type LayerSample struct {
	At       int64        `json:"at"`
	Interval int          `json:"interval"`
	Gap      bool         `json:"gap"`
	URL      string       `json:"url"`
	Proxy    string       `json:"proxy"`
	Label    string       `json:"label"`
	Link     PhysicalLink `json:"link"`
	Route    string       `json:"route"`
	LAN      int          `json:"lan"`
	Direct   WebResult    `json:"direct"`
	Proxied  WebResult    `json:"proxied"`
}

type layerProbes struct {
	discover func(string) (PhysicalLink, string)
	echo     func(PhysicalLink, int) int
	web      func(context.Context, LayerConfig, PhysicalLink, bool) WebResult
}

func probeLayers(ctx context.Context, c Config) LayerSample {
	return (layerProbes{discoverPhysical, physicalEcho, probeWeb}).run(ctx, c)
}

func (p layerProbes) run(ctx context.Context, c Config) LayerSample {
	o := c.Layers
	s := LayerSample{At: time.Now().UnixMilli(), Interval: o.Interval, LAN: Skipped, Direct: emptyWeb(), Proxied: emptyWeb()}
	if o.Direct || o.ViaProxy {
		s.URL = o.URL
	}
	if o.ViaProxy {
		s.Proxy = o.Proxy
		s.Label = o.Label
	}
	s.Link, s.Route = p.discover(c.Primary)
	link := s.Link
	var wg sync.WaitGroup
	if o.LAN {
		s.LAN = Unavailable
		if link.usable() {
			wg.Go(func() { s.LAN = p.echo(link, c.Timeout) })
		}
	}
	if o.Direct {
		wg.Go(func() { s.Direct = p.web(ctx, o, link, false) })
	}
	if o.ViaProxy {
		wg.Go(func() { s.Proxied = p.web(ctx, o, link, true) })
	}
	wg.Wait()
	return s
}
