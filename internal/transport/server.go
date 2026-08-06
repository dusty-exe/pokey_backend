package transport

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"pokey/internal/lobby"
)

type Server struct {
	Manager *lobby.Manager
	Origin  string
	hub     *hub
}

func New(manager *lobby.Manager, origin string) *Server {
	return &Server{Manager: manager, Origin: origin, hub: newHub()}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/lobbies", s.create)
	mux.HandleFunc("POST /api/lobbies/{lobbyId}/join", s.join)
	mux.HandleFunc("GET /api/lobbies/{lobbyId}/history", s.history)
	mux.HandleFunc("GET /api/lobbies/{lobbyId}", s.get)
	mux.HandleFunc("GET /ws/lobbies/{lobbyId}", s.websocket)
	return s.cors(mux)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var c lobby.Config
	if !decode(w, r, &c) {
		return
	}
	credentials, err := s.Manager.Create(c)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusCreated, credentials)
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	credentials, err := s.Manager.Join(r.PathValue("lobbyId"), body.Name)
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, lobby.ErrNotFound) {
			status = http.StatusNotFound
		}
		if errors.Is(err, lobby.ErrName) {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, credentials)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	public, err := s.Manager.Get(r.PathValue("lobbyId"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, public)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if value := r.URL.Query().Get("limit"); value != "" {
		var err error
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 {
			writeError(w, http.StatusUnprocessableEntity, errors.New("limit must be a positive integer"))
			return
		}
	}
	limit = min(limit, lobby.MaxHandHistory)
	history, err := s.Manager.History(r.PathValue("lobbyId"), limit)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		writeError(w, http.StatusUnprocessableEntity, errors.New("invalid request body"))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && strings.EqualFold(origin, s.Origin) {
			w.Header().Set("Access-Control-Allow-Origin", s.Origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
