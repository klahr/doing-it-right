package game

import (
	"testing"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

func TestComputeGrade(t *testing.T) {
	tests := []struct {
		name  string
		input GradeInput
		want  string
	}{
		{
			name: "perfect dive",
			input: GradeInput{
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "A",
		},
		{
			name: "dead diver always F",
			input: GradeInput{
				MaxPPO2:       1.2,
				PeakCNSPct:    10,
				PeakStressPct: 10,
				GasConsumedL:  100,
				AvgDepthM:     20,
				RunTimeMin:    5,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusDead,
			},
			want: "F",
		},
		{
			name: "missed target depth caps at D",
			input: GradeInput{
				MaxPPO2:       1.2,
				PeakCNSPct:    10,
				PeakStressPct: 10,
				GasConsumedL:  500,
				AvgDepthM:     15,
				RunTimeMin:    10,
				MaxDepthM:     20,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "D",
		},
		{
			name: "many danger violations drops grade",
			input: GradeInput{
				Violations: []protocol.Violation{
					{ID: "ascent_violation", Severity: protocol.SeverityDanger, Count: 4},
				},
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "B",
		},
		{
			name: "high PPO2 and CNS drops to C",
			input: GradeInput{
				Violations: []protocol.Violation{
					{ID: "ascent_violation", Severity: protocol.SeverityDanger, Count: 1},
				},
				MaxPPO2:       1.7,
				PeakCNSPct:    110,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "C",
		},
		{
			name: "critical violations heavy penalty",
			input: GradeInput{
				Violations: []protocol.Violation{
					{ID: "oxygen_toxicity", Severity: protocol.SeverityCritical, Count: 2},
				},
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "B",
		},
		{
			name: "warning violations cap at B",
			input: GradeInput{
				Violations: []protocol.Violation{
					{ID: "high_ppo2", Severity: protocol.SeverityWarning, Count: 3},
				},
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
			},
			want: "B",
		},
		{
			name: "ascent over 18 m/min is F",
			input: GradeInput{
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
				MaxAscentMMin: 19.0,
			},
			want: "F",
		},
		{
			name: "ascent at 18 m/min is not F",
			input: GradeInput{
				MaxPPO2:       1.3,
				PeakCNSPct:    20,
				PeakStressPct: 30,
				GasConsumedL:  500,
				AvgDepthM:     20,
				RunTimeMin:    10,
				MaxDepthM:     30,
				PlanMaxDepthM: 30,
				FinalStatus:   protocol.StatusSurfaced,
				MaxAscentMMin: 18.0,
			},
			want: "A",
		},
		{
			name: "skipped safety stop caps at D",
			input: GradeInput{
				MaxPPO2:          1.3,
				PeakCNSPct:       20,
				PeakStressPct:    30,
				GasConsumedL:     500,
				AvgDepthM:        20,
				RunTimeMin:       10,
				MaxDepthM:        30,
				PlanMaxDepthM:    30,
				FinalStatus:      protocol.StatusSurfaced,
				SafetyStopNeeded: true,
				SafetyStopDone:   false,
			},
			want: "D",
		},
		{
			name: "completed safety stop no penalty",
			input: GradeInput{
				MaxPPO2:          1.3,
				PeakCNSPct:       20,
				PeakStressPct:    30,
				GasConsumedL:     500,
				AvgDepthM:        20,
				RunTimeMin:       10,
				MaxDepthM:        30,
				PlanMaxDepthM:    30,
				FinalStatus:      protocol.StatusSurfaced,
				SafetyStopNeeded: true,
				SafetyStopDone:   true,
			},
			want: "A",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeGrade(tt.input)
			if got != tt.want {
				t.Errorf("ComputeGrade() = %q, want %q", got, tt.want)
			}
		})
	}
}
