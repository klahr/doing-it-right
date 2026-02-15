package gas

// PPO2 returns the partial pressure of O2 at the given depth.
func PPO2(fo2, depthM float64) float64 {
	return fo2 * Pamb(depthM)
}

// MaxPPO2Bottom is the max PPO2 for bottom phase.
const MaxPPO2Bottom = 1.4

// MaxPPO2Deco is the max PPO2 for deco stops.
const MaxPPO2Deco = 1.6

// PPO2Level classifies a PPO2 value.
type PPO2Level int

const (
	PPO2OK      PPO2Level = iota
	PPO2Warning           // approaching limit
	PPO2Danger            // exceeds limit
)

// ClassifyPPO2 returns the safety level of a PPO2 value.
func ClassifyPPO2(ppo2, maxPPO2 float64) PPO2Level {
	if ppo2 >= maxPPO2 {
		return PPO2Danger
	}
	if ppo2 >= maxPPO2-0.1 {
		return PPO2Warning
	}
	return PPO2OK
}

// MOD returns the maximum operating depth for a gas at the given max PPO2.
func MOD(fo2, maxPPO2 float64) float64 {
	if fo2 <= 0 {
		return 0
	}
	return (maxPPO2/fo2 - 1.0) * 10.0
}

// BestMix returns the optimal FO2 for a given depth and max PPO2.
func BestMix(depthM, maxPPO2 float64) float64 {
	pamb := Pamb(depthM)
	if pamb <= 0 {
		return 0.21
	}
	fo2 := maxPPO2 / pamb
	if fo2 > 1.0 {
		fo2 = 1.0
	}
	if fo2 < 0.21 {
		fo2 = 0.21
	}
	return fo2
}
