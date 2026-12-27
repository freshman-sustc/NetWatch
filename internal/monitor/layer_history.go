package monitor

import (
	"encoding/json"
	"slices"
)

func (r LayerSample) sameTest(p LayerSample) bool {
	return r.URL == p.URL && r.Proxy == p.Proxy && r.Label == p.Label &&
		(r.LAN == Skipped) == (p.LAN == Skipped) && (r.Direct.State == checkOff) == (p.Direct.State == checkOff) &&
		(r.Proxied.State == checkOff) == (p.Proxied.State == checkOff)
}

func (s *Store) RecordLayers(row LayerSample) (LayerSample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.lastLayer
	row.Gap = p == nil || row.At <= p.At || row.At-p.At > int64(row.Interval)*1800 ||
		p.Interval != row.Interval || !row.sameTest(*p) || row.Link.Name != p.Link.Name ||
		row.Link.Gateway != p.Link.Gateway || row.Route != p.Route || row.Link.source != p.Link.source
	data, err := json.Marshal(row)
	if err != nil {
		return row, err
	}
	if _, err = s.db.Exec("INSERT INTO layer_samples(at,data) VALUES(?,?)", row.At, string(data)); err != nil {
		s.lastLayer = nil
		return row, err
	}
	s.lastLayer = &row
	return row, nil
}

func (s *Store) walkLayers(w Window, visit func(LayerSample) error) error {
	if err := w.Validate(); err != nil {
		return err
	}
	rows, err := s.db.Query("SELECT data FROM layer_samples WHERE at BETWEEN ? AND ? ORDER BY at,id", w.From, w.To)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var buf []byte
		var row LayerSample
		if err = rows.Scan(&buf); err != nil {
			return err
		}
		if err = json.Unmarshal(buf, &row); err != nil {
			return err
		}
		if err = visit(row); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Success rate counts attempted requests. Missing adapters, unsupported
// ICMP, and disabled paths are not lost packets or failed HTTPS requests.
type LayerStats struct {
	Total       int     `json:"total"`
	Failed      int     `json:"failed"`
	Unknown     int     `json:"unknown"`
	Incidents   int     `json:"incidents"`
	SuccessRate float64 `json:"successRate"`
	Average     float64 `json:"average"`
	Peak        int     `json:"peak"`
	Jitter      float64 `json:"jitter"`
}

type LayerEvent struct {
	Layer     string `json:"layer"`
	Start     int64  `json:"start"`
	Last      int64  `json:"last"`
	Recovered int64  `json:"recovered"`
	Count     int    `json:"count"`
	Reason    string `json:"reason"`
	Phase     string `json:"phase"`
	Code      int    `json:"code"`
	Label     string `json:"label"`
}

type LayerOverview struct {
	Rounds  int           `json:"rounds"`
	Mixed   bool          `json:"mixed"`
	LAN     LayerStats    `json:"lan"`
	Direct  LayerStats    `json:"direct"`
	Proxied LayerStats    `json:"proxied"`
	Pairs   int           `json:"pairs"`
	Delta   float64       `json:"delta"`
	Recent  []LayerSample `json:"recent"`
	Events  []*LayerEvent `json:"events"`
}

type accumulator struct {
	LayerStats
	last        int
	sum, diff   float64
	consecutive int
	active      *LayerEvent
}

func (r LayerSample) lanResult() WebResult {
	switch r.LAN {
	case Skipped:
		return emptyWeb()
	case Unavailable:
		return emptyWeb().problem(checkUnknown, "route", "未取得实体网关或系统不支持 Ping")
	case Failed:
		return emptyWeb().problem(checkFailed, "icmp", "实体网关未回复 Ping")
	default:
		return WebResult{State: checkOK, TTFB: r.LAN}
	}
}

func (a *accumulator) add(row LayerSample, path string, v WebResult, o *LayerOverview) {
	if row.Gap || v.State == checkUnknown || v.State == checkOff {
		a.active = nil
		a.last = Skipped
	}
	if v.State == checkUnknown {
		a.Unknown++
		return
	}
	if v.State == checkOff {
		return
	}
	a.Total++
	if v.State == checkFailed {
		a.Failed++
		a.last = Skipped
		if a.active == nil {
			a.Incidents++
			a.active = &LayerEvent{Layer: path, Start: row.At, Reason: v.Reason, Phase: v.Phase, Code: v.Code}
			if path == "proxied" {
				a.active.Label = row.Label
			}
			o.Events = append(o.Events, a.active)
			if len(o.Events) > 30 {
				o.Events = o.Events[1:]
			}
		}
		a.active.Last = row.At
		a.active.Count++
		return
	}
	if a.active != nil {
		a.active.Recovered = row.At
		a.active = nil
	}
	if a.last >= 0 {
		d := v.TTFB - a.last
		a.diff += float64(max(d, -d))
		a.consecutive++
	}
	a.last = v.TTFB
	a.sum += float64(v.TTFB)
	a.Peak = max(a.Peak, v.TTFB)
}

func (a *accumulator) stats() LayerStats {
	n := a.Total - a.Failed
	a.Average = ratio(a.sum, n)
	a.SuccessRate = ratio(float64(n)*100, a.Total)
	a.Jitter = ratio(a.diff, a.consecutive)
	return a.LayerStats
}

// Stream the entire selected window. Only a bounded set of recent rows and
// event details crosses the desktop bridge, even for 90 days of data.
func (s *Store) LayerOverview(w Window) (LayerOverview, error) {
	o := LayerOverview{Events: []*LayerEvent{}, Recent: []LayerSample{}}
	empty := accumulator{last: Skipped, LayerStats: LayerStats{Peak: Skipped}}
	lan, direct, proxied := empty, empty, empty
	var recent [60]LayerSample
	err := s.walkLayers(w, func(r LayerSample) error {
		if o.Rounds > 0 && !r.sameTest(recent[(o.Rounds-1)%len(recent)]) {
			o.Mixed = true
		}
		recent[o.Rounds%len(recent)] = r
		o.Rounds++
		lan.add(r, "lan", r.lanResult(), &o)
		direct.add(r, "direct", r.Direct, &o)
		proxied.add(r, "proxied", r.Proxied, &o)
		if r.Direct.State == checkOK && r.Proxied.State == checkOK {
			o.Pairs++
			o.Delta += float64(r.Proxied.TTFB - r.Direct.TTFB)
		}
		return nil
	})
	if err != nil {
		return LayerOverview{}, err
	}
	o.LAN, o.Direct, o.Proxied = lan.stats(), direct.stats(), proxied.stats()
	if o.Pairs > 0 {
		o.Delta /= float64(o.Pairs)
	}
	for i := 0; i < min(o.Rounds, len(recent)); i++ {
		o.Recent = append(o.Recent, recent[(o.Rounds-1-i)%len(recent)])
	}
	slices.Reverse(o.Events)
	return o, nil
}
