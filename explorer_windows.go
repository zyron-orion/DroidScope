//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"
)

// openInExplorer reveals a folder in Windows Explorer. Kept in its own file so
// the build tag keeps it out of any non-Windows tooling.
func openInExplorer(path string) string {
	cmd := exec.Command("explorer.exe", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		return fmt.Sprintf("Could not open Explorer: %v", err)
	}
	// Explorer returns immediately; the process is not waited on.
	go func() { _ = cmd.Wait() }()
	return ""
}
