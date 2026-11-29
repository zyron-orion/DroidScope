package store

import (
	"fmt"
	"time"

	"droidscope/internal/types"
)

// SaveApps upserts application profiles and appends their recent samples. The
// upsert keeps lifetime peaks across restarts; only the counters that must
// accumulate (samples, runs, disk bytes) are added to.
func (s *Store) SaveApps(apps []types.AppProfile) error {
	if len(apps) == 0 {
		return nil
	}

	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return fmt.Errorf("database is closed")
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin app transaction: %w", err)
	}
	defer tx.Rollback()

	upsert, err := tx.Prepare(`INSERT INTO apps
		(name, first_seen, last_seen, cpu_avg, cpu_peak, mem_avg, mem_peak,
		 mem_first, mem_last, disk_read, disk_write, samples, runs, last_pid)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			last_seen = MAX(apps.last_seen, excluded.last_seen),
			cpu_avg   = excluded.cpu_avg,
			cpu_peak  = MAX(apps.cpu_peak, excluded.cpu_peak),
			mem_avg   = excluded.mem_avg,
			mem_peak  = MAX(apps.mem_peak, excluded.mem_peak),
			mem_last  = excluded.mem_last,
			disk_read = MAX(apps.disk_read, excluded.disk_read),
			disk_write = MAX(apps.disk_write, excluded.disk_write),
			samples   = MAX(apps.samples, excluded.samples),
			runs      = MAX(apps.runs, excluded.runs),
			last_pid  = excluded.last_pid`)
	if err != nil {
		return fmt.Errorf("prepare app upsert: %w", err)
	}
	defer upsert.Close()

	// Upsert on (name, at): the sampler re-sends the tail of each history every
	// flush, so the same observation arrives many times. Overwriting keeps the
	// table bounded without losing the newest value.
	sampleInsert, err := tx.Prepare(`INSERT INTO app_samples
		(name, at, cpu, memory, threads, handles) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(name, at) DO UPDATE SET
			cpu     = excluded.cpu,
			memory  = excluded.memory,
			threads = excluded.threads,
			handles = excluded.handles`)
	if err != nil {
		return fmt.Errorf("prepare app sample insert: %w", err)
	}
	defer sampleInsert.Close()

	for _, app := range apps {
		if _, err := upsert.Exec(app.Name, app.FirstSeen, app.LastSeen, app.CPUAvg,
			app.CPUPeak, app.MemAvg, app.MemPeak, app.MemFirst, app.MemLast,
			app.DiskRead, app.DiskWrite, app.Samples, app.Runs, app.LastPID); err != nil {
			return fmt.Errorf("upsert app %s: %w", app.Name, err)
		}

		// Only the tail is stored; the full in-memory history is already on
		// screen and re-writing it every flush would bloat the table.
		tail := app.History
		if len(tail) > 8 {
			tail = tail[len(tail)-8:]
		}
		for _, sample := range tail {
			if _, err := sampleInsert.Exec(app.Name, sample.At, sample.CPU, sample.Memory,
				sample.Threads, sample.Handles); err != nil {
				return fmt.Errorf("insert app sample for %s: %w", app.Name, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit apps: %w", err)
	}
	return nil
}

// LoadApps reads stored profiles back. Used on startup so a fingerprint from a
// previous session is still visible, marked as not running.
func (s *Store) LoadApps(limit int) ([]types.AppProfile, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}

	rows, err := db.Query(`SELECT name, first_seen, last_seen, cpu_avg, cpu_peak,
		mem_avg, mem_peak, mem_first, mem_last, disk_read, disk_write, samples, runs, last_pid
		FROM apps ORDER BY mem_peak DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("read apps: %w", err)
	}
	defer rows.Close()

	var apps []types.AppProfile
	for rows.Next() {
		var app types.AppProfile
		if err := rows.Scan(&app.Name, &app.FirstSeen, &app.LastSeen, &app.CPUAvg,
			&app.CPUPeak, &app.MemAvg, &app.MemPeak, &app.MemFirst, &app.MemLast,
			&app.DiskRead, &app.DiskWrite, &app.Samples, &app.Runs, &app.LastPID); err != nil {
			return nil, fmt.Errorf("scan app: %w", err)
		}
		app.Trend = "steady"
		app.Category = "Application"
		apps = append(apps, app)
	}
	return apps, rows.Err()
}

// AppHistory reads one application's stored samples.
func (s *Store) AppHistory(name string, since time.Time) ([]types.AppSample, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}

	rows, err := db.Query(`SELECT at, cpu, memory, threads, handles
		FROM app_samples WHERE name = ? AND at >= ? ORDER BY at ASC`, name, since.Unix())
	if err != nil {
		return nil, fmt.Errorf("read app history: %w", err)
	}
	defer rows.Close()

	var samples []types.AppSample
	for rows.Next() {
		var sample types.AppSample
		if err := rows.Scan(&sample.At, &sample.CPU, &sample.Memory,
			&sample.Threads, &sample.Handles); err != nil {
			return nil, fmt.Errorf("scan app sample: %w", err)
		}
		samples = append(samples, sample)
	}
	return samples, rows.Err()
}

// Purge removes every stored row but keeps the schema and settings. Offered as
// an explicit "clear history" action.
func (s *Store) Purge() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return fmt.Errorf("database is closed")
	}

	tables := []string{"samples", "samples_hourly", "app_samples", "findings", "health", "apps"}
	for _, table := range tables {
		if _, err := db.Exec(`DELETE FROM ` + table); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}

	// Reclaim the freed pages so the file shrinks rather than staying large.
	if _, err := db.Exec(`VACUUM`); err != nil {
		return fmt.Errorf("vacuum: %w", err)
	}
	return nil
}

// Optimize runs a WAL checkpoint and the query planner's analysis. Cheap, and
// keeps read latency stable over a long session.
func (s *Store) Optimize() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}

	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	if _, err := db.Exec(`PRAGMA optimize`); err != nil {
		return fmt.Errorf("optimize: %w", err)
	}
	return nil
}
