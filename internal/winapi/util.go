//go:build windows

package winapi

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"time"
)

// ErrNoData means the query succeeded but the machine returned nothing usable.
var ErrNoData = errors.New("no data available")

func isIPv4(value string) bool {
	address := net.ParseIP(value)
	return address != nil && address.To4() != nil
}

// parseCIMDate converts a DMTF datetime (20260415000000.000000+000) to a
// readable date. The zone suffix is dropped: it is machine-local offset noise
// for values shown as plain dates.
func parseCIMDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	main := value
	if dot := strings.IndexByte(main, '.'); dot > 0 {
		main = main[:dot]
	}
	if len(main) < 8 {
		return value
	}

	year, errYear := strconv.Atoi(main[0:4])
	month, errMonth := strconv.Atoi(main[4:6])
	day, errDay := strconv.Atoi(main[6:8])
	if errYear != nil || errMonth != nil || errDay != nil {
		return value
	}

	if len(main) >= 14 {
		hour, _ := strconv.Atoi(main[8:10])
		minute, _ := strconv.Atoi(main[10:12])
		second, _ := strconv.Atoi(main[12:14])
		return time.Date(year, time.Month(month), day, hour, minute, second, 0, time.Local).Format("2006-01-02 15:04:05")
	}

	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local).Format("2006-01-02")
}
