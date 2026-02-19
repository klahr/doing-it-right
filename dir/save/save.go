package save

import (
	"encoding/json"
	"os"
	"path/filepath"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// SaveData persists player progress across sessions.
type SaveData struct {
	PlayerName string                       `json:"player_name"`
	Completed  []string                     `json:"completed"`
	BestGrades map[string]string            `json:"best_grades,omitempty"`  // mission ID → best grade (A–F)
	SavedPlans map[string]protocol.DivePlan `json:"saved_plans,omitempty"` // mission ID → last used plan
}

func savePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".doing-it-right", "save.json")
}

// Load reads the save file, returning a zero value if it doesn't exist.
func Load() SaveData {
	data, err := os.ReadFile(savePath())
	if err != nil {
		return SaveData{}
	}
	var s SaveData
	if err := json.Unmarshal(data, &s); err != nil {
		return SaveData{}
	}
	return s
}

// Save writes the save data to disk.
func (s *SaveData) Save() error {
	p := savePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// IsCompleted returns true if the given mission ID has been completed.
func (s *SaveData) IsCompleted(missionID string) bool {
	for _, id := range s.Completed {
		if id == missionID {
			return true
		}
	}
	return false
}

// AddCompleted marks a mission as completed (no-op if already present).
func (s *SaveData) AddCompleted(missionID string) {
	if s.IsCompleted(missionID) {
		return
	}
	s.Completed = append(s.Completed, missionID)
}


// SetBestGrade records a grade, keeping the best one per mission.
func (s *SaveData) SetBestGrade(missionID, grade string) {
	if s.BestGrades == nil {
		s.BestGrades = make(map[string]string)
	}
	if prev, ok := s.BestGrades[missionID]; ok && protocol.GradeRank(prev) >= protocol.GradeRank(grade) {
		return
	}
	s.BestGrades[missionID] = grade
}

// BestGrade returns the best grade for a mission, or "" if none.
func (s *SaveData) BestGrade(missionID string) string {
	return s.BestGrades[missionID]
}

// SetSavedPlan stores a dive plan for a mission.
func (s *SaveData) SetSavedPlan(missionID string, plan protocol.DivePlan) {
	if s.SavedPlans == nil {
		s.SavedPlans = make(map[string]protocol.DivePlan)
	}
	s.SavedPlans[missionID] = plan
}

// SavedPlan returns the saved dive plan for a mission, if any.
func (s *SaveData) SavedPlan(missionID string) (protocol.DivePlan, bool) {
	plan, ok := s.SavedPlans[missionID]
	return plan, ok
}
