//go:build windows

package winapi

import (
	"encoding/binary"
	"fmt"
	"net"
	"syscall"
	"unsafe"
)

var (
	procGetProcessIoCount   = kernel32.NewProc("GetProcessIoCounters")
	procOpenProcess         = kernel32.NewProc("OpenProcess")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
	procGetProcessHandleCnt = kernel32.NewProc("GetProcessHandleCount")
	iphlpapiDLL             = syscall.NewLazyDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapiDLL.NewProc("GetExtendedTcpTable")
)

// ProcessIO is a process's cumulative I/O, straight from the kernel.
type ProcessIO struct {
	ReadOps    uint64
	WriteOps   uint64
	ReadBytes  uint64
	WriteBytes uint64
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

// processQueryLimitedInformation is the least privilege needed to read
// counters. Requesting more would fail on processes owned by other users even
// though the counters themselves are readable.
const processQueryLimitedInformation = 0x1000

// ProcessIOFor reads one process's I/O counters. This works without elevation
// for processes of the current user; protected processes return an error, which
// callers treat as "unavailable" rather than a failure.
func ProcessIOFor(pid int32) (ProcessIO, error) {
	if pid <= 0 {
		return ProcessIO{}, ErrNoData
	}

	handle, _, err := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if handle == 0 {
		return ProcessIO{}, fmt.Errorf("open process %d: %w", pid, err)
	}
	defer procCloseHandle.Call(handle)

	var counters ioCounters
	ret, _, callErr := procGetProcessIoCount.Call(handle, uintptr(unsafe.Pointer(&counters)))
	if ret == 0 {
		return ProcessIO{}, fmt.Errorf("read I/O counters for %d: %w", pid, callErr)
	}

	return ProcessIO{
		ReadOps:    counters.ReadOperationCount,
		WriteOps:   counters.WriteOperationCount,
		ReadBytes:  counters.ReadTransferCount,
		WriteBytes: counters.WriteTransferCount,
	}, nil
}

// TCP states from the Windows IP helper API.
var tcpStates = map[uint32]string{
	1:  "Closed",
	2:  "Listening",
	3:  "SynSent",
	4:  "SynReceived",
	5:  "Established",
	6:  "FinWait1",
	7:  "FinWait2",
	8:  "CloseWait",
	9:  "Closing",
	10: "LastAck",
	11: "TimeWait",
	12: "DeleteTCB",
}

// rawConnection is the layout shared by MIB_TCPROW_OWNER_PID and
// MIB_TCP6ROW_OWNER_PID, decoded into a neutral form.
type rawConnection struct {
	Protocol   string
	LocalAddr  string
	LocalPort  uint16
	RemoteAddr string
	RemotePort uint16
	State      uint32
	PID        uint32
}

// tcpTableRow mirrors MIB_TCPROW_OWNER_PID (IPv4).
type tcpTableRow struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	PID        uint32
}

// tcp6TableRow mirrors MIB_TCP6ROW_OWNER_PID.
type tcp6TableRow struct {
	LocalAddr   [16]byte
	LocalScope  uint32
	LocalPort   uint32
	RemoteAddr  [16]byte
	RemoteScope uint32
	RemotePort  uint32
	State       uint32
	PID         uint32
}

// tcpTable is the header both tables share: a count followed by rows.
type tcpTable struct {
	Count uint32
}

// AF_INET / AF_INET6 and the table class that includes the owning PID.
const (
	afInet                  = 2
	afInet6                 = 23
	tcpTableOwnerPID        = 5
	udpTableOwnerPID        = 1
	errorInsufficientBuffer = 122
)

// TcpConnections lists every TCP endpoint with its owning process. One syscall
// per address family; no per-process handle is needed, so protected processes
// still appear.
func TcpConnections() ([]rawConnection, error) {
	ipv4, err4 := readTcpTable(afInet)
	ipv6, err6 := readTcpTable(afInet6)

	if err4 != nil && err6 != nil {
		return nil, fmt.Errorf("read TCP table: %v / %v", err4, err6)
	}
	return append(ipv4, ipv6...), nil
}

