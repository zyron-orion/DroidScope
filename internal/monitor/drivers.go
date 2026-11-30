package monitor

import (
	"sort"
	"strings"
	"sync"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	driverRefreshInterval = 5 * time.Minute

	// maxDriverDevices keeps the payload small enough to render. A broken
	// machine can list well over a thousand nodes, and the first four hundred
	// already start with everything that is wrong.
	maxDriverDevices = 400
)

// queryPnP and querySignedDrivers are the two WMI calls behind the page. They
// are variables so a test can merge fixtures instead of taking minutes to walk
// the real device tree.
var (
	queryPnP           = winapi.QueryPnPEntities
	querySignedDrivers = winapi.QuerySignedDrivers
)

// DriverCollector joins the plug-and-play device tree with the driver table.
//
// Both queries enumerate every device on the machine and cost seconds on a real
// system, so the merged report is cached for five minutes. A refresh allowed to
// fail keeps the previous report and only adds the error line: a transient WMI
// failure must not blank a page that was correct a second ago.
type DriverCollector struct {
	mu     sync.Mutex
	cached types.DriverReport
	loaded bool // an attempt has been made, successful or not
	lastAt time.Time
}

func NewDriverCollector() *DriverCollector {
	return &DriverCollector{}
}

// Collect returns the cached report, re-reading the sources when the interval
// has passed.
func (c *DriverCollector) Collect() types.DriverReport {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.loaded || time.Since(c.lastAt) >= driverRefreshInterval {
		c.loadLocked()
	}
	return copyDriverReport(c.cached)
}

// Refresh queries the device tree now instead of waiting for the interval.
func (c *DriverCollector) Refresh() types.DriverReport {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.loadLocked()
	return copyDriverReport(c.cached)
}

// loadLocked reads both classes and replaces the cache. Callers must hold c.mu.
func (c *DriverCollector) loadLocked() {
	report := c.cached

	devices, err := queryPnP()
	var drivers []winapi.SignedDriver
	if err == nil {
		drivers, err = querySignedDrivers()
	}

	if err != nil {
		// The previous devices and counts stay as they were; only the error is
		// new, so the page can say the picture is stale rather than empty.
		report.Error = err.Error()
	} else {
		report = buildDriverReport(devices, drivers)
		report.At = time.Now().Unix()
	}

	c.cached = report
	c.lastAt = time.Now()
	c.loaded = true
}

// buildDriverReport merges the two classes by DeviceID, classifies each device
// and orders the result. It is pure: every input comes from its arguments.
func buildDriverReport(devices []winapi.PnPDevice, drivers []winapi.SignedDriver) types.DriverReport {
	byID := make(map[string]winapi.SignedDriver, len(drivers))
	for _, driver := range drivers {
		deviceID := strings.ToLower(strings.TrimSpace(driver.DeviceID))
		if deviceID == "" {
			continue
		}
		// A staged driver can be listed more than once. A signed row wins over
		// an unsigned one, because calling a working device unsigned is the
		// worse of the two mistakes.
		if existing, ok := byID[deviceID]; ok && (existing.IsSigned || !driver.IsSigned) {
			continue
		}
		byID[deviceID] = driver
	}

	entries := make([]types.DriverDevice, 0, len(devices))
	for _, device := range devices {
		entry := types.DriverDevice{
			Name:         strings.TrimSpace(device.Name),
			Class:        strings.TrimSpace(device.PNPClass),
			Manufacturer: strings.TrimSpace(device.Manufacturer),
			DeviceID:     strings.TrimSpace(device.DeviceID),
			Status:       strings.TrimSpace(device.Status),
			ErrorCode:    device.ConfigManagerErrorCode,
			Problem:      device.ConfigManagerErrorCode != 0,
		}

		// The device tree leaves the name blank for a few pseudo-devices, and
		// the driver table repeats the blank row, so this is decided before the
		// join fills anything in.
		named := entry.Name != ""

		// The device tree and the driver table spell the same identifier with
		// different casing, so the join cannot be exact.
		driver, hasDriver := byID[strings.ToLower(entry.DeviceID)]
		if hasDriver {
			// A driver row names the device even when the tree row is blank,
			// and it is the only class that knows the driver's own class.
			if !named {
				entry.Name = strings.TrimSpace(driver.DeviceName)
			}
			if entry.Class == "" {
				entry.Class = strings.TrimSpace(driver.DeviceClass)
			}
			if entry.Manufacturer == "" {
				entry.Manufacturer = strings.TrimSpace(driver.Manufacturer)
			}
			entry.Signed = driver.IsSigned
			entry.DriverVersion = strings.TrimSpace(driver.DriverVersion)
			entry.InfName = strings.TrimSpace(driver.InfName)
			if !driver.DriverDate.IsZero() {
				entry.DriverDate = driver.DriverDate.Unix()
			}
		}

		// The root enumerator is one of the rows with no name anywhere, and a
		// blank line on the page would be unreadable. Its own identifier is the
		// only label left, and it says more than an empty string does.
		if entry.Name == "" {
			entry.Name = entry.DeviceID
		}

		// Code 28 is "the drivers for this device are not installed", the
		// clearest sign that the machine is missing something. A device with no
		// driver and nothing else to call it is unknown for the same reason.
		entry.Unknown = device.ConfigManagerErrorCode == 28 ||
			(!hasDriver && (!named || unknownDriverClass(entry.Class)))

		entries = append(entries, entry)
	}

	// The counts describe the whole machine, so they are taken before the cap
	// trims the list the page receives.
	report := types.DriverReport{Total: len(entries)}
	for _, entry := range entries {
		if entry.Problem {
			report.ProblemCount++
		}
		if entry.Unknown {
			report.UnknownCount++
		}
		if !entry.Signed {
			report.UnsignedCount++
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		left, right := driverRank(entries[i]), driverRank(entries[j])
		if left != right {
			return left < right
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	if len(entries) > maxDriverDevices {
		entries = entries[:maxDriverDevices]
	}
	report.Devices = entries
	return report
}

// driverRank groups the page by what needs attention: problems first, then the
// devices that never got a driver, then everything that works.
func driverRank(entry types.DriverDevice) int {
	switch {
	case entry.Problem:
		return 0
	case entry.Unknown:
		return 1
	default:
		return 2
	}
}

func unknownDriverClass(class string) bool {
	return class == "" || strings.EqualFold(class, "Unknown")
}

// copyDriverReport hands out an independent slice, so a caller cannot edit the
// cache through the report it was given.
func copyDriverReport(report types.DriverReport) types.DriverReport {
	devices := make([]types.DriverDevice, len(report.Devices))
	copy(devices, report.Devices)
	report.Devices = devices
	return report
}
