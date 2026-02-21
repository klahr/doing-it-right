package gas

// PPO2 returns the partial pressure of O2 at the given depth.
func PPO2(fo2, depthM float64) float64 {
	return fo2 * Pamb(depthM)
}

// MaxPPO2Bottom is the max PPO2 for bottom phase.
const MaxPPO2Bottom = 1.4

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

