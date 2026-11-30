package monitor

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"droidscope/internal/types"
)

// automationStore is the settings table as the engine sees it, with a switch
// for the write failures a real database can produce.
type automationStore struct {
	mu         sync.Mutex
	values     map[string]string
	failWrites bool
}

func newAutomationStore() *automationStore {
	return &automationStore{values: map[string]string{}}
}

func (s *automationStore) Setting(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, found := s.values[key]
	return value, found
}

func (s *automationStore) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failWrites {
		return errors.New("disk is full")
	}
	s.values[key] = value
	return nil
}

func (s *automationStore) setFailing(failing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failWrites = failing
}

// storedAutomationRules decodes what the engine wrote to the settings table.
func (s *automationStore) storedAutomationRules(t *testing.T) []types.AutomationRule {
	t.Helper()

	s.mu.Lock()
	raw, found := s.values[automationRulesKey]
	s.mu.Unlock()
	if !found {
		t.Fatal("no rule list was persisted")
	}

	var rules []types.AutomationRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		t.Fatalf("persisted rules are not valid JSON: %v", err)
	}
	return rules
}

// newAutomationEngine returns an engine with the seeded presets removed, so a
// test only sees the rules it saved itself.
func newAutomationEngine(t *testing.T) *Automation {
	t.Helper()

	engine := NewAutomation(nil)
	for _, rule := range engine.State().Rules {
		if state := engine.DeleteRule(rule.ID); state.StorageError != "" {
			t.Fatalf("clearing presets reported %q", state.StorageError)
		}
	}
	if rules := engine.State().Rules; len(rules) != 0 {
		t.Fatalf("expected no rules before the test added one, got %d", len(rules))
	}
	return engine
}

// saveAutomationRule saves a rule and returns it as the engine stored it.
func saveAutomationRule(t *testing.T, engine *Automation, rule types.AutomationRule) types.AutomationRule {
	t.Helper()

	state := engine.SaveRule(rule)
	if state.StorageError != "" {
		t.Fatalf("saving a rule reported %q", state.StorageError)
	}
	if len(state.Rules) == 0 {
		t.Fatal("saving a rule left the list empty")
	}
	return state.Rules[len(state.Rules)-1]
}

func automationRuleByID(state types.AutomationState, id string) (types.AutomationRule, bool) {
	for _, rule := range state.Rules {
		if rule.ID == id {
			return rule, true
		}
	}
	return types.AutomationRule{}, false
}

func automationAlertsFor(state types.AutomationState, ruleID string) []types.AutomationAlert {
	var matches []types.AutomationAlert
	for _, alert := range state.Alerts {
		if alert.RuleID == ruleID {
			matches = append(matches, alert)
		}
	}
	return matches
}

// The demo rules ship disabled, are written to the store on the first run, and
// keep their identifiers on the next one: a preset that changed identity every
// launch could never be edited or deleted.
func TestAutomationPresetsAreSeededDisabled(t *testing.T) {
	store := newAutomationStore()
	engine := NewAutomation(store)

	state := engine.State()
	if state.StorageError != "" {
		t.Fatalf("a fresh engine reported %q", state.StorageError)
	}
	if len(state.Rules) != 3 {
		t.Fatalf("expected three seeded presets, got %d", len(state.Rules))
	}

	want := []struct {
		metric    string
		operator  string
		threshold float64
		duration  int
		cooldown  int
		label     string
	}{
		{"memory", "gt", 90, 10, 300, ""},
		{"cpu", "gt", 90, 10, 300, ""},
		{"temperature", "gt", 85, 5, 300, ""},
	}

	for index, spec := range want {
		rule := state.Rules[index]
		if rule.Enabled {
			t.Errorf("preset %d ships enabled", index)
		}
		if rule.Metric != spec.metric || rule.Operator != spec.operator {
			t.Errorf("preset %d is %s %s, want %s %s", index, rule.Metric, rule.Operator, spec.metric, spec.operator)
		}
		if rule.Threshold != spec.threshold || rule.DurationSec != spec.duration || rule.CooldownSec != spec.cooldown {
			t.Errorf("preset %d is %v/%ds/%ds, want %v/%ds/%ds", index,
				rule.Threshold, rule.DurationSec, rule.CooldownSec,
				spec.threshold, spec.duration, spec.cooldown)
		}
		if rule.Label != spec.label {
			t.Errorf("preset %d is labelled %q, want %q", index, rule.Label, spec.label)
		}
		if !strings.HasPrefix(rule.ID, "rule-") {
			t.Errorf("preset %d has id %q, want a rule- prefix", index, rule.ID)
		}
		if rule.CreatedAt == 0 {
			t.Errorf("preset %d has no creation time", index)
		}
	}

	stored := store.storedAutomationRules(t)
	if len(stored) != 3 {
		t.Fatalf("the presets were not persisted: store holds %d rules", len(stored))
	}
	for index := range stored {
		if stored[index].ID != state.Rules[index].ID {
			t.Errorf("stored preset %d has id %q, memory has %q", index, stored[index].ID, state.Rules[index].ID)
		}
	}

	again := NewAutomation(store).State()
	if len(again.Rules) != 3 {
		t.Fatalf("a second engine reseeded the store: %d rules", len(again.Rules))
	}
	for index := range again.Rules {
		if again.Rules[index].ID != state.Rules[index].ID {
			t.Errorf("reloading changed preset %d from %q to %q", index, state.Rules[index].ID, again.Rules[index].ID)
		}
	}
}

