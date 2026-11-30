package monitor

import (
	"fmt"
	"sync"
	"time"

	"droidscope/internal/i18n"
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

	// lastKey and lastArgs are the message id and the values that produced last.
	// The sentence itself is always kept in English — that is what the API and
	// the PDF report have always shown — and these two fields let a later read
	// render the same result in another language without repeating the action.
	lastKey  string
	lastArgs i18n.P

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

// Payload builds the profiles page in English. The interface calls PayloadLang
// with the language the user chose; staying English by default keeps the API and
// the PDF report independent of a UI setting.
func (m *ProfileManager) Payload() types.ProfilePayload {
	return m.PayloadLang(i18n.EN)
}

// PayloadLang builds the profiles page, rendering its prose in the requested
// language. Profile identifiers, option keys, the plan names Windows reports and
// the support flags are not translated: the interface and Windows own those.
func (m *ProfileManager) PayloadLang(lang i18n.Lang) types.ProfilePayload {
	m.mu.Lock()
	scheme := m.active
	readErr := m.activeErr
	last := m.last
	lastKey := m.lastKey
	lastArgs := m.lastArgs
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
		LastResult:     localizedText(lang, lastKey, last, lastArgs),
	}

	if readErr != nil {
		payload.ApplyNote = i18n.T(lang, "profiles.apply.error",
			i18n.Args("err", readErr.Error()))
		payload.CanApply = false
	} else {
		payload.ApplyNote = i18n.T(lang, "profiles.apply.note", nil)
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
			Name:        localizedProfileText(lang, "profiles."+spec.ID+".name", spec.Name),
			Description: localizedProfileText(lang, "profiles."+spec.ID+".description", spec.Description),
			Warnings:    localizedWarnings(lang, spec),
			Applies:     readErr == nil,
			Active:      active,
		}

		option := types.ProfileOption{
			Key:       "power-plan",
			Label:     i18n.T(lang, "profiles.option.powerPlan", nil),
			Current:   scheme.Name,
			Target:    state.Name,
			Changes:   !active,
			Supported: readErr == nil,
			Note:      localizedProfileText(lang, "profiles."+spec.ID+".note", spec.Note),
		}

		switch {
		case readErr != nil:
			option.Note = readErr.Error()
			option.Supported = false
		case !state.Installed:
			// Windows 11 hides High performance and Power saver on many machines.
			// They can be restored from the built-in template, which is what
			// Apply does; say so instead of claiming the profile is broken.
			option.Target = i18n.T(lang, "profiles.option.targetUnavailable",
				i18n.Args("plan", state.Name))
			option.Note = i18n.T(lang, "profiles.option.note.missing",
				i18n.Args("plan", state.Name))
			profile.Warnings = append(profile.Warnings,
				i18n.T(lang, "profiles.option.warning.missing", i18n.Args("plan", state.Name)))
		}

		profile.Options = []types.ProfileOption{option}
		payload.Profiles = append(payload.Profiles, profile)
	}

	return payload
}

// localizedProfileText translates prose that already exists in English in the
// profile definitions. The definition stays the English source of truth, so the
// English page cannot drift from it, and the catalog supplies every other
// language.
func localizedProfileText(lang i18n.Lang, key, english string) string {
	return localizedText(lang, key, english, nil)
}

// localizedWarnings translates a profile's warnings by position. A profile that
// gains a warning therefore cannot lose its text: an untranslated entry falls
// back to the English sentence in the definition.
func localizedWarnings(lang i18n.Lang, spec profileSpec) []string {
	warnings := make([]string, len(spec.Warnings))
	for index, warning := range spec.Warnings {
		key := "profiles." + spec.ID + ".warning" + i18n.Num(index+1)
		warnings[index] = localizedProfileText(lang, key, warning)
	}
	return warnings
}

// localizedText returns the translation of key when there is one to make, and
// the English sentence otherwise. The English text is never rebuilt from the
// catalog: what was already recorded is what the English interface, the API and
// the PDF report keep showing.
func localizedText(lang i18n.Lang, key, english string, args i18n.P) string {
	if lang == i18n.EN || key == "" {
		return english
	}
	return i18n.T(lang, key, args)
}

// Apply switches to a profile's plan in English, recording the previous plan the
// first time so Restore can undo it.
func (m *ProfileManager) Apply(profileID string) types.ProfilePayload {
	return m.ApplyLang(profileID, i18n.EN)
}

