package monitor

import (
	"testing"
	"time"
)

const epoch = int64(1800000000000)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func example(i, p int) Sample {
	return Sample{At: epoch + int64(i)*5000, P: p, B: 30, G: 2, D: 4, TCP: Skipped, Interval: 5, Threshold: 150,
		Primary: "192.0.2.1", Backup: "192.0.2.2", Host: "example.org", Gateway: "192.0.2.3"}
}

func record(t *testing.T, s *Store, v Sample) Sample {
	t.Helper()
	v, err := s.Record(v)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRecordAndQuery(t *testing.T) {
	s := openTest(t)
	w := Window{epoch, epoch + 900000}
	o, err := s.Overview(w)
	if err != nil || o.Latest != nil || o.Stats.Average != -1 || len(o.Points) > 0 {
		t.Fatalf("empty: %+v %v", o, err)
	}
	for i, p := range []int{20, 30, -1, -1, -1, 190, 170, 15} {
		row := example(i, p)
		if i == 3 || i == 4 {
			row.B = Failed
			row.TCP = Failed
		}
		record(t, s, row)
	}
	o, err = s.Overview(w)
	if err != nil {
		t.Fatal(err)
	}
	st := o.Stats
	if st.Total != 8 || st.Lost != 3 || st.Average != 85 || st.Min != 15 || st.Peak != 190 || st.Jitter != 185.0/3 ||
		st.Outages != 1 || st.OutageMS != 10000 || o.Latest.P != 15 || len(o.Events) != 3 {
		t.Fatalf("incorrect: %+v", o)
	}
	if e := o.Events[1]; e.Kind != Outage || e.Start != epoch+15000 || e.End != epoch+25000 || e.Count != 2 {
		t.Fatalf("outage: %+v", e)
	}
	if o.Events[0].Kind != Slow || o.Events[0].Peak != 190 || o.Events[2].Kind != Loss {
		t.Fatal(o.Events)
	}
	o, err = s.Overview(Window{epoch + 18000, epoch + 21000})
	if err != nil || o.Stats.OutageMS != 3000 || o.Stats.Outages != 1 {
		t.Fatalf("clipping: %+v %v", o, err)
	}
	o, err = s.Overview(Window{epoch - 604800000, epoch + 35000})
	if err != nil || len(o.Points) != 8 {
		t.Fatal("a short recording must stay detailed in a weekly view")
	}
	rows, err := s.Samples(Page{w, "abnormal", 1, 2})
	if err != nil || rows.Total != 5 || len(rows.Items) != 2 || rows.Items[0].P != 190 {
		t.Fatalf("%+v %v", rows, err)
	}
	events, err := s.Events(Page{w, Outage, 0, 10})
	if err != nil || events.Total != 1 || len(events.Items) != 1 || events.Hours[time.UnixMilli(epoch+15000).Hour()] != 1 {
		t.Fatalf("%+v %v", events, err)
	}
	o, err = s.Overview(Window{epoch + 25000, epoch + 30000})
	if err != nil || o.Stats.Outages != 0 {
		t.Fatal("recovery sample must not count as new outage")
	}
}

func TestBreaksNeverJoinUnrelatedFailures(t *testing.T) {
	for _, mode := range []string{"sleep", "pause", "changed gateway", "restart", "clock correction"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			a := example(2, Failed)
			a.B, a.TCP = Failed, Failed
			record(t, s, a)
			b := a
			b.At += 5000
			switch mode {
			case "pause":
				if err = s.EndSession(); err != nil {
					t.Fatal(err)
				}
			case "changed gateway":
				b.Gateway = "192.0.2.4"
			case "sleep":
				b.At += 60000
			case "restart":
				if err = s.db.Close(); err != nil {
					t.Fatal(err)
				}
				if s, err = Open(dir); err != nil {
					t.Fatal(err)
				}
			case "clock correction":
				b.At -= 10000
			}
			defer s.Close()
			if !record(t, s, b).Gap {
				t.Fatal("missing gap")
			}
			o, err := s.Overview(Window{epoch, epoch + 900000})
			if err != nil || o.Stats.Outages != 0 || len(o.Events) != 2 {
				t.Fatalf("%+v %v", o, err)
			}
		})
	}
}

func TestAggregationAndPruning(t *testing.T) {
	s := openTest(t)
	for i := range 600 {
		p := 50
		if i == 0 {
			p = 250
		}
		if i == 1 {
			p = -1
		}
		record(t, s, example(i, p))
	}
	w := Window{epoch, epoch + 86400000}
	o, err := s.Overview(w)
	if err != nil || len(o.Points) > 480 || len(o.Points) == 0 || o.Points[0].Peak != 250 || o.Points[0].Lost != 1 || o.Stats.Lost != 1 || o.Stats.Total != 600 {
		t.Fatalf("%+v %v", o.Stats, err)
	}
	if err = s.Prune(time.UnixMilli(epoch+86400000+3000000), 1); err != nil {
		t.Fatal(err)
	}
	o, err = s.Overview(w)
	if err != nil || o.Stats.Total != 0 || len(o.Events) != 0 {
		t.Fatal("old data survived retention")
	}
}

func TestConfigRoundTrip(t *testing.T) {
	s := openTest(t)
	c := Defaults()
	c.Interval = 30
	if err := s.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Config(); err != nil || got != c {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.Samples(Page{Window: Window{42, 1}, Limit: 20}); err == nil {
		t.Fatal("inverted time")
	}
	if _, err := s.Events(Page{Window: Window{1, 42}, Limit: 10000}); err == nil {
		t.Fatal("unbounded page")
	}
}