// NewAutomation(nil) must work: no store, no persistence, no panic.
func TestAutomationWithoutStore(t *testing.T) {
	engine := NewAutomation(nil)

	state := engine.State()
	if len(state.Rules) != 3 {
		t.Fatalf("expected the presets in memory, got %d rules", len(state.Rules))
	}
	if state.StorageError != "" {
		t.Errorf("an engine without a store reported %q", state.StorageError)
	}

	state = engine.SaveRule(types.AutomationRule{Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 90, Label: "no store"})
	if state.StorageError != "" {
		t.Errorf("saving without a store reported %q", state.StorageError)
	}
	if len(state.Rules) != 4 {
		t.Errorf("saving without a store left %d rules, want 4", len(state.Rules))
	}
	if state = engine.DeleteRule(state.Rules[len(state.Rules)-1].ID); len(state.Rules) != 3 {
		t.Errorf("deleting without a store left %d rules, want 3", len(state.Rules))
	}
}

func TestAutomationDurationMustElapseAndFalseResets(t *testing.T) {
	engine := newAutomationEngine(t)
	rule := saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 90,
		DurationSec: 10, CooldownSec: 0, Label: "CPU above 90%",
	})
	base := time.Unix(1_700_000_000, 0)

	engine.Evaluate(map[string]float64{"cpu": 95}, base)
	engine.Evaluate(map[string]float64{"cpu": 99}, base.Add(9*time.Second))
	if alerts := engine.State().Alerts; len(alerts) != 0 {
		t.Fatalf("fired after 9s of a 10s window: %+v", alerts)
	}

	engine.Evaluate(map[string]float64{"cpu": 95}, base.Add(10*time.Second))
	alerts := engine.State().Alerts
	if len(alerts) != 1 {
		t.Fatalf("expected one alert once the window elapsed, got %d", len(alerts))
	}

	alert := alerts[0]
	if !strings.HasPrefix(alert.ID, "alert-") {
		t.Errorf("alert id %q does not carry the alert- prefix", alert.ID)
	}
	alert.ID = ""
	want := types.AutomationAlert{
		RuleID: rule.ID, At: base.Add(10 * time.Second).Unix(),
		Metric: "cpu", Operator: "gt", Value: 95, Threshold: 90, Severity: "warning",
	}
	if alert != want {
		t.Errorf("alert = %+v, want %+v", alert, want)
	}

	// One false sample throws the run away, so the next alert needs a fresh
	// window rather than resuming the old one.
	engine.Evaluate(map[string]float64{"cpu": 50}, base.Add(11*time.Second))
	engine.Evaluate(map[string]float64{"cpu": 95}, base.Add(12*time.Second))
	engine.Evaluate(map[string]float64{"cpu": 95}, base.Add(21*time.Second))
	if got := len(engine.State().Alerts); got != 1 {
		t.Fatalf("a false sample did not reset the window: %d alerts", got)
	}

	engine.Evaluate(map[string]float64{"cpu": 95}, base.Add(22*time.Second))
	if got := len(engine.State().Alerts); got != 2 {
		t.Fatalf("expected a second alert after a fresh 10s run, got %d", got)
	}
}

