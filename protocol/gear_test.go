package protocol

import (
	"encoding/json"
	"testing"
)

func TestGearJSONRoundTrip(t *testing.T) {
	plan := DivePlan{
		ScenarioID: "dive_100m",
		MaxDepthM:  100,
		Gear:       FindGearPreset("expedition"),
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
	if plan2.Gear.ID != "expedition" {
		t.Errorf("gear ID = %q, want %q", plan2.Gear.ID, "expedition")
	}
	if plan2.Gear.WingCapL != 60 {
		t.Errorf("wing cap = %.0f, want 60", plan2.Gear.WingCapL)
	}
	if plan2.Gear.OverweightKg != 10 {
		t.Errorf("overweight = %.0f, want 10", plan2.Gear.OverweightKg)
	}
}
