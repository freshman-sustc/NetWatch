package monitor

import (
	"context"
	"net"
	"sync"
	"time"
)

func lookup(ctx context.Context, host string, timeout time.Duration) int {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		return Failed
	}
	return int(time.Since(start).Milliseconds())
}

func connect(ctx context.Context, target string, timeout time.Duration) int {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(target, "443"))
	if err != nil {
		return Failed
	}
	elapsed := time.Since(start)
	conn.Close()
	return int(elapsed.Milliseconds())
}

// Probe performs at most one ICMP echo per target per cycle. TCP is an
// independent cross-check, never mixed into ICMP latency or packet loss.
func Probe(ctx context.Context, c Config) Sample {
	return probes{linkFor, echo, lookup, connect}.run(ctx, c)
}

type probes struct {
	link   func(string) (string, int)
	echo   func(string, int) int
	lookup func(context.Context, string, time.Duration) int
	tcp    func(context.Context, string, time.Duration) int
}

func (p probes) run(ctx context.Context, c Config) Sample {
	s := Sample{At: time.Now().UnixMilli(), Primary: c.Primary, Backup: c.Backup, Host: c.Host, Gateway: c.Gateway,
		Interval: c.Interval, Threshold: c.Threshold, TCP: Skipped}
	gateway, signal := p.link(s.Primary)
	s.WiFi = signal
	if s.Gateway == "" {
		s.Gateway = gateway
	}
	timeout := time.Duration(c.Timeout) * time.Millisecond
	var wg sync.WaitGroup
	wg.Go(func() { s.P = p.echo(s.Primary, c.Timeout) })
	wg.Go(func() { s.B = p.echo(s.Backup, c.Timeout) })
	wg.Go(func() { s.G = p.echo(s.Gateway, c.Timeout) })
	wg.Go(func() { s.D = p.lookup(ctx, s.Host, timeout) })
	wg.Wait()
	if ctx.Err() == nil && s.P == Failed && s.B == Failed {
		var a, b int
		wg.Go(func() { a = p.tcp(ctx, s.Primary, timeout) })
		wg.Go(func() { b = p.tcp(ctx, s.Backup, timeout) })
		wg.Wait()
		s.TCP = a
		if a < 0 || (b >= 0 && b < a) {
			s.TCP = b
		}
	}
	return s
}
