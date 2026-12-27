package monitor

import (
	"context"
	"encoding/csv"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func layerRow(i int) LayerSample {
	return LayerSample{At: epoch + int64(i)*30_000, Interval: 30, URL: "https://example.org/", Proxy: "http://127.0.0.1:7890", Label: "=unsafe", Route: "virtual", LAN: 2,
		Link:    PhysicalLink{Name: "+adapter", Kind: "wifi", WiFi: 80, Gateway: "192.0.2.1"},
		Direct:  WebResult{State: checkOK, DNS: 5, Connect: 10, TLS: 25, TTFB: 80 + i*2, Code: 200, Tunnel: Skipped},
		Proxied: WebResult{State: checkOK, DNS: Skipped, Connect: 0, Tunnel: 40, TLS: 30, TTFB: 110 + i, Code: 200}}
}

func saveLayer(t *testing.T, s *Store, row LayerSample) LayerSample {
	t.Helper()
	result, err := s.RecordLayers(row)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestLayerRecoveryAndStatistics(t *testing.T) {
	s := openTest(t)
	w := Window{epoch, epoch + 600000}
	for i := range 6 {
		r := layerRow(i)
		if i == 1 || i == 2 || i == 4 {
			r.Proxied = emptyWeb().problem(checkFailed, "connect", "代理端口连接失败")
		}
		if i == 5 {
			r.Proxied = emptyWeb().problem(checkUnknown, "route", "无法确认")
		}
		if i == 2 {
			r.LAN = Unavailable
		}
		if i == 3 {
			r.Link.WiFi = 20
		}
		if sample := saveLayer(t, s, r); sample.Gap != (i == 0) {
			t.Fatal("unexpected discontinuity")
		}
	}
	o, err := s.LayerOverview(w)
	if err != nil {
		t.Fatal(err)
	}
	if o.Rounds != 6 || o.Mixed || o.Pairs != 2 || o.Delta != 28.5 || o.LAN.Total != 5 || o.LAN.Unknown != 1 || o.LAN.SuccessRate != 100 || o.LAN.Jitter != 0 || o.Direct.Jitter != 2 || o.Direct.Peak != 90 || o.Direct.Average != 85 {
		t.Errorf("stats mismatch: %+v / %+v", o.LAN, o.Direct)
	}
	if o.Proxied.Jitter >= 0 || o.Proxied.Incidents != 2 || o.Proxied.Unknown != 1 || o.Proxied.SuccessRate != 40 || o.Proxied.Total != 5 || o.Proxied.Failed != 3 || o.Proxied.Average != 111.5 || len(o.Events) != 2 {
		t.Fatalf("proxy accounting: %+v", o.Proxied)
	}
	if o.Events[0].Recovered != 0 || o.Events[1].Start != epoch+30000 || o.Events[1].Last != epoch+60000 || o.Events[1].Recovered != epoch+90000 || o.Events[1].Count != 2 || o.Events[1].Layer != "proxied" {
		t.Error("invalid recovery time")
	}
	if o.Recent[0].At != epoch+150000 || o.Recent[5].At != epoch {
		t.Error("unexpected order")
	}
	if _, err := s.LayerOverview(Window{}); err == nil {
		t.Error("accepted invalid range")
	}
}

func TestLayerSessionBoundaries(t *testing.T) {
	s := openTest(t)
	r := layerRow(0)
	r.Proxied = emptyWeb().problem(checkFailed, "tunnel", "协商失败")
	saveLayer(t, s, r)
	if err := s.EndSession(); err != nil {
		t.Fatal(err)
	}
	if !saveLayer(t, s, layerRow(1)).Gap || !saveLayer(t, s, layerRow(4)).Gap {
		t.Fatal("missing session gap")
	}
	r = layerRow(5)
	r.Label = "new"
	if !saveLayer(t, s, r).Gap {
		t.Error("mixed lines")
	}
	r.At += 30000
	r.Link.Name = "en0"
	if !saveLayer(t, s, r).Gap {
		t.Error("mixed physical adapters")
	}
	r.At += 30000
	r.Route = "physical"
	if !saveLayer(t, s, r).Gap {
		t.Error("mixed routes")
	}
	o, err := s.LayerOverview(Window{epoch, epoch + 500000})
	if err != nil || !o.Mixed || len(o.Events) != 1 || o.Events[0].Recovered != 0 || o.Direct.Jitter >= 0 {
		t.Error("recovery or jitter invented over gap")
	}
	for i := 8; i < 96; i++ {
		r = layerRow(i)
		if i%2 == 0 {
			r.LAN = Failed
		}
		saveLayer(t, s, r)
	}
	w := Window{epoch, epoch + 3000000}
	o, err = s.LayerOverview(w)
	if err != nil || o.Rounds != 94 || len(o.Recent) != 60 || len(o.Events) != 30 || o.LAN.Incidents != 44 || o.Recent[0].At != layerRow(95).At || o.Recent[59].At != layerRow(36).At {
		t.Error("bounded history inconsistent", err)
	}
	if err = s.Prune(time.UnixMilli(epoch).Add(48*time.Hour), 1); err != nil {
		t.Fatal(err)
	}
	o, err = s.LayerOverview(w)
	if err != nil || o.Rounds != 0 || o.Proxied.SuccessRate >= 0 || o.Proxied.Peak >= 0 {
		t.Fatal("retention did not remove layer rows", err)
	}
}

func TestLayerExport(t *testing.T) {
	s := openTest(t)
	saveLayer(t, s, layerRow(0))
	w := Window{epoch, epoch + 60000}
	dir := t.TempDir()
	path := filepath.Join(dir, "layers.csv")
	if s.Export(filepath.Join(dir, "bad.html"), "layers", w) == nil {
		t.Error("wrong extension")
	}
	if err := s.Export(path, "layers", w); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\uFEFF"))).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][5] != "'+adapter" || rows[1][13] != "'=unsafe" || rows[1][32] != "30" {
		t.Fatal("unsafe or incomplete layer CSV", err)
	}
	path = filepath.Join(dir, "report.html")
	if err = s.Export(path, "html", w); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"127.0.0.1", "example.org", "192.0.2.1", "=unsafe", "adapter", "ZgotmplZ"} {
		if strings.Contains(string(b), s) {
			t.Error("unwanted content", s)
		}
	}
	if !strings.Contains(string(b), "三层监测") || !strings.Contains(html.UnescapeString(string(b)), "+30.0 ms") {
		t.Error("missing details")
	}
}