func readTcpTable(family uint32) ([]rawConnection, error) {
	var size uint32
	ret, _, _ := procGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)),
		0, uintptr(family), tcpTableOwnerPID, 0)

	if ret != 0 && ret != errorInsufficientBuffer {
		return nil, fmt.Errorf("size query failed with %d", ret)
	}

	// A machine with no endpoints of this family reports a zero-size table.
	// Taking the address of buffer[0] below would then panic on an empty slice.
	if size == 0 {
		return nil, nil
	}

	for attempt := 0; attempt < 3; attempt++ {
		if size == 0 {
			return nil, nil
		}

		buffer := make([]byte, size)
		ret, _, _ = procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(unsafe.Pointer(&size)),
			0, uintptr(family), tcpTableOwnerPID, 0,
		)
		if ret == errorInsufficientBuffer {
			continue
		}
		if ret != 0 {
			return nil, fmt.Errorf("table read failed with %d", ret)
		}
		return decodeTcpTable(buffer, family), nil
	}
	return nil, fmt.Errorf("TCP table kept growing")
}

func decodeTcpTable(buffer []byte, family uint32) []rawConnection {
	if len(buffer) < 4 {
		return nil
	}

	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	connections := make([]rawConnection, 0, count)
	offset := 4

	for index := 0; index < count; index++ {
		if family == afInet {
			const rowSize = 24
			if offset+rowSize > len(buffer) {
				break
			}
			row := (*tcpTableRow)(unsafe.Pointer(&buffer[offset]))
			connections = append(connections, rawConnection{
				Protocol:   "TCP",
				LocalAddr:  ipv4String(row.LocalAddr),
				LocalPort:  portOf(row.LocalPort),
				RemoteAddr: ipv4String(row.RemoteAddr),
				RemotePort: portOf(row.RemotePort),
				State:      row.State,
				PID:        row.PID,
			})
			offset += rowSize
			continue
		}

		const rowSize = 56
		if offset+rowSize > len(buffer) {
			break
		}
		row := (*tcp6TableRow)(unsafe.Pointer(&buffer[offset]))
		connections = append(connections, rawConnection{
			Protocol:   "TCP6",
			LocalAddr:  net.IP(row.LocalAddr[:]).String(),
			LocalPort:  portOf(row.LocalPort),
			RemoteAddr: net.IP(row.RemoteAddr[:]).String(),
			RemotePort: portOf(row.RemotePort),
			State:      row.State,
			PID:        row.PID,
		})
		offset += rowSize
	}

	return connections
}

// ipv4String converts the little-endian DWORD Windows stores addresses in.
func ipv4String(value uint32) string {
	return net.IPv4(byte(value), byte(value>>8), byte(value>>16), byte(value>>24)).String()
}

// portOf converts a network-order port stored in the high half of a DWORD.
func portOf(value uint32) uint16 {
	return uint16(value>>8) | uint16(value&0xFF)<<8
}

// TCPStateName maps a numeric state to its display name.
func TCPStateName(state uint32) string {
	if name, ok := tcpStates[state]; ok {
		return name
	}
	return "Unknown"
}

// ProcessHandles reports how many kernel handles a process holds. Used as the
// cheapest leak canary for DroidScope itself: a handle count that only climbs
// across a long session means something is not being closed.
func ProcessHandles(pid int32) (uint32, error) {
	handle, _, err := procOpenProcess.Call(
		uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if handle == 0 {
		return 0, fmt.Errorf("open process: %w", err)
	}
	defer procCloseHandle.Call(handle)

	var count uint32
	ret, _, callErr := procGetProcessHandleCnt.Call(handle, uintptr(unsafe.Pointer(&count)))
	if ret == 0 {
		return 0, fmt.Errorf("read handle count: %w", callErr)
	}
	return count, nil
}
