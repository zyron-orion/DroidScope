package monitor

import (
	"sync"

	"github.com/shirou/gopsutil/v4/cpu"
)

var (
	logicalOnce  sync.Once
	logicalCount int
)

// logicalProcessors is read once: the value is fixed for the lifetime of the
// process and every collector needs it.
func logicalProcessors() int {
	logicalOnce.Do(func() {
		count, err := cpu.Counts(true)
		if err != nil || count <= 0 {
			count = 1
		}
		logicalCount = count
	})
	return logicalCount
}
