package monitor

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/process"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// A process sample needs two readings to compute a CPU percentage. The kernel
// process list reports cumulative CPU time, so the delta between ticks divided
// by elapsed wall time is the usage since the previous sample.
type ProcessCollector struct {
	mu         sync.Mutex
	previous   map[int32]int64
	previousAt time.Time
	cached     []types.ProcessInfo
	lastError  error
}

func NewProcessCollector() *ProcessCollector {
	return &ProcessCollector{
		previous: map[int32]int64{},
	}
}

func (c *ProcessCollector) Prime() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sampleLocked()
}

// Refresh re-samples immediately, so the UI reflects a terminated process
// without waiting for the next tick.
func (c *ProcessCollector) Refresh() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sampleLocked()
}

func (c *ProcessCollector) Collect() []types.ProcessInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.sampleLocked()

	result := make([]types.ProcessInfo, len(c.cached))
	copy(result, c.cached)
	return result
}

func (c *ProcessCollector) sampleLocked() {
	raw, err := winapi.ListProcesses()
	if err != nil {
		c.lastError = err
		return
	}

	now := time.Now()
	elapsed := now.Sub(c.previousAt).Seconds()
	if c.previousAt.IsZero() || elapsed <= 0 {
		elapsed = 0
	}

	// Percentages are reported as a share of the whole machine, matching the
	// CPU page. Dividing by the logical processor count is what keeps a
	// single-threaded process at ~6% on a 16-thread CPU instead of 100%.
	coreCount := float64(logicalProcessors())

	processes := make([]types.ProcessInfo, 0, len(raw))
	next := make(map[int32]int64, len(raw))

	for _, entry := range raw {
		// PID 0 is the idle accounting bucket, not a process: its CPU time is
		// the time the CPU spent doing nothing. Listing it would put a fake
		// 95% entry at the top of the table.
		if entry.PID == 0 {
			continue
		}

		next[entry.PID] = entry.CPUTime

		cpu := 0.0
		if elapsed > 0 {
			if before, seen := c.previous[entry.PID]; seen && entry.CPUTime >= before {
				delta := float64(entry.CPUTime-before) / 1e7 // 100ns ticks to seconds
				cpu = delta / elapsed * 100 / coreCount
			}
		}

		processes = append(processes, types.ProcessInfo{
			PID:     entry.PID,
			Name:    entry.Name,
			Icon:    processGlyph(entry.Name),
			CPU:     round2(cpu),
			Memory:  round1(float64(entry.WorkingSet) / (1024 * 1024)),
			Status:  processStatus(entry),
			Threads: entry.Threads,
			Handles: entry.Handles,
		})
	}

	c.previous = next
	c.previousAt = now
	c.lastError = nil

	sort.Slice(processes, func(left, right int) bool {
		return processes[left].CPU > processes[right].CPU
	})

	c.cached = processes
}

func processStatus(entry winapi.RawProcess) string {
	if entry.AllSuspended {
		return "Suspended"
	}
	return "Running"
}

// processGlyph picks a short mark for the table, derived from the executable
// name so an app always gets the same glyph. It is a label, not the real icon.
func processGlyph(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "chrome"), strings.Contains(lower, "msedge"),
		strings.Contains(lower, "firefox"), strings.Contains(lower, "brave"):
		return "◉"
	case strings.Contains(lower, "code"), strings.Contains(lower, "devenv"),
		strings.Contains(lower, "idea"), strings.Contains(lower, "droidscope"):
		return "⌘"
	case strings.Contains(lower, "explorer"):
		return "▰"
	case strings.Contains(lower, "svchost"), strings.Contains(lower, "services"),
		strings.Contains(lower, "system"), strings.Contains(lower, "registry"):
		return "⚙"
	case strings.Contains(lower, "powershell"), strings.Contains(lower, "cmd"),
		strings.Contains(lower, "terminal"), strings.Contains(lower, "conhost"):
		return "▸"
	default:
		return "•"
	}
}

// Kill terminates a process and converts the raw Windows failure into a message
// the UI can display, in English.
func (c *ProcessCollector) Kill(pid int32) error {
	return c.KillProcessLang(pid, i18n.EN)
}

// KillProcessLang terminates a process and converts the raw Windows failure into
// a message the UI can display in lang. PIDs 0 and 4 are refused before Windows
// is asked, and the operating system's own refusal text is passed through
// verbatim because it names the real cause.
func (c *ProcessCollector) KillProcessLang(pid int32, lang i18n.Lang) error {
	// PIDs 0 and 4 are the idle and system pseudo-processes; Windows cannot
	// terminate them and reporting access denied would be misleading.
	if pid <= 4 {
		return &KillError{Message: i18n.T(lang, "process.kill.system", nil)}
	}

	target, err := process.NewProcess(pid)
	if err != nil {
		return &KillError{Message: i18n.T(lang, "process.kill.exited", nil)}
	}

	if err := target.Kill(); err != nil {
		return &KillError{Message: winapi.DescribeProcessError(err)}
	}

	return nil
}

// KillError carries a message already written for display.
type KillError struct {
	Message string
}

func (e *KillError) Error() string {
	return e.Message
}

func (c *ProcessCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}
