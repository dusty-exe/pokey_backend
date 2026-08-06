package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func TestHealth(t *testing.T) {
	s := httptest.NewServer(New(lobby.NewManager(), "http://front").Handler())
	defer s.Close()

	resp, err := http.Get(s.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status %d", resp.StatusCode)
	}
	var health struct {
		Uptime        int64 `json:"uptime"`
		ActiveLobbies int   `json:"activeLobbies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.Uptime < 0 || health.ActiveLobbies != 0 {
		t.Fatalf("bad initial health stats %+v", health)
	}

	resp, err = http.Post(s.URL+"/api/lobbies", "application/json", strings.NewReader(`{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":2}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status %d", resp.StatusCode)
	}

	resp, err = http.Get(s.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.ActiveLobbies != 1 {
		t.Fatalf("active lobbies %d", health.ActiveLobbies)
	}
}
