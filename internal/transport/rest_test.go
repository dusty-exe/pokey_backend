package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pokey/internal/lobby"
)

func TestLobbyRESTLifecycle(t *testing.T) {
	s := httptest.NewServer(New(lobby.NewManager(), "http://front").Handler())
	defer s.Close()
	resp, err := http.Post(s.URL+"/api/lobbies", "application/json", strings.NewReader(`{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 201 {
		t.Fatalf("create status %d", resp.StatusCode)
	}
	var creds lobby.Credentials
	if err := json.NewDecoder(resp.Body).Decode(&creds); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if creds.LobbyID == "" || creds.PlayerToken == "" {
		t.Fatalf("bad credentials %+v", creds)
	}
	resp, err = http.Post(s.URL+"/api/lobbies/"+creds.LobbyID+"/join", "application/json", strings.NewReader(`{"name":"Bob"}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("join status %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp, err = http.Get(s.URL + "/api/lobbies/" + creds.LobbyID)
	if err != nil {
		t.Fatal(err)
	}
	var pub lobby.Public
	if err := json.NewDecoder(resp.Body).Decode(&pub); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(pub.Players) != 2 || pub.TurnTimeSeconds != 30 {
		t.Fatalf("bad lobby %+v", pub)
	}
	resp, _ = http.Post(s.URL+"/api/lobbies/"+creds.LobbyID+"/join", "application/json", strings.NewReader(`{"name":"Charlie"}`))
	if resp.StatusCode != 409 {
		t.Fatalf("full join status %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestHandHistoryEndpoint(t *testing.T) {
	m := lobby.NewManager()
	creds, err := m.Create(lobby.Config{HostName: "Alice", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := m.Lookup(creds.LobbyID)
	for hand := 1; hand <= 3; hand++ {
		l.RecordHand(lobby.HandHistory{
			HandNumber:    hand,
			Winners:       []lobby.HandWinner{{PlayerID: creds.PlayerID, AmountWon: hand * 10, HandDescription: "Pair"}},
			Pot:           hand * 10,
			RevealedHands: []lobby.RevealedHand{{PlayerID: creds.PlayerID, Cards: []string{"As", "Kd"}}},
			Timestamp:     time.Date(2026, time.August, hand, 12, 0, 0, 0, time.UTC),
		})
	}

	s := httptest.NewServer(New(m, "http://front").Handler())
	defer s.Close()
	resp, err := http.Get(s.URL + "/api/lobbies/" + creds.LobbyID + "/history?limit=2")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history status %d", resp.StatusCode)
	}
	var history []lobby.HandHistory
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].HandNumber != 3 || history[1].HandNumber != 2 {
		t.Fatalf("history is not newest first: %+v", history)
	}
	if history[0].Pot != 30 || history[0].Winners[0].PlayerID != creds.PlayerID || len(history[0].RevealedHands[0].Cards) != 2 || history[0].Timestamp.IsZero() {
		t.Fatalf("history omitted hand details: %+v", history[0])
	}
}

func TestHandHistoryEndpointErrors(t *testing.T) {
	m := lobby.NewManager()
	creds, _ := m.Create(lobby.Config{HostName: "Alice", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	s := httptest.NewServer(New(m, "http://front").Handler())
	defer s.Close()

	resp, err := http.Get(s.URL + "/api/lobbies/" + creds.LobbyID + "/history?limit=invalid")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid limit status %d", resp.StatusCode)
	}

	resp, err = http.Get(s.URL + "/api/lobbies/missing/history")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing lobby status %d", resp.StatusCode)
	}
}