func TestAutomationCooldownPreventsImmediateRefire(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "memory", Operator: "gt", Threshold: 90,
		DurationSec: 0, CooldownSec: 300, Label: "RAM above 90%",
	})
	base := time.Unix(1_700_000_000, 0)

	engine.Evaluate(map[string]float64{"memory": 95}, base)
	if got := len(engine.State().Alerts); got != 1 {
		t.Fatalf("a zero-duration rule should fire on its first true sample, got %d alerts", got)
	}

	engine.Evaluate(map[string]float64{"memory": 95}, base.Add(time.Second))
	engine.Evaluate(map[string]float64{"memory": 95}, base.Add(299*time.Second))
	if got := len(engine.State().Alerts); got != 1 {
		t.Fatalf("the cooldown did not hold: %d alerts", got)
	}

	engine.Evaluate(map[string]float64{"memory": 95}, base.Add(300*time.Second))
	if got := len(engine.State().Alerts); got != 2 {
		t.Fatalf("the cooldown never expired: %d alerts", got)
	}
}

// A preset-shaped rule under constant pressure fires once per cooldown, not
// once per tick: 10s of sustained load, then 300s of silence.
func TestAutomationCooldownCadence(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "memory", Operator: "gt", Threshold: 90,
		DurationSec: 10, CooldownSec: 300, Label: "RAM above 90%",
	})
	base := time.Unix(1_700_000_000, 0)

	for tick := 0; tick <= 700; tick++ {
		engine.Evaluate(map[string]float64{"memory": 95}, base.Add(time.Duration(tick)*time.Second))
	}

	alerts := engine.State().Alerts
	if len(alerts) != 3 {
		t.Fatalf("expected three alerts across 700s, got %d", len(alerts))
	}

	// Newest first, so the expected offsets are read backwards.
	want := []int64{610, 310, 10}
	for index, offset := range want {
		if got := alerts[index].At - base.Unix(); got != offset {
			t.Errorf("alert %d fired at +%ds, want +%ds", index, got, offset)
		}
	}
}

func TestAutomationDisabledRulesNeverFire(t *testing.T) {
	engine := newAutomationEngine(t)
	rule := saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: false, Metric: "temperature", Operator: "gt", Threshold: 85,
		DurationSec: 0, CooldownSec: 0, Label: "CPU temperature above 85°C",
	})
	base := time.Unix(1_700_000_000, 0)

	for tick := 0; tick < 20; tick++ {
		engine.Evaluate(map[string]float64{"temperature": 95}, base.Add(time.Duration(tick)*time.Second))
	}
	if got := len(engine.State().Alerts); got != 0 {
		t.Fatalf("a disabled rule fired %d alerts", got)
	}

	// Enabling it starts clean, and disabling it again stops it for good.
	rule.Enabled = true
	if state := engine.SaveRule(rule); len(state.Rules) != 1 {
		t.Fatalf("enabling the rule left %d rules", len(state.Rules))
	}
	engine.Evaluate(map[string]float64{"temperature": 95}, base.Add(30*time.Second))
	if got := len(engine.State().Alerts); got != 1 {
		t.Fatalf("the enabled rule did not fire, got %d alerts", got)
	}

	rule.Enabled = false
	engine.SaveRule(rule)
	for tick := 0; tick < 20; tick++ {
		engine.Evaluate(map[string]float64{"temperature": 95}, base.Add(time.Duration(31+tick)*time.Second))
	}
	if got := len(engine.State().Alerts); got != 1 {
		t.Fatalf("the disabled rule fired again: %d alerts", got)
	}
}

