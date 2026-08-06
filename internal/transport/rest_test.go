package transport

import (
	"encoding/json"
	"io"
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

func TestCreateLobbyValidation(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		field string
	}{
		{"empty host name", `{"hostName":"   ","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":2}`, "hostName"},
		{"long host name", `{"hostName":"1234567890123456789012345678901","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":2}`, "hostName"},
		{"small blind too low", `{"hostName":"Alice","smallBlind":0,"bigBlind":10,"startingStack":1000,"maxPlayers":2}`, "smallBlind"},
		{"small blind too high", `{"hostName":"Alice","smallBlind":1000001,"bigBlind":1000001,"startingStack":2000000,"maxPlayers":2}`, "smallBlind"},
		{"big blind below small blind", `{"hostName":"Alice","smallBlind":10,"bigBlind":5,"startingStack":1000,"maxPlayers":2}`, "bigBlind"},
		{"big blind too high", `{"hostName":"Alice","smallBlind":5,"bigBlind":1000001,"startingStack":2000000,"maxPlayers":2}`, "bigBlind"},
		{"starting stack too low", `{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":10,"maxPlayers":2}`, "startingStack"},
		{"starting stack too high", `{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":1000000001,"maxPlayers":2}`, "startingStack"},
		{"too few players", `{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":1}`, "maxPlayers"},
		{"too many players", `{"hostName":"Alice","smallBlind":5,"bigBlind":10,"startingStack":1000,"maxPlayers":10}`, "maxPlayers"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/lobbies", strings.NewReader(test.body))
			resp := httptest.NewRecorder()
			New(lobby.NewManager(), "http://front").Handler().ServeHTTP(resp, req)

			if resp.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusUnprocessableEntity)
			}
			if !strings.Contains(resp.Body.String(), test.field) {
				t.Fatalf("response %q does not name invalid field %q", resp.Body.String(), test.field)
			}
		})
	}
}

func TestJoinLobbyNameValidation(t *testing.T) {
	manager := lobby.NewManager()
	host, err := manager.Create(lobby.Config{HostName: "Alice", SmallBlind: 5, BigBlind: 10, StartingStack: 1000, MaxPlayers: 3})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(manager, "http://front").Handler()

	for _, name := range []string{"   ", "1234567890123456789012345678901"} {
		req := httptest.NewRequest(http.MethodPost, "/api/lobbies/"+host.LobbyID+"/join", strings.NewReader(`{"name":"`+name+`"}`))
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)

		if resp.Code != http.StatusUnprocessableEntity {
			t.Fatalf("name %q: status = %d, want %d", name, resp.Code, http.StatusUnprocessableEntity)
		}
		body, err := io.ReadAll(resp.Result().Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "name") {
			t.Fatalf("response %q does not name invalid field name", body)
		}
	}
}

func TestLobbyValidationAcceptsBoundariesAndUnicodeNames(t *testing.T) {
	manager := lobby.NewManager()
	host, err := manager.Create(lobby.Config{
		HostName:      strings.Repeat("界", lobby.MaxNameLength),
		SmallBlind:    lobby.MaxBlind,
		BigBlind:      lobby.MaxBlind,
		StartingStack: lobby.MaxStartingStack,
		MaxPlayers:    9,
	})
	if err != nil {
		t.Fatalf("create at boundaries: %v", err)
	}
	if _, err := manager.Join(host.LobbyID, strings.Repeat("界", lobby.MaxNameLength)); err != nil {
		t.Fatalf("join at name boundary: %v", err)
	}
}
