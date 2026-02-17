# Doing It Right

Turn-based multiplayer technical diving simulator. Plan dives collaboratively,
execute them turn-by-turn, and debrief the results.

Go simulation engine with a terminal UI client built on [Bubble Tea](https://github.com/charmbracelet/bubbletea). The server runs embedded inside the client process.

![Diving view](screenshot.png)

## Architecture

Three Go modules with a shared protocol:

```
protocol/   JSON message types, dive plan builder (zero dependencies)
server/     WebSocket server, session management, simulation engine
dir/     Terminal UI (Bubble Tea + Lipgloss)
```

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

### Docker

```sh
docker build -t doing-it-right .
docker run -it -v ~/.doing-it-right:/root/.doing-it-right doing-it-right
```

The client starts an embedded server, connects over a local WebSocket, and
presents the full game flow: enter a name, select a mission, plan the dive,
and lock the plan to start.

## Game Flow

1. **Lobby** -- Players join a session. Host starts the game when ready.
2. **Planning** -- Collaboratively set depth, bottom time, gradient factors, and gas mixes. Edit the dive slate directly or let it auto-generate from plan parameters.
3. **Diving** -- Turn-based execution. The server ticks the simulation; players issue commands (descend, ascend, hold, gas switch).
4. **Debrief** -- Review the dive profile, gas usage, and deco status.

## License

[GPL-3.0](LICENSE)