func TestAutomationMissingMetricIsSkipped(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 90,
		DurationSec: 0, CooldownSec: 0, Label: "CPU above 90%",
	})
	base := time.Unix(1_700_000_000, 0)

	engine.Evaluate(map[string]float64{"memory": 99}, base)
	state := engine.State()
	if got := len(state.Alerts); got != 0 {
		t.Fatalf("a rule fired on a metric that was not sampled: %d alerts", got)
	}
	if _, found := state.Values["cpu"]; found {
		t.Error("the state reports a cpu value that was never evaluated")
	}
	if state.Values["memory"] != 99 {
		t.Errorf("state values = %v, want memory 99", state.Values)
	}
}

func TestAutomationOperators(t *testing.T) {
	cases := []struct {
		operator  string
		value     float64
		threshold float64
		want      bool
	}{
		{"gt", 91, 90, true},
		{"gt", 90, 90, false},
		{"gte", 90, 90, true},
		{"gte", 89.9, 90, false},
		{"lt", 89, 90, true},
		{"lt", 90, 90, false},
		{"lte", 90, 90, true},
		{"lte", 90.1, 90, false},
		{"above", 100, 0, false},
	}

	for _, tc := range cases {
		if got := automationCondition(tc.operator, tc.value, tc.threshold); got != tc.want {
			t.Errorf("%s(%v, %v) = %v, want %v", tc.operator, tc.value, tc.threshold, got, tc.want)
		}
	}
}

func TestAutomationSeverityFollowsMetric(t *testing.T) {
	engine := newAutomationEngine(t)
	hot := saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "temperature", Operator: "gt", Threshold: 85,
		DurationSec: 0, CooldownSec: 0, Label: "hot",
	})
	busy := saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "diskBusy", Operator: "gte", Threshold: 50,
		DurationSec: 0, CooldownSec: 0, Label: "busy",
	})
	base := time.Unix(1_700_000_000, 0)

	engine.Evaluate(map[string]float64{"temperature": 90, "diskBusy": 50}, base)
	state := engine.State()
	if got := len(state.Alerts); got != 2 {
		t.Fatalf("expected two alerts, got %d", got)
	}

	for ruleID, want := range map[string]string{hot.ID: "critical", busy.ID: "warning"} {
		matches := automationAlertsFor(state, ruleID)
		if len(matches) != 1 {
			t.Fatalf("rule %s produced %d alerts, want 1", ruleID, len(matches))
		}
		if matches[0].Severity != want {
			t.Errorf("alert for %s has severity %q, want %q", ruleID, matches[0].Severity, want)
		}
	}
}

func TestAutomationSaveRuleRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		rule types.AutomationRule
	}{
		{"unknown metric", types.AutomationRule{Metric: "gpu", Operator: "gt", Threshold: 50}},
		{"unknown operator", types.AutomationRule{Metric: "cpu", Operator: "above", Threshold: 50}},
		{"missing metric", types.AutomationRule{Operator: "gt", Threshold: 50}},
		{"NaN threshold", types.AutomationRule{Metric: "cpu", Operator: "gt", Threshold: math.NaN()}},
		{"infinite threshold", types.AutomationRule{Metric: "cpu", Operator: "lt", Threshold: math.Inf(-1)}},
	}

	for _, tc := range cases {
		engine := newAutomationEngine(t)
		state := engine.SaveRule(tc.rule)
		if got := len(state.Rules); got != 0 {
			t.Errorf("%s: the rule was stored anyway (%d rules)", tc.name, got)
		}
		if state.StorageError == "" {
			t.Errorf("%s: the rejection was silent", tc.name)
		}

		// A later valid save must clear the message.
		state = engine.SaveRule(types.AutomationRule{Metric: "cpu", Operator: "gt", Threshold: 50, Label: "valid"})
		if state.StorageError != "" {
			t.Errorf("%s: a valid save kept the message %q", tc.name, state.StorageError)
		}
	}
}

