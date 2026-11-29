package monitor

import (
	"fmt"
	"sync"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// baselineKey stores the plan that was active before DroidScope changed
// anything, so a profile can always be undone.
const baselineKey = "power.baseline"

// SettingStore is the small slice of persistence the profile manager needs.
type SettingStore interface {
	Setting(key string) (string, bool)
	SetSetting(key, value string) error
}

// ProfileManager applies and reverses Windows power plans.
//
// Scope is deliberately narrow. Power plans are a supported, documented,
// instantly reversible setting that needs no elevation, so they are the only
// thing this feature changes. Anything that would require disabling services,
// editing the registry or touching security settings is out of scope, and the
// UI says so instead of offering a button that does nothing.
type ProfileManager struct {
	mu sync.Mutex

	store SettingStore
	last  string

	active    winapi.PowerScheme
	activeAt  time.Time
	activeErr error

	applying bool
}

func NewProfileManager(store SettingStore) *ProfileManager {
	return &ProfileManager{store: store}
}

// profileSpec describes one profile as an ordered list of acceptable power
// plans. The first one Windows actually has is the one that gets used.
type profileSpec struct {
	ID          string
	Name        string
	Description string
	// Schemes is a preference order. A machine may not have every plan — most
	// laptops ship without Ultimate Performance — so each profile names a
	// fallback rather than assuming its first choice exists.
	Schemes  []schemePreference
	Note     string
	Warnings []string
}

type schemePreference struct {
	// Name is what is matched against the installed plans. GUIDs are not used
	// because they vary per machine once a plan has been duplicated or added.
	Name string
}

// profileSpecs returns the four profiles. Each names a different Windows power
// plan: presenting two profiles that change the same setting to the same value
// would be misleading, so the four are kept genuinely distinct.
func profileSpecs() []profileSpec {
	return []profileSpec{
		{
			ID:          "gaming",
			Name:        "Gaming",
			Description: "The highest-performance plan Windows offers: no core parking, no power-driven downclocking.",
			Schemes: []schemePreference{
				{Name: winapi.SchemeUltimateName},
			},
			Note: "Uses the Ultimate Performance plan, which is the highest-performance plan " +
				"Windows provides. No promise of higher frame rates is made: the effect " +
				"depends on whether the machine was power-limited to begin with.",
			Warnings: []string{
				"Laptop battery life will drop noticeably.",
				"The fan will run more often.",
			},
		},
		{
			ID:          "productivity",
			Name:        "Productivity",
			Description: "Holds the processor out of its low-power states while keeping a sane power draw.",
			Schemes: []schemePreference{
				{Name: winapi.NameHighPerf},
			},
			Note: "Uses the High performance plan, which keeps the processor out of its " +
				"lowest power states. This is one step below Gaming and a step above Balanced.",
			Warnings: []string{
				"Laptop battery life will be shorter than on Balanced.",
			},
		},
		{
			ID:          "power-saving",
			Name:        "Power Saving",
			Description: "Lowers clocks and display brightness to extend battery life.",
			Schemes: []schemePreference{
				{Name: winapi.NamePowerSaver},
			},
			Note: "Uses the Power saver plan. Expect lower peak performance.",
			Warnings: []string{
				"Heavy compiles, renders and games will be noticeably slower.",
			},
		},
		{
			ID:          "balanced",
			Name:        "Balanced",
			Description: "Windows defaults: clocks follow demand, nothing is forced.",
			Schemes: []schemePreference{
				{Name: winapi.NameBalanced},
			},
			Note: "Restores the standard Windows behaviour.",
		},
	}
}

// Refresh re-reads the active plan.
func (m *ProfileManager) Refresh() {
	scheme, err := winapi.ActivePowerScheme()

	m.mu.Lock()
	defer m.mu.Unlock()
	m.active = scheme
	m.activeAt = time.Now()
	m.activeErr = err
}

// Payload builds the profiles page.
func (m *ProfileManager) Payload() types.ProfilePayload {
	m.mu.Lock()
	scheme := m.active
	readErr := m.activeErr
	last := m.last
	applying := m.applying
	m.mu.Unlock()

	if time.Since(m.activeAt) > 5*time.Second && !applying {
		m.Refresh()
		m.mu.Lock()
		scheme = m.active
		readErr = m.activeErr
		m.mu.Unlock()
	}

	payload := types.ProfilePayload{
		At:             time.Now().Unix(),
		ActiveScheme:   scheme.Name,
		ActiveSchemeID: scheme.ID,
		Elevated:       winapi.IsElevated(),
		CanApply:       readErr == nil,
		LastResult:     last,
	}

	if readErr != nil {
		payload.ApplyNote = fmt.Sprintf("The active power plan could not be read: %v", readErr)
		payload.CanApply = false
	} else {
		payload.ApplyNote = "Profiles switch the Windows power plan. This is a supported, " +
			"instantly reversible setting and needs no administrator rights. Nothing else " +
			"is changed: no services are stopped, no registry keys are edited, and no " +
			"security feature is touched."
	}

	// Baseline: what the plan was before DroidScope first changed it.
	if m.store != nil {
		if value, ok := m.store.Setting(baselineKey); ok && value != "" {
			payload.BaselineSet = true
			payload.BaselineScheme = winapi.PowerSchemeName(value)
		}
	}

	activeID := scheme.ID
	for _, spec := range profileSpecs() {
		state := resolvePlan(spec)

		// A profile is active when the plan Windows is running is the one this
		// profile targets.
		active := state.Installed && equalFold(activeID, state.Plan.ID)

		profile := types.PerformanceProfile{
			ID:          spec.ID,
			Name:        spec.Name,
			Description: spec.Description,
			Warnings:    spec.Warnings,
			Applies:     readErr == nil,
			Active:      active,
		}

		option := types.ProfileOption{
			Key:       "power-plan",
			Label:     "Windows power plan",
			Current:   scheme.Name,
			Target:    state.Name,
			Changes:   !active,
			Supported: readErr == nil,
			Note:      spec.Note,
		}

		switch {
		case readErr != nil:
			option.Note = readErr.Error()
			option.Supported = false
		case !state.Installed:
			// Windows 11 hides High performance and Power saver on many machines.
			// They can be restored from the built-in template, which is what
			// Apply does; say so instead of claiming the profile is broken.
			option.Target = state.Name + " (available to enable)"
			option.Note = fmt.Sprintf(
				"This device does not currently list the %s plan. Applying this profile "+
					"enables it from the built-in Windows template first.", state.Name)
			profile.Warnings = append(profile.Warnings,
				fmt.Sprintf("%s is not listed by Windows right now; applying will enable it.", state.Name))
		}

		profile.Options = []types.ProfileOption{option}
		payload.Profiles = append(payload.Profiles, profile)
	}

	return payload
}

// Apply switches to a profile's plan, recording the previous plan the first
// time so Restore can undo it.
func (m *ProfileManager) Apply(profileID string) types.ProfilePayload {
	m.mu.Lock()
	if m.applying {
		m.mu.Unlock()
		return m.Payload()
	}
	m.applying = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.applying = false
		m.mu.Unlock()
	}()

	var spec *profileSpec
	for _, candidate := range profileSpecs() {
		if candidate.ID == profileID {
			copy := candidate
			spec = &copy
			break
		}
	}

	if spec == nil {
		m.setLast(fmt.Sprintf("Unknown profile %q.", profileID))
		return m.Payload()
	}

	current, err := winapi.ActivePowerScheme()
	if err != nil {
		m.setLast(fmt.Sprintf("Could not read the current power plan: %v", err))
		return m.Payload()
	}

	// Remember the original plan once, so Restore always returns to the state
	// the user actually had.
	if m.store != nil {
		if _, ok := m.store.Setting(baselineKey); !ok {
			_ = m.store.SetSetting(baselineKey, current.ID)
		}
	}

	name := spec.Schemes[0].Name
	template := winapi.TemplateForName(name)
	if template == "" {
		m.setLast(fmt.Sprintf("%s has no plan template, so it cannot be applied.", spec.Name))
		return m.Payload()
	}

	// Enabling a hidden plan is a one-time change to the user's machine, so it
	// happens here rather than while the page is merely being rendered.
	plan, err := winapi.EnsurePowerScheme(name, template)
	if err != nil {
		m.setLast(fmt.Sprintf("Could not enable the %s plan: %v", name, err))
		return m.Payload()
	}

	if equalFold(current.ID, plan.ID) {
		m.setLast(fmt.Sprintf("%s is already active (%s).", spec.Name, plan.Name))
		m.Refresh()
		return m.Payload()
	}

	if err := winapi.SetPowerScheme(plan.ID); err != nil {
		m.setLast(fmt.Sprintf("Windows refused the change: %v", err))
		return m.Payload()
	}

	m.setLast(fmt.Sprintf("Applied %s — power plan is now %s.", spec.Name, plan.Name))
	m.Refresh()
	return m.Payload()
}

