# Doing It Right

Single-player technical diving simulator. Select a mission, plan the dive,
execute it in real time, and debrief the results.

Go simulation engine with a terminal UI built on [Bubble Tea](https://github.com/charmbracelet/bubbletea). The game server runs in-process; an optional WebSocket endpoint lets external clients (AI agents, playtest harness) connect.

![Diving view](screenshot.png)

## Architecture

The server runs a Buhlmann ZHL-16C decompression model with gradient factors,
gas consumption tracking, and physiology simulation (CNS, narcosis, thermal stress).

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

The TUI shows the splash screen as usual. External clients (AI agents, the playtest harness) can connect via `ws://localhost:8080/ws`. The TUI auto-joins when a session starts.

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
2. **Planning** -- Set depth, bottom time, gradient factors, and gas mixes. Lock the plan when ready.
3. **Diving** -- Real-time simulation. Control buoyancy (inflate/deflate wing), switch gas, deploy DSMB, or abort.
4. **Debrief** -- Review the dive profile, gas usage, deco status, and grade.

## License

[GPL-3.0](LICENSE)