func TestAutomationSaveRuleAssignsIdentityAndClamps(t *testing.T) {
	engine := newAutomationEngine(t)

	// Persian characters are two bytes each, so a byte-based cut would produce
	// a shorter label than the 120 characters the contract asks for.
	label := strings.Repeat("ژ", 130)

	state := engine.SaveRule(types.AutomationRule{
		Enabled: true, Metric: "memory", Operator: "gte", Threshold: 75,
		DurationSec: -5, CooldownSec: 999_999, Label: label,
	})
	if state.StorageError != "" {
		t.Fatalf("saving a valid rule reported %q", state.StorageError)
	}

	rule := state.Rules[len(state.Rules)-1]
	if !strings.HasPrefix(rule.ID, "rule-") {
		t.Errorf("assigned id %q does not carry the rule- prefix", rule.ID)
	}
	if rule.CreatedAt == 0 {
		t.Error("the rule was saved without a creation time")
	}
	if got := len([]rune(rule.Label)); got != automationLabelRunes {
		t.Errorf("label kept %d characters, want %d", got, automationLabelRunes)
	}
	if len(rule.Label) <= automationLabelRunes {
		t.Errorf("label is %d bytes, so it was cut by characters not bytes", len(rule.Label))
	}
	if rule.DurationSec != 0 {
		t.Errorf("negative duration became %d, want 0", rule.DurationSec)
	}
	if rule.CooldownSec != automationMaxSeconds {
		t.Errorf("huge cooldown became %d, want %d", rule.CooldownSec, automationMaxSeconds)
	}
	if !rule.Enabled || rule.Metric != "memory" || rule.Operator != "gte" || rule.Threshold != 75 {
		t.Errorf("the saved rule changed: %+v", rule)
	}

	// A short label is kept exactly as written, and every rule gets its own id.
	second := saveAutomationRule(t, engine, types.AutomationRule{
		Metric: "diskBusy", Operator: "lt", Threshold: 5, Label: "Disk idle",
	})
	if second.Label != "Disk idle" {
		t.Errorf("label = %q, want %q", second.Label, "Disk idle")
	}
	if second.ID == rule.ID {
		t.Errorf("two rules share the id %q", rule.ID)
	}

	// Saving the same id again updates in place and keeps its birthday.
	rule.Threshold = 80
	state = engine.SaveRule(rule)
	if got := len(state.Rules); got != 2 {
		t.Fatalf("updating a rule changed the count to %d, want 2", got)
	}
	updated, found := automationRuleByID(state, rule.ID)
	if !found {
		t.Fatalf("updating the rule lost it")
	}
	if updated.Threshold != 80 || updated.CreatedAt != rule.CreatedAt {
		t.Errorf("update = %+v, want threshold 80 and creation time %d", updated, rule.CreatedAt)
	}
}

func TestAutomationPersistenceRoundTrip(t *testing.T) {
	store := newAutomationStore()
	first := NewAutomation(store)
	state := first.SaveRule(types.AutomationRule{
		Enabled: true, Metric: "diskFree", Operator: "lt", Threshold: 10,
		DurationSec: 5, CooldownSec: 60, Label: "Free space below 10%",
	})
	if state.StorageError != "" {
		t.Fatalf("saving reported %q", state.StorageError)
	}
	saved := state.Rules[len(state.Rules)-1]

	second := NewAutomation(store).State()
	if len(second.Rules) != 4 {
		t.Fatalf("reloaded %d rules, want the 3 presets plus the saved one", len(second.Rules))
	}
	reloaded, found := automationRuleByID(second, saved.ID)
	if !found {
		t.Fatalf("the saved rule %q did not survive the reload", saved.ID)
	}
	if reloaded != saved {
		t.Errorf("reloaded rule = %+v, want %+v", reloaded, saved)
	}
}

func TestAutomationDeleteRulePersistsRemaining(t *testing.T) {
	store := newAutomationStore()
	engine := NewAutomation(store)
	rule := saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 95, Label: "temporary",
	})

	state := engine.DeleteRule(rule.ID)
	if state.StorageError != "" {
		t.Fatalf("deleting reported %q", state.StorageError)
	}
	if _, found := automationRuleByID(state, rule.ID); found {
		t.Error("the deleted rule is still in the state")
	}
	if got := len(state.Rules); got != 3 {
		t.Errorf("after deleting one of four, %d rules remain", got)
	}

	stored := store.storedAutomationRules(t)
	if len(stored) != 3 {
		t.Fatalf("the store holds %d rules after the delete, want 3", len(stored))
	}
	for _, candidate := range stored {
		if candidate.ID == rule.ID {
			t.Error("the deleted rule was persisted anyway")
		}
	}

	// Deleting something that is not there must not look like it worked.
	state = engine.DeleteRule("rule-made-up")
	if state.StorageError == "" {
		t.Error("deleting an unknown rule was silent")
	}
	if got := len(state.Rules); got != 3 {
		t.Errorf("a failed delete changed the list to %d rules", got)
	}
}

