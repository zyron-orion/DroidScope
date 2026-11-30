package monitor

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"droidscope/internal/store"
)

// liveSampler builds a real sampler backed by a throwaway database and waits for
// its first complete pass. It is the closest thing to the running application
// that a test can hold.
func liveSampler(t *testing.T) *Sampler {
	t.Helper()

	path := filepath.Join(t.TempDir(), "live.db")
	st, err := store.OpenAt(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	st.StartFlusher()

	sampler := NewSampler("test", "test", false)
	sampler.AttachStore(st)
	sampler.Start(context.Background())

	t.Cleanup(func() { sampler.Close() })

	done := make(chan struct{})
	go func() {
		sampler.WaitReady()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(45 * time.Second):
		t.Fatal("the sampler did not become ready")
	}

	// Let the slower engines run at least once.
	time.Sleep(1500 * time.Millisecond)
	return sampler
}

// finite fails the test if a value is NaN or infinite. A score or pressure of
// +Inf would render as garbage and is always a division that lost its guard.
func finite(t *testing.T, label string, value float64) {
	t.Helper()
	if math.IsNaN(value) || math.IsInf(value, 0) {
		t.Errorf("%s is not finite: %v", label, value)
	}
}

func withinRange(t *testing.T, label string, value, low, high float64) {
	t.Helper()
	finite(t, label, value)
	if value < low || value > high {
		t.Errorf("%s is %v, outside %v..%v", label, value, low, high)
	}
}

// TestSamplerApiSurface calls every accessor the UI can reach and checks that
// each one returns coherent values. This is where a nil map, an unguarded
// division or a stale pointer shows up.
func TestSamplerApiSurface(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real sampler")
	}

	sampler := liveSampler(t)

	t.Run("overview", func(t *testing.T) {
		overview := sampler.Overview()
		if overview.Timestamp == 0 {
			t.Fatal("overview has no timestamp")
		}
		withinRange(t, "cpu usage", overview.CPU.Usage, 0, 100)
		withinRange(t, "memory used percent", overview.Memory.UsedPercent, 0, 100)
		withinRange(t, "storage used percent", overview.Storage.UsedPercent, 0, 100)
		if overview.Memory.Total == 0 {
			t.Error("total memory is zero")
		}
		if overview.CPU.Cores == 0 || overview.CPU.Threads == 0 {
			t.Errorf("cpu topology missing: %d cores, %d threads",
				overview.CPU.Cores, overview.CPU.Threads)
		}
		if len(overview.CPU.CoreLoads) != overview.CPU.Threads {
			t.Errorf("expected %d core loads, got %d",
				overview.CPU.Threads, len(overview.CPU.CoreLoads))
		}
		for index, load := range overview.CPU.CoreLoads {
			if load.Load < 0 || load.Load > 100 {
				t.Errorf("core %d load out of range: %v", index, load.Load)
			}
		}
		for _, drive := range overview.Storage.Drives {
			if drive.Total <= 0 {
				t.Errorf("drive %s reports no capacity", drive.Mount)
			}
			if drive.Used > drive.Total+0.001 {
				t.Errorf("drive %s uses %.1f of %.1f GB", drive.Mount, drive.Used, drive.Total)
			}
		}
	})

	t.Run("processes", func(t *testing.T) {
		processes := sampler.Processes()
		if len(processes) < 10 {
			t.Fatalf("expected a real process list, got %d entries", len(processes))
		}

		seen := make(map[int32]bool, len(processes))
		for _, process := range processes {
			if process.PID == 0 {
				t.Error("PID 0 (System Idle) must not be listed")
			}
			if seen[process.PID] {
				t.Errorf("PID %d listed twice", process.PID)
			}
			seen[process.PID] = true

			if process.Name == "" {
				t.Errorf("PID %d has no name", process.PID)
			}
			if process.CPU < 0 || process.CPU > 100 {
				t.Errorf("%s reports CPU %v", process.Name, process.CPU)
			}
			if process.Memory < 0 {
				t.Errorf("%s reports memory %v", process.Name, process.Memory)
			}
		}
	})

	t.Run("metrics", func(t *testing.T) {
		for _, rangeID := range []string{"1m", "5m", "15m", "1h", "6h", "24h", "7d", "30d"} {
			points := sampler.Metrics(rangeID, -1)
			for _, point := range points {
				if point.CPU < 0 || point.CPU > 100 {
					t.Errorf("%s: cpu %v out of range", rangeID, point.CPU)
				}
				if point.Memory < 0 || point.Memory > 100 {
					t.Errorf("%s: memory %v out of range", rangeID, point.Memory)
				}
			}
			traffic := sampler.Traffic(rangeID)
			for _, point := range traffic {
				if point.Download < 0 || point.Upload < 0 {
					t.Errorf("%s: negative transfer rate", rangeID)
				}
			}
		}

		// A single-core read must not panic on any index the UI can send.
		threads := sampler.Overview().CPU.Threads
		for _, core := range []int{-1, 0, threads / 2, threads - 1, threads, threads + 5} {
			_ = sampler.Metrics("1m", core)
		}
	})

	t.Run("hardware", func(t *testing.T) {
		hardware := sampler.Hardware("en")
		if hardware.DataSource == "" {
			t.Error("hardware has no data source")
		}
	})

	t.Run("diagnosis", func(t *testing.T) {
		diagnosis := sampler.Diagnosis("en")
		if diagnosis.RulesRun == 0 {
			t.Error("no rules ran")
		}
		if diagnosis.Headline == "" {
			t.Error("diagnosis has no headline")
		}
		for _, finding := range diagnosis.Findings {
			if finding.Title == "" {
				t.Error("a finding has no title")
			}
			switch finding.Severity {
			case "critical", "warning", "notice", "info":
			default:
				t.Errorf("unknown severity %q", finding.Severity)
			}
			if finding.Advice == "" {
				t.Errorf("%q has no advice", finding.Title)
			}
		}
	})

	t.Run("bottleneck", func(t *testing.T) {
		verdict := sampler.Bottleneck("en")
		switch verdict.Primary {
		case "CPU", "Memory", "Disk", "Network", "GPU", "Combination", "none", "unknown":
		default:
			t.Errorf("unexpected primary %q", verdict.Primary)
		}
		if verdict.Primary == "GPU" {
			t.Error("GPU must never be named as the bottleneck")
		}
		for _, signal := range verdict.Signals {
			withinRange(t, "signal "+signal.Name+" pressure", signal.Pressure, 0, 100)
			if signal.Name == "GPU" && signal.Available {
				t.Error("GPU reported as available without a counter")
			}
		}
	})

	t.Run("health", func(t *testing.T) {
		health := sampler.Health("en")
		withinRange(t, "health score", float64(health.Score), 0, 100)
		if health.Grade == "" {
			t.Error("health has no grade")
		}
		if len(health.Categories) != 5 {
			t.Errorf("expected 5 categories, got %d", len(health.Categories))
		}
		for _, category := range health.Categories {
			if !category.Available {
				continue
			}
			withinRange(t, "category "+category.Key, float64(category.Score), 0, 100)
		}
		if health.Available > health.Total {
			t.Errorf("%d available of %d", health.Available, health.Total)
		}
		// The current evaluation must be in the series from the first pass.
		if len(health.History) == 0 {
			t.Error("health history is empty right after an evaluation")
		}
	})

	t.Run("thermal", func(t *testing.T) {
		thermal := sampler.Thermal("en")
		withinRange(t, "thermal pressure score", float64(thermal.PressureScore), 0, 100)
		if len(thermal.SourcesTried) == 0 {
			t.Error("the probe log is empty; it must record what was attempted")
		}
		if thermal.Available {
			if thermal.CPUTemp == nil {
				t.Error("thermal is available but has no temperature")
			} else {
				withinRange(t, "cpu temperature", *thermal.CPUTemp, -20, 150)
			}
		} else if thermal.CPUTemp != nil {
			t.Error("thermal is unavailable but still reports a temperature")
		}
		for _, sensor := range thermal.Sensors {
			if sensor.Source == "" {
				t.Errorf("sensor %q has no source", sensor.Label)
			}
		}
	})

	t.Run("network", func(t *testing.T) {
		network := sampler.NetworkDetail("en")
		if network.DownloadBps < 0 || network.UploadBps < 0 {
			t.Error("negative transfer rate")
		}
		for _, app := range network.Apps {
			withinRange(t, "app share "+app.Name, app.Share, 0, 100)
			if app.RecvBps < 0 || app.SendBps < 0 {
				t.Errorf("%s has a negative rate", app.Name)
			}
		}
		for _, entry := range network.Connections {
			if entry.Protocol == "" || entry.State == "" {
				t.Error("a connection is missing its protocol or state")
			}
			if entry.LocalPort == 0 {
				t.Error("a connection has no local port")
			}
		}
		if network.PerProcessNote == "" {
			t.Error("the per-process estimate must be labelled")
		}
	})

	t.Run("leaks", func(t *testing.T) {
		report := sampler.Leaks("en")
		if report.WindowMinutes <= 0 {
			t.Error("leak report has no window")
		}
		for _, suspect := range report.Suspects {
			if suspect.GrowthMB <= 0 {
				t.Errorf("%s flagged without growth", suspect.Name)
			}
			if suspect.Confidence == "" {
				t.Errorf("%s has no confidence", suspect.Name)
			}
			if len(suspect.Evidence) == 0 {
				t.Errorf("%s flagged without evidence", suspect.Name)
			}
			finite(t, "leak slope "+suspect.Name, suspect.SlopeMBPerMin)
		}
	})

	t.Run("fingerprints", func(t *testing.T) {
		payload := sampler.Fingerprints("en")
		if payload.Note == "" {
			t.Error("the fingerprint payload must explain itself")
		}
		for _, app := range payload.Apps {
			if app.Name == "" {
				t.Error("a profile has no name")
			}
			if app.Samples < 2 {
				t.Errorf("%s exposed with %d samples", app.Name, app.Samples)
			}
			if app.MemPeak < app.MemAvg {
				t.Errorf("%s: peak %.1f below average %.1f", app.Name, app.MemPeak, app.MemAvg)
			}
			switch app.Trend {
			case "rising", "falling", "steady", "new":
			default:
				t.Errorf("%s has unknown trend %q", app.Name, app.Trend)
			}
		}
	})

	t.Run("profiles", func(t *testing.T) {
		payload := sampler.Profiles("en")
		if len(payload.Profiles) != 4 {
			t.Fatalf("expected 4 profiles, got %d", len(payload.Profiles))
		}
		active := 0
		for _, profile := range payload.Profiles {
			if profile.Name == "" || profile.Description == "" {
				t.Errorf("profile %q is incomplete", profile.ID)
			}
			if len(profile.Options) == 0 {
				t.Errorf("%s lists no options", profile.ID)
			}
			if profile.Active {
				active++
			}
		}
		if active > 1 {
			t.Errorf("%d profiles claim to be active at once", active)
		}
		if payload.ApplyNote == "" {
			t.Error("the profile page must state what a profile changes")
		}
	})

	t.Run("timeline", func(t *testing.T) {
		for _, rangeID := range []string{"1m", "1h", "24h", "7d", "30d", "bogus"} {
			for _, point := range sampler.Timeline(rangeID) {
				if point.Samples <= 0 {
					t.Errorf("%s: a bucket has no samples", rangeID)
				}
				withinRange(t, rangeID+" cpu", point.CPU, 0, 100)
			}
		}

		stats := sampler.TimelineStats("en")
		if stats.Path == "" {
			t.Error("timeline stats have no database path")
		}
		if stats.Retention == "" {
			t.Error("timeline stats do not describe retention")
		}
	})

	t.Run("self usage", func(t *testing.T) {
		usage := sampler.SelfUsage()
		withinRange(t, "self cpu", usage.CPUPercent, 0, 100*100)
		if usage.MemoryMB <= 0 {
			t.Errorf("self usage reports %.1f MB", usage.MemoryMB)
		}
		if usage.Goroutines <= 0 {
			t.Error("goroutine count missing")
		}
	})
}

