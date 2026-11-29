//go:build windows

package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// GetIfTable2 returns every interface's counters in one syscall. gopsutil's
// implementation enumerates interfaces with net.Interfaces() and then calls
// GetIfEntry2 once per adapter, which on a machine with a VPN stack means a few
// dozen syscalls per tick. One table read costs a fraction of that.
var (
	procGetIfTable2  = iphlpapi.NewProc("GetIfTable2")
	procFreeMibTable = iphlpapi.NewProc("FreeMibTable")
)

// ifFlagFilter marks a filter interface: a lightweight miniport stacked on top
// of a real adapter (QoS Packet Scheduler, VPN callouts, capture drivers). These
// rows report the same octet counters as the adapter underneath them, so adding
// them to a total counts the same bytes several times over. They are skipped.
//
// See the bitfield in MIB_IF_ROW2: HardwareInterface is bit 0, FilterInterface
// bit 1.
const ifFlagFilter = 0x02

// IfCounter is one interface's cumulative byte counters.
type IfCounter struct {
	Index uint32
	Name  string
	Recv  uint64
	Sent  uint64
}

// InterfaceCounters reads all interface counters in a single call.
func InterfaceCounters() ([]IfCounter, error) {
	var table *windows.MibIfTable2

	ret, _, err := procGetIfTable2.Call(uintptr(unsafe.Pointer(&table)))
	if ret != 0 {
		return nil, err
	}
	if table == nil {
		return nil, ErrNoData
	}
	defer procFreeMibTable.Call(uintptr(unsafe.Pointer(table)))

	count := int(table.NumEntries)
	if count <= 0 {
		return nil, ErrNoData
	}

	// The rows are contiguous after NumEntries, so index them through a slice
	// and let the runtime do the bounds checking.
	rows := unsafe.Slice(&table.Table[0], count)
	counters := make([]IfCounter, 0, count)
	for index := range rows {
		row := &rows[index]

		// Filter miniports duplicate their parent's octets; counting them would
		// multiply the totals by the number of layered drivers.
		if row.InterfaceAndOperStatusFlags&ifFlagFilter != 0 {
			continue
		}

		counters = append(counters, IfCounter{
			Index: row.InterfaceIndex,
			Name:  windows.UTF16ToString(row.Alias[:]),
			Recv:  row.InOctets,
			Sent:  row.OutOctets,
		})
	}
	return counters, nil
}
