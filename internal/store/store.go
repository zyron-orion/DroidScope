package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Retention windows. Raw one-second samples are only interesting for the last
// few hours; the hourly rollup is what makes a week of history cheap.
const (
	rawRetention    = 24 * time.Hour
	rollupRetention = 30 * 24 * time.Hour

	// Samples are written in batches. One transaction per second would mean
	// 86400 disk commits a day for data nobody reads at that resolution.
	flushInterval = 5 * time.Second
)

// Store owns the SQLite file. Everything the app remembers across restarts
// lives here: the performance timeline, per-application fingerprints, leak
// observations, and health history.
type Store struct {
	mu   sync.Mutex
	db   *sql.DB
	path string

	pending []Sample
	lastErr error

	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// Sample is one row of the performance timeline. Cores holds the per-logical-
// processor load, stored as a compact comma-separated list because a fixed
// 64-column table would be wasteful for a 4-core laptop.
type Sample struct {
	At        time.Time
	CPU       float64
	Memory    float64
	Disk      float64
	Network   float64
	DownBps   float64
	UpBps     float64
	CPUTemp   *float64
	Processes int
	Threads   int
	Cores     []float64
}

// Open creates or opens the database in the user's local application data
// folder. A failure here is not fatal: the app keeps running with in-memory
// history and reports the problem, because losing persistence must never stop
// live monitoring.
func Open() (*Store, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	return OpenAt(filepath.Join(dir, "droidscope.db"))
}

// DataDir is where DroidScope keeps its local state.
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config directory: %w", err)
	}
	dir := filepath.Join(base, "DroidScope")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create data directory: %w", err)
	}
	return dir, nil
}

