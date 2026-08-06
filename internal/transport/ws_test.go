package transport

import (
	"encoding/json"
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
func nextEnvelope(t *testing.T, c *websocket.Conn) envelope {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var e envelope
	if err := c.ReadJSON(&e); err != nil {
		t.Fatal(err)
	}
	return e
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

func TestSpectatorSeesStateButCannotAct(t *testing.T) {
	m := lobby.NewManager()
	host, err := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2, TurnTimeSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Join(host.LobbyID, "B"); err != nil {
		t.Fatal(err)
	}
	spectator, err := m.Spectate(host.LobbyID)
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(New(m, "http://localhost").Handler())
	defer httpServer.Close()
	hostConn := dialPlayer(t, httpServer.URL, host.LobbyID, host)
	defer hostConn.Close()
	spectatorConn := dialPlayer(t, httpServer.URL, host.LobbyID, spectator)
	defer spectatorConn.Close()

	if err := hostConn.WriteJSON(map[string]any{"type": "start_game"}); err != nil {
		t.Fatal(err)
	}
	e := nextEnvelope(t, spectatorConn)
	if e.Type != "state" || e.State.Status != "in_progress" || len(e.State.Players) != 2 {
		t.Fatalf("spectator did not receive public state: %+v", e)
	}
	if len(e.Cards) != 0 {
		t.Fatalf("spectator received private cards: %+v", e.Cards)
	}
	if err := spectatorConn.WriteJSON(map[string]any{"type": "action", "action": "fold"}); err != nil {
		t.Fatal(err)
	}
	e = nextEnvelope(t, spectatorConn)
	if e.Type != "error" || e.Message != "spectators cannot act" {
		t.Fatalf("unexpected spectator action response: %+v", e)
	}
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
