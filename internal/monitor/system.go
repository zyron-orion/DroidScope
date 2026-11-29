package monitor

import (
	"os/user"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/host"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// Static OS and board data changes only across a reboot, so it is cached and
// refreshed on a long interval rather than on every tick.
const systemRefreshInterval = 5 * time.Minute

type SystemCollector struct {
	mu        sync.Mutex
	info      types.SystemInfo
	infoAt    time.Time
	infoOK    bool
	lastError error
}

func NewSystemCollector() *SystemCollector {
	return &SystemCollector{}
}

func (c *SystemCollector) Refresh() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshLocked()
}

func (c *SystemCollector) Info() types.SystemInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.infoOK || time.Since(c.infoAt) > systemRefreshInterval {
		c.refreshLocked()
	}

	info := c.info
	// Uptime is the only field that changes every second.
	if uptime, err := host.Uptime(); err == nil {
		info.UptimeSec = uptime
	}
	return info
}

func (c *SystemCollector) refreshLocked() {
	info := c.info

	if details, err := host.Info(); err == nil {
		info.Hostname = details.Hostname
		if info.OSName == "" {
			info.OSName = strings.TrimSpace(details.Platform)
		}
		if info.OSVersion == "" {
			info.OSVersion = strings.TrimSpace(details.PlatformVersion)
		}
		info.Architecture = normalizeArch(details.KernelArch)
		info.UptimeSec = details.Uptime
	} else {
		c.lastError = err
	}

	if osInfo, err := winapi.QueryOperatingSystem(); err == nil {
		if osInfo.Caption != "" {
			info.OSName = osInfo.Caption
		}
		info.OSVersion = osInfo.Version
		info.OSBuild = osInfo.Build
		if arch := normalizeArch(osInfo.Architecture); arch != "" {
			info.Architecture = arch
		}
		info.BootTime = osInfo.LastBootTime
		if info.Username == "" {
			info.Username = osInfo.RegisteredUser
		}
	} else {
		c.lastError = err
	}

	// Win32_OperatingSystem reports Version as the internal 10.0.<build> number,
	// which repeats OSBuild. Prefer the marketing release name when the registry
	// has it, and fall back to the internal version otherwise.
	if release := WindowsRelease(); release != "" {
		info.OSVersion = release
	}

	if computer, err := winapi.QueryComputerSystem(); err == nil {
		info.Manufacturer = computer.Manufacturer
		info.Model = computer.Model
	} else {
		c.lastError = err
	}

	if board, err := winapi.QueryMotherboard(); err == nil {
		parts := nonEmpty(board.Manufacturer, board.Product)
		info.Motherboard = strings.Join(parts, " ")
	} else {
		c.lastError = err
	}

	if bios, err := winapi.QueryBIOS(); err == nil {
		info.BIOS = strings.TrimSpace(bios.Manufacturer + " " + bios.Version)
		info.BIOSDate = bios.ReleaseDate
	} else {
		c.lastError = err
	}

	if gpus, err := winapi.QueryGPU(); err == nil {
		names := make([]string, 0, len(gpus))
		for _, gpu := range gpus {
			names = append(names, gpu.Name)
		}
		info.GPU = names
	} else {
		c.lastError = err
	}

	if info.Username == "" {
		if current, err := user.Current(); err == nil {
			info.Username = current.Username
		}
	}

	c.info = info
	c.infoOK = true
	c.infoAt = time.Now()
}

func (c *SystemCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}

func normalizeArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64", "x86_64", "64-bit":
		return "x64"
	case "386", "x86", "32-bit":
		return "x86"
	case "arm64", "aarch64":
		return "ARM64"
	case "":
		return ""
	default:
		return arch
	}
}

func nonEmpty(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
