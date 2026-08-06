# Pokey backend

Pokey is an in-memory Texas Hold'em server for private, link-based games. It provides the lobby REST API and authenticated WebSocket protocol used by the Pokey frontend.

## Requirements

- Go 1.26 or newer

## Run

```sh
go run ./cmd/server
```

The server listens at `http://localhost:8080` by default. All lobby and game state is held in memory and is lost when the process stops.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | TCP port on which the HTTP and WebSocket server listens. |
| `FRONTEND_ORIGIN` | `http://localhost:5173` | Origin allowed by REST CORS responses. Credentials are not enabled. |

Example:

```sh
PORT=9000 FRONTEND_ORIGIN=https://pokey.example go run ./cmd/server
```

## API overview

- `POST /api/lobbies` creates a lobby and seats its host.
- `POST /api/lobbies/:lobbyId/join` seats another player while the lobby is waiting.
- `GET /api/lobbies/:lobbyId` returns public lobby metadata.
- `GET /ws/lobbies/:lobbyId?playerId=...&token=...` upgrades an authenticated player connection.

Lobby creation accepts a `rebuysAllowed` boolean table rule. The WebSocket accepts `start_game`, poker `action`, and `{"type":"rebuy","amount":number}` messages. When rebuys are enabled, a busted player can rebuy between hands for an amount up to the original starting stack. Hole cards are delivered only through a private `hole_cards` message to the player who owns them.

## Development checks

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

Tests cover hand ranking and kickers, betting legality and under-raises, side-pot construction, heads-up blinds and dealer rotation, all-in side pots, WebSocket authentication, card privacy, and a complete two-client hand through showdown.
