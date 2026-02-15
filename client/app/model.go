package app

import (
	"context"
	"encoding/json"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~klahr/doing-it-right/client/net"
	"git.sr.ht/~klahr/doing-it-right/client/views/connect"
	"git.sr.ht/~klahr/doing-it-right/client/views/debrief"
	"git.sr.ht/~klahr/doing-it-right/client/views/diving"
	"git.sr.ht/~klahr/doing-it-right/client/views/lobby"
	"git.sr.ht/~klahr/doing-it-right/client/views/planning"
	"git.sr.ht/~klahr/doing-it-right/protocol"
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

// Model is the root Bubble Tea model.
type Model struct {
	view     ViewState
	client   *net.Client
	playerID string
	isHost   bool

	connect  connect.Model
	lobby    lobby.Model
	planning planning.Model
	diving   diving.Model
	debrief  debrief.Model

	sessionCode    string
	reconnectToken string
	connected      bool
	width          int
	height         int
}

// New creates the root model.
func New() Model {
	return Model{
		view:    ViewConnect,
		connect: connect.New(),
		diving:  diving.New(),
		debrief: debrief.New(),
	}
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

// connectCmd dials the server, sends the initial message, reads the response.
func connectCmd(req connect.ConnectRequest) tea.Cmd {
	return func() tea.Msg {
		client := net.New(req.ServerAddr)
		if err := client.Dial(context.Background()); err != nil {
			return ConnErrorMsg{Err: err}
		}

		ctx := context.Background()
		var err error
		switch req.Mode {
		case connect.ModeCreate:
			scenarioID := req.ScenarioID
			if scenarioID == "" {
				scenarioID = "default"
			}
			err = client.Send(ctx, protocol.TypeCreateSession, protocol.CreateSessionMsg{
				DisplayName: req.DisplayName,
				ScenarioID:  scenarioID,
			})
		case connect.ModeJoin:
			err = client.Send(ctx, protocol.TypeJoinSession, protocol.JoinSessionMsg{
				SessionCode: req.SessionCode,
				DisplayName: req.DisplayName,
			})
		}
		if err != nil {
			client.Close()
			return ConnErrorMsg{Err: err}
		}

		env, err := client.Recv(ctx)
		if err != nil {
			client.Close()
			return ConnErrorMsg{Err: err}
		}

		switch env.Type {
		case protocol.TypeSessionCreated:
			var msg protocol.SessionCreatedMsg
			json.Unmarshal(env.Payload, &msg)
			return connectedResult{
				client: client,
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
				isHost: true,
			}
		case protocol.TypeSessionJoined:
			var msg protocol.SessionJoinedMsg
			json.Unmarshal(env.Payload, &msg)
			return connectedResult{
				client: client,
				info: SessionInfoMsg{
					SessionCode:    msg.SessionCode,
					ReconnectToken: msg.ReconnectToken,
					PlayerID:       msg.PlayerID,
					Players:        msg.Players,
					Phase:          msg.Phase,
				},
				isHost: false,
			}
		case protocol.TypeError:
			var errMsg protocol.ErrorMsg
			json.Unmarshal(env.Payload, &errMsg)
			client.Close()
			return ConnErrorMsg{Err: fmt.Errorf("%s: %s", errMsg.Code, errMsg.Message)}
		default:
			client.Close()
			return ConnErrorMsg{Err: fmt.Errorf("unexpected response: %s", env.Type)}
		}
	}
}

// connectedResult is an internal message carrying the client + session info.
type connectedResult struct {
	client *net.Client
	info   SessionInfoMsg
	isHost bool
}
