package monitor

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS config(id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS samples(
  id INTEGER PRIMARY KEY, at INTEGER NOT NULL,
  p INTEGER NOT NULL, b INTEGER NOT NULL, g INTEGER NOT NULL, d INTEGER NOT NULL,
  tcp INTEGER NOT NULL, jitter INTEGER NOT NULL, kind TEXT NOT NULL,
  target TEXT NOT NULL, backup TEXT NOT NULL, gateway TEXT NOT NULL, host TEXT NOT NULL,
  interval INTEGER NOT NULL, threshold INTEGER NOT NULL, gap INTEGER NOT NULL,
  wifi INTEGER NOT NULL DEFAULT -2
);
CREATE INDEX IF NOT EXISTS sample_time ON samples(at);
CREATE TABLE IF NOT EXISTS incidents(
  id INTEGER PRIMARY KEY, start INTEGER NOT NULL, last INTEGER NOT NULL, end INTEGER NOT NULL,
  kind TEXT NOT NULL, peak INTEGER NOT NULL, count INTEGER NOT NULL, hint TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS incident_time ON incidents(start);
CREATE INDEX IF NOT EXISTS incident_kind ON incidents(kind,start);
CREATE TABLE IF NOT EXISTS layer_samples (
  id INTEGER PRIMARY KEY, at INTEGER NOT NULL, data TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS layer_time ON layer_samples(at);
PRAGMA user_version=3;`

const sampleCols = `at,p,b,g,d,tcp,jitter,kind,target,backup,gateway,host,interval,threshold,gap,wifi`

type Store struct {
	db        *sql.DB
	mu        sync.Mutex
	prev      *Sample
	active    *Incident
	lastLayer *LayerSample
}

func Open(dir string) (*Store, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "netwatch.sqlite")+"?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	fail := func(err error) (*Store, error) { db.Close(); return nil, err }
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version > 3 {
		return fail(fmt.Errorf("数据库版本较新，请使用更新的 NetWatch"))
	}
	migration := ""
	if version == 1 {
		migration = "ALTER TABLE samples ADD COLUMN wifi INTEGER NOT NULL DEFAULT -2;"
	}
	if _, err = db.Exec("PRAGMA journal_mode=WAL; BEGIN;" + migration + schema + " COMMIT;"); err != nil {
		return fail(err)
	}
	// A crashed or killed instance left no evidence beyond its last sample.
	if _, err = db.Exec("UPDATE incidents SET end=last WHERE end=0"); err != nil {
		return fail(err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Config() (Config, error) {
	var raw string
	err := s.db.QueryRow("SELECT value FROM config WHERE id=1").Scan(&raw)
	c := Defaults()
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal([]byte(raw), &c); err != nil {
		return c, err
	}
	return c, c.Validate()
}

func (s *Store) SaveConfig(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO config(id,value) VALUES(1,?)", string(raw))
	return err
}

func (s *Store) Prune(now time.Time, days int) error {
	if days < 1 || days > 90 {
		return fmt.Errorf("无效的保留期限")
	}
	cut := now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM samples WHERE at<?", cut); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM layer_samples WHERE at<?", cut); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM incidents WHERE end>0 AND end<?", cut); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) EndSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastLayer = nil
	return s.endPingLocked()
}

func (s *Store) endPingSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endPingLocked()
}

func (s *Store) endPingLocked() error {
	s.prev = nil
	if s.active != nil {
		if _, err := s.db.Exec("UPDATE incidents SET end=last WHERE id=?", s.active.ID); err != nil {
			return err
		}
		s.active = nil
	}
	return nil
}

func (s *Store) Close() error {
	err := s.EndSession()
	return errors.Join(err, s.db.Close())
}

// Commit the sample and its incident together. Advance in-memory state only if
// the transaction succeeds, so a failed write can't invent a consecutive drop.
func (s *Store) Record(row Sample) (Sample, error) {
	if row.P == Unavailable || row.B == Unavailable || row.G == Unavailable {
		return row, fmt.Errorf("本机无法执行 ICMP 检测，请确认系统允许普通用户使用 ping")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	row.prepare(s.prev)
	tx, err := s.db.Begin()
	if err != nil {
		return row, err
	}
	defer tx.Rollback()
	_, err = tx.Exec("INSERT INTO samples("+sampleCols+") VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		row.At, row.P, row.B, row.G, row.D, row.TCP, row.Jitter, row.Kind, row.Primary, row.Backup, row.Gateway,
		row.Host, row.Interval, row.Threshold, row.Gap, row.WiFi)
	if err != nil {
		return row, err
	}
	next, err := advance(tx, s.active, row)
	if err != nil {
		return row, err
	}
	if err = tx.Commit(); err != nil {
		return row, err
	}
	s.active = next
	s.prev = &row
	return row, nil
}

func advance(tx *sql.Tx, prev *Incident, row Sample) (*Incident, error) {
	if prev != nil {
		same := prev.Kind == row.Kind || (prev.Kind == Outage && row.Kind == Unreachable)
		if !row.Gap && same {
			n := *prev
			n.Last = row.At
			n.Count++
			n.Peak = max(n.Peak, row.P)
			if n.Kind == Unreachable {
				n.Kind = Outage
			}
			_, err := tx.Exec("UPDATE incidents SET last=?,kind=?,peak=?,count=? WHERE id=?", n.Last, n.Kind, n.Peak, n.Count, n.ID)
			return &n, err
		}
		end := row.At
		if row.Gap {
			end = prev.Last
		}
		_, err := tx.Exec("UPDATE incidents SET end=? WHERE id=?", end, prev.ID)
		if err != nil {
			return nil, err
		}
	}
	if row.Kind == OK {
		return nil, nil
	}
	n := &Incident{Start: row.At, Last: row.At, Kind: row.Kind, Count: 1, Peak: row.P, Hint: hint(row)}
	r, err := tx.Exec("INSERT INTO incidents(start,last,end,kind,peak,count,hint) VALUES(?,?,0,?,?,1,?)", n.Start, n.Last, n.Kind, n.Peak, n.Hint)
	if err != nil {
		return nil, err
	}
	n.ID, err = r.LastInsertId()
	return n, err
}
