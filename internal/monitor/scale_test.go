package monitor

import (
	"testing"
	"time"
)

func TestUpgradeRetainsExistingSamples(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	record(t, s, example(0, 30))
	_, err = s.db.Exec("ALTER TABLE samples DROP COLUMN wifi; PRAGMA user_version=1;")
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
	next := example(1, 25)
	next.WiFi = 85
	record(t, s, next)
	res, err := s.Samples(Page{Window: Window{epoch, epoch + 10000}, Limit: 10})
	if err != nil || len(res.Items) != 2 || res.Items[0].WiFi != 85 || res.Items[1].WiFi != Skipped {
		t.Fatalf("failed to retain measurements: %+v , %v", res, err)
	}
}

func BenchmarkWeek(b *testing.B) {
	s, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	const week = 7 * 24 * 3600
	_, err = s.db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM seq WHERE i<?)
		 INSERT INTO samples(`+sampleCols+`)
		 SELECT ?+i*5000,i%50,30,1,10,-2,1,'ok','192.0.2.1','192.0.2.2','192.0.2.3','example.org',5,150,0,-2 FROM seq`, week/5-1, epoch)
	if err != nil {
		b.Fatal(err)
	}
	w := Window{epoch, epoch + week*int64(time.Second/time.Millisecond)}
	for b.Loop() {
		o, err := s.Overview(w)
		if err != nil || o.Stats.Total != week/5 || len(o.Points) > 480 {
			b.Fatalf("%+v, %v", o.Stats, err)
		}
	}
}
