package app

import (
	"context"
	"encoding/json"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"io"
	"log/slog"

	"git.sr.ht/~klahr/doing-it-right/client/net"
	"git.sr.ht/~klahr/doing-it-right/client/save"
	"git.sr.ht/~klahr/doing-it-right/client/views/connect"
	"git.sr.ht/~klahr/doing-it-right/client/views/debrief"
	"git.sr.ht/~klahr/doing-it-right/client/views/diving"
	"git.sr.ht/~klahr/doing-it-right/client/views/lobby"
	"git.sr.ht/~klahr/doing-it-right/client/views/planning"
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/hosted"
)

// ViewState tracks which view is active.
type ViewState int

const (
	ViewConnect ViewState = iota
	ViewLobby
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
}

// clientMissions returns the static mission list matching the server's 12 missions.
func clientMissions() []missionMeta {
	return []missionMeta{
		{"dive_6m", "First Breath", 6, 1},
		{"dive_12m", "The Shallows", 12, 2},
		{"dive_18m", "Reef Cruise", 18, 3},
		{"dive_24m", "The Wall", 24, 4},
		{"dive_30m", "Deep Air", 30, 5},
		{"dive_36m", "Narcosis", 36, 6},
		{"dive_42m", "First Nitrox", 42, 7},
		{"dive_50m", "Deco Obligation", 50, 8},
		{"dive_60m", "Trimix Intro", 60, 9},
		{"dive_72m", "Deep Trimix", 72, 10},
		{"dive_85m", "Heavy Deco", 85, 11},
		{"dive_100m", "The Hundred", 100, 12},
	}
}

// Model is the root Bubble Tea model.
type Model struct {
	view           ViewState
	client         *net.Client
	embeddedServer *hosted.Server
	ownsSrv        bool // true if we started the server (should stop on disconnect)
	playerID       string
	isHost         bool
	saveData       save.SaveData

	connect  connect.Model
	lobby    lobby.Model
	planning planning.Model
	diving   diving.Model
	debrief  debrief.Model

	sessionCode    string
	reconnectToken string
	missionID      string // current mission ID (for grade save)
	connected      bool
	width          int
	height         int
}

// Option configures the root model.
type Option func(*Model)

// WithServer sets a pre-started embedded server to reuse for all connections.
func WithServer(srv *hosted.Server) Option {
	return func(m *Model) {
		m.embeddedServer = srv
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

// listenCmd blocks on reading from the server and returns each message as a tea.Msg.
func listenCmd(client *net.Client) tea.Cmd {
	return func() tea.Msg {
		env, err := client.Recv(context.Background())
		if err != nil {
			return ConnErrorMsg{Err: err}
		}
		return ServerMsg{Envelope: env}
	}
}

// connectCmd starts an embedded server (or reuses an existing one), dials it,
// sends the initial message, reads the response.
func connectCmd(existing *hosted.Server, req connect.ConnectRequest) tea.Cmd {
	return func() tea.Msg {
		srv := existing
		if srv == nil {
			silentLog := slog.New(slog.NewTextHandler(io.Discard, nil))
			var err error
			srv, err = hosted.Start(silentLog)
			if err != nil {
				return ConnErrorMsg{Err: fmt.Errorf("start server: %w", err)}
			}
		}

		addr := "ws://" + srv.Addr + "/ws"
		client := net.New(addr)
		if err := client.Dial(context.Background()); err != nil {
			if existing == nil {
				srv.Stop()
			}
			return ConnErrorMsg{Err: err}
		}

		ctx := context.Background()
		createMsg := protocol.CreateSessionMsg{
			DisplayName: req.DisplayName,
		}
		if req.Scenario != nil {
			createMsg.Scenario = req.Scenario
		} else {
			createMsg.ScenarioID = req.ScenarioID
			if createMsg.ScenarioID == "" {
				createMsg.ScenarioID = "default"
			}
		}
		cleanup := func() {
			client.Close()
			if existing == nil {
				srv.Stop()
			}
		}

		if err := client.Send(ctx, protocol.TypeCreateSession, createMsg); err != nil {
			cleanup()
			return ConnErrorMsg{Err: err}
		}

		env, err := client.Recv(ctx)
		if err != nil {
			cleanup()
			return ConnErrorMsg{Err: err}
		}

		switch env.Type {
		case protocol.TypeSessionCreated:
			var msg protocol.SessionCreatedMsg
			json.Unmarshal(env.Payload, &msg)
			return connectedResult{
				client:  client,
				server:  srv,
				ownsSrv: existing == nil,
				info: SessionInfoMsg{
					SessionCode:    msg.SessionCode,
					ReconnectToken: msg.ReconnectToken,
					PlayerID:       msg.PlayerID,
					Players: []protocol.PlayerInfo{{
						ID:          msg.PlayerID,
						DisplayName: req.DisplayName,
						IsHost:      true,
						IsConnected: true,
					}},
					Phase: protocol.PhaseLobby,
				},
				isHost:      true,
				displayName: req.DisplayName,
			}
		case protocol.TypeError:
			var errMsg protocol.ErrorMsg
			json.Unmarshal(env.Payload, &errMsg)
			cleanup()
			return ConnErrorMsg{Err: fmt.Errorf("%s: %s", errMsg.Code, errMsg.Message)}
		default:
			cleanup()
			return ConnErrorMsg{Err: fmt.Errorf("unexpected response: %s", env.Type)}
		}
	}
}

// connectedResult is an internal message carrying the client + session info.
type connectedResult struct {
	client      *net.Client
	server      *hosted.Server
	ownsSrv     bool // true if we started the server and should stop it on disconnect
	info        SessionInfoMsg
	isHost      bool
	displayName string
}
