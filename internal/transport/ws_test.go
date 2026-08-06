package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"pokey/internal/game"
	"pokey/internal/lobby"
)

type envelope struct {
	Type    string     `json:"type"`
	State   game.State `json:"state"`
	Cards   []string   `json:"cards"`
	Message string     `json:"message"`
}

func dialPlayer(t *testing.T, base, lobbyID string, c lobby.Credentials) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(base, "http") + "/ws/lobbies/" + lobbyID + "?playerId=" + c.PlayerID + "&token=" + c.PlayerToken
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}
func nextState(t *testing.T, c *websocket.Conn) game.State {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var e envelope
		if err := c.ReadJSON(&e); err != nil {
			t.Fatal(err)
		}
		if e.Type == "state" {
			return e.State
		}
	}
}

func nextStateAndCards(t *testing.T, c *websocket.Conn) (game.State, []string) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var state game.State
	var cards []string
	for state.LobbyID == "" || len(cards) != 2 {
		var e envelope
		if err := c.ReadJSON(&e); err != nil {
			t.Fatal(err)
		}
		switch e.Type {
		case "state":
			state = e.State
		case "hole_cards":
			cards = e.Cards
		}
	}
	return state, cards
}

func TestWebSocketFullHandAndPrivacy(t *testing.T) {
	m := lobby.NewManager()
	host, err := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2, TurnTimeSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := m.Join(host.LobbyID, "B")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(New(m, "http://localhost").Handler())
	defer httpServer.Close()
	a := dialPlayer(t, httpServer.URL, host.LobbyID, host)
	defer a.Close()
	b := dialPlayer(t, httpServer.URL, host.LobbyID, guest)
	defer b.Close()
	if err := a.WriteJSON(map[string]any{"type": "start_game"}); err != nil {
		t.Fatal(err)
	}
	state := nextState(t, a)
	_ = nextState(t, b)
	if state.Pot != 15 || state.ActionOnPlayerID == nil || *state.ActionOnPlayerID != host.PlayerID {
		t.Fatalf("bad initial state: %+v", state)
	}
	if len(state.CommunityCards) != 0 {
		t.Fatal("preflop exposed community cards")
	}
	// Drive a call/check hand through all four streets using the authoritative state.
	for state.Status == "in_progress" {
		id := *state.ActionOnPlayerID
		conn := a
		if id == guest.PlayerID {
			conn = b
		}
		var current int
		for _, p := range state.Players {
			if p.ID == id {
				current = p.CurrentBet
			}
		}
		action := "check"
		if current < state.CurrentBetToMatch {
			action = "call"
		}
		if err := conn.WriteJSON(map[string]any{"type": "action", "action": action}); err != nil {
			t.Fatal(err)
		}
		state = nextState(t, a)
		_ = nextState(t, b)
	}
	if state.Status != "hand_complete" || state.Phase != game.Showdown || len(state.CommunityCards) != 5 || state.LastHandResult == nil {
		t.Fatalf("hand did not reach showdown: %+v", state)
	}
	if len(state.LastHandResult.RevealedHands) != 2 {
		t.Fatalf("expected two revealed hands: %+v", state.LastHandResult)
	}
	resp, err := http.Get(httpServer.URL + "/api/lobbies/" + host.LobbyID + "/history")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var history []lobby.HandHistory
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].HandNumber != state.HandNumber || history[0].Pot != state.Pot || len(history[0].RevealedHands) != 2 || history[0].Timestamp.IsZero() {
		t.Fatalf("completed hand was not persisted: %+v", history)
	}
}

func TestWebSocketRejectsBadToken(t *testing.T) {
	m := lobby.NewManager()
	c, _ := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	s := httptest.NewServer(New(m, "x").Handler())
	defer s.Close()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/ws/lobbies/" + c.LobbyID + "?playerId=" + c.PlayerID + "&token=bad"
	_, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil || resp.StatusCode != 401 {
		t.Fatalf("expected 401, response=%v err=%v", resp, err)
	}
}

func TestWebSocketReconnectReplaysStateAndHoleCards(t *testing.T) {
	m := lobby.NewManager()
	host, err := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2, TurnTimeSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	guest, err := m.Join(host.LobbyID, "B")
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(New(m, "http://localhost").Handler())
	defer s.Close()

	a := dialPlayer(t, s.URL, host.LobbyID, host)
	b := dialPlayer(t, s.URL, host.LobbyID, guest)
	defer b.Close()
	if err := a.WriteJSON(map[string]any{"type": "start_game"}); err != nil {
		t.Fatal(err)
	}
	initial, originalCards := nextStateAndCards(t, a)
	_ = nextState(t, b)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	disconnected := nextState(t, b)
	for _, p := range disconnected.Players {
		if p.ID == host.PlayerID && p.Connected {
			t.Fatal("host remained connected after closing WebSocket")
		}
	}

	reconnected := dialPlayer(t, s.URL, host.LobbyID, host)
	defer reconnected.Close()
	replayed, replayedCards := nextStateAndCards(t, reconnected)
	if replayed.HandNumber != initial.HandNumber || replayed.Phase != initial.Phase || replayed.Pot != initial.Pot {
		t.Fatalf("replayed state does not match current hand: initial=%+v replayed=%+v", initial, replayed)
	}
	if strings.Join(replayedCards, ",") != strings.Join(originalCards, ",") {
		t.Fatalf("replayed hole cards changed: initial=%v replayed=%v", originalCards, replayedCards)
	}
	for _, p := range replayed.Players {
		if p.ID == host.PlayerID && !p.Connected {
			t.Fatal("replayed state did not mark host connected")
		}
	}
}

func TestStateJSONNeverContainsHoleCards(t *testing.T) {
	table := game.New("x", 5, 10, 30, []game.PlayerInput{{ID: "a", Name: "A", Seat: 0, Stack: 100}, {ID: "b", Name: "B", Seat: 1, Stack: 100}})
	if _, err := table.StartHand(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(table.State())
	if strings.Contains(string(data), "hole") || strings.Contains(string(data), table.HoleCards("a")[0]) {
		t.Fatalf("state leaked cards: %s", data)
	}
}
