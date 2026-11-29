package store

import (
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"droidscope/internal/types"
)

// Range describes a chart window. ID is what the UI sends; Duration is how far
// back to read. Resolution decides whether raw samples or the hourly rollup are
// the right source.
type Range struct {
	ID        string
	Duration  time.Duration
	Hourly    bool
	MaxPoints int
}

// Ranges is the single source of truth for chart windows, shared by the
// timeline page and the report.
var Ranges = map[string]Range{
	"1m":  {ID: "1m", Duration: time.Minute, MaxPoints: 60},
	"5m":  {ID: "5m", Duration: 5 * time.Minute, MaxPoints: 60},
	"15m": {ID: "15m", Duration: 15 * time.Minute, MaxPoints: 90},
	"1h":  {ID: "1h", Duration: time.Hour, MaxPoints: 120},
	"6h":  {ID: "6h", Duration: 6 * time.Hour, MaxPoints: 120},
	"24h": {ID: "24h", Duration: 24 * time.Hour, MaxPoints: 144},
	"7d":  {ID: "7d", Duration: 7 * 24 * time.Hour, Hourly: true, MaxPoints: 168},
	"30d": {ID: "30d", Duration: 30 * 24 * time.Hour, Hourly: true, MaxPoints: 180},
}

// LookupRange resolves a range identifier, falling back to fifteen minutes.
func LookupRange(id string) Range {
	if value, ok := Ranges[id]; ok {
		return value
	}
	return Ranges["15m"]
}

// TimelinePoint is one aggregated point of stored history.
type TimelinePoint = types.TimelinePoint

// Timeline reads stored history for a range, aggregated into at most MaxPoints
// buckets. Buckets are averages of real samples; a gap stays a gap.
func (s *Store) Timeline(rangeID string) ([]TimelinePoint, error) {
	window := LookupRange(rangeID)

	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}

	now := time.Now()
	since := now.Add(-window.Duration).Unix()

	if window.Hourly {
		return s.readHourly(db, since, window)
	}
	return s.readRaw(db, since, window)
}

