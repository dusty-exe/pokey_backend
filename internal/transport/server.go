package transport

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"pokey/internal/lobby"
)

type Server struct {
	Manager *lobby.Manager
	Origin  string
	hub     *hub
	limiter *rateLimiter
}

func New(manager *lobby.Manager, origin string) *Server {
	return &Server{Manager: manager, Origin: origin, hub: newHub(), limiter: newRateLimiter(10, time.Minute)}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/lobbies", s.limit(http.HandlerFunc(s.create)))
	mux.Handle("POST /api/lobbies/{lobbyId}/join", s.limit(http.HandlerFunc(s.join)))
	mux.HandleFunc("GET /api/lobbies/{lobbyId}", s.get)
	mux.HandleFunc("GET /ws/lobbies/{lobbyId}", s.websocket)
	return s.cors(mux)
}

type rateLimitWindow struct {
	start time.Time
	count int
}

type rateLimiter struct {
	mu          sync.Mutex
	limit       int
	period      time.Duration
	windows     map[string]rateLimitWindow
	lastCleanup time.Time
}

func newRateLimiter(limit int, period time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, period: period, windows: make(map[string]rateLimitWindow)}
}

func (l *rateLimiter) allow(ip string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= l.period {
		for key, window := range l.windows {
			if now.Sub(window.start) >= l.period {
				delete(l.windows, key)
			}
		}
		l.lastCleanup = now
	}

	window := l.windows[ip]
	if window.start.IsZero() || now.Sub(window.start) >= l.period {
		l.windows[ip] = rateLimitWindow{start: now, count: 1}
		return true, 0
	}
	if window.count >= l.limit {
		return false, l.period - now.Sub(window.start)
	}
	window.count++
	l.windows[ip] = window
	return true, 0
}

func (s *Server) limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := s.limiter.allow(clientIP(r), time.Now())
		if !allowed {
			seconds := max(1, int((retryAfter+time.Second-1)/time.Second))
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeError(w, http.StatusTooManyRequests, errors.New("rate limit exceeded"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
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
