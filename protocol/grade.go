package protocol

// GradeRank returns a numeric rank where higher is better (A=4, F=0).
func GradeRank(grade string) int {
	switch grade {
	case "A":
		return 4
	case "B":
		return 3
	case "C":
		return 2
	case "D":
		return 1
	default:
		return 0
	}
}
