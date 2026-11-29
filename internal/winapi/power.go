//go:build windows

package winapi

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Well-known Windows power scheme template GUIDs. These identify the built-in
// plan templates; a machine may or may not have each one listed.
//
// Windows 11 hides "High performance" and "Power saver" from `powercfg /list`
// on many laptops, and tools that add "Ultimate Performance" create a copy with
// a fresh GUID rather than using the template. So a plan is matched by its name,
// and only created from these GUIDs when it is genuinely absent.
const (
	SchemeBalanced     = "381b4222-f694-41f0-9685-ff5bb260df2e"
	SchemeHighPerf     = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"
	SchemePowerSaver   = "a1841308-3541-4fab-bc81-f71556f20b4a"
	SchemeUltimate     = "e9a42b02-d5df-448d-aa00-03f14749eb61"
	SchemeUltimateName = "Ultimate Performance"

	// Names are the stable identifier across machines.
	NameBalanced   = "Balanced"
	NameHighPerf   = "High performance"
	NamePowerSaver = "Power saver"
)

// PowerScheme is the currently active plan.
type PowerScheme struct {
	ID   string
	Name string
}

// powerctl serialises powercfg calls: they are process launches, and two at
// once can race on the same registry key.
var powerctl sync.Mutex

// runPowercfg executes powercfg with a timeout. A hung call must not freeze the
// UI thread that triggered it.
func runPowercfg(args ...string) (string, error) {
	powerctl.Lock()
	defer powerctl.Unlock()

	cmd := exec.Command("powercfg", args...)
	done := make(chan struct{})
	var output []byte
	var err error

	go func() {
		output, err = cmd.CombinedOutput()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(8 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return "", fmt.Errorf("powercfg timed out")
	}

	text := strings.TrimSpace(string(output))
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("powercfg: %s", firstLine(text))
		}
		return text, fmt.Errorf("powercfg failed: %w", err)
	}
	return text, nil
}

func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return strings.TrimSpace(text[:index])
	}
	return text
}

// ActivePowerScheme reports the plan Windows is currently using.
func ActivePowerScheme() (PowerScheme, error) {
	output, err := runPowercfg("/getactivescheme")
	if err != nil {
		return PowerScheme{}, err
	}

	// Format: "Power Scheme GUID: <guid>  (<name>)"
	const marker = "GUID:"
	index := strings.Index(output, marker)
	if index < 0 {
		return PowerScheme{}, fmt.Errorf("unexpected powercfg output")
	}

	rest := strings.TrimSpace(output[index+len(marker):])
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return PowerScheme{}, fmt.Errorf("no scheme identifier in powercfg output")
	}

	scheme := PowerScheme{ID: fields[0]}
	if open := strings.Index(rest, "("); open >= 0 {
		if close := strings.LastIndex(rest, ")"); close > open {
			scheme.Name = strings.TrimSpace(rest[open+1 : close])
		}
	}
	if scheme.Name == "" {
		scheme.Name = scheme.ID
	}
	return scheme, nil
}

// SetPowerScheme switches to a plan by GUID. This works without elevation for
// the built-in plans, which is why profiles are implemented through power
// plans rather than registry edits.
func SetPowerScheme(id string) error {
	if id == "" {
		return fmt.Errorf("no power scheme specified")
	}
	_, err := runPowercfg("/setactive", id)
	return err
}

// AvailablePowerSchemes lists the plans Windows knows about.
func AvailablePowerSchemes() ([]PowerScheme, error) {
	output, err := runPowercfg("/list")
	if err != nil {
		return nil, err
	}

	var schemes []PowerScheme
	for _, line := range strings.Split(output, "\n") {
		const marker = "GUID:"
		index := strings.Index(line, marker)
		if index < 0 {
			continue
		}
		rest := strings.TrimSpace(line[index+len(marker):])
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		scheme := PowerScheme{ID: fields[0]}
		if open := strings.Index(rest, "("); open >= 0 {
			if close := strings.LastIndex(rest, ")"); close > open {
				scheme.Name = strings.TrimSpace(rest[open+1 : close])
			}
		}
		if scheme.Name == "" {
			scheme.Name = scheme.ID
		}
		schemes = append(schemes, scheme)
	}
	return schemes, nil
}

// PowerSchemeName resolves a GUID to its display name.
func PowerSchemeName(id string) string {
	schemes, err := AvailablePowerSchemes()
	if err != nil {
		return id
	}
	for _, scheme := range schemes {
		if strings.EqualFold(scheme.ID, id) {
			return scheme.Name
		}
	}
	return id
}

// FindPowerScheme locates an installed plan by display name. Names are used
// rather than GUIDs because tools that add a plan (including this one) create it
// with a freshly generated GUID.
func FindPowerScheme(name string) (PowerScheme, bool) {
	schemes, err := AvailablePowerSchemes()
	if err != nil {
		return PowerScheme{}, false
	}
	for _, scheme := range schemes {
		if strings.EqualFold(strings.TrimSpace(scheme.Name), strings.TrimSpace(name)) {
			return scheme, true
		}
	}
	return PowerScheme{}, false
}

// EnsurePowerScheme returns the GUID of the named plan, creating it from the
// built-in template when Windows does not list it.
//
// Windows 11 hides "High performance" and "Power saver" on many machines without
// deleting them, so `powercfg -duplicatescheme` is the supported way to bring one
// back. It works without elevation. The created plan is a normal power plan the
// user can remove from Windows' own settings.
func EnsurePowerScheme(name, templateID string) (PowerScheme, error) {
	if existing, ok := FindPowerScheme(name); ok {
		return existing, nil
	}

	output, err := runPowercfg("-duplicatescheme", templateID)
	if err != nil {
		return PowerScheme{}, fmt.Errorf("enable the %s plan: %w", name, err)
	}

	// The new GUID is printed as "Power Scheme GUID: <guid>  (Name)".
	const marker = "GUID:"
	index := strings.Index(output, marker)
	if index < 0 {
		return PowerScheme{}, fmt.Errorf("enable the %s plan: powercfg returned no GUID", name)
	}

	fields := strings.Fields(strings.TrimSpace(output[index+len(marker):]))
	if len(fields) == 0 {
		return PowerScheme{}, fmt.Errorf("enable the %s plan: powercfg returned no GUID", name)
	}

	created := PowerScheme{ID: fields[0], Name: name}
	return created, nil
}

// TemplateForName maps a plan name to the built-in template it is created from.
func TemplateForName(name string) string {
	switch {
	case strings.EqualFold(name, NameHighPerf):
		return SchemeHighPerf
	case strings.EqualFold(name, NamePowerSaver):
		return SchemePowerSaver
	case strings.EqualFold(name, NameBalanced):
		return SchemeBalanced
	case strings.EqualFold(name, SchemeUltimateName):
		return SchemeUltimate
	default:
		return ""
	}
}

// DeletePowerScheme removes a plan. Used to undo a plan this app created.
func DeletePowerScheme(id string) error {
	if id == "" {
		return fmt.Errorf("no power scheme specified")
	}
	_, err := runPowercfg("-delete", id)
	return err
}