// Clearing history must clear what is on screen too. Before this, the database
// was emptied while the charts and the application profiles kept showing the
// samples the user had just deleted.
func TestPurgeHistoryClearsMemoryToo(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real sampler")
	}

	sampler := liveSampler(t)

	// Wait until there is something to clear. Application profiles need two
	// observations, which are thirty seconds apart.
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if len(sampler.Metrics("1m", -1)) > 3 &&
			len(sampler.Timeline("1m")) > 0 &&
			len(sampler.Fingerprints("en").Apps) > 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	before := len(sampler.Metrics("1m", -1))
	if before == 0 {
		t.Fatal("no samples collected to clear")
	}
	if len(sampler.Fingerprints("en").Apps) == 0 {
		t.Fatal("no application profiles collected to clear")
	}

	if err := sampler.PurgeHistory(); err != nil {
		t.Fatalf("purge: %v", err)
	}

	if after := len(sampler.Metrics("1m", -1)); after != 0 {
		t.Errorf("live metrics still hold %d points after purge", after)
	}
	if after := len(sampler.Traffic("1m")); after != 0 {
		t.Errorf("live traffic still holds %d points after purge", after)
	}
	if after := len(sampler.Fingerprints("en").Apps); after != 0 {
		t.Errorf("%d application profiles survived the purge", after)
	}
	if after := len(sampler.Leaks("en").Suspects); after != 0 {
		t.Errorf("%d leak suspects survived the purge", after)
	}
	if after := len(sampler.Timeline("1h")); after != 0 {
		t.Errorf("stored timeline still holds %d points after purge", after)
	}

	// Monitoring must keep working afterwards.
	time.Sleep(2 * time.Second)
	if len(sampler.Metrics("1m", -1)) == 0 {
		t.Error("monitoring did not resume after the purge")
	}
}

