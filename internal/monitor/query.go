package monitor

import (
	"database/sql"
	"fmt"
	"time"
)

type Stats struct {
	Total       int     `json:"total"`
	Lost        int     `json:"lost"`
	Average     float64 `json:"average"`
	Jitter      float64 `json:"jitter"`
	Peak        int     `json:"peak"`
	Min         int     `json:"min"`
	DNSFailures int     `json:"dnsFailures"`
	Outages     int     `json:"outages"`
	OutageMS    int64   `json:"outageMS"`
	First       int64   `json:"first"`
	Last        int64   `json:"last"`
}

type Point struct {
	At   int64   `json:"at"`
	P    float64 `json:"p"`
	B    float64 `json:"b"`
	G    float64 `json:"g"`
	D    float64 `json:"d"`
	Peak int     `json:"peak"`
	N    int     `json:"n"`
	Lost int     `json:"lost"`
	Gap  bool    `json:"gap"`
}

type Overview struct {
	Hours  []int      `json:"hours,omitempty"`
	Window Window     `json:"window"`
	Stats  Stats      `json:"stats"`
	Points []Point    `json:"points"`
	Events []Incident `json:"events"`
	Latest *Sample    `json:"latest"`
}

type Page struct {
	Window Window `json:"window"`
	Kind   string `json:"kind"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}
type Results[T any] struct {
	Hours []int `json:"hours,omitempty"`
	Total int   `json:"total"`
	Items []T   `json:"items"`
}

func (p Page) validate() error {
	if err := p.Window.Validate(); err != nil {
		return err
	}
	if p.Offset < 0 || p.Limit < 1 || p.Limit > 500 {
		return fmt.Errorf("无效的分页参数")
	}
	switch p.Kind {
	case "", OK, Loss, Unreachable, Outage, Slow, DNS, "abnormal":
		return nil
	default:
		return fmt.Errorf("未知的事件类型")
	}
}

type scanner interface{ Scan(...any) error }

func scanSample(r scanner) (Sample, error) {
	var s Sample
	err := r.Scan(&s.At, &s.P, &s.B, &s.G, &s.D, &s.TCP, &s.Jitter, &s.Kind, &s.Primary, &s.Backup, &s.Gateway,
		&s.Host, &s.Interval, &s.Threshold, &s.Gap, &s.WiFi)
	return s, err
}

func filter(p Page, events bool) (string, []any) {
	where := "at BETWEEN ? AND ?"
	args := []any{p.Window.From, p.Window.To}
	if events {
		where = "(CASE WHEN end=0 OR end=last THEN last ELSE end-1 END)>=? AND start<=?"
	}
	if p.Kind == "abnormal" {
		where += " AND kind<>'ok'"
	} else if p.Kind != "" {
		where += " AND kind=?"
		args = append(args, p.Kind)
	}
	return where, args
}

func (s *Store) Samples(p Page) (res Results[Sample], err error) {
	if err = p.validate(); err != nil {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	where, args := filter(p, false)
	err = tx.QueryRow("SELECT count(*) FROM samples WHERE "+where, args...).Scan(&res.Total)
	if err != nil {
		return
	}
	rows, err := tx.Query("SELECT "+sampleCols+" FROM samples WHERE "+where+" ORDER BY at DESC,id DESC LIMIT ? OFFSET ?", append(args, p.Limit, p.Offset)...)
	if err != nil {
		return
	}
	defer rows.Close()
	res.Items = make([]Sample, 0, p.Limit)
	for rows.Next() {
		v, e := scanSample(rows)
		if e != nil {
			return res, e
		}
		res.Items = append(res.Items, v)
	}
	return res, rows.Err()
}

func (s *Store) Events(p Page) (res Results[Incident], err error) {
	if err = p.validate(); err != nil {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	where, args := filter(p, true)
	res.Hours, err = hourly(tx, where, args)
	for _, n := range res.Hours {
		res.Total += n
	}
	if err != nil {
		return
	}
	res.Items, err = readEvents(tx, where, args, p.Limit, p.Offset)
	return
}

// Use local clock hours at the instant of each event, including daylight saving changes.
func hourly(tx *sql.Tx, where string, args []any) ([]int, error) {
	hours := make([]int, 24)
	rows, err := tx.Query("SELECT start FROM incidents WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var start int64
		if err = rows.Scan(&start); err != nil {
			return nil, err
		}
		hours[time.UnixMilli(start).Local().Hour()]++
	}
	return hours, rows.Err()
}

func readEvents(tx *sql.Tx, where string, args []any, limit, offset int) ([]Incident, error) {
	rows, err := tx.Query("SELECT id,start,last,end,kind,peak,count,hint FROM incidents WHERE "+where+
		" ORDER BY start DESC,id DESC LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Incident, 0)
	for rows.Next() {
		var e Incident
		if err = rows.Scan(&e.ID, &e.Start, &e.Last, &e.End, &e.Kind, &e.Peak, &e.Count, &e.Hint); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Store) Overview(w Window) (o Overview, err error) { return s.overview(w, false) }

func (s *Store) overview(w Window, report bool) (o Overview, err error) {
	if err = w.Validate(); err != nil {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	o.Window = w
	o.Points = []Point{}
	sample, err := scanSample(tx.QueryRow("SELECT "+sampleCols+" FROM samples WHERE at BETWEEN ? AND ? ORDER BY at DESC,id DESC LIMIT 1", w.From, w.To))
	if err == nil {
		o.Latest = &sample
	} else if err != sql.ErrNoRows {
		return
	}
	where, args := filter(Page{Window: w}, true)
	limit := 5
	if report {
		limit = 100
	}
	o.Events, err = readEvents(tx, where, args, limit, 0)
	if err != nil {
		return
	}
	if report {
		o.Hours, err = hourly(tx, where, args)
		if err != nil {
			return
		}
	}
	// Overlapping incidents count once. Duration is clipped to the selected
	// range; for an open incident only use evidence through the last sample.
	st := &o.Stats
	err = tx.QueryRow(`SELECT count(*),coalesce(sum(max(0,min(CASE WHEN end=0 THEN last ELSE end END,?)-max(start,?))),0)
		FROM incidents WHERE kind='outage' AND `+where, w.To, w.From, w.From, w.To).Scan(&st.Outages, &st.OutageMS)
	if err != nil {
		return
	}
	st.Min, st.Peak = -1, -1
	// One grouped pass over the range. Send fewer than 500 points to WebView,
	// preserving spikes and losses that would disappear with simple decimation.
	// Size buckets against the available history. Opening a 7-day view on the
	// first day should still reveal changes in the last few minutes.
	firstAt := w.From
	if o.Latest != nil {
		err = tx.QueryRow("SELECT at FROM samples WHERE at BETWEEN ? AND ? ORDER BY at LIMIT 1", w.From, w.To).Scan(&firstAt)
		if err != nil {
			return
		}
	}
	width := (w.To-firstAt)/480 + 1
	q := `SELECT max(at),min(at),count(*),sum(p<0),coalesce(avg(p) FILTER (WHERE p>=0),-1),
		coalesce(avg(b) FILTER (WHERE b>=0),-1),coalesce(avg(g) FILTER (WHERE g>=0),-1),
		coalesce(avg(d) FILTER (WHERE d>=0),-1),max(p),coalesce(min(p) FILTER (WHERE p>=0),-1),
		sum(d<0),max(gap),sum(max(0,jitter)),sum(jitter>=0)
		FROM samples WHERE at BETWEEN ? AND ? GROUP BY ((at-?)/?) ORDER BY 1`
	rows, err := tx.Query(q, w.From, w.To, firstAt, width)
	if err != nil {
		return
	}
	defer rows.Close()
	var jitterN int
	for rows.Next() {
		var pt Point
		var first int64
		var minimum, dnsFail, js, jn int
		err = rows.Scan(&pt.At, &first, &pt.N, &pt.Lost, &pt.P, &pt.B, &pt.G, &pt.D, &pt.Peak, &minimum, &dnsFail, &pt.Gap, &js, &jn)
		if err != nil {
			return
		}
		if st.Total == 0 {
			st.First = first
		}
		st.Last = pt.At
		st.Total += pt.N
		st.Lost += pt.Lost
		st.DNSFailures += dnsFail
		st.Peak = max(st.Peak, pt.Peak)
		if minimum >= 0 && (st.Min < 0 || minimum < st.Min) {
			st.Min = minimum
		}
		st.Average += pt.P * float64(pt.N-pt.Lost)
		st.Jitter += float64(js)
		jitterN += jn
		o.Points = append(o.Points, pt)
	}
	if err = rows.Err(); err != nil {
		return
	}
	st.Average = ratio(st.Average, st.Total-st.Lost)
	st.Jitter = ratio(st.Jitter, jitterN)
	return o, nil
}

func ratio(sum float64, n int) float64 {
	if n == 0 {
		return -1
	}
	return sum / float64(n)
}

func (s *Store) WalkSamples(w Window, visit func(Sample) error) error {
	if err := w.Validate(); err != nil {
		return err
	}
	rows, err := s.db.Query("SELECT "+sampleCols+" FROM samples WHERE at BETWEEN ? AND ? ORDER BY at,id", w.From, w.To)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		v, e := scanSample(rows)
		if e != nil {
			return e
		}
		if err = visit(v); err != nil {
			return err
		}
	}
	return rows.Err()
}
