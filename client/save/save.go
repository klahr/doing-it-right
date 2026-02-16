package save

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SaveData persists player progress across sessions.
type SaveData struct {
	PlayerName string   `json:"player_name"`
	ServerAddr string   `json:"server_addr"`
	Completed  []string `json:"completed"`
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
	json.Unmarshal(data, &s)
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
