package monitor

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"droidscope/internal/types"
)

// automationRulesKey is the settings row the rule list is stored in. Rules are
// configuration, so they live with the other preferences; alerts are not
// persisted, because a threshold that was crossed is news rather than history.
const automationRulesKey = "automation.rules"

const (
	// automationAlertLimit caps the in-memory alert history, newest first.
	automationAlertLimit = 64

	// automationMaxSeconds bounds a rule window. A hand-edited ten-year
	// cooldown would otherwise silence a rule for good.
	automationMaxSeconds = 86400

	// automationLabelRunes caps a label by characters rather than bytes: the
	// interface also ships Persian, where a 120-byte label is barely 60
	// characters and would be cut mid-word.
	automationLabelRunes = 120
)

// RuleStore is the slice of persistence the rule engine needs. *store.Store
// satisfies it; nil is accepted and turns the engine into memory-only.
type RuleStore interface {
	Setting(key string) (string, bool)
	SetSetting(key, value string) error
}

// Automation evaluates threshold rules against the live sample and remembers
// where each rule's condition stands between ticks.
//
// Duration and cooldown are tracked per rule in memory rather than persisted:
// they describe a run of observations, and a restart genuinely interrupts it.
type Automation struct {
	mu sync.Mutex

	store RuleStore

	rules  []types.AutomationRule
	alerts []types.AutomationAlert // newest first
	values map[string]float64      // last evaluated sample, minus non-finite entries

	// firstTrue is when each rule's condition first held in the current
	// unbroken run. A rule with no entry is not currently true.
	firstTrue map[string]time.Time
	lastFired map[string]time.Time

	// Several rules can fire on the same tick, and the clock can repeat a
	// nanosecond, so the timestamp an identifier is built from is nudged
	// forward instead of being handed out twice.
	lastRuleNano  int64
	lastAlertNano int64

	storageErr string
}

// NewAutomation loads the stored rules, seeding the demo presets on a machine
// that has never run the page.
func NewAutomation(store RuleStore) *Automation {
	a := &Automation{
		store:     store,
		values:    map[string]float64{},
		firstTrue: map[string]time.Time{},
		lastFired: map[string]time.Time{},
	}

	if store == nil {
		a.rules = a.seedRules()
		return a
	}

	raw, found := store.Setting(automationRulesKey)
	if found && raw != "" {
		var stored []types.AutomationRule
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			// Unreadable rules are reported rather than replaced: overwriting
			// them would destroy whatever the user had. The next save repairs
			// the row.
			a.storageErr = fmt.Sprintf("read automation rules: %v", err)
			return a
		}
		a.rules = a.adoptRules(stored)
		return a
	}

	// The presets ship disabled, so the page can show what a rule looks like
	// without firing an alert nobody asked for. They are written back so their
	// identifiers survive the next launch.
	a.rules = a.seedRules()
	if err := a.persistLocked(); err != nil {
		a.storageErr = err.Error()
	}
	return a
}

// Evaluate runs every enabled rule against one sample. It is called once per
// second by the sampler.
func (a *Automation) Evaluate(values map[string]float64, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()

	observed := make(map[string]float64, len(values))
	for metric, value := range values {
		// A non-finite reading cannot be compared and cannot be encoded as
		// JSON, which would break the whole page payload. Drop it and let the
		// rule treat the metric as missing.
		if math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		observed[metric] = value
	}
	a.values = observed

	for _, rule := range a.rules {
		if !rule.Enabled {
			continue
		}
		value, present := observed[rule.Metric]
		if !present {
			// A metric the machine does not report says nothing about the
			// condition, so the observation window is left alone instead of
			// being counted as a false sample.
			continue
		}

		if !automationCondition(rule.Operator, value, rule.Threshold) {
			delete(a.firstTrue, rule.ID)
			continue
		}

		first, running := a.firstTrue[rule.ID]
		if !running {
			a.firstTrue[rule.ID] = now
			first = now
		}
		if now.Sub(first) < automationSeconds(rule.DurationSec) {
			continue
		}
		if last, fired := a.lastFired[rule.ID]; fired && now.Sub(last) < automationSeconds(rule.CooldownSec) {
			continue
		}

		a.pushAlertLocked(types.AutomationAlert{
			ID:        a.nextAlertID(now),
			RuleID:    rule.ID,
			At:        now.Unix(),
			Metric:    rule.Metric,
			Operator:  rule.Operator,
			Value:     value,
			Threshold: rule.Threshold,
			Severity:  automationSeverity(rule.Metric),
		})
		a.lastFired[rule.ID] = now
		// The run that produced this alert is spent, so the next one needs a
		// fresh sustained window on top of the cooldown.
		delete(a.firstTrue, rule.ID)
	}
}

