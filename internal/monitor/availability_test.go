package monitor

import "testing"

func TestLocalProbeFailureIsNotLoss(t *testing.T) {
	s := openTest(t)
	row := example(1, Unavailable)
	row.B = Unavailable
	if _, err := s.Record(row); err == nil {
		t.Fatal("expected a local probe error")
	}
	o, err := s.Overview(Window{epoch, epoch + 60000})
	if err != nil || o.Stats.Total != 0 || len(o.Events) != 0 {
		t.Fatalf("unexpected measurements: %+v %v", o, err)
	}
}
