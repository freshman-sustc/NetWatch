package monitor

import (
	"context"
	"testing"
	"time"
)

func TestPauseDiscardsPending(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 2)
	release := make(chan struct{}, 2)
	signal := make(chan struct{}, 10)
	r, err := NewRecorder(s, func() { signal <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	r.layerProbe = nil // Isolate the original Ping scheduler.
	r.probe = func(ctx context.Context, c Config) Sample {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return example(0, 20)
	}
	r.Start()
	defer r.Stop()
	wait := func(ch chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("timeout")
		}
	}
	wait(started)
	r.Pause(true)
	wait(signal)
	release <- struct{}{}
	r.Pause(false)
	wait(signal)
	wait(started)
	release <- struct{}{}
	wait(signal)
	if r.Status().Live == nil {
		t.Fatal("missing live result")
	}
	items, err := s.Samples(Page{Window: Window{epoch, epoch + 1}, Limit: 5})
	if err != nil || items.Total != 1 {
		t.Fatalf("expected one committed result, got %+v %v", items, err)
	}
}
