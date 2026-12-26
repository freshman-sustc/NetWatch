package monitor

import "testing"

func TestConfig(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*Config){
		func(c *Config) { c.Primary = c.Backup }, func(c *Config) { c.Backup = "0.0.0.0" },
		func(c *Config) { c.Gateway = "::1" }, func(c *Config) { c.Primary = "224.0.0.1" },
		func(c *Config) { c.Host = "1.2.3.4" }, func(c *Config) { c.Host = "a..b" },
		func(c *Config) { c.Host = "invalid:80" }, func(c *Config) { c.Interval = 1 },
		func(c *Config) { c.Timeout = 5000 }, func(c *Config) { c.Threshold = 1600 },
		func(c *Config) { c.Retention = 365 },
	} {
		c := Defaults()
		bad(&c)
		if c.Validate() == nil {
			t.Errorf("should reject %+v", c)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		p, b, d, tcp int
		want         string
	}{
		{10, 20, 2, -2, OK}, {10, -1, 0, -2, OK}, {-1, 12, 0, -2, Loss}, {-1, -1, 0, 80, Loss},
		{150, 8, 0, -2, Slow}, {250, 3, -1, -2, DNS}, {-1, -1, 0, -1, Unreachable},
	} {
		s := Sample{P: tc.p, B: tc.b, G: Failed, D: tc.d, TCP: tc.tcp, Threshold: 150}
		if got := s.classify(); got != tc.want {
			t.Errorf("%+v got %s", tc, got)
		}
	}
}
