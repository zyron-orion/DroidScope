// Snapshot dumps one real reading from every engine to JSON, so the frontend can
// be verified against genuine backend output instead of hand-written fixtures.
//
// The engines now render their prose in the language they are asked for, so the
// snapshot holds one complete payload per language. The render check then serves
// the matching set when the stub's SetLanguage is called.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/monitor"
	"droidscope/internal/report"
	"droidscope/internal/store"
)

// registry mirrors the bound API surface for one language.
type registry struct {
	Overview      any `json:"overview"`
	Processes     any `json:"processes"`
	Hardware      any `json:"hardware"`
	AppInfo       any `json:"appInfo"`
	Timeline      any `json:"timeline"`
	TimelineStats any `json:"timelineStats"`
	Diagnosis     any `json:"diagnosis"`
	Fingerprint   any `json:"fingerprints"`
	Thermal       any `json:"thermal"`
	Network       any `json:"networkDetail"`
	Bottleneck    any `json:"bottleneck"`
	Leaks         any `json:"leaks"`
	Profiles      any `json:"profiles"`
	Health        any `json:"health"`
	Storage       any `json:"storageStats"`
	Self          any `json:"selfUsage"`
	DefaultPath   any `json:"defaultReportPath"`
}

func collect(sampler *monitor.Sampler, lang i18n.Lang) registry {
	language := string(lang)
	return registry{
		Overview:      sampler.Overview(),
		Processes:     sampler.Processes(),
		Hardware:      sampler.Hardware(language),
		AppInfo:       sampler.App(),
		Timeline:      sampler.Timeline("1h"),
		TimelineStats: sampler.TimelineStats(language),
		Diagnosis:     sampler.Diagnosis(language),
		Fingerprint:   sampler.Fingerprints(language),
		Thermal:       sampler.Thermal(language),
		Network:       sampler.NetworkDetail(language),
		Bottleneck:    sampler.Bottleneck(language),
		Leaks:         sampler.Leaks(language),
		Profiles:      sampler.Profiles(language),
		Health:        sampler.Health(language),
		Storage:       sampler.StorageStats(language),
		Self:          sampler.SelfUsage(),
	}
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

	// Force one rollup so the hourly path is real.
	_ = st.RollupHour()

	out := map[string]registry{
		string(i18n.EN): collect(sampler, i18n.EN),
		string(i18n.FA): collect(sampler, i18n.FA),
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
	// The report is deliberately English: the PDF encoder only carries WinAnsi.
	if len(os.Args) > 4 {
		data := report.Data{
			Generated:  time.Now(),
			App:        sampler.App(),
			Overview:   sampler.Overview(),
			Hardware:   sampler.Hardware(string(i18n.EN)),
			Processes:  sampler.Processes(),
			Diagnosis:  sampler.Diagnosis(string(i18n.EN)),
			Bottleneck: sampler.Bottleneck(string(i18n.EN)),
			Health:     sampler.Health(string(i18n.EN)),
			Thermal:    sampler.Thermal(string(i18n.EN)),
			Network:    sampler.NetworkDetail(string(i18n.EN)),
			Apps:       sampler.Fingerprints(string(i18n.EN)).Apps,
			Timeline:   sampler.Timeline("24h"),
			Leaks:      sampler.Leaks(string(i18n.EN)),
		}
		stats := sampler.StorageStats(string(i18n.EN))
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
