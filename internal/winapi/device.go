//go:build windows

package winapi

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yusufpapurcu/wmi"
)

// PnPDevice is one node of the plug-and-play device tree.
type PnPDevice struct {
	Name, DeviceID, Status, PNPClass, Manufacturer string
	ConfigManagerErrorCode                         uint32
}

type win32PnPEntity struct {
	Name                   string
	DeviceID               string
	Status                 string
	PNPClass               string
	Manufacturer           string
	ConfigManagerErrorCode uint32
}

// win32PnPEntityNoClass is the same row without the class property, for builds
// whose Win32_PnPEntity predates PNPClass.
type win32PnPEntityNoClass struct {
	Name                   string
	DeviceID               string
	Status                 string
	Manufacturer           string
	ConfigManagerErrorCode uint32
}

// QueryPnPEntities lists every plug-and-play device with its status and its
// configuration manager error code. This is the half of the picture that does
// not depend on a driver being installed: Windows enumerates these rows either
// way, which is what makes a missing driver visible.
func QueryPnPEntities() ([]PnPDevice, error) {
	var rows []win32PnPEntity
	err := wmi.Query("SELECT Name, DeviceID, Status, PNPClass, Manufacturer, ConfigManagerErrorCode FROM Win32_PnPEntity", &rows)
	if err != nil {
		// PNPClass arrived in Windows 10. An older build rejects the whole
		// statement over that one property, so the tree is read again without
		// it rather than reporting that the machine has no devices.
		devices, fallbackErr := queryPnPEntitiesWithoutClass()
		if fallbackErr != nil {
			return nil, fmt.Errorf("query Win32_PnPEntity: %w", err)
		}
		return devices, nil
	}

	devices := make([]PnPDevice, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, PnPDevice{
			Name:                   strings.TrimSpace(row.Name),
			DeviceID:               strings.TrimSpace(row.DeviceID),
			Status:                 strings.TrimSpace(row.Status),
			PNPClass:               strings.TrimSpace(row.PNPClass),
			Manufacturer:           strings.TrimSpace(row.Manufacturer),
			ConfigManagerErrorCode: row.ConfigManagerErrorCode,
		})
	}
	if len(devices) == 0 {
		return nil, ErrNoData
	}
	return devices, nil
}

func queryPnPEntitiesWithoutClass() ([]PnPDevice, error) {
	var rows []win32PnPEntityNoClass
	if err := wmi.Query("SELECT Name, DeviceID, Status, Manufacturer, ConfigManagerErrorCode FROM Win32_PnPEntity", &rows); err != nil {
		return nil, err
	}

	devices := make([]PnPDevice, 0, len(rows))
	for _, row := range rows {
		devices = append(devices, PnPDevice{
			Name:                   strings.TrimSpace(row.Name),
			DeviceID:               strings.TrimSpace(row.DeviceID),
			Status:                 strings.TrimSpace(row.Status),
			Manufacturer:           strings.TrimSpace(row.Manufacturer),
			ConfigManagerErrorCode: row.ConfigManagerErrorCode,
		})
	}
	if len(devices) == 0 {
		return nil, ErrNoData
	}
	return devices, nil
}

// SignedDriver is one row of the driver table. DriverDate names the day the
// package was published, not the day it was installed; a zero value means the
// device has never had a driver.
type SignedDriver struct {
	DeviceName, DeviceID, DriverVersion, Manufacturer, DeviceClass, InfName string
	DriverDate                                                              time.Time
	IsSigned                                                                bool
}

// DriverDate is read as text rather than as a time.Time column on purpose: the
// WMI decoder fails the whole row when one datetime is malformed, and a device
// with an empty or odd DriverDate would then cost the entire driver table.
type win32PnPSignedDriver struct {
	DeviceName    string
	DeviceID      string
	DriverVersion string
	Manufacturer  string
	DeviceClass   string
	InfName       string
	DriverDate    string
	IsSigned      bool
}

