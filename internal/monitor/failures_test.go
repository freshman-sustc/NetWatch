package monitor

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeFallback(t *testing.T) {
	c := Defaults()
	for _, tc := range []struct {
		p, b, one, two, want int
		kind                 string
	}{
		{9, 11, 1, 1, Skipped, OK},
		{Failed, 12, 0, 0, Skipped, Loss},
		{Failed, Failed, Failed, 20, 20, Loss},
		{Failed, Failed, 30, 25, 25, Loss},
		{Failed, Failed, 25, Failed, 25, Loss},
		{Failed, Failed, Failed, Failed, Failed, Unreachable},
	} {
		var connects atomic.Int32
		fake := probes{
			link: func(string) (string, int) { return "192.0.2.1", 55 },
			echo: func(target string, timeout int) int {
				if target == c.Primary {
					return tc.p
				}
				if target == c.Backup {
					return tc.b
				}
				return 3
			},
			lookup: func(context.Context, string, time.Duration) int { return 9 },
			tcp: func(_ context.Context, target string, _ time.Duration) int {
				connects.Add(1)
				if target == c.Primary {
					return tc.one
				}
				return tc.two
			},
		}
		r := fake.run(context.Background(), c)
		wantCalls := int32(2)
		if tc.want == Skipped {
			wantCalls = 0
		}
		if r.G != 3 || r.WiFi != 55 || r.TCP != tc.want || r.classify() != tc.kind || connects.Load() != wantCalls {
			t.Errorf("%+v: %+v", tc, r)
		}
	}
}

func TestSuspendAndChangeWhilePending(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	updates := make(chan Config, 4)
	unblock := make(chan struct{}, 4)
	published := make(chan struct{}, 4)
	r, err := NewRecorder(s, func() { published <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	r.layerProbe = nil // Isolate the original Ping scheduler.
	r.probe = func(ctx context.Context, c Config) Sample {
		updates <- c
		select {
		case <-ctx.Done():
		case <-unblock:
		}
		v := example(1, 10)
		v.Primary = c.Primary
		return v
	}
	r.Start()
	defer r.Stop()
	next := func() Config {
		t.Helper()
		select {
		case v := <-updates:
			return v
		case <-time.After(2 * time.Second):
			t.Fatal("probe not started")
			return Config{}
		}
	}
	c := next()
	r.Suspend(true)
	unblock <- struct{}{}
	c.Primary = "192.0.2.8"
	if err = r.Configure(c); err != nil {
		t.Fatal(err)
	}
	<-published
	select {
	case <-updates:
		t.Fatal("sampled despite suspend")
	case <-time.After(30 * time.Millisecond):
	}
	r.Suspend(false)
	if next() != c {
		t.Fatal("stale config")
	}
	unblock <- struct{}{}
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("no sample after wake")
	}
	if r.Status().Live == nil || r.Status().Live.Primary != c.Primary {
		t.Fatal("result from stale generation")
	}
	c.Interval = 0
	if r.Configure(c) == nil || r.Status().Config.Interval != 5 {
		t.Fatal("invalid config replaced good settings")
	}
}

func TestConcurrentReadingAndSampling(t *testing.T) {
	s := openTest(t)
	w := Window{epoch, epoch + 900000}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 150 {
			row := example(i, 22)
			if i%3 == 0 {
				row.P = 155
			}
			if _, err := s.Record(row); err != nil {
				t.Error(err)
				return
			}
		}
	})
	for range 3 {
		wg.Go(func() {
			for range 15 {
				o, err := s.Overview(w)
				if err != nil {
					t.Error(err)
					return
				}
				if o.Stats.Total != len(o.Points) {
					t.Error("inconsistent snapshot")
				}
				if _, err = s.Events(Page{w, Slow, 0, 15}); err != nil {
					t.Error(err)
					return
				}
				if err = s.WalkSamples(w, func(v Sample) error {
					if v.P < 0 {
						return fmt.Errorf("bad row")
					}
					return nil
				}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	o, err := s.Overview(w)
	if err != nil || o.Stats.Total != 150 {
		t.Errorf("failed write: %+v %v", o.Stats, err)
	}
}