func TestUpgradeV110(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	record(t, s, example(0, 8))
	_, err = s.db.Exec(`DROP TABLE layer_samples; INSERT INTO config(id,value) VALUES(1,'{"primary":"1.0.0.1","tray":false,"retention":12}'); PRAGMA user_version=2;`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.Config()
	if err != nil || c.Primary != "1.0.0.1" || c.Tray || c.Retention != 12 || c.Layers != Defaults().Layers {
		t.Fatal(c, err)
	}
	o, err := s.Overview(Window{epoch, epoch + 60000})
	if err != nil || o.Stats.Total != 1 || o.Stats.Peak != 8 {
		t.Error("lost previous data")
	}
	saveLayer(t, s, layerRow(0))
}

func TestIndependentLayerSchedule(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRecorder(s, func() {})
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan Config, 4)
	stopped := make(chan struct{}, 4)
	ready := make(chan struct{})
	r.probe = func(ctx context.Context, c Config) Sample { return example(0, 15) }
	r.layerProbe = func(ctx context.Context, c Config) LayerSample {
		entered <- c
		select {
		case <-ctx.Done():
			stopped <- struct{}{}
		case <-ready:
		}
		return layerRow(0)
	}
	r.Start()
	defer r.Stop()
	wait := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("timed out")
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait(func() bool { return len(entered) == 1 && r.Status().Live != nil })
	if !r.Status().Measuring || r.CheckLayers() == nil {
		t.Error("overlapping layer probes allowed")
	}
	r.Pause(true)
	wait(func() bool { return len(stopped) == 1 })
	if r.Status().Layer != nil || r.Status().Measuring || r.CheckLayers() == nil {
		t.Error("probe leaked into pause")
	}
	r.Pause(false)
	wait(func() bool { return len(entered) == 2 })
	r.Suspend(true)
	wait(func() bool { return len(stopped) == 2 })
	r.Suspend(false)
	wait(func() bool { return len(entered) == 3 })
	c := r.Status().Config
	c.Layers.Interval = 45
	if err = r.Configure(c); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return len(stopped) == 3 && len(entered) == 4 })
	close(ready)
	wait(func() bool { return r.Status().Layer != nil })
	o, err := s.LayerOverview(Window{epoch, epoch + 30000})
	if err != nil || o.Rounds != 1 {
		t.Error("stale result persisted")
	}
	c.Layers.LAN = false
	if err = r.Configure(c); err != nil || r.CheckLayers() == nil {
		t.Error("manual disabled test unexpectedly enabled")
	}
}