// OpenAt opens a database at an explicit path. Tests use this to work on a
// throwaway file instead of the real profile.
func OpenAt(path string) (*Store, error) {
	// WAL keeps readers from blocking the sampler's writes, and the busy
	// timeout absorbs the rare moment when both touch the file at once.
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// modernc's driver is safe for concurrent use, but a single writer keeps
	// lock contention predictable on a spinning disk.
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	store := &Store{db: db, path: path, stop: make(chan struct{})}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// migrate creates the schema. Each statement is idempotent so an existing
// database is upgraded in place rather than discarded.
func (s *Store) migrate() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS samples (
			id       INTEGER PRIMARY KEY,
			at       INTEGER NOT NULL,
			cpu      REAL NOT NULL,
			memory   REAL NOT NULL,
			disk     REAL NOT NULL,
			network  REAL NOT NULL,
			down_bps REAL NOT NULL,
			up_bps   REAL NOT NULL,
			cpu_temp REAL,
			processes INTEGER NOT NULL,
			threads  INTEGER NOT NULL,
			cores    TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_samples_at ON samples(at)`,

		// Hourly rollup. Keeps a month of trend at 720 rows instead of 2.5M.
		`CREATE TABLE IF NOT EXISTS samples_hourly (
			bucket    INTEGER PRIMARY KEY,
			cpu       REAL NOT NULL,
			memory    REAL NOT NULL,
			disk      REAL NOT NULL,
			network   REAL NOT NULL,
			cpu_temp  REAL,
			samples   INTEGER NOT NULL
		)`,

		// Per-application resource profile, aggregated over its lifetime.
		`CREATE TABLE IF NOT EXISTS apps (
			name         TEXT PRIMARY KEY,
			first_seen   INTEGER NOT NULL,
			last_seen    INTEGER NOT NULL,
			cpu_avg      REAL NOT NULL,
			cpu_peak     REAL NOT NULL,
			mem_avg      REAL NOT NULL,
			mem_peak     REAL NOT NULL,
			mem_first    REAL NOT NULL,
			mem_last     REAL NOT NULL,
			disk_read    INTEGER NOT NULL,
			disk_write   INTEGER NOT NULL,
			samples      INTEGER NOT NULL,
			runs         INTEGER NOT NULL,
			last_pid     INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_apps_mem_peak ON apps(mem_peak DESC)`,

		// Time series for one application, so a leak can be shown as evidence
		// rather than asserted.
		`CREATE TABLE IF NOT EXISTS app_samples (
			id       INTEGER PRIMARY KEY,
			name     TEXT NOT NULL,
			at       INTEGER NOT NULL,
			cpu      REAL NOT NULL,
			memory   REAL NOT NULL,
			threads  INTEGER NOT NULL,
			handles  INTEGER NOT NULL
		)`,

		// Health score history: one row per evaluation.
		`CREATE TABLE IF NOT EXISTS health (
			at      INTEGER PRIMARY KEY,
			score   INTEGER NOT NULL,
			grade   TEXT NOT NULL,
			cpu     INTEGER NOT NULL,
			memory  INTEGER NOT NULL,
			storage INTEGER NOT NULL,
			thermal INTEGER NOT NULL,
			stability INTEGER NOT NULL
		)`,

		// Detected issues, so the UI can show what was found and when.
		`CREATE TABLE IF NOT EXISTS findings (
			id       INTEGER PRIMARY KEY,
			at       INTEGER NOT NULL,
			source   TEXT NOT NULL,
			key      TEXT NOT NULL DEFAULT '',
			severity TEXT NOT NULL,
			title    TEXT NOT NULL,
			detail   TEXT NOT NULL,
			evidence TEXT NOT NULL,
			advice   TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_findings_at ON findings(at DESC)`,

		// Key/value settings, including the profile baseline needed to undo a
		// performance profile change.
		`CREATE TABLE IF NOT EXISTS settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
	}

	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
	}

	if err := s.ensureFindingsKey(); err != nil {
		return err
	}
	return s.ensureAppSampleIndex()
}

// ensureFindingsKey adds the key column to a database created before findings
// had a stable identity. Without it, an existing install would fail every
// insert once the queries started naming the column.
func (s *Store) ensureFindingsKey() error {
	rows, err := s.db.Query(`PRAGMA table_info(findings)`)
	if err != nil {
		return fmt.Errorf("inspect findings table: %w", err)
	}
	defer rows.Close()

	hasKey := false
	for rows.Next() {
		var (
			cid        int
			name       string
			kind       string
			notNull    int
			defaultV   any
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultV, &primaryKey); err != nil {
			return fmt.Errorf("read findings column: %w", err)
		}
		if name == "key" {
			hasKey = true
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate findings columns: %w", err)
	}

	if hasKey {
		return nil
	}

	if _, err := s.db.Exec(`ALTER TABLE findings ADD COLUMN key TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add findings key column: %w", err)
	}
	return nil
}

// ensureAppSampleIndex makes (name, at) unique so a repeated flush cannot
// duplicate history rows.
//
// The sampler re-sends the tail of each application's history on every flush, to
// survive a crash. Without uniqueness that is roughly 800 duplicate rows every
// thirty seconds. An older build created duplicates, so they are removed before
// the index is applied.
func (s *Store) ensureAppSampleIndex() error {
	const create = `CREATE UNIQUE INDEX IF NOT EXISTS idx_app_samples_unique
		ON app_samples(name, at)`

	if _, err := s.db.Exec(create); err == nil {
		// The unique index supersedes the old non-unique one.
		_, _ = s.db.Exec(`DROP INDEX IF EXISTS idx_app_samples_name_at`)
		return nil
	}

	// Duplicates already present: keep the earliest row of each pair.
	if _, err := s.db.Exec(`DELETE FROM app_samples WHERE id NOT IN (
		SELECT MIN(id) FROM app_samples GROUP BY name, at
	)`); err != nil {
		return fmt.Errorf("remove duplicate app samples: %w", err)
	}

	if _, err := s.db.Exec(create); err != nil {
		return fmt.Errorf("create app sample index: %w", err)
	}
	_, _ = s.db.Exec(`DROP INDEX IF EXISTS idx_app_samples_name_at`)
	return nil
}

// StartFlusher begins the background writer. Samples are buffered in memory and
// committed in one transaction every few seconds.
func (s *Store) StartFlusher() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(flushInterval)
		defer ticker.Stop()

		for {
			select {
			case <-s.stop:
				s.Flush()
				return
			case <-ticker.C:
				s.Flush()
			}
		}
	}()
}

// Add queues a sample. It never blocks: if the database is slow or broken the
// buffer is trimmed and the failure is reported through LastError.
func (s *Store) Add(sample Sample) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// A long outage must not grow without bound.
	const maxPending = 3600
	if len(s.pending) >= maxPending {
		s.pending = s.pending[len(s.pending)-maxPending/2:]
	}
	s.pending = append(s.pending, sample)
}

// Flush writes buffered samples in one transaction.
func (s *Store) Flush() {
	s.mu.Lock()
	batch := s.pending
	s.pending = nil
	s.mu.Unlock()

	if len(batch) == 0 {
		return
	}

	if err := s.writeSamples(batch); err != nil {
		s.setError(err)
		return
	}
	s.setError(nil)
}

func (s *Store) writeSamples(batch []Sample) error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()

	// A write racing shutdown has nowhere to go; dropping it is correct, and it
	// must not dereference the closed handle.
	if db == nil {
		return fmt.Errorf("database is closed")
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin sample transaction: %w", err)
	}
	defer tx.Rollback()

	statement, err := tx.Prepare(`INSERT INTO samples
		(at, cpu, memory, disk, network, down_bps, up_bps, cpu_temp, processes, threads, cores)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare sample insert: %w", err)
	}
	defer statement.Close()

	for _, sample := range batch {
		var temp any
		if sample.CPUTemp != nil {
			temp = *sample.CPUTemp
		}
		if _, err := statement.Exec(
			sample.At.Unix(), sample.CPU, sample.Memory, sample.Disk, sample.Network,
			sample.DownBps, sample.UpBps, temp, sample.Processes, sample.Threads,
			joinCores(sample.Cores),
		); err != nil {
			return fmt.Errorf("insert sample: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit samples: %w", err)
	}
	return nil
}

func (s *Store) setError(err error) {
	s.mu.Lock()
	s.lastErr = err
	s.mu.Unlock()
}

// LastError reports the most recent write failure, or nil.
func (s *Store) LastError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

// Path is the database file location, shown in the UI.
func (s *Store) Path() string { return s.path }

// Size returns the database file size in bytes.
func (s *Store) Size() int64 {
	info, err := os.Stat(s.path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// Close flushes pending samples and releases the file.
func (s *Store) Close() error {
	s.stopOnce.Do(func() { close(s.stop) })
	s.wg.Wait()

	s.Flush()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func joinCores(cores []float64) string {
	if len(cores) == 0 {
		return ""
	}
	builder := make([]byte, 0, len(cores)*5)
	for index, core := range cores {
		if index > 0 {
			builder = append(builder, ',')
		}
		builder = appendFloat(builder, core)
	}
	return string(builder)
}

func appendFloat(buffer []byte, value float64) []byte {
	// One decimal is all the UI shows, and it keeps the row small.
	scaled := int64(value*10 + 0.5)
	if scaled < 0 {
		scaled = 0
	}
	whole := scaled / 10
	frac := scaled % 10

	buffer = appendInt(buffer, whole)
	buffer = append(buffer, '.')
	buffer = append(buffer, byte('0'+frac))
	return buffer
}

func appendInt(buffer []byte, value int64) []byte {
	if value == 0 {
		return append(buffer, '0')
	}
	var digits [20]byte
	position := len(digits)
	for value > 0 {
		position--
		digits[position] = byte('0' + value%10)
		value /= 10
	}
	return append(buffer, digits[position:]...)
}