// State returns the page payload. Everything in it is a copy, so the interface
// cannot reach into the engine through a slice it was handed.
func (a *Automation) State() types.AutomationState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stateLocked()
}

// SaveRule adds or replaces a rule, then persists the list.
func (a *Automation) SaveRule(rule types.AutomationRule) types.AutomationState {
	a.mu.Lock()
	defer a.mu.Unlock()

	normalised, problem := a.normaliseRule(rule)
	if problem != "" {
		// The payload has no place for a validation message, so the rejection
		// is reported alongside storage faults; the interface at least learns
		// why the rule did not appear.
		a.storageErr = "invalid rule: " + problem
		return a.stateLocked()
	}

	if existing := a.ruleIndexLocked(normalised.ID); existing >= 0 {
		// Editing a rule keeps its identity and its birthday, and invalidates
		// the current observation window: time spent above the old threshold
		// says nothing about the new one. The cooldown is kept so a tweak made
		// mid-incident cannot produce a second alert immediately.
		if rule.CreatedAt == 0 {
			normalised.CreatedAt = a.rules[existing].CreatedAt
		}
		a.rules[existing] = normalised
		delete(a.firstTrue, normalised.ID)
	} else {
		a.rules = append(a.rules, normalised)
	}

	a.recordWriteLocked()
	return a.stateLocked()
}

// DeleteRule removes a rule and persists the remaining list. A request that
// matches nothing is reported instead of being treated as success.
func (a *Automation) DeleteRule(id string) types.AutomationState {
	a.mu.Lock()
	defer a.mu.Unlock()

	index := a.ruleIndexLocked(id)
	if index < 0 {
		a.storageErr = fmt.Sprintf("no rule with id %q", id)
		return a.stateLocked()
	}

	a.rules = append(a.rules[:index], a.rules[index+1:]...)
	delete(a.firstTrue, id)
	delete(a.lastFired, id)

	a.recordWriteLocked()
	return a.stateLocked()
}

// ClearAlerts empties the alert history. The list is in memory only, so no
// write is involved.
func (a *Automation) ClearAlerts() types.AutomationState {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.alerts = nil
	return a.stateLocked()
}

func (a *Automation) stateLocked() types.AutomationState {
	state := types.AutomationState{
		At:           time.Now().Unix(),
		Rules:        append([]types.AutomationRule(nil), a.rules...),
		Alerts:       append([]types.AutomationAlert(nil), a.alerts...),
		Values:       make(map[string]float64, len(a.values)),
		StorageError: a.storageErr,
	}
	for metric, value := range a.values {
		state.Values[metric] = value
	}
	return state
}

// recordWriteLocked persists the rule list and keeps whichever error came out
// of it, since the caller only ever sees the returned state.
func (a *Automation) recordWriteLocked() {
	if err := a.persistLocked(); err != nil {
		a.storageErr = err.Error()
		return
	}
	a.storageErr = ""
}

func (a *Automation) persistLocked() error {
	if a.store == nil {
		return nil
	}

	rules := a.rules
	if rules == nil {
		// DeleteRule of the last rule must store an empty array, not null,
		// otherwise the next launch would read it back as "never saved".
		rules = []types.AutomationRule{}
	}
	encoded, err := json.Marshal(rules)
	if err != nil {
		return fmt.Errorf("encode automation rules: %w", err)
	}
	if err := a.store.SetSetting(automationRulesKey, string(encoded)); err != nil {
		return fmt.Errorf("save automation rules: %w", err)
	}
	return nil
}

// normaliseRule validates a rule and prepares it for storage. The returned
// reason is empty when the rule is usable.
func (a *Automation) normaliseRule(rule types.AutomationRule) (types.AutomationRule, string) {
	if !automationMetricKnown(rule.Metric) {
		return rule, fmt.Sprintf("unknown metric %q", rule.Metric)
	}
	if !automationOperatorKnown(rule.Operator) {
		return rule, fmt.Sprintf("unknown operator %q", rule.Operator)
	}
	if math.IsNaN(rule.Threshold) || math.IsInf(rule.Threshold, 0) {
		return rule, fmt.Sprintf("threshold %v is not a finite number", rule.Threshold)
	}

	rule.DurationSec = automationClampSeconds(rule.DurationSec)
	rule.CooldownSec = automationClampSeconds(rule.CooldownSec)
	rule.Label = automationTrimLabel(rule.Label)

	if rule.ID == "" {
		rule.ID = a.nextRuleID(time.Now())
	}
	if rule.CreatedAt == 0 {
		rule.CreatedAt = time.Now().Unix()
	}
	return rule, ""
}

