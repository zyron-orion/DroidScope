//go:build windows

package winapi

import (
	"testing"
	"time"
)

// DriverDate is a DMTF datetime, and this machine writes the UTC offset as
// whole minutes (+270 for +04:30) rather than the ±hhmm the specification
// shows. Both must land on the same instant.
func TestParseCIMDateTime(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  time.Time
	}{
		{
			name:  "utc offset zero",
			value: "20260415000000.000000+000",
			want:  time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
		},
		{
			name:  "offset in minutes as WMI writes it",
			value: "20060621033000.000000+270",
			want:  time.Date(2006, 6, 21, 3, 30, 0, 0, time.FixedZone("", 4*3600+30*60)),
		},
		{
			name:  "offset in hours and minutes",
			value: "20260415120000.000000+0430",
			want:  time.Date(2026, 4, 15, 12, 0, 0, 0, time.FixedZone("", 4*3600+30*60)),
		},
		{
			name:  "negative offset",
			value: "20260415000000.000000-300",
			want:  time.Date(2026, 4, 15, 0, 0, 0, 0, time.FixedZone("", -5*3600)),
		},
		{
			name:  "zulu suffix",
			value: "20260415120000.000000Z",
			want:  time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC),
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := parseCIMDateTime(testCase.value)
			if !got.Equal(testCase.want) {
				t.Errorf("parseCIMDateTime(%q) = %s, want %s", testCase.value, got, testCase.want)
			}
		})
	}
}

// A value the writer does not understand must become the zero time, which the
// page shows as an unknown date, and never a panic.
func TestParseCIMDateTimeRejectsUnusableValues(t *testing.T) {
	unusable := []string{
		"",
		"   ",
		"not a date",
		"20260415",
		"20261301000000.000000+000", // month 13
		"20260432000000.000000+000", // day 32
		"19600101000000.000000+000", // before the epoch this package calls unknown
	}

	for _, value := range unusable {
		if got := parseCIMDateTime(value); !got.IsZero() {
			t.Errorf("parseCIMDateTime(%q) = %s, want the zero time", value, got)
		}
	}

	// Truncated values are what a half-filled column looks like; none of the
	// prefixes may take the parser down.
	full := "20060621033000.000000+270"
	for length := 0; length <= len(full); length++ {
		parseCIMDateTime(full[:length])
	}
}
