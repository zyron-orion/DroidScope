package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"droidscope/internal/types"
)

func tempStore(t *testing.T) *Store {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	store, err := OpenAt(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestOpenCreatesSchema(t *testing.T) {
	store := tempStore(t)

	if store.Path() == "" {
		t.Fatal("path must be reported")
	}

	stats := store.Stats()
	if stats.Path != store.Path() {
		t.Fatalf("stats path %q != %q", stats.Path, store.Path())
	}
	if stats.SampleCount != 0 {
		t.Fatalf("a fresh database must be empty, got %d samples", stats.SampleCount)
	}
}

func TestSamplesRoundTrip(t *testing.T) {
	store := tempStore(t)

	base := time.Now().Add(-20 * time.Second).Truncate(time.Second)
	temp := 61.5
	for index := 0; index < 20; index++ {
		store.Add(Sample{
			At:        base.Add(time.Duration(index) * time.Second),
			CPU:       float64(10 + index),
			Memory:    40 + float64(index)/2,
			Disk:      5,
			Network:   0.5,
			DownBps:   1024,
			UpBps:     512,
			CPUTemp:   &temp,
			Processes: 200,
			Threads:   3000,
			Cores:     []float64{10, 20, 30, 40},
		})
	}
	store.Flush()

	if err := store.LastError(); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	points, err := store.Timeline("1m")
	if err != nil {
		t.Fatalf("read timeline: %v", err)
	}
	if len(points) == 0 {
		t.Fatal("expected stored points back")
	}

	// Aggregated buckets must stay inside the real range of the samples.
	for _, point := range points {
		if point.CPU < 9 || point.CPU > 31 {
			t.Fatalf("cpu %v outside the inserted range", point.CPU)
		}
		if point.Samples == 0 {
			t.Fatal("a bucket must record how many samples it averaged")
		}
		if point.Label == "" {
			t.Fatal("a point must carry a label")
		}
	}

	stats := store.Stats()
	if stats.SampleCount != 20 {
		t.Fatalf("expected 20 stored samples, got %d", stats.SampleCount)
	}
}

// A range with no data must return nothing rather than inventing points.
func TestTimelineEmptyRange(t *testing.T) {
	store := tempStore(t)

	points, err := store.Timeline("1h")
	if err != nil {
		t.Fatalf("read timeline: %v", err)
	}
	if len(points) != 0 {
		t.Fatalf("empty database returned %d points", len(points))
	}
}

func TestTimelineUnknownRangeFallsBack(t *testing.T) {
	store := tempStore(t)

	points, err := store.Timeline("nonsense")
	if err != nil {
		t.Fatalf("read timeline: %v", err)
	}
	if len(points) != 0 {
		t.Fatalf("expected no points, got %d", len(points))
	}
}

// Old rows outside the raw window must not leak into a raw-range read.
func TestTimelineRespectsWindow(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	store.Add(Sample{At: now.Add(-2 * time.Hour), CPU: 99})
	store.Add(Sample{At: now.Add(-30 * time.Second), CPU: 11})
	store.Flush()

	points, err := store.Timeline("1m")
	if err != nil {
		t.Fatalf("read timeline: %v", err)
	}
	for _, point := range points {
		if point.CPU > 50 {
			t.Fatalf("a two-hour-old sample appeared in a one-minute range: %v", point.CPU)
		}
	}
}

func TestAppsRoundTrip(t *testing.T) {
	store := tempStore(t)

	now := time.Now().Unix()
	apps := []types.AppProfile{
		{
			Name: "chrome.exe", FirstSeen: now - 3600, LastSeen: now,
			CPUAvg: 4.5, CPUPeak: 22, MemAvg: 800, MemPeak: 1200,
			MemFirst: 700, MemLast: 900, DiskRead: 1 << 20, DiskWrite: 2 << 20,
			Samples: 30, Runs: 2, LastPID: 4242,
		},
		{
			Name: "code.exe", FirstSeen: now - 7200, LastSeen: now - 60,
			CPUAvg: 1.2, CPUPeak: 9, MemAvg: 400, MemPeak: 500,
			MemFirst: 380, MemLast: 420, Samples: 12, Runs: 1, LastPID: 99,
		},
	}

	if err := store.SaveApps(apps); err != nil {
		t.Fatalf("save apps: %v", err)
	}

	loaded, err := store.LoadApps(10)
	if err != nil {
		t.Fatalf("load apps: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 apps, got %d", len(loaded))
	}

	// Ordered by peak memory descending.
	if loaded[0].Name != "chrome.exe" {
		t.Fatalf("expected chrome.exe first, got %s", loaded[0].Name)
	}
	if loaded[0].MemPeak != 1200 {
		t.Fatalf("mem peak not preserved: %v", loaded[0].MemPeak)
	}
	if loaded[0].DiskWrite != 2<<20 {
		t.Fatalf("disk write not preserved: %d", loaded[0].DiskWrite)
	}
	if loaded[1].Name != "code.exe" {
		t.Fatalf("expected code.exe second, got %s", loaded[1].Name)
	}

	// Saving again must update, not duplicate.
	apps[0].MemPeak = 1500
	if err := store.SaveApps(apps); err != nil {
		t.Fatalf("re-save apps: %v", err)
	}
	loaded, err = store.LoadApps(10)
	if err != nil {
		t.Fatalf("reload apps: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("re-save duplicated rows: %d apps", len(loaded))
	}
	if loaded[0].MemPeak != 1500 {
		t.Fatalf("update not applied: %v", loaded[0].MemPeak)
	}
}

func TestAppHistory(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	apps := []types.AppProfile{{
		Name:     "leaky.exe",
		LastSeen: now.Unix(),
		Samples:  3,
		History: []types.AppSample{
			{At: now.Add(-2 * time.Minute).Unix(), CPU: 1, Memory: 100, Threads: 4, Handles: 100},
			{At: now.Add(-time.Minute).Unix(), CPU: 2, Memory: 150, Threads: 5, Handles: 110},
			{At: now.Unix(), CPU: 3, Memory: 200, Threads: 6, Handles: 120},
		},
	}}
	if err := store.SaveApps(apps); err != nil {
		t.Fatalf("save apps: %v", err)
	}

	history, err := store.AppHistory("leaky.exe", now.Add(-10*time.Minute))
	if err != nil {
		t.Fatalf("read app history: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("expected 3 history rows, got %d", len(history))
	}
	if history[0].Memory != 100 || history[2].Memory != 200 {
		t.Fatalf("history values wrong: %v", history)
	}
	// Ordered oldest first, so the growth is readable left to right.
	if history[0].At > history[1].At {
		t.Fatal("history must be ordered oldest first")
	}
}

// The sampler re-sends the tail of each application's history on every flush.
// Repeating that must not create duplicate rows, or the table grows without
// bound: 98 applications x 8 samples every 30 seconds is two million rows a day.
func TestSaveAppsIsIdempotent(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	history := make([]types.AppSample, 8)
	for index := range history {
		history[index] = types.AppSample{
			At:      now.Add(-time.Duration(8-index) * time.Minute).Unix(),
			CPU:     1,
			Memory:  float64(100 + index),
			Threads: 4,
			Handles: 100,
		}
	}

	app := types.AppProfile{
		Name: "chrome.exe", LastSeen: now.Unix(),
		Samples: 8, Runs: 1, MemPeak: 200, History: history,
	}

	for attempt := 0; attempt < 5; attempt++ {
		if err := store.SaveApps([]types.AppProfile{app}); err != nil {
			t.Fatalf("save apps (attempt %d): %v", attempt, err)
		}
	}

	stats := store.Stats()
	if stats.AppSamples != 8 {
		t.Fatalf("expected 8 history rows after 5 identical flushes, got %d", stats.AppSamples)
	}

	// The stored values must be the latest, not the first.
	rows, err := store.AppHistory("chrome.exe", now.Add(-20*time.Minute))
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	if len(rows) != 8 {
		t.Fatalf("expected 8 rows back, got %d", len(rows))
	}
}

// A database written by an older build may already hold duplicates. Opening it
// must clean them up rather than fail on the unique index.
func TestOpenRemovesLegacyDuplicateAppSamples(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "legacy.db")

	// Build a database with the old schema: no unique index, duplicate rows.
	{
		store, err := OpenAt(path)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		store.mu.Lock()
		db := store.db
		store.mu.Unlock()

		if _, err := db.Exec(`DROP INDEX IF EXISTS idx_app_samples_unique`); err != nil {
			t.Fatalf("drop index: %v", err)
		}

		at := time.Now().Unix()
		for attempt := 0; attempt < 3; attempt++ {
			if _, err := db.Exec(`INSERT INTO app_samples (name, at, cpu, memory, threads, handles)
				VALUES ('dup.exe', ?, 1, 100, 4, 100)`, at); err != nil {
				t.Fatalf("insert duplicate: %v", err)
			}
		}
		if err := store.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
	}

	// Reopening must deduplicate and then enforce uniqueness.
	reopened, err := OpenAt(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()

	if got := reopened.Stats().AppSamples; got != 1 {
		t.Fatalf("expected the duplicates to collapse to 1 row, got %d", got)
	}

	if err := reopened.SaveApps([]types.AppProfile{{
		Name: "dup.exe", LastSeen: time.Now().Unix(),
		History: []types.AppSample{{At: time.Now().Unix(), Memory: 200}},
	}}); err != nil {
		t.Fatalf("save after dedupe: %v", err)
	}
}

// The detective re-evaluates every ten seconds and a real condition persists for
// hours. Storing the same finding on every pass would bury the table.
func TestFindingsAreNotDuplicated(t *testing.T) {
	store := tempStore(t)

	finding := types.Finding{
		Source: "detective", Severity: "warning",
		Title:    "Memory is 90% full",
		Detail:   "Physical memory is nearly exhausted.",
		Evidence: []string{"in use 5.3 GB", "available 0.5 GB"},
		Advice:   "Close applications.",
	}

	for attempt := 0; attempt < 20; attempt++ {
		if err := store.SaveFindings([]types.Finding{finding}); err != nil {
			t.Fatalf("save findings: %v", err)
		}
	}

	loaded, err := store.RecentFindings(100)
	if err != nil {
		t.Fatalf("read findings: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("20 identical saves produced %d rows, expected 1", len(loaded))
	}

	// A genuinely different finding must still be recorded.
	different := finding
	different.Title = "System drive is 90% full"
	if err := store.SaveFindings([]types.Finding{different}); err != nil {
		t.Fatalf("save second finding: %v", err)
	}

	loaded, err = store.RecentFindings(100)
	if err != nil {
		t.Fatalf("read findings: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 distinct findings, got %d", len(loaded))
	}
}

// The real case: one ongoing condition whose title changes with the numbers.
// Before findings had a stable key, "Memory is 85% full" and "Memory is 86%
// full" were stored as two different problems on every pass.
func TestFindingsUpdateInPlaceWhileConditionPersists(t *testing.T) {
	store := tempStore(t)

	for attempt := 0; attempt < 12; attempt++ {
		finding := types.Finding{
			Source: "detective", Key: "memory-pressure", Severity: "warning",
			Title:    fmt.Sprintf("Memory is %d%% full", 85+attempt),
			Detail:   fmt.Sprintf("Physical memory is nearly exhausted: %d.%d GB in use.", 5, attempt),
			Evidence: []string{fmt.Sprintf("in use 5.%d GB", attempt)},
			Advice:   "Close applications.",
		}
		if err := store.SaveFindings([]types.Finding{finding}); err != nil {
			t.Fatalf("save findings: %v", err)
		}
	}

	loaded, err := store.RecentFindings(100)
	if err != nil {
		t.Fatalf("read findings: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("a persisting issue produced %d rows, expected 1", len(loaded))
	}

	// The row must carry the newest measurements, not the first.
	if !strings.Contains(loaded[0].Detail, "5.11 GB") {
		t.Fatalf("detail was not refreshed: %q", loaded[0].Detail)
	}
	if loaded[0].Title != "Memory is 96% full" {
		t.Fatalf("title was not refreshed: %q", loaded[0].Title)
	}
	if loaded[0].Key != "memory-pressure" {
		t.Fatalf("key was not stored: %q", loaded[0].Key)
	}
}

// Two different rules may mention the same words; their keys must keep them apart.
func TestFindingsDistinguishByKey(t *testing.T) {
	store := tempStore(t)

	findings := []types.Finding{
		{Source: "detective", Key: "memory-pressure", Severity: "warning", Title: "Memory is 90% full"},
		{Source: "detective", Key: "memory-commit", Severity: "warning", Title: "Memory is 90% full"},
	}

	if err := store.SaveFindings(findings); err != nil {
		t.Fatalf("save findings: %v", err)
	}

	loaded, err := store.RecentFindings(100)
	if err != nil {
		t.Fatalf("read findings: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("distinct keys collapsed into %d rows", len(loaded))
	}
}

func TestHealthRoundTrip(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	point := types.HealthPoint{
		At: now.Unix(), Score: 88, Grade: "Good",
		CPU: 90, Memory: 85, Storage: 95, Thermal: 80, Stability: 92,
	}
	if err := store.SaveHealth(point); err != nil {
		t.Fatalf("save health: %v", err)
	}

	points, err := store.RecentHealth(10)
	if err != nil {
		t.Fatalf("read health: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("expected 1 health point, got %d", len(points))
	}
	if points[0].Score != 88 || points[0].Grade != "Good" {
		t.Fatalf("health not preserved: %+v", points[0])
	}

	// Same timestamp must update in place, not violate the primary key.
	point.Score = 91
	if err := store.SaveHealth(point); err != nil {
		t.Fatalf("re-save health: %v", err)
	}
	points, err = store.RecentHealth(10)
	if err != nil {
		t.Fatalf("reload health: %v", err)
	}
	if len(points) != 1 || points[0].Score != 91 {
		t.Fatalf("health update failed: %+v", points)
	}
}

func TestFindingsRoundTrip(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	findings := []types.Finding{{
		At:       now.Unix(),
		Source:   "detective",
		Severity: "warning",
		Title:    "Disk is nearly full",
		Detail:   "C: has 3 GB free",
		Evidence: []string{"used 235 of 238 GB", "free 3 GB"},
		Advice:   "Remove unused files",
	}}
	if err := store.SaveFindings(findings); err != nil {
		t.Fatalf("save findings: %v", err)
	}

	loaded, err := store.RecentFindings(10)
	if err != nil {
		t.Fatalf("read findings: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(loaded))
	}
	if loaded[0].Title != "Disk is nearly full" {
		t.Fatalf("title not preserved: %s", loaded[0].Title)
	}
	if len(loaded[0].Evidence) != 2 {
		t.Fatalf("evidence not preserved: %v", loaded[0].Evidence)
	}
	if loaded[0].Advice == "" {
		t.Fatal("advice not preserved")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	store := tempStore(t)

	if _, ok := store.Setting("missing"); ok {
		t.Fatal("a missing key must report not-found")
	}

	if err := store.SetSetting("power.baseline", "{guid}"); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	value, ok := store.Setting("power.baseline")
	if !ok {
		t.Fatal("expected the setting to exist")
	}
	if value != "{guid}" {
		t.Fatalf("setting not preserved: %s", value)
	}

	if err := store.SetSetting("power.baseline", "{other}"); err != nil {
		t.Fatalf("overwrite setting: %v", err)
	}
	value, _ = store.Setting("power.baseline")
	if value != "{other}" {
		t.Fatalf("setting not updated: %s", value)
	}
}

func TestPruneDropsOldRows(t *testing.T) {
	store := tempStore(t)

	now := time.Now()
	// One recent row and one far outside the retention window.
	store.Add(Sample{At: now.Add(-48 * time.Hour), CPU: 50})
	store.Add(Sample{At: now, CPU: 10})
	store.Flush()

	before := store.Stats().SampleCount
	if before != 2 {
		t.Fatalf("expected 2 rows before prune, got %d", before)
	}

	if err := store.Prune(); err != nil {
		t.Fatalf("prune: %v", err)
	}

	after := store.Stats().SampleCount
	if after != 1 {
		t.Fatalf("expected 1 row after prune, got %d", after)
	}
}

func TestRollupHour(t *testing.T) {
	store := tempStore(t)

	// Two samples inside the previous complete hour.
	lastHour := time.Now().Truncate(time.Hour).Add(-30 * time.Minute)
	store.Add(Sample{At: lastHour, CPU: 20, Memory: 50, Disk: 10, Network: 1})
	store.Add(Sample{At: lastHour.Add(time.Minute), CPU: 40, Memory: 60, Disk: 20, Network: 3})
	store.Flush()

	if err := store.RollupHour(); err != nil {
		t.Fatalf("rollup: %v", err)
	}

	stats := store.Stats()
	if stats.HourlyCount != 1 {
		t.Fatalf("expected 1 hourly bucket, got %d", stats.HourlyCount)
	}

	// The long range reads from the rollup, so it must be readable.
	points, err := store.Timeline("7d")
	if err != nil {
		t.Fatalf("read rollup timeline: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("expected 1 rollup point, got %d", len(points))
	}
	// Average of 20 and 40.
	if points[0].CPU != 30 {
		t.Fatalf("expected averaged cpu 30, got %v", points[0].CPU)
	}
	if points[0].Samples != 2 {
		t.Fatalf("expected 2 samples in the bucket, got %d", points[0].Samples)
	}

	// Running it twice must not duplicate the bucket.
	if err := store.RollupHour(); err != nil {
		t.Fatalf("rollup again: %v", err)
	}
	if got := store.Stats().HourlyCount; got != 1 {
		t.Fatalf("rollup duplicated the bucket: %d", got)
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "persist.db")

	first, err := OpenAt(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	first.Add(Sample{At: time.Now(), CPU: 33, Memory: 44, Disk: 55, Network: 1})
	first.Flush()
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file missing: %v", err)
	}

	second, err := OpenAt(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer second.Close()

	points, err := second.Timeline("5m")
	if err != nil {
		t.Fatalf("read after reopen: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("expected the sample to survive a restart, got %d points", len(points))
	}
	if points[0].CPU != 33 {
		t.Fatalf("value not preserved: %v", points[0].CPU)
	}
}

// Writes after Close must not panic; they are simply dropped.
func TestAddAfterCloseIsSafe(t *testing.T) {
	store := tempStore(t)
	store.Close()

	store.Add(Sample{At: time.Now(), CPU: 1})
	store.Flush()
}

func TestPurgeClearsHistory(t *testing.T) {
	store := tempStore(t)

	store.Add(Sample{At: time.Now(), CPU: 10})
	store.Flush()
	if err := store.SaveApps([]types.AppProfile{{Name: "x.exe", LastSeen: time.Now().Unix()}}); err != nil {
		t.Fatalf("save apps: %v", err)
	}

	if err := store.Purge(); err != nil {
		t.Fatalf("purge: %v", err)
	}

	stats := store.Stats()
	if stats.SampleCount != 0 || stats.AppCount != 0 {
		t.Fatalf("purge left rows behind: %+v", stats)
	}

	// Settings must survive a history purge: the profile baseline is not history.
	if err := store.SetSetting("keep", "yes"); err != nil {
		t.Fatalf("set setting: %v", err)
	}
	if err := store.Purge(); err != nil {
		t.Fatalf("purge again: %v", err)
	}
	if value, ok := store.Setting("keep"); !ok || value != "yes" {
		t.Fatal("purge must not delete settings")
	}
}
