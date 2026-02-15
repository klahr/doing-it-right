package gas

import "fmt"

// ValidateSwitch checks if switching to the target cylinder is safe at the given depth.
func ValidateSwitch(cyls []Cylinder, targetIdx int, depthM float64) error {
	if targetIdx < 0 || targetIdx >= len(cyls) {
		return fmt.Errorf("invalid cylinder index %d", targetIdx)
	}
	cyl := cyls[targetIdx]
	if cyl.IsEmpty() {
		return fmt.Errorf("cylinder %d is empty", targetIdx)
	}
	ppo2 := PPO2(cyl.Mix.FO2, depthM)
	if ppo2 > MaxPPO2Deco {
		return fmt.Errorf("PPO2 %.2f exceeds max %.2f at %.0fm", ppo2, MaxPPO2Deco, depthM)
	}
	if depthM > cyl.Mix.MOD+1.0 { // 1m tolerance
		return fmt.Errorf("depth %.0fm exceeds MOD %.0fm for %s", depthM, cyl.Mix.MOD, cyl.Mix.Label)
	}
	return nil
}

// ExecuteSwitch switches the active gas to the target cylinder.
func ExecuteSwitch(cyls []Cylinder, targetIdx int) {
	for i := range cyls {
		cyls[i].IsActive = (i == targetIdx)
	}
}
