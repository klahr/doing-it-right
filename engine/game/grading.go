package game

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/gas"
)

// GradeInput holds the metrics needed to compute a dive grade.
type GradeInput struct {
	Violations       []protocol.Violation
	MaxPPO2          float64
	PeakCNSPct       float64
	PeakStressPct    float64
	GasConsumedL     float64
	AvgDepthM        float64
	RunTimeMin       float64
	MaxDepthM        float64
	PlanMaxDepthM    float64
	FinalStatus      protocol.DiverStatus
	MaxAscentMMin    float64
	SafetyStopNeeded bool    // true if the plan included a safety stop
	SafetyStopDone   bool    // true if the diver completed the safety stop
}

// ComputeGrade returns a letter grade "A" through "F" for a dive.
func ComputeGrade(in GradeInput) string {
	if in.FinalStatus == protocol.StatusDead {
		return "F"
	}

	points := 100

	// Violations: penalty per episode scaled by severity
	for _, v := range in.Violations {
		perEpisode := 0
		switch v.Severity {
		case protocol.SeverityWarning:
			perEpisode = 2
		case protocol.SeverityDanger:
			perEpisode = 5
		case protocol.SeverityCritical:
			perEpisode = 10
		}
		points -= perEpisode * v.Count
	}

	// PPO2
	if in.MaxPPO2 > 1.6 {
		points -= 15
	} else if in.MaxPPO2 > 1.4 {
		points -= 5
	}

	// CNS
	if in.PeakCNSPct > 100 {
		points -= 15
	} else if in.PeakCNSPct > 80 {
		points -= 10
	} else if in.PeakCNSPct > 60 {
		points -= 5
	}

	// Stress
	if in.PeakStressPct > 80 {
		points -= 10
	} else if in.PeakStressPct > 60 {
		points -= 5
	}

	// Gas efficiency: ratio of actual vs ideal consumption
	if in.RunTimeMin > 0 && in.AvgDepthM >= 0 {
		idealGas := protocol.DefaultSACRate * gas.Pamb(in.AvgDepthM) * in.RunTimeMin
		if idealGas > 0 {
			ratio := in.GasConsumedL / idealGas
			if ratio > 2.0 {
				points -= 15
			} else if ratio > 1.5 {
				points -= 10
			} else if ratio > 1.2 {
				points -= 5
			}
		}
	}

	// Depth accuracy: % error from plan MaxDepthM
	didntReachTarget := false
	if in.PlanMaxDepthM > 0 {
		pctError := math.Abs(in.MaxDepthM-in.PlanMaxDepthM) / in.PlanMaxDepthM * 100
		if pctError > 20 {
			points -= 20
		} else if pctError > 10 {
			points -= 10
		} else if pctError > 5 {
			points -= 5
		}

		if in.MaxDepthM < in.PlanMaxDepthM {
			didntReachTarget = true
		}
	}

	if points < 0 {
		points = 0
	}

	grade := pointsToGrade(points)

	// Hard override: ascent rate > 18 m/min → F (uncontrolled ascent)
	if in.MaxAscentMMin > 18 {
		return "F"
	}

	// Hard override: skipped safety stop → cap at D
	if in.SafetyStopNeeded && !in.SafetyStopDone {
		if protocol.GradeRank(grade) > protocol.GradeRank("D") {
			grade = "D"
		}
	}

	// Hard override: any violation → cap at B
	if len(in.Violations) > 0 && protocol.GradeRank(grade) > protocol.GradeRank("B") {
		grade = "B"
	}

	// Hard override: didn't reach target depth → cap at D
	if didntReachTarget && protocol.GradeRank(grade) > protocol.GradeRank("D") {
		grade = "D"
	}

	return grade
}

func pointsToGrade(points int) string {
	switch {
	case points >= 90:
		return "A"
	case points >= 75:
		return "B"
	case points >= 60:
		return "C"
	case points >= 40:
		return "D"
	default:
		return "F"
	}
}