func TestAutomationClearAlerts(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 10,
		DurationSec: 0, CooldownSec: 0, Label: "noisy",
	})
	base := time.Unix(1_700_000_000, 0)

	engine.Evaluate(map[string]float64{"cpu": 50}, base)
	engine.Evaluate(map[string]float64{"cpu": 50}, base.Add(time.Second))
	if got := len(engine.State().Alerts); got != 2 {
		t.Fatalf("expected two alerts before clearing, got %d", got)
	}

	state := engine.ClearAlerts()
	if got := len(state.Alerts); got != 0 {
		t.Fatalf("clearing left %d alerts", got)
	}
	if got := len(state.Rules); got != 1 {
		t.Errorf("clearing alerts touched the rules: %d left", got)
	}

	// The history is gone, but the rule still works.
	engine.Evaluate(map[string]float64{"cpu": 50}, base.Add(2*time.Second))
	if got := len(engine.State().Alerts); got != 1 {
		t.Errorf("the rule stopped firing after the history was cleared: %d alerts", got)
	}
}

func TestAutomationStorageFailureKeepsRule(t *testing.T) {
	store := newAutomationStore()
	engine := NewAutomation(store)
	store.setFailing(true)

	state := engine.SaveRule(types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 95, Label: "survives",
	})
	if state.StorageError == "" {
		t.Fatal("a failed write was not reported")
	}
	if len(state.Rules) != 4 {
		t.Fatalf("a failed write left %d rules, want 4", len(state.Rules))
	}
	saved := state.Rules[len(state.Rules)-1]
	if saved.Label != "survives" {
		t.Fatalf("the rule was not kept in memory: %+v", saved)
	}

	// The next successful write persists it and clears the message.
	store.setFailing(false)
	state = engine.SaveRule(saved)
	if state.StorageError != "" {
		t.Fatalf("the error survived a successful write: %q", state.StorageError)
	}
	stored := store.storedAutomationRules(t)
	if len(stored) != 4 {
		t.Fatalf("the store holds %d rules, want 4", len(stored))
	}
	if _, found := automationRuleByID(types.AutomationState{Rules: stored}, saved.ID); !found {
		t.Error("the rule was not persisted once the store recovered")
	}
}

func TestAutomationSeedFailureIsReported(t *testing.T) {
	store := newAutomationStore()
	store.setFailing(true)

	state := NewAutomation(store).State()
	if len(state.Rules) != 3 {
		t.Errorf("a failing store skipped the presets in memory: %d rules", len(state.Rules))
	}
	if state.StorageError == "" {
		t.Error("a failed seed write was not reported")
	}
}

// A row that cannot be decoded is reported and left in place. Replacing it with
// presets would destroy whatever the user had; the next save repairs it.
func TestAutomationCorruptRulesAreReported(t *testing.T) {
	store := newAutomationStore()
	store.values[automationRulesKey] = "{not json"

	state := NewAutomation(store).State()
	if state.StorageError == "" {
		t.Error("a corrupt rule row was not reported")
	}
	if len(state.Rules) != 0 {
		t.Errorf("corrupt rules were replaced by %d presets", len(state.Rules))
	}

	state = NewAutomation(store).SaveRule(types.AutomationRule{
		Metric: "cpu", Operator: "gt", Threshold: 90, Label: "fresh start",
	})
	if state.StorageError != "" {
		t.Fatalf("saving over a corrupt row reported %q", state.StorageError)
	}
	if stored := store.storedAutomationRules(t); len(stored) != 1 {
		t.Errorf("the corrupt row still holds %d rules, want the single saved one", len(stored))
	}
}

