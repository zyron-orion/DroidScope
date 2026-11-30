package monitor

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// The merge is the whole point of the page: a device with a problem, a device
// with no driver at all and a working device must be told apart, and the driver
// table must be joined to the device tree even though the two classes spell the
// same identifier with different casing.
func TestBuildDriverReportMergesAndClassifies(t *testing.T) {
	devices := []winapi.PnPDevice{
		{
			Name:                   "Intel USB 3.0 controller",
			DeviceID:               `PCI\VEN_8086&DEV_9C31&SUBSYS_0000&REV_03\3&11583659&0&E8`,
			Status:                 "Error",
			PNPClass:               "USB",
			Manufacturer:           "Intel Corporation",
			ConfigManagerErrorCode: 10,
		},
		{
			Name:                   "Unknown device",
			DeviceID:               `ACPI\UNKNOWN01\1`,
			Status:                 "Error",
			ConfigManagerErrorCode: 28,
		},
		{
			Name:                   "Realtek Ethernet",
			DeviceID:               `PCI\VEN_10EC&DEV_8168\4&1`,
			Status:                 "OK",
			PNPClass:               "Net",
			Manufacturer:           "Realtek",
			ConfigManagerErrorCode: 0,
		},
		{
			Name:                   "Base system device",
			DeviceID:               `PCI\VEN_80EE&DEV_CAFE\5&2`,
			Status:                 "OK",
			ConfigManagerErrorCode: 0,
		},
		{
			Name:                   "Motherboard resources",
			DeviceID:               `ACPI\PNP0C02\6`,
			Status:                 "OK",
			PNPClass:               "System",
			ConfigManagerErrorCode: 0,
		},
		{
			Name:                   "   ",
			DeviceID:               `ROOT\BLANK\7`,
			Status:                 "OK",
			PNPClass:               "System",
			ConfigManagerErrorCode: 0,
		},
		{
			DeviceID:               `ROOT\NAMEDBYDRIVER\8`,
			Status:                 "OK",
			ConfigManagerErrorCode: 0,
		},
	}

	drivers := []winapi.SignedDriver{
		{
			DeviceName:    "Intel USB 3.0 controller",
			DeviceID:      `pci\ven_8086&dev_9c31&subsys_0000&rev_03\3&11583659&0&e8`,
			DriverVersion: "10.0.18362.1",
			Manufacturer:  "Intel",
			DeviceClass:   "USB",
			InfName:       "usbxhci.inf",
			DriverDate:    time.Date(2021, 4, 6, 0, 0, 0, 0, time.UTC),
			IsSigned:      true,
		},
		{
			DeviceName:    "Realtek Ethernet",
			DeviceID:      `PCI\VEN_10EC&DEV_8168\4&1`,
			DriverVersion: "10.42.526.2021",
			Manufacturer:  "Realtek",
			DeviceClass:   "Net",
			InfName:       "rt640x64.inf",
			IsSigned:      false,
		},
		{
			DeviceName:  "Driven name",
			DeviceID:    `ROOT\NAMEDBYDRIVER\8`,
			DeviceClass: "System",
			IsSigned:    true,
		},
	}

	report := buildDriverReport(devices, drivers)

	if report.Total != len(devices) {
		t.Fatalf("total = %d, want %d", report.Total, len(devices))
	}
	if len(report.Devices) != len(devices) {
		t.Fatalf("devices = %d, want %d", len(report.Devices), len(devices))
	}

	byID := map[string]types.DriverDevice{}
	for _, device := range report.Devices {
		byID[strings.ToLower(device.DeviceID)] = device
	}

	usb := byID[`pci\ven_8086&dev_9c31&subsys_0000&rev_03\3&11583659&0&e8`]
	if !usb.Problem {
		t.Error("a device with error code 10 must be a problem")
	}
	if usb.Unknown {
		t.Error("a device with error code 10 is not an unknown device")
	}
	if !usb.Signed {
		t.Error("the driver matched by lowercase id must be reported as signed")
	}
	if usb.DriverVersion != "10.0.18362.1" || usb.InfName != "usbxhci.inf" {
		t.Errorf("driver details not filled: version %q inf %q", usb.DriverVersion, usb.InfName)
	}
	if usb.DriverDate != time.Date(2021, 4, 6, 0, 0, 0, 0, time.UTC).Unix() {
		t.Errorf("driver date = %d, want the date the driver row carries", usb.DriverDate)
	}
	if usb.ErrorCode != 10 || usb.Status != "Error" {
		t.Errorf("error code %d and status %q must be passed through", usb.ErrorCode, usb.Status)
	}

	missing := byID[`acpi\unknown01\1`]
	if !missing.Problem {
		t.Error("error code 28 sets the problem flag too: the code is not zero")
	}
	if !missing.Unknown {
		t.Error("error code 28 means no driver is installed, which is unknown")
	}
	if missing.Signed {
		t.Error("a device with no driver cannot be signed")
	}

	realtek := byID[`pci\ven_10ec&dev_8168\4&1`]
	if realtek.Problem || realtek.Unknown {
		t.Error("a working device with a driver is neither a problem nor unknown")
	}
	if realtek.Signed {
		t.Error("an unsigned driver must not be reported as signed")
	}
	if realtek.DriverVersion != "10.42.526.2021" {
		t.Errorf("driver version = %q, want the matched row", realtek.DriverVersion)
	}

	bare := byID[`pci\ven_80ee&dev_cafe\5&2`]
	if !bare.Unknown {
		t.Error("a device without a driver and without a class is unknown")
	}
	if bare.Problem {
		t.Error("a device without a driver but with error code 0 is not a problem")
	}

	resources := byID[`acpi\pnp0c02\6`]
	if resources.Unknown {
		t.Error("a device without a driver but with a real class is not unknown")
	}
	if resources.Signed {
		t.Error("a device without a driver is not signed")
	}

	blank := byID[`root\blank\7`]
	if !blank.Unknown {
		t.Error("a device with no name and no driver is unknown")
	}
	if blank.Name != `ROOT\BLANK\7` {
		t.Errorf("a nameless device must be labelled with its identifier, got %q", blank.Name)
	}

	named := byID[`root\namedbydriver\8`]
	if named.Unknown {
		t.Error("a device named by its driver row is not unknown")
	}
	if named.Name != "Driven name" {
		t.Errorf("name = %q, want the driver row to fill the blank", named.Name)
	}
	if !named.Signed {
		t.Error("the matched driver is signed")
	}

	if report.ProblemCount != 2 {
		t.Errorf("problem count = %d, want 2", report.ProblemCount)
	}
	if report.UnknownCount != 3 {
		t.Errorf("unknown count = %d, want 3", report.UnknownCount)
	}
	if report.UnsignedCount != 5 {
		t.Errorf("unsigned count = %d, want 5", report.UnsignedCount)
	}
}