func (s *Store) readRaw(db *sql.DB, since int64, window Range) ([]TimelinePoint, error) {
	rows, err := db.Query(`SELECT at, cpu, memory, disk, network, cpu_temp
		FROM samples WHERE at >= ? ORDER BY at ASC`, since)
	if err != nil {
		return nil, fmt.Errorf("read samples: %w", err)
	}
	defer rows.Close()

	points := make([]TimelinePoint, 0, 256)
	for rows.Next() {
		var at int64
		var cpu, memory, disk, network float64
		var temp sql.NullFloat64

		if err := rows.Scan(&at, &cpu, &memory, &disk, &network, &temp); err != nil {
			return nil, fmt.Errorf("scan sample: %w", err)
		}

		point := TimelinePoint{
			At: at, CPU: cpu, Memory: memory, Disk: disk, Network: network, Samples: 1,
			Label: time.Unix(at, 0).Format(labelLayout(window.Duration)),
		}
		if temp.Valid {
			value := temp.Float64
			point.CPUTemp = &value
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate samples: %w", err)
	}

	return bucketize(points, window), nil
}

func (s *Store) readHourly(db *sql.DB, since int64, window Range) ([]TimelinePoint, error) {
	rows, err := db.Query(`SELECT bucket, cpu, memory, disk, network, cpu_temp, samples
		FROM samples_hourly WHERE bucket >= ? ORDER BY bucket ASC`, since)
	if err != nil {
		return nil, fmt.Errorf("read hourly samples: %w", err)
	}
	defer rows.Close()

	points := make([]TimelinePoint, 0, 256)
	for rows.Next() {
		var bucket int64
		var cpu, memory, disk, network float64
		var temp sql.NullFloat64
		var samples int

		if err := rows.Scan(&bucket, &cpu, &memory, &disk, &network, &temp, &samples); err != nil {
			return nil, fmt.Errorf("scan hourly sample: %w", err)
		}

		point := TimelinePoint{
			At: bucket, CPU: cpu, Memory: memory, Disk: disk, Network: network, Samples: samples,
			Label: time.Unix(bucket, 0).Format("Jan 2 15:00"),
		}
		if temp.Valid {
			value := temp.Float64
			point.CPUTemp = &value
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate hourly samples: %w", err)
	}

	return bucketize(points, window), nil
}

func labelLayout(duration time.Duration) string {
	switch {
	case duration <= 15*time.Minute:
		return "15:04:05"
	case duration <= 6*time.Hour:
		return "15:04"
	default:
		return "15:04"
	}
}

// bucketize merges consecutive points so a long range does not ship thousands
// of rows to the browser. Averages are weighted by the number of underlying
// samples so the hourly rollup and raw rows mix correctly.
func bucketize(points []TimelinePoint, window Range) []TimelinePoint {
	if len(points) == 0 {
		return nil
	}
	if len(points) <= window.MaxPoints {
		return points
	}

	groupSize := int(math.Ceil(float64(len(points)) / float64(window.MaxPoints)))
	result := make([]TimelinePoint, 0, window.MaxPoints)

	for start := 0; start < len(points); start += groupSize {
		end := start + groupSize
		if end > len(points) {
			end = len(points)
		}
		group := points[start:end]

		var cpu, memory, disk, network float64
		var tempSum float64
		var tempCount int
		var samples int

		for _, point := range group {
			weight := float64(point.Samples)
			if weight <= 0 {
				weight = 1
			}
			cpu += point.CPU * weight
			memory += point.Memory * weight
			disk += point.Disk * weight
			network += point.Network * weight
			samples += point.Samples
			if point.CPUTemp != nil {
				tempSum += *point.CPUTemp * weight
				tempCount += int(weight)
			}
		}

		total := float64(samples)
		if total <= 0 {
			total = float64(len(group))
		}

		merged := TimelinePoint{
			At:      group[len(group)-1].At,
			Label:   group[len(group)-1].Label,
			CPU:     round2(cpu / total),
			Memory:  round2(memory / total),
			Disk:    round2(disk / total),
			Network: round2(network / total),
			Samples: samples,
		}
		if tempCount > 0 {
			value := round2(tempSum / float64(tempCount))
			merged.CPUTemp = &value
		}
		result = append(result, merged)
	}

	return result
}

// RollupHour folds finished raw samples into the hourly table and drops rows
// past the retention window. Called once a minute by the sampler.
func (s *Store) RollupHour() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}

	// The previous complete hour, so a bucket is never half-written.
	currentHour := time.Now().Truncate(time.Hour)
	start := currentHour.Add(-time.Hour).Unix()
	end := currentHour.Unix()

	var cpu, memory, disk, network float64
	var temp sql.NullFloat64
	var count int

	err := db.QueryRow(`SELECT COALESCE(AVG(cpu),0), COALESCE(AVG(memory),0),
		COALESCE(AVG(disk),0), COALESCE(AVG(network),0), AVG(cpu_temp), COUNT(*)
		FROM samples WHERE at >= ? AND at < ?`, start, end).
		Scan(&cpu, &memory, &disk, &network, &temp, &count)
	if err != nil {
		return fmt.Errorf("aggregate hour: %w", err)
	}
	if count == 0 {
		return nil
	}

	var tempValue any
	if temp.Valid {
		tempValue = temp.Float64
	}

	_, err = db.Exec(`INSERT INTO samples_hourly (bucket, cpu, memory, disk, network, cpu_temp, samples)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(bucket) DO UPDATE SET
			cpu=excluded.cpu, memory=excluded.memory, disk=excluded.disk,
			network=excluded.network, cpu_temp=excluded.cpu_temp, samples=excluded.samples`,
		start, round2(cpu), round2(memory), round2(disk), round2(network), tempValue, count)
	if err != nil {
		return fmt.Errorf("write hourly rollup: %w", err)
	}
	return nil
}

