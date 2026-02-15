# Doing It Right

Turn-based multiplayer technical diving simulator. Plan dives collaboratively,
execute them turn-by-turn, and debrief the results.

Go server with a terminal UI client built on [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Architecture

Three Go modules with a shared protocol:

```
protocol/   JSON message types, dive plan builder (zero dependencies)
server/     WebSocket server, session management, simulation engine
client/     Terminal UI (Bubble Tea + Lipgloss)
```

The server runs a Buhlmann ZHL-16C decompression model with gradient factors,
gas consumption tracking, and physiology simulation (CNS, narcosis, thermal stress).

## Build

Requires Go 1.25+.

```sh
make build          # builds bin/server and bin/client
make test           # runs all module tests
```

## Run

Start the server:

```sh
./bin/server -addr :8080
```

Connect with the client:

```sh
./bin/client
```

The client connects to `ws://localhost:8080/ws` by default. Enter a name,
create or join a session, plan the dive together, and lock the plan to start.

## Docker

```sh
docker build -t doing-it-right .
docker run -p 8080:8080 doing-it-right
```

## Game Flow

1. **Lobby** -- Players join a session. Host starts the game when ready.
2. **Planning** -- Collaboratively set depth, bottom time, gradient factors, and gas mixes. Edit the dive slate directly or let it auto-generate from plan parameters.
3. **Diving** -- Turn-based execution. The server ticks the simulation; players issue commands (descend, ascend, hold, gas switch).
4. **Debrief** -- Review the dive profile, gas usage, and deco status.

## License

[GPL-3.0](LICENSE)
