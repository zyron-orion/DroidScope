package monitor

import (
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// secureBootState reads the firmware state Windows maintains in the registry.
// It reports unavailable rather than guessing when the key is absent, which is
// the normal case on a legacy BIOS install.
func secureBootState() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, registry.QUERY_VALUE)
	if err != nil {
		return "Not available (legacy BIOS or key missing)"
	}
	defer key.Close()

	value, _, err := key.GetIntegerValue("UEFISecureBootEnabled")
	if err != nil {
		return "Not available"
	}
	if value == 1 {
		return "Enabled"
	}
	return "Disabled"
}

// hypervisorState reports whether the CPU exposes firmware virtualization.
func hypervisorState() string {
	if windows.IsProcessorFeaturePresent(windows.PF_VIRT_FIRMWARE_ENABLED) {
		return "Firmware virtualization enabled"
	}
	return "Not reported"
}

// WindowsRelease returns the marketing release name, such as "24H2", which is
// what a user recognises as their Windows version. It is empty when the registry
// has no DisplayVersion, which happens on older builds.
func WindowsRelease() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer key.Close()

	release, _, err := key.GetStringValue("DisplayVersion")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(release)
}