// Prune applies the retention policy. Keeping a month of raw per-second rows
// would be gigabytes; the rollup carries that window instead.
func (s *Store) Prune() error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}

	now := time.Now()
	cutoffs := []struct {
		statement string
		cutoff    int64
	}{
		{`DELETE FROM samples WHERE at < ?`, now.Add(-rawRetention).Unix()},
		{`DELETE FROM samples_hourly WHERE bucket < ?`, now.Add(-rollupRetention).Unix()},
		{`DELETE FROM app_samples WHERE at < ?`, now.Add(-rawRetention).Unix()},
		{`DELETE FROM findings WHERE at < ?`, now.Add(-7 * 24 * time.Hour).Unix()},
		{`DELETE FROM health WHERE at < ?`, now.Add(-rollupRetention).Unix()},
	}

	for _, item := range cutoffs {
		if _, err := db.Exec(item.statement, item.cutoff); err != nil {
			return fmt.Errorf("prune: %w", err)
		}
	}
	return nil
}

// Stats summarises what is stored, for the settings page.
type Stats struct {
	Path         string `json:"path"`
	SizeBytes    int64  `json:"sizeBytes"`
	SampleCount  int64  `json:"sampleCount"`
	HourlyCount  int64  `json:"hourlyCount"`
	AppCount     int64  `json:"appCount"`
	AppSamples   int64  `json:"appSamples"`
	FindingCount int64  `json:"findingCount"`
	HealthCount  int64  `json:"healthCount"`
	OldestSample int64  `json:"oldestSample"`
	LastError    string `json:"lastError"`
}

// Stats reports database size and row counts.
func (s *Store) Stats() Stats {
	s.mu.Lock()
	db := s.db
	path := s.path
	lastErr := s.lastErr
	s.mu.Unlock()

	stats := Stats{Path: path}
	if db == nil {
		return stats
	}

	stats.SizeBytes = s.Size()
	stats.SampleCount = s.count(db, `SELECT COUNT(*) FROM samples`)
	stats.HourlyCount = s.count(db, `SELECT COUNT(*) FROM samples_hourly`)
	stats.AppCount = s.count(db, `SELECT COUNT(*) FROM apps`)
	stats.AppSamples = s.count(db, `SELECT COUNT(*) FROM app_samples`)
	stats.FindingCount = s.count(db, `SELECT COUNT(*) FROM findings`)
	stats.HealthCount = s.count(db, `SELECT COUNT(*) FROM health`)

	var oldest sql.NullInt64
	if err := db.QueryRow(`SELECT MIN(at) FROM samples`).Scan(&oldest); err == nil && oldest.Valid {
		stats.OldestSample = oldest.Int64
	}

	if lastErr != nil {
		stats.LastError = lastErr.Error()
	}
	return stats
}

func (s *Store) count(db *sql.DB, query string) int64 {
	var value int64
	if err := db.QueryRow(query).Scan(&value); err != nil {
		return 0
	}
	return value
}

// RecentHealth returns the most recent health evaluations, newest first.
func (s *Store) RecentHealth(limit int) ([]types.HealthPoint, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}

	rows, err := db.Query(`SELECT at, score, grade, cpu, memory, storage, thermal, stability
		FROM health ORDER BY at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("read health history: %w", err)
	}
	defer rows.Close()

	var points []types.HealthPoint
	for rows.Next() {
		var point types.HealthPoint
		if err := rows.Scan(&point.At, &point.Score, &point.Grade, &point.CPU,
			&point.Memory, &point.Storage, &point.Thermal, &point.Stability); err != nil {
			return nil, fmt.Errorf("scan health point: %w", err)
		}
		points = append(points, point)
	}
	return points, rows.Err()
}

// SaveHealth stores one health evaluation.
func (s *Store) SaveHealth(point types.HealthPoint) error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}

	_, err := db.Exec(`INSERT OR REPLACE INTO health
		(at, score, grade, cpu, memory, storage, thermal, stability)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		point.At, point.Score, point.Grade, point.CPU, point.Memory,
		point.Storage, point.Thermal, point.Stability)
	if err != nil {
		return fmt.Errorf("save health: %w", err)
	}
	return nil
}