// QuerySignedDrivers lists the installed driver packages with their version,
// INF and signature state. It is the only class that answers "is this driver
// signed", and it can return the same device more than once when several
// versions of a package are staged.
func QuerySignedDrivers() ([]SignedDriver, error) {
	var rows []win32PnPSignedDriver
	if err := wmi.Query("SELECT DeviceName, DeviceID, DriverVersion, Manufacturer, DeviceClass, InfName, DriverDate, IsSigned FROM Win32_PnPSignedDriver", &rows); err != nil {
		return nil, fmt.Errorf("query Win32_PnPSignedDriver: %w", err)
	}

	drivers := make([]SignedDriver, 0, len(rows))
	for _, row := range rows {
		deviceID := strings.TrimSpace(row.DeviceID)
		if deviceID == "" {
			continue
		}
		drivers = append(drivers, SignedDriver{
			DeviceName:    strings.TrimSpace(row.DeviceName),
			DeviceID:      deviceID,
			DriverVersion: strings.TrimSpace(row.DriverVersion),
			Manufacturer:  strings.TrimSpace(row.Manufacturer),
			DeviceClass:   strings.TrimSpace(row.DeviceClass),
			InfName:       strings.TrimSpace(row.InfName),
			DriverDate:    parseCIMDateTime(row.DriverDate),
			IsSigned:      row.IsSigned,
		})
	}
	if len(drivers) == 0 {
		return nil, ErrNoData
	}
	return drivers, nil
}

// parseCIMDateTime converts a DMTF datetime (20260415000000.000000+000) to the
// instant it names. A date that cannot be read comes back as the zero time,
// which the collector reports as "unknown" instead of inventing a day.
func parseCIMDateTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if len(value) < 8 {
		return time.Time{}
	}

	// The clock is the first fourteen digits; the fraction and the UTC offset
	// follow it, and the offset is what makes the value a real instant instead
	// of a wall clock read on whichever machine happens to read it.
	main, suffix := value, ""
	if zone := strings.IndexAny(value, "+-Zz"); zone > 0 {
		main, suffix = value[:zone], value[zone:]
	}
	if dot := strings.IndexByte(main, '.'); dot > 0 {
		main = main[:dot]
	}
	if len(main) < 14 {
		return time.Time{}
	}

	year, errYear := strconv.Atoi(main[0:4])
	month, errMonth := strconv.Atoi(main[4:6])
	day, errDay := strconv.Atoi(main[6:8])
	hour, errHour := strconv.Atoi(main[8:10])
	minute, errMinute := strconv.Atoi(main[10:12])
	second, errSecond := strconv.Atoi(main[12:14])
	if errYear != nil || errMonth != nil || errDay != nil ||
		errHour != nil || errMinute != nil || errSecond != nil {
		return time.Time{}
	}
	if month < 1 || month > 12 || day < 1 || day > 31 ||
		hour > 23 || minute > 59 || second > 59 {
		return time.Time{}
	}

	date := time.Date(year, time.Month(month), day, hour, minute, second, 0, cimDateTimeZone(suffix))

	// The epoch is this package's "unknown" marker, so a value before it is
	// garbage rather than a usable date.
	if date.Unix() < 0 {
		return time.Time{}
	}
	return date
}

// cimDateTimeZone reads the DMTF UTC offset. The suffix is written as ±hhmm,
// but this machine's own driver dates come as whole minutes (±270 for +04:30),
// so both shapes are accepted. Anything unrecognised is machine-local, which is
// the zone the value was written in anyway.
func cimDateTimeZone(suffix string) *time.Location {
	if suffix == "" {
		return time.Local
	}
	if suffix == "Z" || suffix == "z" {
		return time.UTC
	}
	if suffix[0] != '+' && suffix[0] != '-' {
		return time.Local
	}

	minutes := 0
	switch digits := suffix[1:]; len(digits) {
	case 3:
		value, err := strconv.Atoi(digits)
		if err != nil {
			return time.Local
		}
		minutes = value
	case 4:
		hours, errHours := strconv.Atoi(digits[0:2])
		part, errMinutes := strconv.Atoi(digits[2:4])
		if errHours != nil || errMinutes != nil || part > 59 {
			return time.Local
		}
		minutes = hours*60 + part
	default:
		return time.Local
	}
	if minutes > 24*60 {
		return time.Local
	}

	offset := minutes * 60
	if suffix[0] == '-' {
		offset = -offset
	}
	return time.FixedZone("", offset)
}
