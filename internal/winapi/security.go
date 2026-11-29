//go:build windows

package winapi

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procOpenProcessToken    = advapi32.NewProc("OpenProcessToken")
	procGetTokenInformation = advapi32.NewProc("GetTokenInformation")

	procGetCurrentProcess = kernel32.NewProc("GetCurrentProcess")
)

const (
	tokenQuery     = 0x0008
	tokenElevation = 20
)

type tokenElevationInfo struct {
	TokenIsElevated uint32
}

// IsElevated reports whether the process holds an elevated token, which
// decides whether protected processes can be terminated.
func IsElevated() bool {
	var token syscall.Handle
	process, _, _ := procGetCurrentProcess.Call()

	ok, _, _ := procOpenProcessToken.Call(
		process,
		uintptr(tokenQuery),
		uintptr(unsafe.Pointer(&token)),
	)
	if ok == 0 {
		return false
	}
	defer syscall.CloseHandle(token)

	var elevation tokenElevationInfo
	var returned uint32
	ok, _, _ = procGetTokenInformation.Call(
		uintptr(token),
		uintptr(tokenElevation),
		uintptr(unsafe.Pointer(&elevation)),
		uintptr(unsafe.Sizeof(elevation)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if ok == 0 {
		return false
	}

	return elevation.TokenIsElevated != 0
}

// DescribeProcessError turns a termination failure into text the UI can show.
// Ending a process fails far more often than it succeeds, so each branch names
// the actual cause instead of surfacing a raw Windows error code.
func DescribeProcessError(err error) string {
	if err == nil {
		return ""
	}

	if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		return "Access denied. This process runs as another user or is protected by Windows. Restart DroidScope as administrator to end it."
	}
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return "Windows rejected the request. The process has already exited."
	}

	message := err.Error()
	lower := strings.ToLower(message)

	switch {
	case strings.Contains(lower, "access is denied"), strings.Contains(lower, "access denied"):
		return "Access denied. This process runs as another user or is protected by Windows. Restart DroidScope as administrator to end it."
	case strings.Contains(lower, "parameter is incorrect"), strings.Contains(lower, "not found"), strings.Contains(lower, "does not exist"), strings.Contains(lower, "no such process"):
		return "The process has already exited."
	case strings.Contains(lower, "openprocess"):
		return "Windows blocked access to this process. It is either protected or owned by another account."
	default:
		return message
	}
}
