package monitor

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

const (
	Failed      = -1 // sent, but no successful response
	Skipped     = -2 // no gateway, no need for a fallback, etc.
	Unavailable = -3 // local probe could not be started, not evidence of a loss
	OK          = "ok"
	Unreachable = "unreachable"
	Outage      = "outage"
	Loss        = "loss"
	Slow        = "slow"
	DNS         = "dns"
)

type Config struct {
	Primary   string      `json:"primary"`
	Backup    string      `json:"backup"`
	Gateway   string      `json:"gateway"`
	Host      string      `json:"host"`
	Interval  int         `json:"interval"`
	Timeout   int         `json:"timeout"`
	Threshold int         `json:"threshold"`
	Retention int         `json:"retention"`
	Tray      bool        `json:"tray"`
	Layers    LayerConfig `json:"layers"`
}

func Defaults() Config {
	return Config{Primary: "223.5.5.5", Backup: "119.29.29.29", Host: "www.qq.com",
		Interval: 5, Timeout: 1500, Threshold: 150, Retention: 30, Tray: true,
		Layers: LayerConfig{LAN: true, URL: "https://1.1.1.1/", Proxy: "http://127.0.0.1:7890", Interval: 30}}
}

var labelPattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func (c Config) Validate() error {
	for i, target := range []string{c.Primary, c.Backup, c.Gateway} {
		if i == 2 && target == "" {
			continue
		}
		ip, err := netip.ParseAddr(target)
		if err != nil || !ip.Is4() || ip.IsMulticast() || ip.IsUnspecified() || ip.String() == "255.255.255.255" {
			return fmt.Errorf("%s需要有效的 IPv4 单播地址", []string{"主目标", "备用目标", "网关"}[i])
		}
	}
	if c.Primary == c.Backup {
		return fmt.Errorf("主目标和备用目标应不同")
	}
	labels := strings.Split(c.Host, ".")
	if len(c.Host) > 253 || len(labels) < 2 || netipValid(c.Host) {
		return fmt.Errorf("请填写用于解析测试的完整域名")
	}
	for _, part := range labels {
		if !labelPattern.MatchString(part) {
			return fmt.Errorf("域名格式有误，请使用英文字母、数字、连字符和点")
		}
	}
	if c.Interval < 3 || c.Interval > 300 {
		return fmt.Errorf("采样间隔应在 3 至 300 秒之间")
	}
	if c.Timeout < 300 || c.Timeout > 5000 || c.Timeout > c.Interval*500 {
		return fmt.Errorf("超时应在 300 至 5000 毫秒之间，且不超过采样间隔的一半")
	}
	if c.Threshold < 10 || c.Threshold > c.Timeout {
		return fmt.Errorf("高延迟阈值应在 10 毫秒与超时时间之间")
	}
	if c.Retention < 1 || c.Retention > 90 {
		return fmt.Errorf("保留期限应为 1 至 90 天")
	}
	return c.Layers.validate()
}

func netipValid(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil
}

// A sample records the actual targets at probe time, even after settings change.
type Sample struct {
	At        int64  `json:"at"`
	Primary   string `json:"primary"`
	Backup    string `json:"backup"`
	Gateway   string `json:"gateway"`
	Host      string `json:"host"`
	P         int    `json:"p"`
	B         int    `json:"b"`
	G         int    `json:"g"`
	D         int    `json:"d"`
	TCP       int    `json:"tcp"`
	Jitter    int    `json:"jitter"`
	Kind      string `json:"kind"`
	Interval  int    `json:"interval"`
	Threshold int    `json:"threshold"`
	Gap       bool   `json:"gap"`
	WiFi      int    `json:"wifi"`
}

func (s Sample) classify() string {
	switch {
	case s.P < 0 && s.B < 0 && s.TCP < 0:
		return Unreachable
	case s.P < 0:
		return Loss
	case s.D < 0:
		return DNS
	case s.P >= s.Threshold:
		return Slow
	default:
		return OK
	}
}

func (s *Sample) prepare(prev *Sample) {
	s.Kind = s.classify()
	s.Jitter = Skipped
	s.Gap = prev == nil || s.At <= prev.At || s.At-prev.At > int64(s.Interval)*1800 ||
		prev.Interval != s.Interval || prev.Primary != s.Primary || prev.Backup != s.Backup ||
		prev.Gateway != s.Gateway || prev.Host != s.Host || prev.Threshold != s.Threshold
	if !s.Gap && s.P >= 0 && prev.P >= 0 {
		s.Jitter = s.P - prev.P
		if s.Jitter < 0 {
			s.Jitter = -s.Jitter
		}
	}
}

type Incident struct {
	ID    int64  `json:"id"`
	Start int64  `json:"start"`
	Last  int64  `json:"last"`
	End   int64  `json:"end"`
	Kind  string `json:"kind"`
	Peak  int    `json:"peak"`
	Count int    `json:"count"`
	Hint  string `json:"hint"`
}

func hint(s Sample) string {
	switch s.Kind {
	case Unreachable:
		if s.G == Failed {
			return "网关也未响应。先检查本机连接和路由器，部分网关会忽略 Ping。"
		}
		if s.G >= 0 {
			return "网关有响应，两个外网目标的 Ping 和 TCP 443 均失败。建议核实上游链路与探测策略。"
		}
		return "两个目标的 Ping 和 TCP 443 均失败。未检测到网关，暂时无法区分局域网与外网。"
	case Loss:
		if s.B >= 0 {
			return "备用目标有响应。可能存在单条路径丢包或主目标限速。"
		}
		return "两个目标都未回复 Ping，但 TCP 443 可连接。网络可能限制 ICMP。"
	case DNS:
		return "主目标可达，系统域名解析失败。可换一个域名复测或检查 DNS 配置。"
	case Slow:
		if s.G >= 20 && s.G*2 >= s.P {
			return "网关也有较高延迟。可用网线复测，排查本地无线干扰或设备负载。"
		}
		return "主目标达到延迟阈值。对比网关和备用目标，判断波动是否只出现在某条路径。"
	}
	return ""
}

type Window struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// Inclusive bounds in Unix milliseconds; local time is only a presentation concern.
func (w Window) Validate() error {
	if w.From < 0 || w.To <= w.From || w.To-w.From > int64(91*24*time.Hour/time.Millisecond) {
		return fmt.Errorf("请选择不超过 91 天的有效时段")
	}
	return nil
}
