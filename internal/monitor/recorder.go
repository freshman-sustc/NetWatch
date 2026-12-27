package monitor

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Status struct {
	Config     Config       `json:"config"`
	Paused     bool         `json:"paused"`
	Error      string       `json:"error"`
	Live       *Sample      `json:"live"`
	Layer      *LayerSample `json:"layer"`
	LayerError string       `json:"layerError"`
	Measuring  bool         `json:"measuring"`
}

type Recorder struct {
	store       *Store
	notify      func()
	probe       func(context.Context, Config) Sample
	layerProbe  func(context.Context, Config) LayerSample
	layerCancel context.CancelFunc
	layerWake   chan struct{}
	layerDone   chan struct{}
	lastStart   time.Time
	mu          sync.Mutex
	state       Status
	suspended   bool
	generation  uint64
	wake        chan struct{}
	done        chan struct{}
	cancel      context.CancelFunc
}

func NewRecorder(store *Store, notify func()) (*Recorder, error) {
	c, err := store.Config()
	if err != nil {
		return nil, err
	}
	return &Recorder{store: store, notify: notify, probe: Probe, state: Status{Config: c},
		layerProbe: probeLayers, layerWake: make(chan struct{}, 1), layerDone: make(chan struct{}),
		wake: make(chan struct{}, 1), done: make(chan struct{})}, nil
}

func (r *Recorder) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go r.run(ctx)
	go r.runLayers(ctx)
}

func (r *Recorder) Stop() error {
	r.cancel()
	<-r.done
	<-r.layerDone
	return r.store.Close()
}

func (r *Recorder) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// All mutations invalidate any probe still in flight. In particular, a late
// response after the user pauses must not leak into the next session.
func (r *Recorder) restartLocked() {
	r.generation++
	r.state.Live = nil
	r.state.Layer = nil
	r.state.LayerError = ""
	r.state.Measuring = false
	if r.layerCancel != nil {
		r.layerCancel()
	}
	r.wakeLayers()
	if err := r.store.EndSession(); err != nil {
		r.state.Error = err.Error()
	}
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Recorder) Pause(v bool) {
	r.mu.Lock()
	if r.state.Paused != v {
		r.state.Paused = v
		r.restartLocked()
	}
	r.mu.Unlock()
	r.notify()
}

func (r *Recorder) Suspend(v bool) {
	r.mu.Lock()
	if r.suspended != v {
		r.suspended = v
		r.restartLocked()
	}
	r.mu.Unlock()
}

func (r *Recorder) Configure(c Config) error {
	r.mu.Lock()
	if err := r.store.SaveConfig(c); err != nil {
		r.mu.Unlock()
		return err
	}
	r.state.Config = c
	r.restartLocked()
	r.mu.Unlock()
	r.notify()
	return nil
}

func (r *Recorder) run(ctx context.Context) {
	defer close(r.done)
	timer := time.NewTimer(0)
	defer timer.Stop()
	var lastPrune time.Time
	var retention int
	var pruneErr error
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
			timer.Reset(0)
			continue
		case <-timer.C:
		}
		r.mu.Lock()
		gen, c, paused := r.generation, r.state.Config, r.state.Paused || r.suspended
		r.mu.Unlock()
		if paused {
			continue
		}
		start := time.Now()
		if retention != c.Retention || time.Since(lastPrune) >= time.Hour {
			pruneErr = r.store.Prune(start, c.Retention)
			lastPrune = start
			retention = c.Retention
		}
		sample := r.probe(ctx, c)
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		if gen != r.generation {
			r.mu.Unlock()
			continue
		}
		saved, err := r.store.Record(sample)
		if err != nil {
			r.state.Error = "采样未记录：" + err.Error()
			r.state.Live = nil
			_ = r.store.endPingSession()
		} else {
			r.state.Live = &saved
			r.state.Error = ""
			if pruneErr != nil {
				r.state.Error = "历史清理失败：" + pruneErr.Error()
			}
		}
		r.mu.Unlock()
		r.notify()
		timer.Reset(max(100*time.Millisecond, time.Duration(c.Interval)*time.Second-time.Since(start)))
	}
}

func (r *Recorder) wakeLayers() {
	select {
	case r.layerWake <- struct{}{}:
	default:
	}
}

func (r *Recorder) CheckLayers() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state.Paused || r.suspended {
		return fmt.Errorf("监测已暂停")
	}
	if !r.state.Config.Layers.enabled() {
		return fmt.Errorf("请先开启至少一层监测")
	}
	if r.state.Measuring || time.Since(r.lastStart) < 2*time.Second {
		return fmt.Errorf("正在采样或刚刚完成，请稍后再试")
	}
	r.wakeLayers()
	return nil
}

// A slow HTTPS handshake must not stretch the independent Ping cadence.
func (r *Recorder) runLayers(ctx context.Context) {
	defer close(r.layerDone)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.layerWake:
			timer.Reset(0)
			continue
		case <-timer.C:
		}
		r.mu.Lock()
		gen, c := r.generation, r.state.Config
		if r.suspended || r.state.Paused || !c.Layers.enabled() || r.layerProbe == nil {
			r.mu.Unlock()
			continue
		}
		// Coalesce a manual refresh or setting change racing this tick.
		select {
		case <-r.layerWake:
		default:
		}
		round, cancel := context.WithCancel(ctx)
		start := time.Now()
		r.lastStart, r.layerCancel, r.state.Measuring = start, cancel, true
		r.mu.Unlock()
		r.notify()
		sample := r.layerProbe(round, c)
		cancel()
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		r.layerCancel = nil
		if gen != r.generation {
			r.mu.Unlock()
			continue
		}
		r.state.Measuring = false
		saved, err := r.store.RecordLayers(sample)
		if err != nil {
			r.state.LayerError = "三层采样未保存：" + err.Error()
			r.state.Layer = nil
		} else {
			r.state.Layer = &saved
			r.state.LayerError = ""
		}
		r.mu.Unlock()
		r.notify()
		timer.Reset(max(time.Second, time.Duration(c.Layers.Interval)*time.Second-time.Since(start)))
	}
}
