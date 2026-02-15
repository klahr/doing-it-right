package protocol

import (
	"encoding/json"
	"testing"
)

func TestMakeEnvelope(t *testing.T) {
	env, err := MakeEnvelope(TypeSetReady, SetReadyMsg{Ready: true})
	if err != nil {
		t.Fatal(err)
	}
	if env.Type != TypeSetReady {
		t.Errorf("expected type %q, got %q", TypeSetReady, env.Type)
	}

	// Verify payload roundtrips
	var msg SetReadyMsg
	if err := json.Unmarshal(env.Payload, &msg); err != nil {
		t.Fatal(err)
	}
	if !msg.Ready {
		t.Error("expected Ready=true")
	}
}

func TestEnvelopeJSON(t *testing.T) {
	env, _ := MakeEnvelope(TypeCreateSession, CreateSessionMsg{
		DisplayName: "Alice",
		ScenarioID:  "reef_40m",
	})

	data, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}

	var decoded Envelope
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.Type != TypeCreateSession {
		t.Errorf("expected type %q, got %q", TypeCreateSession, decoded.Type)
	}

	var msg CreateSessionMsg
	if err := json.Unmarshal(decoded.Payload, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.DisplayName != "Alice" {
		t.Errorf("expected DisplayName 'Alice', got %q", msg.DisplayName)
	}
}

func TestDiverStateViewJSON(t *testing.T) {
	view := DiverStateView{
		PlayerID:    "p1",
		DisplayName: "Bob",
		DepthM:      30,
		PPO2:        1.26,
		NDLMin:      15,
		CeilingM:    0,
		StressPct:   10,
		CNSPct:      5,
		Narcosis:    NarcosisMild,
		Status:      StatusOK,
		RunTimeMin:  12,
	}

	data, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}

	var decoded DiverStateView
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.DepthM != 30 {
		t.Errorf("expected depth 30, got %f", decoded.DepthM)
	}
	if decoded.Narcosis != NarcosisMild {
		t.Errorf("expected narcosis %d, got %d", NarcosisMild, decoded.Narcosis)
	}
}
