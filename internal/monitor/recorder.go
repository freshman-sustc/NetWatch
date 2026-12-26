package monitor

import (
	"context"
	"sync"
	"time"
)

type Status struct {
	Config Config  `json:"config"`
	Paused bool    `json:"paused"`
	Error  string  `json:"error"`
	Live   *Sample `json:"live"`
}

type Recorder struct {
	store      *Store
	notify     func()
	probe      func(context.Context, Config) Sample
	mu         sync.Mutex
	state      Status
	suspended  bool
	generation uint64
	wake       chan struct{}
	done       chan struct{}
	cancel     context.CancelFunc
}

func NewRecorder(store *Store, notify func()) (*Recorder, error) {
	c, err := store.Config()
	if err != nil {
		return nil, err
	}
	return &Recorder{store: store, notify: notify, probe: Probe, state: Status{Config: c},
		wake: make(chan struct{}, 1), done: make(chan struct{})}, nil
}

func (r *Recorder) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go r.run(ctx)
}

func (r *Recorder) Stop() error {
	r.cancel()
	<-r.done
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
			_ = r.store.EndSession()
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
