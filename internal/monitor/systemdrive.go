package monitor

import (
	"os"
	"strings"
)

// systemDriveLetter returns the drive letter Windows boots from, without the
// trailing colon, so it can be compared with a volume's device ID.
func systemDriveLetter() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = os.Getenv("windir")
	}
	if len(root) >= 2 && root[1] == ':' {
		return strings.ToUpper(root[:1])
	}
	return "C"
}
