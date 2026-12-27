package monitor

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
)

func (s *Store) writeLayerCSV(out io.Writer, w Window) error {
	if _, err := io.WriteString(out, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(out)
	writer.UseCRLF = true
	fields := []string{"本地时间", "UTC 偏移", "新片段", "间隔 s", "主目标路由类型", "实体接口", "类型", "网关", "Wi-Fi %", "局域网状态", "网关 Ping ms", "测试网址", "本机代理", "线路备注"}
	for _, path := range []string{"直连", "代理"} {
		for _, metric := range []string{"状态", "失败阶段", "说明", "DNS ms", "建连 ms", "协商 ms", "TLS ms", "首字节 ms", "HTTP 状态码"} {
			fields = append(fields, path+" "+metric)
		}
	}
	if err := writer.Write(append(fields, "代理减直连 ms")); err != nil {
		return err
	}
	number := func(n int) string {
		if n < 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	// Do not let a custom interface name or note be evaluated by spreadsheets.
	safe := func(s string) string {
		if t := strings.TrimSpace(s); t != "" && strings.ContainsAny(t[:1], "=+-@") {
			return "'" + s
		}
		return s
	}
	states := map[string]string{checkOff: "关闭", checkUnknown: "无法确认", checkFailed: "失败", checkOK: "成功"}
	err := s.walkLayers(w, func(r LayerSample) error {
		t := time.UnixMilli(r.At).Local()
		cells := []string{t.Format("2006-01-02 15:04:05.000"), t.Format("UTC-07:00"), strconv.FormatBool(r.Gap), number(r.Interval), r.Route, safe(r.Link.Name), r.Link.Kind, r.Link.Gateway, number(r.Link.WiFi), states[r.lanResult().State], number(r.LAN), r.URL, r.Proxy, safe(r.Label)}
		for _, v := range []WebResult{r.Direct, r.Proxied} {
			code := ""
			if v.Code > 0 {
				code = number(v.Code)
			}
			cells = append(cells, states[v.State], v.Phase, v.Reason, number(v.DNS), number(v.Connect), number(v.Tunnel), number(v.TLS), number(v.TTFB), code)
		}
		delta := ""
		if r.Direct.State == checkOK && r.Proxied.State == checkOK {
			delta = strconv.Itoa(r.Proxied.TTFB - r.Direct.TTFB)
		}
		return writer.Write(append(cells, delta))
	})
	if err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}
