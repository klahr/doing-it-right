package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~klahr/doing-it-right/dir/save"
	"git.sr.ht/~klahr/doing-it-right/dir/views/connect"
	"git.sr.ht/~klahr/doing-it-right/dir/views/debrief"
	"git.sr.ht/~klahr/doing-it-right/dir/views/diving"
	"git.sr.ht/~klahr/doing-it-right/dir/views/planning"
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/hosted"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// ViewState tracks which view is active.
type ViewState int

const (
	ViewConnect ViewState = iota
	ViewPlanning
	ViewDiving
	ViewDebrief
)

// Model is the root Bubble Tea model.
type Model struct {
	view     ViewState
	game     *hosted.Game
	chanConn *transport.ChanConn
	playerID string
	saveData save.SaveData

	connect  connect.Model
	planning planning.Model
	diving   diving.Model
	debrief  debrief.Model

	missionID string // current mission ID (for grade save)
	connected bool
	width     int
	height    int
}

// New creates the root model.
func New() Model {
	sd := save.Load()

	c := connect.New()
	c.SetSaveData(sd)
	c.SetMissions(buildMissionOptions(sd))

	return Model{
		view:     ViewConnect,
		connect:  c,
		diving:   diving.New(),
		debrief:  debrief.New(),
		saveData: sd,
	}
}

// buildMissionOptions creates the connect screen's mission list from save data.
func buildMissionOptions(sd save.SaveData) []connect.MissionOption {
	missions := hosted.MissionList()
	opts := make([]connect.MissionOption, len(missions))
	for i, m := range missions {
		unlocked := i == 0 // first mission always unlocked
		if i > 0 {
			unlocked = sd.IsCompleted(missions[i-1].ID)
		}
		opts[i] = connect.MissionOption{
			ID:        m.ID,
			Name:      m.Name,
			DepthM:    m.TargetDepthM,
			Order:     m.Order,
			Rating:    m.Rating,
			Unlocked:  unlocked,
			Done:      sd.IsCompleted(m.ID),
			BestGrade: sd.BestGrade(m.ID),
		}
	}
	// Append "Free Dive" as the last entry — always unlocked, never done
	opts = append(opts, connect.MissionOption{
		ID:       "free_dive",
		Name:     "Free Dive",
		Order:    len(missions) + 1,
		Unlocked: true,
	})
	return opts
}

func (m Model) Init() tea.Cmd {
	return m.connect.Init()
}

// listenCmd blocks on reading from the ChanConn and returns each message as a tea.Msg.
func listenCmd(ch *transport.ChanConn) tea.Cmd {
	return func() tea.Msg {
		env, err := ch.Recv(context.Background())
		if err != nil {
			return ConnErrorMsg{Err: err}
		}
		return ServerMsg{Envelope: env}
	}
}

// connectCmd creates an in-process Game, opens a ChanConn, and connects directly.
func connectCmd(req connect.ConnectRequest) tea.Cmd {
	return func() tea.Msg {
		silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
		g := hosted.NewGame(silentLog)

		ch := transport.NewChanConn(256)
		ctx := context.Background()

		connectMsg := protocol.ConnectMsg{
			DisplayName:   req.DisplayName,
			DiverWeightKg: req.DiverWeightKg,
			SACRate:       req.SACRate,
		}
		if req.Scenario != nil {
			connectMsg.Scenario = req.Scenario
		} else {
			connectMsg.ScenarioID = req.ScenarioID
			if connectMsg.ScenarioID == "" {
				connectMsg.ScenarioID = "default"
			}
		}

		connected, err := g.Connect(ctx, ch, connectMsg)
		if err != nil {
			ch.Close()
			return ConnErrorMsg{Err: fmt.Errorf("connect: %w", err)}
		}

		return connectedResult{
			game:        g,
			chanConn:    ch,
			playerID:    connected.PlayerID,
			phase:       connected.Phase,
			scenario:    connected.Scenario,
			plan:        connected.Plan,
			displayName: req.DisplayName,
		}
	}
}

// connectedResult is an internal message carrying the game + channel + session info.
type connectedResult struct {
	game        *hosted.Game
	chanConn    *transport.ChanConn
	playerID    string
	phase       protocol.Phase
	scenario    *protocol.Scenario
	plan        *protocol.DivePlan
	displayName string
}
