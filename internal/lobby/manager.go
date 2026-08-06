package lobby

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const MaxHandHistory = 100

var (
	ErrNotFound = errors.New("lobby not found")
	ErrFull     = errors.New("lobby is full")
	ErrStarted  = errors.New("lobby is not accepting players")
	ErrName     = errors.New("name must not be empty")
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
	history         []HandHistory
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

type HandWinner struct {
	PlayerID        string `json:"playerId"`
	AmountWon       int    `json:"amountWon"`
	HandDescription string `json:"handDescription"`
}

type RevealedHand struct {
	PlayerID string   `json:"playerId"`
	Cards    []string `json:"cards"`
}

type HandHistory struct {
	HandNumber    int            `json:"handNumber"`
	Winners       []HandWinner   `json:"winners"`
	Pot           int            `json:"pot"`
	RevealedHands []RevealedHand `json:"revealedHands"`
	Timestamp     time.Time      `json:"timestamp"`
}

type Manager struct {
	mu      sync.RWMutex
	lobbies map[string]*Lobby
}

func NewManager() *Manager { return &Manager{lobbies: make(map[string]*Lobby)} }

func (m *Manager) Create(c Config) (Credentials, error) {
	c.HostName = strings.TrimSpace(c.HostName)
	if c.HostName == "" {
		return Credentials{}, ErrName
	}
	if c.SmallBlind <= 0 || c.BigBlind < c.SmallBlind || c.StartingStack <= c.BigBlind || c.MaxPlayers < 2 || c.MaxPlayers > 9 || c.TurnTimeSeconds < 0 {
		return Credentials{}, errors.New("invalid lobby settings")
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
	if name == "" {
		return Credentials{}, ErrName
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

func (m *Manager) History(id string, limit int) ([]HandHistory, error) {
	l, ok := m.Lookup(id)
	if !ok {
		return nil, ErrNotFound
	}
	return l.History(limit), nil
}

func (l *Lobby) Lock()   { l.mu.Lock() }
func (l *Lobby) Unlock() { l.mu.Unlock() }

func (l *Lobby) RecordHand(hand HandHistory) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.history = append(l.history, cloneHandHistory(hand))
	if len(l.history) > MaxHandHistory {
		l.history = append([]HandHistory(nil), l.history[len(l.history)-MaxHandHistory:]...)
	}
}

func (l *Lobby) History(limit int) []HandHistory {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit <= 0 {
		return []HandHistory{}
	}
	limit = min(limit, len(l.history))
	history := make([]HandHistory, 0, limit)
	for i := len(l.history) - 1; i >= len(l.history)-limit; i-- {
		history = append(history, cloneHandHistory(l.history[i]))
	}
	return history
}

func cloneHandHistory(hand HandHistory) HandHistory {
	hand.Winners = append([]HandWinner(nil), hand.Winners...)
	hand.RevealedHands = append([]RevealedHand(nil), hand.RevealedHands...)
	for i := range hand.RevealedHands {
		hand.RevealedHands[i].Cards = append([]string(nil), hand.RevealedHands[i].Cards...)
	}
	return hand
}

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