// SaveFindings stores detected issues.
//
// The detective re-evaluates every ten seconds and a real condition can persist
// for hours. A finding is identified by its source and key, both of which stay
// stable while the numbers behind them move: memory pressure reads "87% full"
// one moment and "88% the next", and the title changes with it. So an ongoing
// issue updates the row it already has instead of adding one per measurement,
// and its original timestamp is kept so the age of the problem stays visible.
// A different key, or the same key after a long gap, is recorded as a new event.
func (s *Store) SaveFindings(findings []types.Finding) error {
	if len(findings) == 0 {
		return nil
	}

	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin findings transaction: %w", err)
	}
	defer tx.Rollback()

	const recurrenceWindow = 6 * time.Hour
	since := time.Now().Add(-recurrenceWindow).Unix()

	// A finding without a key predates this column, so its title is used instead
	// and those older rows still de-duplicate among themselves.
	update, err := tx.Prepare(`UPDATE findings
		SET severity = ?, title = ?, detail = ?, evidence = ?, advice = ?
		WHERE id = (
			SELECT id FROM findings
			WHERE source = ? AND at > ?
			  AND (
			        (key <> '' AND key = ?)
			     OR (key = '' AND ? = '' AND title = ?)
			  )
			ORDER BY at DESC LIMIT 1
		)`)
	if err != nil {
		return fmt.Errorf("prepare finding update: %w", err)
	}
	defer update.Close()

	insert, err := tx.Prepare(`INSERT INTO findings
		(at, source, key, severity, title, detail, evidence, advice)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare finding insert: %w", err)
	}
	defer insert.Close()

	for _, finding := range findings {
		evidence := strings.Join(finding.Evidence, "\n")

		result, err := update.Exec(
			finding.Severity, finding.Title, finding.Detail, evidence, finding.Advice,
			finding.Source, since, finding.Key, finding.Key, finding.Title,
		)
		if err != nil {
			return fmt.Errorf("update finding: %w", err)
		}

		// Nothing matched, so this issue has not been seen recently.
		if changed, err := result.RowsAffected(); err == nil && changed > 0 {
			continue
		}

		if _, err := insert.Exec(
			time.Now().Unix(), finding.Source, finding.Key, finding.Severity,
			finding.Title, finding.Detail, evidence, finding.Advice,
		); err != nil {
			return fmt.Errorf("insert finding: %w", err)
		}
	}

	return tx.Commit()
}

// RecentFindings returns the newest stored findings.
func (s *Store) RecentFindings(limit int) ([]types.Finding, error) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}

	rows, err := db.Query(`SELECT at, source, key, severity, title, detail, evidence, advice
		FROM findings ORDER BY at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("read findings: %w", err)
	}
	defer rows.Close()

	var findings []types.Finding
	for rows.Next() {
		var finding types.Finding
		var at int64
		var evidence string
		if err := rows.Scan(&at, &finding.Source, &finding.Key, &finding.Severity,
			&finding.Title, &finding.Detail, &evidence, &finding.Advice); err != nil {
			return nil, fmt.Errorf("scan finding: %w", err)
		}
		finding.At = at
		if evidence != "" {
			finding.Evidence = strings.Split(evidence, "\n")
		}
		findings = append(findings, finding)
	}
	return findings, rows.Err()
}

// Setting reads a stored preference.
func (s *Store) Setting(key string) (string, bool) {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return "", false
	}

	var value string
	if err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value); err != nil {
		return "", false
	}
	return value, true
}

// SetSetting stores a preference.
func (s *Store) SetSetting(key, value string) error {
	s.mu.Lock()
	db := s.db
	s.mu.Unlock()
	if db == nil {
		return fmt.Errorf("database is closed")
	}

	_, err := db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("save setting: %w", err)
	}
	return nil
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

// parseIntList is a small helper used by tests and the app fingerprint reader.
func parseIntList(value string) []int {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]int, 0, len(parts))
	for _, part := range parts {
		if number, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			result = append(result, number)
		}
	}
	return result
}
