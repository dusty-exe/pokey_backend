package transport

import (
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"pokey/internal/game"
	"pokey/internal/lobby"
	"pokey/internal/poker"
)

type client struct {
	conn     *websocket.Conn
	playerID string
	write    sync.Mutex
}
type room struct {
	mu               sync.Mutex
	lobby            *lobby.Lobby
	table            *game.Table
	clients          map[*client]bool
	timer            uint64
	lastRecordedHand int
}
type hub struct {
	mu    sync.Mutex
	rooms map[string]*room
}

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

func newHub() *hub { return &hub{rooms: map[string]*room{}} }
func (s *Server) room(l *lobby.Lobby) *room {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	r := s.hub.rooms[l.ID]
	if r == nil {
		r = &room{lobby: l, clients: map[*client]bool{}}
		s.hub.rooms[l.ID] = r
	}
	return r
}

func (s *Server) websocket(w http.ResponseWriter, q *http.Request) {
	l, ok := s.Manager.Lookup(q.PathValue("lobbyId"))
	if !ok {
		http.Error(w, "not found", 404)
		return
	}
	l.Lock()
	p, valid := l.Authenticate(q.URL.Query().Get("playerId"), q.URL.Query().Get("token"))
	l.Unlock()
	if !valid {
		http.Error(w, "unauthorized", 401)
		return
	}
	conn, err := upgrader.Upgrade(w, q, nil)
	if err != nil {
		return
	}
	c := &client{conn: conn, playerID: p.ID}
	r := s.room(l)
	r.mu.Lock()
	r.clients[c] = true
	p.Connected = true
	if r.table != nil {
		r.table.SetConnected(p.ID, true)
	}
	r.broadcast()
	r.sendHoleCards(c)
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.clients, c)
		p.Connected = false
		if r.table != nil {
			r.table.SetConnected(p.ID, false)
		}
		r.broadcast()
		r.mu.Unlock()
		conn.Close()
	}()
	for {
		var m struct {
			Type   string       `json:"type"`
			Action poker.Action `json:"action"`
			Amount *int         `json:"amount"`
		}
		if conn.ReadJSON(&m) != nil {
			return
		}
		r.mu.Lock()
		e := r.handle(c, m.Type, m.Action, m.Amount)
		if e != nil {
			c.send(map[string]any{"type": "error", "message": e.Error()})
		} else {
			r.broadcast()
		}
		r.mu.Unlock()
	}
}

func (r *room) handle(c *client, typ string, a poker.Action, amount *int) error {
	switch typ {
	case "start_game":
		if c.playerID != r.lobby.HostPlayerID {
			return textError("only the host can start")
		}
		if r.table != nil && r.table.Status == "in_progress" {
			return textError("game already started")
		}
		in := []game.PlayerInput{}
		for _, p := range r.lobby.Players {
			in = append(in, game.PlayerInput{ID: p.ID, Name: p.Name, Seat: p.Seat, Stack: p.Stack})
		}
		r.table = game.New(r.lobby.ID, r.lobby.SmallBlind, r.lobby.BigBlind, r.lobby.TurnTimeSeconds, in)
		r.lastRecordedHand = 0
		dealt, e := r.table.StartHand()
		if e != nil {
			return e
		}
		r.lobby.Status = lobby.InProgress
		r.sendCards(dealt)
		r.arm()
		return nil
	case "action":
		if r.table == nil {
			return textError("game has not started")
		}
		if (a == poker.Bet || a == poker.Raise) && amount == nil {
			return textError("amount is required")
		}
		n := 0
		if amount != nil {
			n = *amount
		}
		if e := r.table.Act(c.playerID, a, n); e != nil {
			return e
		}
		r.sync()
		r.after()
		return nil
	default:
		return textError("invalid message type")
	}
}

type textError string

func (e textError) Error() string { return string(e) }
func (r *room) sendCards(dealt map[string][]string) {
	for c := range r.clients {
		if x := dealt[c.playerID]; len(x) == 2 {
			c.send(map[string]any{"type": "hole_cards", "cards": x})
		}
	}
}
func (r *room) sendHoleCards(c *client) {
	if r.table != nil {
		if cards := r.table.HoleCards(c.playerID); len(cards) == 2 {
			c.send(map[string]any{"type": "hole_cards", "cards": cards})
		}
	}
}
func (r *room) after() {
	if r.table.Status == "hand_complete" {
		r.recordHand()
		r.timer++
		time.AfterFunc(100*time.Millisecond, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			dealt, e := r.table.StartHand()
			if e != nil {
				r.table.Status = "finished"
				r.lobby.Status = lobby.Finished
				r.broadcast()
				return
			}
			r.sendCards(dealt)
			r.broadcast()
			r.arm()
		})
	} else {
		r.arm()
	}
}

func (r *room) recordHand() {
	if r.table.Result == nil || r.table.HandNumber == r.lastRecordedHand {
		return
	}
	hand := lobby.HandHistory{
		HandNumber: r.table.HandNumber,
		Pot:        r.table.State().Pot,
		Timestamp:  time.Now().UTC(),
	}
	for _, winner := range r.table.Result.Winners {
		hand.Winners = append(hand.Winners, lobby.HandWinner{
			PlayerID: winner.PlayerID, AmountWon: winner.AmountWon, HandDescription: winner.HandDescription,
		})
	}
	for _, revealed := range r.table.Result.RevealedHands {
		hand.RevealedHands = append(hand.RevealedHands, lobby.RevealedHand{
			PlayerID: revealed.PlayerID, Cards: append([]string(nil), revealed.Cards...),
		})
	}
	r.lobby.RecordHand(hand)
	r.lastRecordedHand = r.table.HandNumber
}
func (r *room) sync() {
	for _, g := range r.table.Players {
		for _, p := range r.lobby.Players {
			if p.ID == g.ID {
				p.Stack = g.Stack
			}
		}
	}
}
func (r *room) arm() {
	r.timer++
	gen := r.timer
	if r.table == nil || r.table.Status != "in_progress" {
		return
	}
	time.AfterFunc(time.Duration(r.lobby.TurnTimeSeconds)*time.Second, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if gen != r.timer || !r.table.TimedOut() {
			return
		}
		_ = r.table.AutoAct()
		r.sync()
		r.after()
		r.broadcast()
	})
}
func (r *room) broadcast() {
	if r.table == nil {
		return
	}
	s := r.table.State()
	for c := range r.clients {
		c.send(map[string]any{"type": "state", "state": s})
	}
}
func (c *client) send(v any) { c.write.Lock(); defer c.write.Unlock(); _ = c.conn.WriteJSON(v) }