// ApplyLang switches to a profile's plan and reports the outcome in the
// requested language, recording the previous plan the first time so Restore can
// undo it. The recorded result itself stays English, so an interface setting can
// never change what was written down.
func (m *ProfileManager) ApplyLang(profileID string, lang i18n.Lang) types.ProfilePayload {
	m.mu.Lock()
	if m.applying {
		m.mu.Unlock()
		return m.PayloadLang(lang)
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
		m.setLast("profiles.result.unknownProfile",
			i18n.Args("name", fmt.Sprintf("%q", profileID)))
		return m.PayloadLang(lang)
	}

	current, err := winapi.ActivePowerScheme()
	if err != nil {
		m.setLast("profiles.result.readFailed", i18n.Args("err", err.Error()))
		return m.PayloadLang(lang)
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
		m.setLast("profiles.result.noTemplate", i18n.Args("profile", spec.Name))
		return m.PayloadLang(lang)
	}

	// Enabling a hidden plan is a one-time change to the user's machine, so it
	// happens here rather than while the page is merely being rendered.
	plan, err := winapi.EnsurePowerScheme(name, template)
	if err != nil {
		m.setLast("profiles.result.enableFailed", i18n.Args("plan", name, "err", err.Error()))
		return m.PayloadLang(lang)
	}

	if equalFold(current.ID, plan.ID) {
		m.setLast("profiles.result.alreadyActive",
			i18n.Args("profile", spec.Name, "plan", plan.Name))
		m.Refresh()
		return m.PayloadLang(lang)
	}

	if err := winapi.SetPowerScheme(plan.ID); err != nil {
		m.setLast("profiles.result.refused", i18n.Args("err", err.Error()))
		return m.PayloadLang(lang)
	}

	m.setLast("profiles.result.applied", i18n.Args("profile", spec.Name, "plan", plan.Name))
	m.Refresh()
	return m.PayloadLang(lang)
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

// Restore returns to the plan recorded before the first profile change, in
// English.
func (m *ProfileManager) Restore() types.ProfilePayload {
	return m.RestoreLang(i18n.EN)
}

// RestoreLang returns to the plan recorded before the first profile change and
// reports the outcome in the requested language.
func (m *ProfileManager) RestoreLang(lang i18n.Lang) types.ProfilePayload {
	m.mu.Lock()
	if m.applying {
		m.mu.Unlock()
		return m.PayloadLang(lang)
	}
	m.applying = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.applying = false
		m.mu.Unlock()
	}()

	if m.store == nil {
		m.setLast("profiles.result.noBaseline", nil)
		return m.PayloadLang(lang)
	}

	baseline, ok := m.store.Setting(baselineKey)
	if !ok || baseline == "" {
		m.setLast("profiles.result.nothingToRestore", nil)
		return m.PayloadLang(lang)
	}

	if err := winapi.SetPowerScheme(baseline); err != nil {
		m.setLast("profiles.result.restoreRefused", i18n.Args("err", err.Error()))
		return m.PayloadLang(lang)
	}

	name := winapi.PowerSchemeName(baseline)
	m.setLast("profiles.result.restored", i18n.Args("plan", name))
	m.Refresh()
	return m.PayloadLang(lang)
}

// ForgetBaseline clears the saved plan after the user accepts the current one
// as their new baseline. The page it returns is English.
func (m *ProfileManager) ForgetBaseline() types.ProfilePayload {
	return m.ForgetBaselineLang(i18n.EN)
}

// ForgetBaselineLang clears the saved plan and reports the outcome in the
// requested language.
func (m *ProfileManager) ForgetBaselineLang(lang i18n.Lang) types.ProfilePayload {
	if m.store != nil {
		_ = m.store.SetSetting(baselineKey, "")
	}
	m.setLast("profiles.result.baselineCleared", nil)
	return m.PayloadLang(lang)
}

// setLast records the outcome of the last action in English, together with the
// message id and values that produced it. The English sentence is what the API
// and the PDF report have always returned and is kept verbatim; the id lets a
// later read render the same result in the language the user picked.
func (m *ProfileManager) setLast(key string, args i18n.P) {
	message := i18n.T(i18n.EN, key, args)

	m.mu.Lock()
	m.last = message
	m.lastKey = key
	m.lastArgs = args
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
