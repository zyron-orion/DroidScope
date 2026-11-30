package monitor

import (
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"droidscope/internal/i18n"
)

// secureBootStatus is the firmware state as read, before it is written in a
// language: which value the registry held, or why it could not be read. Keeping
// the case rather than a finished sentence is what lets the hardware sheet show
// the same measurement in English or Persian.
type secureBootStatus int

const (
	secureBootEnabled secureBootStatus = iota
	secureBootDisabled
	secureBootUnavailable
	secureBootLegacyUnavailable
)

// secureBootRead reads the firmware state Windows maintains in the registry.
// It reports unavailable rather than guessing when the key is absent, which is
// the normal case on a legacy BIOS install.
func secureBootRead() secureBootStatus {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\SecureBoot\State`, registry.QUERY_VALUE)
	if err != nil {
		return secureBootLegacyUnavailable
	}
	defer key.Close()

	value, _, err := key.GetIntegerValue("UEFISecureBootEnabled")
	if err != nil {
		return secureBootUnavailable
	}
	if value == 1 {
		return secureBootEnabled
	}
	return secureBootDisabled
}

// text writes the state in lang.
func (s secureBootStatus) text(lang i18n.Lang) string {
	switch s {
	case secureBootEnabled:
		return i18n.T(lang, "hardware.secureBoot.enabled", nil)
	case secureBootDisabled:
		return i18n.T(lang, "hardware.secureBoot.disabled", nil)
	case secureBootUnavailable:
		return i18n.T(lang, "hardware.secureBoot.unavailable", nil)
	default:
		return i18n.T(lang, "hardware.secureBoot.legacyUnavailable", nil)
	}
}

// secureBootState reports the firmware state in English.
func secureBootState() string {
	return secureBootStateLang(i18n.EN)
}

// secureBootStateLang reports the firmware state in lang.
func secureBootStateLang(lang i18n.Lang) string {
	return secureBootRead().text(lang)
}

// hypervisorStatus reports whether the CPU exposes firmware virtualization.
type hypervisorStatus int

const (
	hypervisorFirmwareEnabled hypervisorStatus = iota
	hypervisorNotReported
)

// hypervisorRead asks the processor feature flags.
func hypervisorRead() hypervisorStatus {
	if windows.IsProcessorFeaturePresent(windows.PF_VIRT_FIRMWARE_ENABLED) {
		return hypervisorFirmwareEnabled
	}
	return hypervisorNotReported
}

// text writes the state in lang.
func (s hypervisorStatus) text(lang i18n.Lang) string {
	if s == hypervisorFirmwareEnabled {
		return i18n.T(lang, "hardware.hypervisor.enabled", nil)
	}
	return i18n.T(lang, "hardware.hypervisor.notReported", nil)
}

// hypervisorState reports whether the CPU exposes firmware virtualization, in
// English.
func hypervisorState() string {
	return hypervisorStateLang(i18n.EN)
}

// hypervisorStateLang reports whether the CPU exposes firmware virtualization in
// lang.
func hypervisorStateLang(lang i18n.Lang) string {
	return hypervisorRead().text(lang)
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
