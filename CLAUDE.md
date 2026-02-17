# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Test

Requires Go 1.25+. Four separate Go modules linked via `replace` directives.

```sh
make build              # builds bin/dir
make test               # runs tests in all three modules
make run                # go run dir

# Single-module test
cd protocol && go test ./...
cd server && go test ./...

# Single test
cd server && go test ./sim/deco/ -run TestBuhlmann

# Run with explicit server address (exposes WebSocket for external clients)
cd dir && go run . -addr :8080

# Headless server (no TUI, requires -addr)
cd dir && go run . -addr :8080 -headless

# Playtest: headless integration test with AI diver
cd playtest && go run .
```

## Architecture

Four Go modules sharing a `protocol` module (zero dependencies):

- **`protocol/`** — Shared types, message envelopes, dive plan builder. All WebSocket messages use a `{"type": ..., "payload": ...}` envelope format. Message type constants are in `protocol/messages.go`.
- **`server/`** — Embedded WebSocket server (no standalone binary; started in-process by the client via `server/hosted/`). Key subsystems:
  - `server/hosted/` — Embedded server startup, WebSocket handler, scenario definitions
  - `server/session/` — Session and player lifecycle (create/join/reconnect)
  - `server/game/` — Phase-based message handler (`loop.go` dispatches by phase; `planning.go`, `diving.go`, `debrief.go` implement each)
  - `server/sim/` — Physics simulation engine
  - `server/transport/` — WebSocket connection wrapper
- **`dir/`** — Terminal UI using Bubble Tea. Root model in `dir/app/model.go` owns a view per game phase (`dir/views/{connect,lobby,planning,diving,debrief}/`). Reusable UI components in `dir/components/`. Supports `-addr` to expose a WebSocket endpoint and `-headless` to run without the TUI.
- **`playtest/`** — Headless integration test with an AI diver (proportional controller). Starts an embedded server, runs a full dive cycle (connect → plan → dive → debrief), and validates results. Also serves as an example of programmatic client interaction.

All non-protocol modules depend on `protocol` via a local `replace` directive in their `go.mod`.

## Game Flow & Phases

Phases progress: `LOBBY → PLANNING → DIVING → DEBRIEF`. Phase type is in `protocol/phase.go`. The server's `game.Handler.HandleMessage` dispatches based on current phase. Only the host can advance phases (start game, lock plan).

## Simulation Engine

The simulation runs server-side in `server/sim/`. Key concepts:

- **Engine** (`sim/engine.go`) — Manages all diver state, ticks at 50ms intervals (each tick = 0.05s sim time). Player input is continuous wing inflation/deflation (`SetWingInput`) plus discrete commands (`QueueCommand` for gas switch, DSMB, abort).
- **Resolve pipeline** (`sim/resolve/pipeline.go`) — Each tick runs a 6-step pipeline per diver: Validate → Movement → Gas Ops → Deco Update → Physiology → Summary.
- **Deco model** (`sim/deco/`) — Buhlmann ZHL-16C with configurable gradient factors.
- **Subsystems** in `sim/`: `gas/` (consumption, PPO2, cylinder tracking), `physiology/` (CNS, narcosis, stress, fatigue, cold, workload), `buoyancy/` (wing/suit buoyancy model), `environment/` (dive site, temperature profiles).

## TUI Message Flow

The Bubble Tea client follows a unidirectional flow:

1. `listenCmd()` blocks on `client.Recv()`, returns a `ServerMsg{Envelope}` to the Bubble Tea runtime.
2. Root `Model.Update()` receives the message and routes to the active view's `Update()`.
3. Views emit custom `tea.Msg` types for user actions (e.g., `SetRateMsg`, `UpdatePlanMsg`).
4. Root model translates those into protocol messages and sends via `client.Send()`.

## Session Lifecycle

Sessions are identified by a 4-character uppercase code. Players receive a reconnect token (random hex) on join, allowing graceful reconnect within a grace period if disconnected. The session persists until all players disconnect.

## Protocol Conventions

- Client→Server message types: `create_session`, `join_session`, `set_rate`, `command`, `update_plan`, `lock_plan`, etc.
- Server→Client message types: `session_created`, `tick`, `phase_changed`, `debrief`, etc.
- All messages go through `protocol.MakeEnvelope()` and are parsed with `transport.ParsePayload[T]()` (generic).
- Actions during diving use the `protocol.Action` type with `ActionType` discriminator.
