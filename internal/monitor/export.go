package monitor

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed report.html
var report string

var names = map[string]string{OK: "正常", Slow: "高延迟", DNS: "解析失败", Unreachable: "目标无响应", Outage: "探测中断", Loss: "主目标丢包"}

func stamp(t int64) string { return time.UnixMilli(t).Local().Format("2006-01-02 15:04:05") }
func metric(v float64) string {
	if v < 0 {
		return "—"
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}
func duration(ms int64) string {
	sec := ms / 1000
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%d 分 %d 秒", sec/60, sec%60)
	}
	return fmt.Sprintf("%d 小时 %d 分", sec/3600, sec/60%60)
}

func (s *Store) Export(path, format string, w Window) error {
	if err := w.Validate(); err != nil {
		return err
	}
	ext := format
	if format == "layers" {
		ext = "csv"
	}
	if (ext != "csv" && ext != "html") || !strings.EqualFold(filepath.Ext(path), "."+ext) {
		return fmt.Errorf("请选择与报告格式一致的扩展名")
	}
	// Stage beside the destination so even a full disk won't truncate an old report.
	f, err := os.CreateTemp(filepath.Dir(path), ".netwatch-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if format == "layers" {
		err = s.writeLayerCSV(f, w)
	} else if format == "csv" {
		err = s.writeCSV(f, w)
	} else {
		err = s.writeReport(f, w)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, path)
}

func (s *Store) writeCSV(out io.Writer, w Window) error {
	if _, err := io.WriteString(out, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(out)
	writer.UseCRLF = true
	if err := writer.Write([]string{"本地时间", "UTC 偏移", "状态", "主目标 ms", "备用目标 ms", "网关 ms", "DNS ms", "TCP 复核 ms", "抖动 ms", "主目标", "备用目标", "网关", "解析域名", "采样间隔 s", "阈值 ms", "新片段", "Wi-Fi 信号 %"}); err != nil {
		return err
	}
	cell := func(v int) string {
		if v == Skipped {
			return ""
		}
		if v == Failed {
			return "失败"
		}
		return strconv.Itoa(v)
	}
	err := s.WalkSamples(w, func(v Sample) error {
		t := time.UnixMilli(v.At).Local()
		return writer.Write([]string{t.Format("2006-01-02 15:04:05.000"), t.Format("UTC-07:00"), names[v.Kind], cell(v.P), cell(v.B), cell(v.G), cell(v.D), cell(v.TCP), cell(v.Jitter), v.Primary, v.Backup, v.Gateway, v.Host, cell(v.Interval), cell(v.Threshold), strconv.FormatBool(v.Gap), cell(v.WiFi)})
	})
	if err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}

type segment struct {
	X, Y, Top            float64
	P                    int
	Has, Lost            bool
	PreviousX, PreviousY float64
	Linked               bool
}
type reportData struct {
	Overview
	Layers     LayerOverview
	ChartStart int64
	Chart      []segment
	Maximum    int
	Loss       string
	Zone       string
}

func (s *Store) writeReport(out io.Writer, w Window) error {
	o, err := s.overview(w, true)
	if err != nil {
		return err
	}
	st := o.Stats
	layers, err := s.LayerOverview(w)
	if err != nil {
		return err
	}
	data := reportData{Overview: o, Layers: layers, Maximum: max(10, st.Peak), Loss: metric(ratio(float64(st.Lost)*100, st.Total)),
		ChartStart: max(w.From, min(st.First, w.To-60000)),
		Zone:       time.UnixMilli(w.From).Format("UTC-07:00")}
	var prev segment
	for _, pt := range o.Points {
		v := segment{X: 900 * float64(pt.At-data.ChartStart) / float64(w.To-data.ChartStart), P: pt.Peak, Has: pt.P >= 0, Lost: pt.Lost > 0}
		v.Y = 155 - 145*pt.P/float64(data.Maximum)
		v.Top = 155 - 145*float64(pt.Peak)/float64(data.Maximum)
		v.Linked = prev.Has && v.Has && !pt.Gap && !prev.Lost
		v.PreviousX, v.PreviousY = prev.X, prev.Y
		data.Chart = append(data.Chart, v)
		prev = v
	}
	funcs := template.FuncMap{
		"scale": func(n int) int { return 76 * n / max(1, slices.Max(o.Hours)) },
		"stamp": stamp, "ms": metric, "duration": duration, "label": func(k string) string { return names[k] },
		"span": func(e Incident) string {
			if e.End == 0 {
				return "记录中"
			}
			return duration(e.End - e.Start)
		},
	}
	tpl, err := template.New("report").Funcs(funcs).Parse(report)
	if err != nil {
		return err
	}
	return tpl.Execute(out, data)
}
