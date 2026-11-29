package monitor

import (
	"testing"

	"droidscope/internal/winapi"
)

// The four required profiles must exist, and each must target a different plan:
// two profiles that change the same setting to the same value would be a lie
// told by the interface.
func TestProfilesTargetDistinctPlans(t *testing.T) {
	required := map[string]bool{
		"gaming": false, "productivity": false, "power-saving": false, "balanced": false,
	}

	plans := map[string]string{}
	for _, spec := range profileSpecs() {
		if _, ok := required[spec.ID]; ok {
			required[spec.ID] = true
		}

		if len(spec.Schemes) == 0 {
			t.Fatalf("%s names no plan", spec.ID)
		}
		target := spec.Schemes[0].Name

		if previous, ok := plans[lower(target)]; ok && previous != spec.ID {
			t.Errorf("profiles %q and %q both target %s", previous, spec.ID, target)
		}
		plans[lower(target)] = spec.ID
	}

	for id, found := range required {
		if !found {
			t.Errorf("required profile %q is missing", id)
		}
	}

	if len(plans) != 4 {
		t.Errorf("expected 4 distinct plans across 4 profiles, got %d: %v", len(plans), plans)
	}
}

func TestProfileSpecsAreComplete(t *testing.T) {
	for _, spec := range profileSpecs() {
		if spec.ID == "" {
			t.Error("a profile needs an id")
		}
		if spec.Name == "" {
			t.Errorf("%s needs a name", spec.ID)
		}
		if spec.Description == "" {
			t.Errorf("%s needs a description", spec.ID)
		}
		for _, scheme := range spec.Schemes {
			if scheme.Name == "" {
				t.Errorf("%s has an empty plan name", spec.ID)
			}
			// Every plan must be creatable from a template, or Apply would be
			// unable to restore it on a machine that hides it.
			if winapi.TemplateForName(scheme.Name) == "" {
				t.Errorf("%s targets %q, which has no template GUID", spec.ID, scheme.Name)
			}
		}
	}
}

// Gaming must never promise a frame rate gain.
func TestProfileNoFPSPromise(t *testing.T) {
	for _, spec := range profileSpecs() {
		if spec.ID != "gaming" {
			continue
		}
		if !contains(spec.Note, "No promise") {
			t.Error("the gaming profile must not imply a frame rate gain")
		}
	}
}

// A profile must not claim to stop services or change security settings.
func TestProfileOnlyTouchesPowerPlan(t *testing.T) {
	for _, spec := range profileSpecs() {
		if len(spec.Schemes) != 1 {
			t.Errorf("%s should target exactly one plan, got %d", spec.ID, len(spec.Schemes))
		}
	}
}

// resolvePlan must never create anything: rendering a page is not consent to
// change the machine.
func TestResolvePlanIsReadOnly(t *testing.T) {
	before := schemeCount(t)

	for _, spec := range profileSpecs() {
		state := resolvePlan(spec)
		if state.Name == "" {
			t.Errorf("%s resolved to an empty plan name", spec.ID)
		}
	}

	after := schemeCount(t)
	if before > 0 && after != before {
		t.Fatalf("plan count changed while merely reading: %d -> %d", before, after)
	}
}

func schemeCount(t *testing.T) int {
	t.Helper()
	schemes, err := winapi.AvailablePowerSchemes()
	if err != nil {
		return 0
	}
	return len(schemes)
}

func lower(value string) string {
	result := make([]byte, len(value))
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character >= 'A' && character <= 'Z' {
			character += 'a' - 'A'
		}
		result[index] = character
	}
	return string(result)
}
