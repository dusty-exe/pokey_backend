package lobby

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("lobby not found")
	ErrFull     = errors.New("lobby is full")
	ErrStarted  = errors.New("lobby is not accepting players")
	ErrName     = errors.New("name must be between 1 and 30 characters")
)

const (
	MaxNameLength    = 30
	MaxBlind         = 1_000_000
	MaxStartingStack = 1_000_000_000
)

type Status string

const (
	Waiting    Status = "waiting"
	InProgress Status = "in_progress"
	Finished   Status = "finished"
)

type Config struct {
	HostName        string `json:"hostName"`
	SmallBlind      int    `json:"smallBlind"`
	BigBlind        int    `json:"bigBlind"`
	StartingStack   int    `json:"startingStack"`
	MaxPlayers      int    `json:"maxPlayers"`
	TurnTimeSeconds int    `json:"turnTimeSeconds"`
}

type Player struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Seat      int    `json:"seat"`
	Stack     int    `json:"stack"`
	Connected bool   `json:"connected"`
	Token     string `json:"-"`
}

type Lobby struct {
	mu              sync.Mutex
	ID              string
	Status          Status
	SmallBlind      int
	BigBlind        int
	StartingStack   int
	MaxPlayers      int
	TurnTimeSeconds int
	Players         []*Player
	HostPlayerID    string
	Game            any
}

type Public struct {
	LobbyID         string    `json:"lobbyId"`
	Status          Status    `json:"status"`
	SmallBlind      int       `json:"smallBlind"`
	BigBlind        int       `json:"bigBlind"`
	StartingStack   int       `json:"startingStack"`
	MaxPlayers      int       `json:"maxPlayers"`
	TurnTimeSeconds int       `json:"turnTimeSeconds"`
	Players         []*Player `json:"players"`
}

type Credentials struct {
	LobbyID     string `json:"lobbyId,omitempty"`
	PlayerID    string `json:"playerId"`
	PlayerToken string `json:"playerToken"`
}

type Manager struct {
	mu      sync.RWMutex
	lobbies map[string]*Lobby
}

func NewManager() *Manager { return &Manager{lobbies: make(map[string]*Lobby)} }

func (m *Manager) Create(c Config) (Credentials, error) {
	c.HostName = strings.TrimSpace(c.HostName)
	if err := validateName("hostName", c.HostName); err != nil {
		return Credentials{}, err
	}
	if c.SmallBlind < 1 || c.SmallBlind > MaxBlind {
		return Credentials{}, errors.New("smallBlind must be between 1 and 1000000")
	}
	if c.BigBlind < c.SmallBlind || c.BigBlind > MaxBlind {
		return Credentials{}, errors.New("bigBlind must be between smallBlind and 1000000")
	}
	if c.StartingStack <= c.BigBlind || c.StartingStack > MaxStartingStack {
		return Credentials{}, errors.New("startingStack must be greater than bigBlind and at most 1000000000")
	}
	if c.MaxPlayers < 2 || c.MaxPlayers > 9 {
		return Credentials{}, errors.New("maxPlayers must be between 2 and 9")
	}
	if c.TurnTimeSeconds < 0 {
		return Credentials{}, errors.New("turnTimeSeconds must not be negative")
	}
	if c.TurnTimeSeconds == 0 {
		c.TurnTimeSeconds = 30
	}
	lobbyID, playerID, token := randomID(8), randomID(12), randomID(24)
	p := &Player{ID: playerID, Name: c.HostName, Seat: 0, Stack: c.StartingStack, Token: token}
	l := &Lobby{ID: lobbyID, Status: Waiting, SmallBlind: c.SmallBlind, BigBlind: c.BigBlind, StartingStack: c.StartingStack, MaxPlayers: c.MaxPlayers, TurnTimeSeconds: c.TurnTimeSeconds, Players: []*Player{p}, HostPlayerID: playerID}
	m.mu.Lock()
	m.lobbies[lobbyID] = l
	m.mu.Unlock()
	return Credentials{LobbyID: lobbyID, PlayerID: playerID, PlayerToken: token}, nil
}

func (m *Manager) Join(lobbyID, name string) (Credentials, error) {
	l, ok := m.Lookup(lobbyID)
	if !ok {
		return Credentials{}, ErrNotFound
	}
	name = strings.TrimSpace(name)
	if err := validateName("name", name); err != nil {
		return Credentials{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Status != Waiting {
		return Credentials{}, ErrStarted
	}
	if len(l.Players) >= l.MaxPlayers {
		return Credentials{}, ErrFull
	}
	id, token := randomID(12), randomID(24)
	l.Players = append(l.Players, &Player{ID: id, Name: name, Seat: nextSeat(l.Players), Stack: l.StartingStack, Token: token})
	return Credentials{PlayerID: id, PlayerToken: token}, nil
}

func validateName(field, name string) error {
	length := utf8.RuneCountInString(name)
	if length < 1 || length > MaxNameLength {
		if field == "name" {
			return ErrName
		}
		return errors.New(field + " must be between 1 and 30 characters")
	}
	return nil
}

func nextSeat(players []*Player) int {
	used := map[int]bool{}
	for _, p := range players {
		used[p.Seat] = true
	}
	for i := 0; ; i++ {
		if !used[i] {
			return i
		}
	}
}

func (m *Manager) Lookup(id string) (*Lobby, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.lobbies[id]
	return l, ok
}

func (m *Manager) Get(id string) (Public, error) {
	l, ok := m.Lookup(id)
	if !ok {
		return Public{}, ErrNotFound
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	players := make([]*Player, len(l.Players))
	for i, p := range l.Players {
		copy := *p
		copy.Token = ""
		players[i] = &copy
	}
	return Public{l.ID, l.Status, l.SmallBlind, l.BigBlind, l.StartingStack, l.MaxPlayers, l.TurnTimeSeconds, players}, nil
}

func (l *Lobby) Lock()   { l.mu.Lock() }
func (l *Lobby) Unlock() { l.mu.Unlock() }

func (l *Lobby) Authenticate(playerID, token string) (*Player, bool) {
	for _, p := range l.Players {
		if p.ID == playerID && p.Token == token {
			return p, true
		}
	}
	return nil, false
}

func randomID(bytes int) string {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
