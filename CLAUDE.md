# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Test

Requires Go 1.25+. Four separate Go modules linked via `replace` directives.

```sh
make build              # builds bin/dir
make test               # runs tests in all modules
make run                # go run dir

# Single-module test
cd protocol && go test ./...
cd engine && go test ./...

# Single test
cd engine && go test ./sim/deco/ -run TestBuhlmann

# Playtest: headless integration test with AI diver
cd playtest && go run .
```

## Architecture

Four Go modules sharing a `protocol` module (zero dependencies):

- **`protocol/`** — Shared types, message envelopes, dive plan builder. Messages use a `{"type": ..., "payload": ...}` envelope format. Message type constants are in `protocol/messages.go`.
- **`engine/`** — In-process game engine (no standalone binary; started by the client via `engine/hosted/`). Root package contains `Sender`, `ChanConn`, `Session`, `Player`, and `ParsePayload`. Key subsystems:
  - `engine/hosted/` — Game facade, scenario definitions
  - `engine/game/` — Phase-based message handler (`loop.go` dispatches by phase; `planning.go`, `diving.go`, `debrief.go` implement each)
  - `engine/sim/` — Physics simulation engine
- **`dir/`** — Terminal UI using Bubble Tea. Root model in `dir/app/model.go` owns a view per game phase (`dir/views/{connect,planning,diving,debrief}/`). Reusable UI components in `dir/components/`.
- **`playtest/`** — Headless integration test with an AI diver (proportional controller). Starts an embedded engine, runs a full dive cycle (connect → plan → dive → debrief), and validates results.

All non-protocol modules depend on `protocol` via a local `replace` directive in their `go.mod`.

## Game Flow & Phases

Phases progress: `PLANNING → DIVING → DEBRIEF`. Phase type is in `protocol/phase.go`. The engine's `game.Handler.HandleMessage` dispatches based on current phase.

## Simulation Engine

The simulation runs in `engine/sim/`. Key concepts:

- **Engine** (`sim/engine.go`) — Manages all diver state, ticks at 50ms intervals (each tick = 0.05s sim time). Player input is continuous wing inflation/deflation (`SetWingInput`) plus discrete commands (`QueueCommand` for gas switch, DSMB, abort).
- **Resolve pipeline** (`sim/resolve/pipeline.go`) — Each tick runs a 5-step pipeline per diver: Validate → Movement → Gas Ops → Deco Update → Physiology.
- **Deco model** (`sim/deco/`) — Buhlmann ZHL-16C with configurable gradient factors.
- **Subsystems** in `sim/`: `gas/` (consumption, PPO2, cylinder tracking), `physiology/` (CNS, narcosis, stress, fatigue, cold, workload), `buoyancy/` (wing/suit buoyancy model), `environment/` (dive site, temperature profiles).

## TUI Message Flow

The Bubble Tea client follows a unidirectional flow:

1. `listenCmd()` blocks on `client.Recv()`, returns a `ServerMsg{Envelope}` to the Bubble Tea runtime.
2. Root `Model.Update()` receives the message and routes to the active view's `Update()`.
3. Views emit custom `tea.Msg` types for user actions (e.g., `SetRateMsg`, `UpdatePlanMsg`).
4. Root model translates those into protocol messages and sends via `client.Send()`.

## Protocol Conventions

- Client→Server message types: `connect`, `set_ready`, `update_plan`, `lock_plan`, `set_rate`, `set_lung`, `command`, `request_state`.
- Server→Client message types: `connected`, `phase_changed`, `state_sync`, `plan_updated`, `ready_state`, `tick`, `dive_complete`, `mission_complete`, `debrief`, `error`.
- All messages go through `protocol.MakeEnvelope()` and are parsed with `engine.ParsePayload[T]()` (generic).
- Actions during diving use the `protocol.Action` type with `ActionType` discriminator.
