# Doing It Right

Single-player technical diving simulator. Select a mission, plan the dive,
execute it in real time, and debrief the results.

Go simulation engine with a terminal UI built on [Bubble Tea](https://github.com/charmbracelet/bubbletea). The game server runs in-process; an optional WebSocket endpoint lets external clients connect.

![Diving view](screenshot.png)

## Build

Requires Go 1.25+.

```sh
make build          # builds bin/dir
make test           # runs all module tests
```

## Run

```sh
./bin/dir
```

### Expose WebSocket for external clients

```sh
./bin/dir -addr :8080
```

The TUI shows the splash screen as usual. External clients (AI agents, the playtest harness) can connect via `ws://localhost:8080/ws`.

### Headless server (no TUI)

```sh
./bin/dir -addr :8080 -headless
```

### Docker

```sh
docker build -t doing-it-right .
docker run -it -v ~/.doing-it-right:/root/.doing-it-right doing-it-right
```

## Game Flow

1. **Connect** -- Enter a name, select a mission.
2. **Planning** -- Set depth, bottom time, gradient factors, gas mixes, and gear. Lock the plan when ready.
3. **Diving** -- Real-time buoyancy simulation. Inflate/deflate wing, control breathing, switch gas, deploy DSMB, or abort.
4. **Debrief** -- Review the dive profile, violations, and grade (A--F). Best grades are saved per mission.

## Missions

12 missions from Open Water to deep trimix, graded by certification level:

| # | Name | Depth | Rating |
|---|------|-------|--------|
| 1 | First Breath | 6 m | OW |
| 2 | The Shallows | 12 m | OW |
| 3 | Reef Cruise | 18 m | OW |
| 4 | The Wall | 24 m | AOW |
| 5 | Deep Air | 30 m | AOW |
| 6 | Narcosis | 36 m | Deep |
| 7 | First Nitrox | 30 m | AOW |
| 8 | Deco Obligation | 50 m | Tech |
| 9 | Trimix Intro | 60 m | Tech |
| 10 | Deep Trimix | 72 m | Tech |
| 11 | Heavy Deco | 85 m | Tech |
| 12 | The Hundred | 100 m | Tech |

## Simulation

The physics engine ticks at 20 Hz. Each diver is simulated independently through a resolve pipeline: input validation, buoyancy-driven movement, gas consumption, decompression model update, and physiology.

- **Decompression** -- Buhlmann ZHL-16C with configurable gradient factors. Tracks ceiling, NDL, and TTS.
- **Buoyancy** -- Wing inflation/deflation, suit compression, lung volume, and drag. The diver is free-flying; there is no automatic depth hold.
- **Gas** -- PPO2, consumption at depth (SAC-based), cylinder tracking, gas switching.
- **Physiology** -- CNS oxygen clock, nitrogen narcosis (END), thermal stress, fatigue, workload, and stress.
- **Grading** -- A--F based on violations (ceiling breach, fast ascent, high PPO2, skipped safety stop, etc.).

## Architecture

Three Go modules sharing a zero-dependency `protocol/` module:

- **`protocol/`** -- Message types, dive plan builder, gear/gas presets.
- **`server/`** -- Simulation engine, game phase handler, session management, WebSocket transport.
- **`dir/`** -- Terminal UI, embedded server startup. One view per game phase.

All messages use a JSON envelope (`{"type":"...","payload":{...}}`) over WebSocket.

## License

[GPL-3.0](LICENSE)
