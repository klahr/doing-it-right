# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Test

Requires Go 1.25+. Three separate Go modules linked via `replace` directives.

```sh
make build              # builds bin/client
make test               # runs tests in all three modules
make run                # go run the client

# Single-module test
cd protocol && go test ./...
cd server && go test ./...

# Single test
cd server && go test ./sim/deco/ -run TestBuhlmann
```

## Architecture

Three Go modules sharing a `protocol` module (zero dependencies):

- **`protocol/`** — Shared types, message envelopes, dive plan builder. All WebSocket messages use a `{"type": ..., "payload": ...}` envelope format. Message type constants are in `protocol/messages.go`.
- **`server/`** — Embedded WebSocket server (no standalone binary; started in-process by the client via `server/hosted/`). Key subsystems:
  - `server/hosted/` — Embedded server startup, WebSocket handler, scenario definitions
  - `server/session/` — Session and player lifecycle (create/join/reconnect)
  - `server/game/` — Phase-based message handler (`loop.go` dispatches by phase; `planning.go`, `diving.go`, `debrief.go` implement each)
  - `server/sim/` — Physics simulation engine
  - `server/transport/` — WebSocket connection wrapper
- **`client/`** — Terminal UI using Bubble Tea. Root model in `client/app/model.go` owns a view per game phase (`client/views/{connect,lobby,planning,diving,debrief}/`). Reusable UI components in `client/components/`.
- **`playtest/`** — Headless integration tests that connect to a running server over WebSocket.

All three non-protocol modules depend on `protocol` via a local `replace` directive in their `go.mod`.

## Game Flow & Phases

Phases progress: `LOBBY → PLANNING → DIVING → DEBRIEF`. Phase type is in `protocol/phase.go`. The server's `game.Handler.HandleMessage` dispatches based on current phase. Only the host can advance phases (start game, lock plan).

## Simulation Engine

The simulation runs server-side in `server/sim/`. Key concepts:

- **Engine** (`sim/engine.go`) — Manages all diver state, ticks at 50ms intervals (each tick = 0.05s sim time). Player input is continuous wing inflation/deflation (`SetWingInput`) plus discrete commands (`QueueCommand` for gas switch, DSMB, abort).
- **Resolve pipeline** (`sim/resolve/pipeline.go`) — Each tick runs a 6-step pipeline per diver: Validate → Movement → Gas Ops → Deco Update → Physiology → Summary.
- **Deco model** (`sim/deco/`) — Buhlmann ZHL-16C with configurable gradient factors.
- **Subsystems** in `sim/`: `gas/` (consumption, PPO2, cylinder tracking), `physiology/` (CNS, narcosis, stress, fatigue, cold, workload), `buoyancy/` (wing/suit buoyancy model), `environment/` (dive site, temperature profiles).

## Protocol Conventions

- Client→Server message types: `create_session`, `join_session`, `set_rate`, `command`, `update_plan`, `lock_plan`, etc.
- Server→Client message types: `session_created`, `tick`, `phase_changed`, `debrief`, etc.
- All messages go through `protocol.MakeEnvelope()` and are parsed with `transport.ParsePayload[T]()` (generic).
- Actions during diving use the `protocol.Action` type with `ActionType` discriminator.