// planState describes what a profile would do, without changing anything.
type planState struct {
	// Installed is true when Windows already lists the plan.
	Installed bool
	// Plan is the installed plan, when there is one.
	Plan winapi.PowerScheme
	// Name is the plan this profile targets.
	Name string
}

// resolve reports whether a profile's plan is present. It never creates
// anything: creating a plan is a change to the user's machine, so it only
// happens when they press Apply.
func resolvePlan(spec profileSpec) planState {
	target := spec.Schemes[0]
	plan, found := winapi.FindPowerScheme(target.Name)
	return planState{Installed: found, Plan: plan, Name: target.Name}
}

// Restore returns to the plan recorded before the first profile change.
func (m *ProfileManager) Restore() types.ProfilePayload {
	m.mu.Lock()
	if m.applying {
		m.mu.Unlock()
		return m.Payload()
	}
	m.applying = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.applying = false
		m.mu.Unlock()
	}()

	if m.store == nil {
		m.setLast("No previous plan was recorded.")
		return m.Payload()
	}

	baseline, ok := m.store.Setting(baselineKey)
	if !ok || baseline == "" {
		m.setLast("No previous plan was recorded, so there is nothing to restore.")
		return m.Payload()
	}

	if err := winapi.SetPowerScheme(baseline); err != nil {
		m.setLast(fmt.Sprintf("Windows refused the restore: %v", err))
		return m.Payload()
	}

	name := winapi.PowerSchemeName(baseline)
	m.setLast(fmt.Sprintf("Restored the original power plan (%s).", name))
	m.Refresh()
	return m.Payload()
}

// ForgetBaseline clears the saved plan after the user accepts the current one
// as their new baseline.
func (m *ProfileManager) ForgetBaseline() types.ProfilePayload {
	if m.store != nil {
		_ = m.store.SetSetting(baselineKey, "")
	}
	m.setLast("Baseline cleared; the current plan is now the reference.")
	return m.Payload()
}

func (m *ProfileManager) setLast(message string) {
	m.mu.Lock()
	m.last = message
	m.mu.Unlock()
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := 0; index < len(a); index++ {
		ca, cb := a[index], b[index]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
