//go:build windows

package winapi

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	ntdll = syscall.NewLazyDLL("ntdll.dll")

	procNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
)

const (
	systemProcessInformation = 5
	statusInfoLengthMismatch = 0xC0000004

	threadStateWaiting  = 5
	waitReasonSuspended = 5
)

type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

// systemProcessInfo mirrors SYSTEM_PROCESS_INFORMATION on x64. Only the fields
// before the thread array are read; the kernel appends one thread array entry
// per thread after this struct.
type systemProcessInfo struct {
	NextEntryOffset              uint32
	NumberOfThreads              uint32
	WorkingSetPrivateSize        int64
	HardFaultCount               uint32
	NumberOfThreadsHighWatermark uint32
	CycleTime                    uint64
	CreateTime                   int64
	UserTime                     int64
	KernelTime                   int64
	ImageName                    unicodeString
	BasePriority                 int32
	_                            uint32
	UniqueProcessID              uintptr
	InheritedFromUniqueProcessID uintptr
	HandleCount                  uint32
	SessionID                    uint32
	UniqueProcessKey             uintptr
	PeakVirtualSize              uintptr
	VirtualSize                  uintptr
	PageFaultCount               uint32
	_                            uint32
	PeakWorkingSetSize           uintptr
	WorkingSetSize               uintptr
	QuotaPeakPagedPoolUsage      uintptr
	QuotaPagedPoolUsage          uintptr
	QuotaPeakNonPagedPoolUsage   uintptr
	QuotaNonPagedPoolUsage       uintptr
	PagefileUsage                uintptr
	PeakPagefileUsage            uintptr
	PrivatePageCount             uintptr
	ReadOperationCount           int64
	WriteOperationCount          int64
	OtherOperationCount          int64
	ReadTransferCount            int64
	WriteTransferCount           int64
	OtherTransferCount           int64
}

type systemThreadInfo struct {
	KernelTime      int64
	UserTime        int64
	CreateTime      int64
	WaitTime        uint32
	_               uint32
	StartAddress    uintptr
	ClientID        [2]uintptr
	Priority        int32
	BasePriority    int32
	ContextSwitches uint32
	ThreadState     uint32
	WaitReason      uint32
	_               uint32
}

// RawProcess is one entry from the kernel process list. CPUTime is user plus
// kernel time in 100ns units and is monotonically increasing per process.
type RawProcess struct {
	PID          int32
	Name         string
	WorkingSet   uint64
	CPUTime      int64
	Threads      int32
	Handles      int32
	AllSuspended bool
	CreateTime   int64
}

const (
	pidIdle   = 0
	pidSystem = 4
)

func queryProcessBuffer() ([]byte, error) {
	size := uint32(1 << 20)

	for attempt := 0; attempt < 6; attempt++ {
		buffer := make([]byte, size)
		var needed uint32

		status, _, _ := procNtQuerySystemInformation.Call(
			uintptr(systemProcessInformation),
			uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(size),
			uintptr(unsafe.Pointer(&needed)),
		)
		if status == 0 {
			return buffer[:needed], nil
		}
		if status == statusInfoLengthMismatch {
			size = needed + 64*1024
			continue
		}
		return nil, fmt.Errorf("NtQuerySystemInformation failed with status 0x%X", uint32(status))
	}

	return nil, fmt.Errorf("process list grew while reading")
}

func utf16String(pointer *uint16, length uint16) string {
	if pointer == nil || length == 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice(pointer, int(length/2)))
}

// ListProcesses reads the whole process table in a single syscall. Unlike a
// handle-per-process loop it also sees protected processes, which is why the
// system process names resolve instead of coming back empty.
func ListProcesses() ([]RawProcess, error) {
	buffer, err := queryProcessBuffer()
	if err != nil {
		return nil, err
	}

	entrySize := int(unsafe.Sizeof(systemProcessInfo{}))
	threadSize := int(unsafe.Sizeof(systemThreadInfo{}))

	processes := make([]RawProcess, 0, 256)
	offset := 0

	for offset+entrySize <= len(buffer) {
		entry := (*systemProcessInfo)(unsafe.Pointer(&buffer[offset]))

		name := utf16String(entry.ImageName.Buffer, entry.ImageName.Length)
		switch uint32(entry.UniqueProcessID) {
		case pidIdle:
			name = "System Idle Process"
		case pidSystem:
			if name == "" {
				name = "System"
			}
		}

		allSuspended := entry.NumberOfThreads > 0
		threadBase := offset + entrySize
		for index := uint32(0); index < entry.NumberOfThreads; index++ {
			threadOffset := threadBase + int(index)*threadSize
			if threadOffset+threadSize > len(buffer) {
				allSuspended = false
				break
			}
			thread := (*systemThreadInfo)(unsafe.Pointer(&buffer[threadOffset]))
			if thread.ThreadState != threadStateWaiting || thread.WaitReason != waitReasonSuspended {
				allSuspended = false
				break
			}
		}

		processes = append(processes, RawProcess{
			PID:          int32(entry.UniqueProcessID),
			Name:         name,
			WorkingSet:   uint64(entry.WorkingSetSize),
			CPUTime:      entry.UserTime + entry.KernelTime,
			Threads:      int32(entry.NumberOfThreads),
			Handles:      int32(entry.HandleCount),
			AllSuspended: allSuspended,
			CreateTime:   entry.CreateTime,
		})

		if entry.NextEntryOffset == 0 {
			break
		}
		offset += int(entry.NextEntryOffset)
	}

	return processes, nil
}

// SystemTotals returns thread and handle counts summed over all processes.
func SystemTotals(processes []RawProcess) (threads int32, handles int32) {
	for _, process := range processes {
		threads += process.Threads
		handles += process.Handles
	}
	return threads, handles
}
