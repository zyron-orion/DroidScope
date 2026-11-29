//go:build windows

package winapi

import (
	"encoding/binary"
	"net"
	"syscall"
	"time"
	"unsafe"
)

var (
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")

	procIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
	procIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
)

const (
	icmpSuccess     = 0
	icmpReplyBuffer = 512
)

// Pinger sends ICMP echo requests through the Windows ICMP helper API. It uses
// raw ICMP, so unlike a TCP dial it does not measure the gateway's TLS stack.
type Pinger struct {
	handle uintptr
	open   bool
}

func NewPinger() *Pinger {
	handle, _, _ := procIcmpCreateFile.Call()
	if handle == 0 || handle == uintptr(syscall.InvalidHandle) {
		return &Pinger{}
	}
	return &Pinger{handle: handle, open: true}
}

func (p *Pinger) Close() {
	if p == nil || !p.open {
		return
	}
	procIcmpCloseHandle.Call(p.handle)
	p.open = false
}

// Ping returns the round trip time in milliseconds. A non-nil error means the
// host did not answer inside the timeout or the address could not be used.
func (p *Pinger) Ping(target string, timeout time.Duration) (float64, error) {
	if p == nil || !p.open {
		return 0, syscall.EINVAL
	}

	address := net.ParseIP(target).To4()
	if address == nil {
		return 0, syscall.EINVAL
	}

	payload := make([]byte, 32)
	reply := make([]byte, icmpReplyBuffer)

	sent, _, _ := procIcmpSendEcho.Call(
		p.handle,
		uintptr(binary.LittleEndian.Uint32(address)),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		0,
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(len(reply)),
		uintptr(timeout.Milliseconds()),
	)
	if sent == 0 {
		return 0, syscall.ETIMEDOUT
	}

	// ICMP_ECHO_REPLY: Address, Status, RoundTripTime, DataSize, Reserved, Data...
	status := binary.LittleEndian.Uint32(reply[4:8])
	if status != icmpSuccess {
		return 0, syscall.ETIMEDOUT
	}

	roundTrip := binary.LittleEndian.Uint32(reply[8:12])
	return float64(roundTrip), nil
}
