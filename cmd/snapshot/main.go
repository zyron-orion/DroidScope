// Snapshot dumps one real reading from every engine to JSON, so the frontend can
// be verified against genuine backend output instead of hand-written fixtures.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"droidscope/internal/monitor"
	"droidscope/internal/report"
	"droidscope/internal/store"
)

type payload struct {
	Overview  any `json:"overview"`
	Processes any `json:"processes"`
	Hardware  any `json:"hardware"`
	AppInfo   any `json:"appInfo"`

	Diagnosis   any `json:"diagnosis"`
	Timeline    any `json:"timeline"`
	TimelineS   any `json:"timelineStats"`
	Fingerprint any `json:"fingerprints"`
	Thermal     any `json:"thermal"`
	Network     any `json:"networkDetail"`
	Bottleneck  any `json:"bottleneck"`
	Leaks       any `json:"leaks"`
	Profiles    any `json:"profiles"`
	Health      any `json:"health"`
	Storage     any `json:"storageStats"`
	Self        any `json:"selfUsage"`
	DefaultPath any `json:"defaultReportPath"`
}

func main() {
	dbPath := os.Args[1]

	st, err := store.OpenAt(dbPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "store:", err)
		os.Exit(1)
	}
	st.StartFlusher()

	sampler := monitor.NewSampler("0.2.0", "snapshot", false)
	sampler.AttachStore(st)
	sampler.Start(context.Background())
	defer sampler.Close()

	// Give the sampler time to fill its first windows and let the engines run.
	wait := 22 * time.Second
	if len(os.Args) > 3 {
		if seconds, err := time.ParseDuration(os.Args[3]); err == nil {
			wait = seconds
		}
	}
	time.Sleep(wait)

	// Push a few synthetic-free extra samples by simply waiting: the ticker
	// already produced real ones. Force one rollup so the hourly path is real.
	_ = st.RollupHour()

	out := payload{
		Overview:    sampler.Overview(),
		Processes:   sampler.Processes(),
		Hardware:    sampler.Hardware(),
		AppInfo:     sampler.App(),
		Diagnosis:   sampler.Diagnosis(),
		Timeline:    sampler.Timeline("1h"),
		TimelineS:   sampler.TimelineStats(),
		Fingerprint: sampler.Fingerprints(),
		Thermal:     sampler.Thermal(),
		Network:     sampler.NetworkDetail(),
		Bottleneck:  sampler.Bottleneck(),
		Leaks:       sampler.Leaks(),
		Profiles:    sampler.Profiles(),
		Health:      sampler.Health(),
		Storage:     sampler.StorageStats(),
		Self:        sampler.SelfUsage(),
	}

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, "encode:", err)
		os.Exit(1)
	}

	// Written directly rather than through a shell redirect, which on Windows
	// would re-encode the JSON as UTF-16 and break every reader downstream.
	if len(os.Args) > 2 {
		if err := os.WriteFile(os.Args[2], buffer.Bytes(), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "write:", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %d bytes to %s\n", buffer.Len(), os.Args[2])
	} else {
		os.Stdout.Write(buffer.Bytes())
	}

	// An optional fourth argument produces a diagnostic report through exactly
	// the same path app.go uses, so the PDF can be verified against live data.
	if len(os.Args) > 4 {
		data := report.Data{
			Generated:  time.Now(),
			App:        sampler.App(),
			Overview:   sampler.Overview(),
			Hardware:   sampler.Hardware(),
			Processes:  sampler.Processes(),
			Diagnosis:  sampler.Diagnosis(),
			Bottleneck: sampler.Bottleneck(),
			Health:     sampler.Health(),
			Thermal:    sampler.Thermal(),
			Network:    sampler.NetworkDetail(),
			Apps:       sampler.Fingerprints().Apps,
			Timeline:   sampler.Timeline("24h"),
			Leaks:      sampler.Leaks(),
		}
		stats := sampler.StorageStats()
		data.StorePath = stats.Path
		data.StoreSize = stats.SizeBytes
		data.SampleCount = stats.SampleCount

		result, err := report.Generate(data, report.DefaultOptions(), os.Args[4])
		if err != nil {
			fmt.Fprintln(os.Stderr, "report:", err)
			os.Exit(1)
		}
		fmt.Printf("report: %s (%d bytes, %d pages, %d sections)\n",
			result.Path, result.Bytes, result.Pages, result.Sections)
	}
}
