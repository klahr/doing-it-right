package protocol

import (
	"encoding/json"
	"testing"
)

func TestGearJSONRoundTrip(t *testing.T) {
	plan := DivePlan{
		ScenarioID: "dive_100m",
		MaxDepthM:  100,
		Gear:       FindGearPreset("ursuit_softdura"),
	}
	b, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("JSON: %s", b)

	var plan2 DivePlan
	if err := json.Unmarshal(b, &plan2); err != nil {
		t.Fatal(err)
	}
	if plan2.Gear.ID != "ursuit_softdura" {
		t.Errorf("gear ID = %q, want %q", plan2.Gear.ID, "ursuit_softdura")
	}
	if plan2.Gear.SuitBuoyKg != 2.5 {
		t.Errorf("suit buoy = %.1f, want 2.5", plan2.Gear.SuitBuoyKg)
	}
	if plan2.Gear.OverweightKg != 7 {
		t.Errorf("overweight = %.0f, want 7", plan2.Gear.OverweightKg)
	}
}