// The page is a triage list, so what is broken comes first and what never got a
// driver comes second. Equal ranks stay in name order.
func TestBuildDriverReportSortsProblemsThenUnknown(t *testing.T) {
	devices := []winapi.PnPDevice{
		{Name: "Zulu controller", DeviceID: `PCI\ZULU`, PNPClass: "USB", ConfigManagerErrorCode: 10},
		{Name: "Charlie port", DeviceID: `ACPI\CHARLIE`, PNPClass: "System"},
		{Name: "delta modem", DeviceID: `PCI\DELTA`},
		{Name: "alpha port", DeviceID: `ACPI\ALPHA`, PNPClass: "System"},
		{Name: "Bravo port", DeviceID: `ACPI\BRAVO`, PNPClass: "System"},
	}

	report := buildDriverReport(devices, nil)

	want := []string{"Zulu controller", "delta modem", "alpha port", "Bravo port", "Charlie port"}
	if len(report.Devices) != len(want) {
		t.Fatalf("devices = %d, want %d", len(report.Devices), len(want))
	}
	for index, name := range want {
		if report.Devices[index].Name != name {
			got := make([]string, 0, len(report.Devices))
			for _, device := range report.Devices {
				got = append(got, device.Name)
			}
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// The counts describe the machine, not the slice that was handed to the page.
func TestBuildDriverReportCountsWholeListBeforeCap(t *testing.T) {
	devices := make([]winapi.PnPDevice, 0, 405)
	for index := 0; index < 405; index++ {
		device := winapi.PnPDevice{
			Name:     fmt.Sprintf("Device %04d", index),
			DeviceID: fmt.Sprintf(`ACPI\DEV%04d`, index),
			PNPClass: "System",
			Status:   "OK",
		}
		if index < 3 {
			device.ConfigManagerErrorCode = 10
		}
		devices = append(devices, device)
	}

	report := buildDriverReport(devices, nil)

	if report.Total != 405 {
		t.Errorf("total = %d, want 405", report.Total)
	}
	if report.ProblemCount != 3 {
		t.Errorf("problem count = %d, want 3", report.ProblemCount)
	}
	if report.UnsignedCount != 405 {
		t.Errorf("unsigned count = %d, want 405 devices without a driver", report.UnsignedCount)
	}
	if len(report.Devices) != maxDriverDevices {
		t.Fatalf("devices = %d, want the cap %d", len(report.Devices), maxDriverDevices)
	}
	if report.Total <= len(report.Devices) {
		t.Error("the total must still count the devices the cap dropped")
	}

	if !report.Devices[0].Problem || !report.Devices[2].Problem {
		t.Error("the capped list must still lead with the devices that are broken")
	}
	if report.Devices[3].Problem {
		t.Error("only three devices were broken")
	}
	if name := report.Devices[maxDriverDevices-1].Name; name == "" {
		t.Error("the capped list ends with a real device")
	}
}

// collectWithFixtures points the collector's two queries at fixtures and counts
// how often the device tree is read.
func collectWithFixtures(t *testing.T, devices []winapi.PnPDevice, drivers []winapi.SignedDriver) *int {
	t.Helper()

	calls := 0
	originalPnP, originalSigned := queryPnP, querySignedDrivers
	queryPnP = func() ([]winapi.PnPDevice, error) {
		calls++
		return devices, nil
	}
	querySignedDrivers = func() ([]winapi.SignedDriver, error) {
		return drivers, nil
	}
	t.Cleanup(func() {
		queryPnP = originalPnP
		querySignedDrivers = originalSigned
	})

	return &calls
}

func TestDriverCollectorCachesUntilRefresh(t *testing.T) {
	devices := []winapi.PnPDevice{{Name: "Controller", DeviceID: `PCI\ONE`, PNPClass: "USB"}}
	drivers := []winapi.SignedDriver{{DeviceID: `pci\one`, DriverVersion: "1.2.3", IsSigned: true}}
	calls := collectWithFixtures(t, devices, drivers)

	collector := NewDriverCollector()

	first := collector.Collect()
	second := collector.Collect()
	if *calls != 1 {
		t.Fatalf("device tree read %d times, want the cached report reused", *calls)
	}
	if first.Total != second.Total || first.Total != 1 {
		t.Fatalf("totals %d and %d, want 1", first.Total, second.Total)
	}
	if first.At == 0 {
		t.Error("a fresh report carries the time it was measured")
	}

	// The report is shared with the page, so editing it must not touch the cache.
	second.Devices[0].Name = "edited"
	if got := collector.Collect(); got.Devices[0].Name != "Controller" {
		t.Fatalf("cache was edited through a returned report: %q", got.Devices[0].Name)
	}

	collector.Refresh()
	if *calls != 2 {
		t.Fatalf("refresh read the device tree %d times, want 2", *calls)
	}
}

// A failed query must not blank a page that was correct a second ago.
func TestDriverCollectorKeepsPreviousReportOnError(t *testing.T) {
	devices := []winapi.PnPDevice{
		{Name: "Controller", DeviceID: `PCI\ONE`, PNPClass: "USB"},
		{Name: "Port", DeviceID: `ACPI\TWO`, PNPClass: "System"},
	}
	calls := collectWithFixtures(t, devices, nil)
	collector := NewDriverCollector()

	good := collector.Refresh()
	if *calls != 1 || good.Total != 2 {
		t.Fatalf("first refresh: %d calls, total %d", *calls, good.Total)
	}

	originalPnP := queryPnP
	queryPnP = func() ([]winapi.PnPDevice, error) {
		return nil, errors.New("WMI is unavailable")
	}
	t.Cleanup(func() { queryPnP = originalPnP })

	failed := collector.Refresh()
	if failed.Error == "" {
		t.Fatal("a failed query must be reported, not hidden behind stale data")
	}
	if failed.Total != good.Total || len(failed.Devices) != len(good.Devices) {
		t.Fatalf("the previous devices were dropped: total %d, devices %d", failed.Total, len(failed.Devices))
	}
	if failed.At != good.At {
		t.Error("the kept report must keep its original measurement time")
	}

	// The error stays visible until a query succeeds again.
	if cached := collector.Collect(); cached.Error == "" {
		t.Error("the error must survive a cached read")
	}
}

func TestDriverCollectorReturnsEmptySlicesOnFirstError(t *testing.T) {
	originalPnP := queryPnP
	queryPnP = func() ([]winapi.PnPDevice, error) {
		return nil, errors.New("WMI is unavailable")
	}
	t.Cleanup(func() { queryPnP = originalPnP })

	report := NewDriverCollector().Collect()
	if report.Error == "" {
		t.Fatal("a failed first query must be reported")
	}
	if report.Devices == nil {
		t.Fatal("devices must be an empty slice, not nil")
	}
	if len(report.Devices) != 0 || report.Total != 0 {
		t.Fatalf("total %d, devices %d, want an empty report", report.Total, len(report.Devices))
	}
}

// The live test walks the real device tree, so it only runs when asked. It is
// the only check that the column lists still exist on this machine's WMI.
func TestDriverCollectorLive(t *testing.T) {
	if os.Getenv("DROIDSCOPE_LIVE_WMI") != "1" {
		t.Skip("set DROIDSCOPE_LIVE_WMI=1 to query the real device tree")
	}

	report := NewDriverCollector().Refresh()
	if report.Error != "" {
		t.Fatalf("query failed: %s", report.Error)
	}
	if report.Total == 0 {
		t.Fatal("no devices were reported")
	}
	if report.Total < len(report.Devices) {
		t.Errorf("total %d is smaller than the %d devices returned", report.Total, len(report.Devices))
	}
	if len(report.Devices) > maxDriverDevices {
		t.Errorf("devices %d exceed the cap %d", len(report.Devices), maxDriverDevices)
	}

	t.Logf("devices=%d problems=%d unknown=%d unsigned=%d",
		report.Total, report.ProblemCount, report.UnknownCount, report.UnsignedCount)

	problems := 0
	dated := 0
	for _, device := range report.Devices {
		if device.Problem {
			problems++
			if problems == 1 {
				t.Logf("problem device: %s (%s) code=%d class=%s signed=%t",
					device.Name, device.DeviceID, device.ErrorCode, device.Class, device.Signed)
			}
		}
		// A driver date is the proof that the DMTF datetime column decoded, and
		// not into a zero the page would show as "unknown".
		if device.DriverDate > 0 {
			dated++
			if dated == 1 {
				t.Logf("driver sample: %s version=%s inf=%s date=%s signed=%t",
					device.Name, device.DriverVersion, device.InfName,
					time.Unix(device.DriverDate, 0).UTC().Format("2006-01-02"), device.Signed)
			}
		}
		if device.Signed {
			continue
		}
		t.Logf("unsigned device: %s (%s) class=%s driver=%s",
			device.Name, device.DeviceID, device.Class, device.DriverVersion)
	}
	if dated == 0 {
		t.Error("no device reported a driver date")
	}
	if problems == 0 {
		t.Log("no problem device on this machine")
	}
}
