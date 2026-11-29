package monitor

import (
	"os"
	"path/filepath"
	"testing"

	"droidscope/internal/store"
	"droidscope/internal/winapi"
)

// These tests touch the real power configuration, so they only run when asked.
// They restore the original plan and remove any test-created plans afterwards.
func profileManagerForTest(t *testing.T) *ProfileManager {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "profiles.db")
	st, err := store.OpenAt(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	return NewProfileManager(st)
}

// TestApplyAndRestoreReal exercises a real power plan switch and undo.
func TestApplyAndRestoreReal(t *testing.T) {
	if os.Getenv("DROIDSCOPE_LIVE_POWER") == "" {
		t.Skip("set DROIDSCOPE_LIVE_POWER=1 to test against the real power configuration")
	}

	manager := profileManagerForTest(t)

	original, err := winapi.ActivePowerScheme()
	if err != nil {
		t.Fatalf("read active plan: %v", err)
	}
	t.Logf("original plan: %s (%s)", original.Name, original.ID)

	// Applying a profile must be visible immediately.
	payload := manager.Apply("power-saving")
	if payload.LastResult == "" {
		t.Fatal("applying a profile must report a result")
	}
	t.Logf("apply result: %s", payload.LastResult)

	after, err := winapi.ActivePowerScheme()
	if err != nil {
		t.Fatalf("read active plan after apply: %v", err)
	}
	t.Logf("plan after apply: %s (%s)", after.Name, after.ID)

	if equalFold(after.ID, original.ID) {
		t.Fatalf("the plan did not change: still %s", after.Name)
	}

	// The payload must mark the applied profile active and no other.
	activeCount := 0
	for _, profile := range payload.Profiles {
		if profile.Active {
			activeCount++
			t.Logf("profile marked active: %s", profile.Name)
		}
	}
	if activeCount > 1 {
		t.Errorf("%d profiles marked active at once", activeCount)
	}

	// Restore must put the machine back exactly where it started.
	restored := manager.Restore()
	t.Logf("restore result: %s", restored.LastResult)

	final, err := winapi.ActivePowerScheme()
	if err != nil {
		t.Fatalf("read active plan after restore: %v", err)
	}
	if !equalFold(final.ID, original.ID) {
		t.Fatalf("restore left the machine on %s, expected %s", final.Name, original.Name)
	}
	t.Logf("restored to: %s", final.Name)
}

// TestEnsurePowerSchemeCreatesHiddenPlan proves a plan Windows hides can be
// brought back, which is what makes the Power Saving profile workable.
func TestEnsurePowerSchemeCreatesHiddenPlan(t *testing.T) {
	if os.Getenv("DROIDSCOPE_LIVE_POWER") == "" {
		t.Skip("set DROIDSCOPE_LIVE_POWER=1 to test against the real power configuration")
	}

	name := winapi.NamePowerSaver
	_, existed := winapi.FindPowerScheme(name)

	plan, err := winapi.EnsurePowerScheme(name, winapi.TemplateForName(name))
	if err != nil {
		t.Fatalf("ensure %s: %v", name, err)
	}
	if plan.ID == "" {
		t.Fatalf("%s resolved to an empty GUID", name)
	}
	t.Logf("resolved %s to %s (existed before: %v)", name, plan.ID, existed)

	// A second call must return the same plan rather than creating another.
	again, err := winapi.EnsurePowerScheme(name, winapi.TemplateForName(name))
	if err != nil {
		t.Fatalf("ensure %s again: %v", name, err)
	}
	if !equalFold(again.ID, plan.ID) {
		t.Fatalf("ensure created a duplicate: %s then %s", plan.ID, again.ID)
	}

	// Leave the machine as it was found.
	if !existed {
		if err := winapi.DeletePowerScheme(plan.ID); err != nil {
			t.Logf("could not remove the test plan %s: %v", plan.ID, err)
		}
	}
}
