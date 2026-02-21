package gas

import "fmt"

// ValidateSwitch checks if switching to the target cylinder is possible.
// It only rejects truly impossible switches (bad index, empty cylinder).
// Dangerous switches (high PPO2, beyond MOD) are allowed — the player
// confirmed the action and the physiology system handles consequences.
func ValidateSwitch(cyls []Cylinder, targetIdx int) error {
	if targetIdx < 0 || targetIdx >= len(cyls) {
		return fmt.Errorf("invalid cylinder index %d", targetIdx)
	}
	if cyls[targetIdx].IsEmpty() {
		return fmt.Errorf("cylinder %d is empty", targetIdx)
	}
	return nil
}

// ExecuteSwitch switches the active gas to the target cylinder.
func ExecuteSwitch(cyls []Cylinder, targetIdx int) {
	for i := range cyls {
		cyls[i].IsActive = (i == targetIdx)
	}
}
