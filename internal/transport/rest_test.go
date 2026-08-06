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
	credentials, err := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := m.Lookup(credentials.LobbyID)
	for handNumber := 1; handNumber <= 3; handNumber++ {
		l.AddHandHistory(lobby.HandHistory{
			HandNumber: handNumber,
			Winners:    []lobby.HandWinner{{PlayerID: "a", AmountWon: 20, HandDescription: "Pair"}},
			Pot:        20,
			RevealedHands: []lobby.RevealedHand{{
				PlayerID: "a", Cards: []string{"As", "Ah"},
			}},
			Timestamp: time.Date(2026, time.August, handNumber, 12, 0, 0, 0, time.UTC),
		})
	}

	s := httptest.NewServer(New(m, "http://front").Handler())
	defer s.Close()
	resp, err := http.Get(s.URL + "/api/lobbies/" + credentials.LobbyID + "/history?limit=2")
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
		t.Fatalf("unexpected history: %+v", history)
	}
	if history[0].Pot != 20 || len(history[0].Winners) != 1 || len(history[0].RevealedHands) != 1 || history[0].Timestamp.IsZero() {
		t.Fatalf("incomplete history entry: %+v", history[0])
	}
}

func TestHandHistoryEndpointValidation(t *testing.T) {
	m := lobby.NewManager()
	credentials, _ := m.Create(lobby.Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	s := httptest.NewServer(New(m, "http://front").Handler())
	defer s.Close()

	resp, err := http.Get(s.URL + "/api/lobbies/" + credentials.LobbyID + "/history?limit=0")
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
