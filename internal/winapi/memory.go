//go:build windows

package winapi

import (
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type MemoryStatus struct {
	LoadPercent   float64
	TotalPhys     uint64
	AvailPhys     uint64
	TotalPageFile uint64
	AvailPageFile uint64
}

// GlobalMemoryStatusEx reports physical memory including memory the OS holds
// back from WMI's FreePhysicalMemory, and it costs microseconds.
func GlobalMemory() (MemoryStatus, error) {
	var status memoryStatusEx
	status.Length = uint32(unsafe.Sizeof(status))

	ok, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 {
		return MemoryStatus{}, err
	}

	return MemoryStatus{
		LoadPercent:   float64(status.MemoryLoad),
		TotalPhys:     status.TotalPhys,
		AvailPhys:     status.AvailPhys,
		TotalPageFile: status.TotalPageFile,
		AvailPageFile: status.AvailPageFile,
	}, nil
}
