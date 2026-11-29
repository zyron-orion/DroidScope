//go:build windows

package winapi

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

// PDH is the only API that exposes disk throughput and processor frequency
// without administrator rights. WMI performance classes are slower and the
// IOCTL_DISK_PERFORMANCE path requires elevation.
var (
	pdhDLL = syscall.NewLazyDLL("pdh.dll")

	procPdhOpenQuery              = pdhDLL.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter      = pdhDLL.NewProc("PdhAddEnglishCounterW")
	procPdhAddCounter             = pdhDLL.NewProc("PdhAddCounterW")
	procPdhCollectQueryData       = pdhDLL.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterVal = pdhDLL.NewProc("PdhGetFormattedCounterValue")
	procPdhCloseQuery             = pdhDLL.NewProc("PdhCloseQuery")
)

const (
	pdhFmtDouble = 0x00000200
	pdhValidData = 0x00000000
	pdhNewData   = 0x00000001
)

type pdhFormattedValue struct {
	Status uint32
	Value  float64
}

// Query holds one PDH query with several counters, so a single Collect call
// refreshes every counter at once.
type Query struct {
	mu       sync.Mutex
	handle   uintptr
	counters map[string]uintptr
	missing  map[string]bool
	closed   bool
}

func OpenQuery(paths []string) (*Query, error) {
	var handle uintptr
	if status, _, _ := procPdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&handle))); status != 0 {
		return nil, errors.New("pdh: cannot open query")
	}

	q := &Query{
		handle:   handle,
		counters: make(map[string]uintptr, len(paths)),
		missing:  make(map[string]bool),
	}

	for _, path := range paths {
		name, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			q.missing[path] = true
			continue
		}

		var counter uintptr
		status, _, _ := procPdhAddEnglishCounter.Call(
			handle,
			uintptr(unsafe.Pointer(name)),
			0,
			uintptr(unsafe.Pointer(&counter)),
		)
		// Localized Windows installs reject English names, so retry with the
		// machine's own counter names before giving up.
		if status != 0 {
			status, _, _ = procPdhAddCounter.Call(
				handle,
				uintptr(unsafe.Pointer(name)),
				0,
				uintptr(unsafe.Pointer(&counter)),
			)
		}
		if status != 0 {
			q.missing[path] = true
			continue
		}
		q.counters[path] = counter
	}

	return q, nil
}

func (q *Query) Collect() {
	if q == nil || q.closed {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	procPdhCollectQueryData.Call(q.handle)
}

// Value returns the formatted counter value. Rate counters are already
// converted to per-second values by PDH.
func (q *Query) Value(path string) (float64, bool) {
	if q == nil || q.closed {
		return 0, false
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	counter, ok := q.counters[path]
	if !ok {
		return 0, false
	}

	var value pdhFormattedValue
	var valueType uint32
	status, _, _ := procPdhGetFormattedCounterVal.Call(
		counter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&valueType)),
		uintptr(unsafe.Pointer(&value)),
	)
	if status != 0 {
		return 0, false
	}
	if value.Status != pdhValidData && value.Status != pdhNewData {
		return 0, false
	}
	return value.Value, true
}

func (q *Query) Missing() map[string]bool {
	if q == nil {
		return nil
	}
	return q.missing
}

func (q *Query) Close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	procPdhCloseQuery.Call(q.handle)
}