// adoptRules takes over a stored list, repairing only what would otherwise
// misbehave: a missing identity or an out-of-range window. A rule naming a
// metric this version does not know is left alone rather than dropped, so a
// downgrade cannot delete the user's configuration.
func (a *Automation) adoptRules(rules []types.AutomationRule) []types.AutomationRule {
	if len(rules) == 0 {
		return nil
	}
	now := time.Now()
	for index := range rules {
		if rules[index].ID == "" {
			rules[index].ID = a.nextRuleID(now)
		}
		if rules[index].CreatedAt == 0 {
			rules[index].CreatedAt = now.Unix()
		}
		rules[index].DurationSec = automationClampSeconds(rules[index].DurationSec)
		rules[index].CooldownSec = automationClampSeconds(rules[index].CooldownSec)
	}
	return rules
}

// seedRules builds the three presets shown on a page that has no rules yet.
func (a *Automation) seedRules() []types.AutomationRule {
	presets := []types.AutomationRule{
		{Metric: "memory", Operator: "gt", Threshold: 90, DurationSec: 10, CooldownSec: 300, Label: ""},
		{Metric: "cpu", Operator: "gt", Threshold: 90, DurationSec: 10, CooldownSec: 300, Label: ""},
		{Metric: "temperature", Operator: "gt", Threshold: 85, DurationSec: 5, CooldownSec: 300, Label: ""},
	}

	now := time.Now()
	for index := range presets {
		presets[index].Enabled = false
		presets[index].ID = a.nextRuleID(now)
		presets[index].CreatedAt = now.Unix()
	}
	return presets
}

func (a *Automation) ruleIndexLocked(id string) int {
	for index, rule := range a.rules {
		if rule.ID == id {
			return index
		}
	}
	return -1
}

func (a *Automation) pushAlertLocked(alert types.AutomationAlert) {
	a.alerts = append(a.alerts, types.AutomationAlert{})
	copy(a.alerts[1:], a.alerts[:len(a.alerts)-1])
	a.alerts[0] = alert
	if len(a.alerts) > automationAlertLimit {
		a.alerts = a.alerts[:automationAlertLimit]
	}
}

func (a *Automation) nextRuleID(now time.Time) string {
	a.lastRuleNano = automationNextNano(a.lastRuleNano, now)
	return "rule-" + strconv.FormatInt(a.lastRuleNano, 10)
}

func (a *Automation) nextAlertID(now time.Time) string {
	a.lastAlertNano = automationNextNano(a.lastAlertNano, now)
	return "alert-" + strconv.FormatInt(a.lastAlertNano, 10)
}

// automationNextNano hands out a strictly increasing nanosecond so no
// identifier repeats.
func automationNextNano(previous int64, now time.Time) int64 {
	nano := now.UnixNano()
	if nano <= previous {
		return previous + 1
	}
	return nano
}

func automationSeverity(metric string) string {
	if metric == "temperature" {
		return "critical"
	}
	return "warning"
}

func automationCondition(operator string, value, threshold float64) bool {
	switch operator {
	case "gt":
		return value > threshold
	case "gte":
		return value >= threshold
	case "lt":
		return value < threshold
	case "lte":
		return value <= threshold
	default:
		return false
	}
}

func automationMetricKnown(metric string) bool {
	switch metric {
	case "cpu", "memory", "temperature", "diskBusy", "diskFree":
		return true
	default:
		return false
	}
}

func automationOperatorKnown(operator string) bool {
	switch operator {
	case "gt", "gte", "lt", "lte":
		return true
	default:
		return false
	}
}

func automationClampSeconds(value int) int {
	if value < 0 {
		return 0
	}
	if value > automationMaxSeconds {
		return automationMaxSeconds
	}
	return value
}

// automationTrimLabel cuts a label to automationLabelRunes characters, counting
// characters rather than bytes so a non-Latin label is not cut too early.
func automationTrimLabel(label string) string {
	characters := []rune(label)
	if len(characters) <= automationLabelRunes {
		return label
	}
	return string(characters[:automationLabelRunes])
}

func automationSeconds(value int) time.Duration {
	return time.Duration(value) * time.Second
}
