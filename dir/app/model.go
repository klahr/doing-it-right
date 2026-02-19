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

// missionMeta is static mission metadata for the connect screen.
type missionMeta struct {
	ID     string
	Name   string
	DepthM float64
	Order  int
	Rating string
}

// clientMissions returns the static mission list matching the server's 12 missions.
func clientMissions() []missionMeta {
	return []missionMeta{
		{"dive_6m", "First Breath", 6, 1, "OW"},
		{"dive_12m", "The Shallows", 12, 2, "OW"},
		{"dive_18m", "Reef Cruise", 18, 3, "OW"},
		{"dive_24m", "The Wall", 24, 4, "AOW"},
		{"dive_30m", "Deep Air", 30, 5, "AOW"},
		{"dive_36m", "Narcosis", 36, 6, "Deep"},
		{"dive_42m", "First Nitrox", 30, 7, "AOW"},
		{"dive_50m", "Deco Obligation", 50, 8, "Tech"},
		{"dive_60m", "Trimix Intro", 60, 9, "Tech"},
		{"dive_72m", "Deep Trimix", 72, 10, "Tech"},
		{"dive_85m", "Heavy Deco", 85, 11, "Tech"},
		{"dive_100m", "The Hundred", 100, 12, "Tech"},
	}
}

// Model is the root Bubble Tea model.
type Model struct {
	view     ViewState
	game     *hosted.Game
	chanConn *transport.ChanConn
	ownsSrv  bool           // true if we started the server (should stop on disconnect)
	server   *hosted.Server // non-nil when -addr was used (keeps WS endpoint alive)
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

// Option configures the root model.
type Option func(*Model)

// WithServer sets a pre-started embedded server to reuse for all connections.
func WithServer(srv *hosted.Server) Option {
	return func(m *Model) {
		m.server = srv
		m.game = srv.Game
	}
}

// New creates the root model.
func New(opts ...Option) Model {
	sd := save.Load()

	c := connect.New()
	c.SetSaveData(sd)
	c.SetMissions(buildMissionOptions(sd))

	m := Model{
		view:     ViewConnect,
		connect:  c,
		diving:   diving.New(),
		debrief:  debrief.New(),
		saveData: sd,
	}
	for _, opt := range opts {
		opt(&m)
	}
	return m
}

// buildMissionOptions creates the connect screen's mission list from save data.
func buildMissionOptions(sd save.SaveData) []connect.MissionOption {
	missions := clientMissions()
	opts := make([]connect.MissionOption, len(missions))
	for i, m := range missions {
		unlocked := i == 0 // first mission always unlocked
		if i > 0 {
			unlocked = sd.IsCompleted(missions[i-1].ID)
		}
		opts[i] = connect.MissionOption{
			ID:        m.ID,
			Name:      m.Name,
			DepthM:    m.DepthM,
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
	cmds := []tea.Cmd{m.connect.Init()}
	if m.game != nil {
		cmds = append(cmds, observeCmd(m.game))
	}
	return tea.Batch(cmds...)
}

// observeCmd blocks until a WS client creates a session, then auto-joins it.
func observeCmd(g *hosted.Game) tea.Cmd {
	return func() tea.Msg {
		ch := transport.NewChanConn(256)
		connected, err := g.Observe(context.Background(), ch)
		if err != nil {
			ch.Close()
			return ConnErrorMsg{Err: err}
		}
		return connectedResult{
			game:     g,
			chanConn: ch,
			playerID: connected.PlayerID,
			phase:    connected.Phase,
			scenario: connected.Scenario,
			plan:     connected.Plan,
		}
	}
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

// connectCmd creates an in-process Game (if needed), opens a ChanConn, and connects directly.
func connectCmd(existing *hosted.Game, req connect.ConnectRequest) tea.Cmd {
	return func() tea.Msg {
		g := existing
		ownsGame := false
		if g == nil {
			silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
			g = hosted.NewGame(silentLog)
			ownsGame = true
		}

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
			ownsGame:    ownsGame,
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
	ownsGame    bool // true if we created the Game (no -addr) and should discard on disconnect
	playerID    string
	phase       protocol.Phase
	scenario    *protocol.Scenario
	plan        *protocol.DivePlan
	displayName string
}