func TestAutomationStateIsACopy(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 90,
		DurationSec: 0, CooldownSec: 0, Label: "CPU above 90%",
	})
	base := time.Unix(1_700_000_000, 0)
	engine.Evaluate(map[string]float64{"cpu": 95}, base)

	first := engine.State()
	if len(first.Rules) != 1 || len(first.Alerts) != 1 {
		t.Fatalf("expected one rule and one alert, got %d and %d", len(first.Rules), len(first.Alerts))
	}

	first.Rules[0].Label = "mutated"
	first.Rules[0].Threshold = -1
	first.Rules = append(first.Rules, types.AutomationRule{ID: "rule-injected"})
	first.Alerts[0].Value = -1
	first.Alerts[0].Severity = "mutated"
	first.Values["cpu"] = -1
	first.Values["injected"] = 1

	second := engine.State()
	if len(second.Rules) != 1 {
		t.Errorf("appending to the returned rules changed the engine: %d rules", len(second.Rules))
	}
	if second.Rules[0].Label != "CPU above 90%" || second.Rules[0].Threshold != 90 {
		t.Errorf("mutating the returned rule changed the engine: %+v", second.Rules[0])
	}
	if len(second.Alerts) != 1 {
		t.Errorf("the returned alerts share memory with the engine: %d alerts", len(second.Alerts))
	}
	if second.Alerts[0].Value != 95 || second.Alerts[0].Severity != "warning" {
		t.Errorf("mutating the returned alert changed the engine: %+v", second.Alerts[0])
	}
	if len(second.Values) != 1 || second.Values["cpu"] != 95 {
		t.Errorf("mutating the returned values changed the engine: %v", second.Values)
	}
}

func TestAutomationAlertHistoryIsCapped(t *testing.T) {
	engine := newAutomationEngine(t)
	saveAutomationRule(t, engine, types.AutomationRule{
		Enabled: true, Metric: "cpu", Operator: "gt", Threshold: 0,
		DurationSec: 0, CooldownSec: 0, Label: "every tick",
	})
	base := time.Unix(1_700_000_000, 0)

	const ticks = automationAlertLimit + 6
	for tick := 0; tick < ticks; tick++ {
		engine.Evaluate(map[string]float64{"cpu": 50}, base.Add(time.Duration(tick)*time.Second))
	}

	alerts := engine.State().Alerts
	if len(alerts) != automationAlertLimit {
		t.Fatalf("history holds %d alerts, want %d", len(alerts), automationAlertLimit)
	}
	if want := base.Add((ticks - 1) * time.Second).Unix(); alerts[0].At != want {
		t.Errorf("newest alert is at %d, want %d", alerts[0].At, want)
	}
	if want := base.Add((ticks - automationAlertLimit) * time.Second).Unix(); alerts[len(alerts)-1].At != want {
		t.Errorf("oldest kept alert is at %d, want %d", alerts[len(alerts)-1].At, want)
	}
}

// Evaluate runs on the sampler tick while the interface saves and deletes
// rules; this only has to be free of races and panics, which the race detector
// checks.
func TestAutomationConcurrentUse(t *testing.T) {
	store := newAutomationStore()
	engine := NewAutomation(store)
	base := time.Unix(1_700_000_000, 0)

	var wait sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for step := 0; step < 40; step++ {
				switch worker {
				case 0:
					engine.Evaluate(map[string]float64{
						"cpu": 95, "memory": 95, "temperature": 95, "diskBusy": 95,
					}, base.Add(time.Duration(step)*time.Second))
				case 1:
					engine.SaveRule(types.AutomationRule{
						Enabled: true, Metric: "cpu", Operator: "gt", Threshold: float64(step),
						DurationSec: step, CooldownSec: step, Label: "concurrent",
					})
				case 2:
					engine.State()
				default:
					if rules := engine.State().Rules; len(rules) > 0 {
						engine.DeleteRule(rules[len(rules)-1].ID)
					}
				}
			}
		}(worker)
	}
	wait.Wait()

	if state := engine.State(); state.At == 0 {
		t.Error("the engine did not survive concurrent use")
	}
}
