//go:build windows

package winapi

import (
	"fmt"

	"github.com/yusufpapurcu/wmi"
)

// StorageTemperature is one drive's reported temperature.
type StorageTemperature struct {
	Name    string
	Celsius float64
}

type msAcpiThermalZone struct {
	CurrentTemperature uint32
	InstanceName       string
}

type win32Fan struct {
	Name          string
	DesiredSpeed  uint64
	VariableSpeed bool
	Status        string
	ActiveCooling bool
}

// QueryACPIWarmth reads the raw ACPI thermal zone class. On many machines the
// class is not registered at all, which is reported as an error rather than an
// empty success.
func QueryACPIWarmth() ([]float64, error) {
	var zones []msAcpiThermalZone
	if err := wmi.Query("SELECT CurrentTemperature, InstanceName FROM MSAcpi_ThermalZoneTemperature", &zones); err != nil {
		return nil, err
	}

	values := make([]float64, 0, len(zones))
	for _, zone := range zones {
		// The class reports tenths of a Kelvin.
		if zone.CurrentTemperature == 0 {
			continue
		}
		celsius := float64(zone.CurrentTemperature)/10 - 273.15
		if celsius < -40 || celsius > 150 {
			continue
		}
		values = append(values, celsius)
	}
	if len(values) == 0 {
		return nil, ErrNoData
	}
	return values, nil
}

// QueryStorageTemperature reads NVMe/SSD temperatures from the storage
// reliability counters. The Temperature property is in degrees Celsius and is
// absent on many SATA devices.
func QueryStorageTemperature() ([]StorageTemperature, error) {
	var rows []struct {
		DeviceID    string
		Temperature uint16
	}

	// MSStorageDriver_ATAPISmartData carries vendor-specific SMART blocks; the
	// generic reliability class below is the portable one.
	if err := wmi.Query("SELECT DeviceID, Temperature FROM MSFT_StorageReliabilityCounter", &rows); err != nil {
		return nil, err
	}

	var result []StorageTemperature
	for index, row := range rows {
		if row.Temperature == 0 || row.Temperature == 0xFFFF {
			continue
		}
		// Values above 100 are almost certainly not Celsius.
		if row.Temperature > 100 {
			continue
		}
		result = append(result, StorageTemperature{
			Name:    fmt.Sprintf("Storage device %d", index+1),
			Celsius: float64(row.Temperature),
		})
	}
	if len(result) == 0 {
		return nil, ErrNoData
	}
	return result, nil
}

// FanReading is one fan with a reported speed.
type FanReading struct {
	Name string
	RPM  float64
}

// QueryFanSpeed reads fan speeds. Win32_Fan almost never populates DesiredSpeed
// on laptops; the class is still probed because the UI should be able to say it
// was checked.
func QueryFanSpeed() ([]FanReading, error) {
	var fans []win32Fan
	if err := wmi.Query("SELECT Name, DesiredSpeed, VariableSpeed, Status FROM Win32_Fan", &fans); err != nil {
		return nil, err
	}

	var result []FanReading
	for _, fan := range fans {
		if fan.DesiredSpeed == 0 {
			continue
		}
		result = append(result, FanReading{Name: fan.Name, RPM: float64(fan.DesiredSpeed)})
	}
	if len(result) == 0 {
		return nil, ErrNoData
	}
	return result, nil
}