// The sampler must survive being closed twice and stay readable afterwards.
// Wails calls Close on shutdown, and a second call happens if the window is
// closed while a call is in flight.
func TestSamplerCloseIsSafeAndIdempotent(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the real sampler")
	}

	path := filepath.Join(t.TempDir(), "close.db")
	st, err := store.OpenAt(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	st.StartFlusher()

	sampler := NewSampler("test", "test", false)
	sampler.AttachStore(st)
	sampler.Start(context.Background())
	sampler.WaitReady()
	time.Sleep(500 * time.Millisecond)

	sampler.Close()

	// A second close must not panic or hang.
	done := make(chan struct{})
	go func() {
		sampler.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the second Close hung")
	}

	// Reading after shutdown must return something sane rather than panic.
	_ = sampler.Overview()
	_ = sampler.Processes()
	_ = sampler.Diagnosis("en")
	_ = sampler.Health("en")
	_ = sampler.Thermal("en")
	_ = sampler.Leaks("en")
	_ = sampler.Profiles("en")
	_ = sampler.Timeline("1h")
	_ = sampler.TimelineStats("en")
	_ = sampler.SelfUsage()

	// The sampler closes the store it was given, so durability is checked by
	// reopening the file from disk: this is what a restart would see.
	reopened, err := store.OpenAt(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()

	stats := reopened.Stats()
	if stats.SampleCount == 0 {
		t.Error("shutdown did not flush any samples to the database")
	}
	if stats.Path != path {
		t.Errorf("reopened the wrong file: %s", stats.Path)
	}
	if err := reopened.LastError(); err != nil {
		t.Errorf("the store reported an error: %v", err)
	}
	if err := reopened.Prune(); err != nil {
		t.Errorf("prune after reopen: %v", err)
	}
}
