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

func TestLobbyPostRateLimit(t *testing.T) {
	handler := New(lobby.NewManager(), "http://front").Handler()
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/lobbies/missing/join", strings.NewReader(`{"name":"Bob"}`))
		req.RemoteAddr = "192.0.2.1:1234"
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusNotFound {
			t.Fatalf("request %d status %d", i+1, resp.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/lobbies", strings.NewReader(`{}`))
	req.RemoteAddr = "192.0.2.1:5678"
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("limited status %d", resp.Code)
	}
	if resp.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/lobbies", strings.NewReader(`{}`))
	req.RemoteAddr = "192.0.2.2:1234"
	resp = httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("different IP status %d", resp.Code)
	}
}

func TestRateLimitWindowExpires(t *testing.T) {
	limiter := newRateLimiter(1, time.Minute)
	now := time.Date(2026, time.August, 6, 0, 0, 0, 0, time.UTC)
	if allowed, _ := limiter.allow("192.0.2.1", now); !allowed {
		t.Fatal("first request was limited")
	}
	if allowed, _ := limiter.allow("192.0.2.1", now); allowed {
		t.Fatal("request above limit was allowed")
	}
	if allowed, _ := limiter.allow("192.0.2.1", now.Add(time.Minute)); !allowed {
		t.Fatal("request after window was limited")
	}
}
