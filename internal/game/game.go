package game

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"pokey/internal/poker"
)

type Phase string

const (
	Preflop  Phase = "preflop"
	Flop     Phase = "flop"
	Turn     Phase = "turn"
	River    Phase = "river"
	Showdown Phase = "showdown"
)

type PlayerInput struct {
	ID, Name    string
	Seat, Stack int
}

type Player struct {
	ID                       string
	Name                     string
	Seat                     int
	Stack                    int
	CurrentBet               int
	Folded, AllIn, Connected bool
	IsDealer, IsTurn         bool
	TimeLeftSeconds          int
	Hole                     []poker.Card
	Contribution             int
	Bettor                   poker.Bettor
}

type PlayerState struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Seat            int    `json:"seat"`
	Stack           int    `json:"stack"`
	CurrentBet      int    `json:"currentBet"`
	Folded          bool   `json:"folded"`
	AllIn           bool   `json:"allIn"`
	Connected       bool   `json:"connected"`
	IsDealer        bool   `json:"isDealer"`
	IsTurn          bool   `json:"isTurn"`
	TimeLeftSeconds int    `json:"timeLeftSeconds"`
}
type Winner struct {
	PlayerID        string `json:"playerId"`
	AmountWon       int    `json:"amountWon"`
	HandDescription string `json:"handDescription"`
}
type RevealedHand struct {
	PlayerID string   `json:"playerId"`
	Cards    []string `json:"cards"`
}
type HandResult struct {
	Winners       []Winner       `json:"winners"`
	RevealedHands []RevealedHand `json:"revealedHands"`
}
type State struct {
	LobbyID           string          `json:"lobbyId"`
	HandNumber        int             `json:"handNumber"`
	Status            string          `json:"status"`
	Phase             Phase           `json:"phase"`
	Players           []PlayerState   `json:"players"`
	CommunityCards    []string        `json:"communityCards"`
	Pot               int             `json:"pot"`
	SidePots          []poker.SidePot `json:"sidePots"`
	CurrentBetToMatch int             `json:"currentBetToMatch"`
	MinRaiseTo        int             `json:"minRaiseTo"`
	ActionOnPlayerID  *string         `json:"actionOnPlayerId"`
	DealerSeat        int             `json:"dealerSeat"`
	SmallBlind        int             `json:"smallBlind"`
	BigBlind          int             `json:"bigBlind"`
	StartingStack     int             `json:"startingStack"`
	RebuysAllowed     bool            `json:"rebuysAllowed"`
	LastHandResult    *HandResult     `json:"lastHandResult,omitempty"`
	ActionLog         []string        `json:"actionLog"`
}

type Table struct {
	LobbyID                           string
	SmallBlind, BigBlind, TurnSeconds int
	StartingStack                     int
	RebuysAllowed                     bool
	Players                           []*Player
	HandNumber                        int
	Status                            string
	Phase                             Phase
	DealerSeat                        int
	Community                         []poker.Card
	deck                              []poker.Card
	deckPos                           int
	action                            int
	round                             poker.BettingRound
	needs                             map[string]bool
	Log                               []string
	Result                            *HandResult
	deadline                          time.Time
}

func New(lobbyID string, sb, bb, turnSeconds int, inputs []PlayerInput) *Table {
	t := &Table{LobbyID: lobbyID, SmallBlind: sb, BigBlind: bb, TurnSeconds: turnSeconds, Status: "waiting", Phase: Preflop, DealerSeat: -1, action: -1}
	for _, in := range inputs {
		t.Players = append(t.Players, &Player{ID: in.ID, Name: in.Name, Seat: in.Seat, Stack: in.Stack, Connected: true})
	}
	sort.Slice(t.Players, func(i, j int) bool { return t.Players[i].Seat < t.Players[j].Seat })
	return t
}

func (t *Table) Rebuy(playerID string, amount int) error {
	if !t.RebuysAllowed {
		return errors.New("rebuys are not allowed")
	}
	if t.Status == "in_progress" {
		return errors.New("rebuy is only available between hands")
	}
	p := t.player(playerID)
	if p == nil {
		return errors.New("player not found")
	}
	if p.Stack != 0 {
		return errors.New("only a busted player can rebuy")
	}
	if amount <= 0 || amount > t.StartingStack {
		return errors.New("rebuy amount must be between 1 and the starting stack")
	}
	p.Stack = amount
	return nil
}

func (t *Table) StartHand() (map[string][]string, error) {
	active := 0
	for _, p := range t.Players {
		if p.Stack > 0 {
			active++
		}
	}
	if active < 2 {
		t.Status = "finished"
		return nil, errors.New("at least two players with chips required")
	}
	t.HandNumber++
	t.Status = "in_progress"
	t.Phase = Preflop
	t.Community = nil
	t.Result = nil
	t.Log = nil
	t.deck = poker.NewDeck()
	if err := poker.Shuffle(t.deck); err != nil {
		return nil, err
	}
	t.deckPos = 0
	t.DealerSeat = t.nextFundedSeat(t.DealerSeat)
	for _, p := range t.Players {
		p.CurrentBet = 0
		p.Contribution = 0
		p.Folded = p.Stack == 0
		p.AllIn = false
		p.IsDealer = p.Seat == t.DealerSeat
		p.IsTurn = false
		p.Hole = nil
		p.Bettor = poker.Bettor{Stack: p.Stack, Folded: p.Folded}
	}
	dealt := map[string][]string{}
	for round := 0; round < 2; round++ {
		for _, i := range t.orderAfterSeat(t.DealerSeat) {
			p := t.Players[i]
			if !p.Folded {
				p.Hole = append(p.Hole, t.draw())
				dealt[p.ID] = append(dealt[p.ID], string(p.Hole[len(p.Hole)-1]))
			}
		}
	}
	dealer := t.indexSeat(t.DealerSeat)
	sb, bb := t.nextCanPlay(dealer), -1
	if active == 2 {
		sb = dealer
	}
	bb = t.nextCanPlay(sb)
	t.postBlind(sb, t.SmallBlind, "small blind")
	t.postBlind(bb, t.BigBlind, "big blind")
	t.round = poker.BettingRound{CurrentBet: max(t.Players[sb].CurrentBet, t.Players[bb].CurrentBet), LastRaise: t.BigBlind, BigBlind: t.BigBlind}
	t.needs = map[string]bool{}
	for _, p := range t.Players {
		if !p.Folded && !p.AllIn {
			t.needs[p.ID] = true
		}
	}
	first := t.nextCanAct(bb)
	if active == 2 {
		first = dealer
	}
	t.setAction(first)
	return dealt, nil
}

func (t *Table) postBlind(i, amount int, label string) {
	p := t.Players[i]
	paid := min(amount, p.Stack)
	p.Stack -= paid
	p.CurrentBet += paid
	p.Contribution += paid
	p.AllIn = p.Stack == 0
	p.Bettor = poker.Bettor{Stack: p.Stack, CurrentBet: p.CurrentBet, AllIn: p.AllIn}
	t.Log = append(t.Log, fmt.Sprintf("%s posts %s %d", p.Name, label, paid))
}

func (t *Table) Act(playerID string, action poker.Action, amount int) error {
	if t.Status != "in_progress" || t.action < 0 || t.Players[t.action].ID != playerID {
		return errors.New("not your turn")
	}
	p := t.Players[t.action]
	before := p.CurrentBet
	res, err := t.round.Apply(&p.Bettor, action, amount)
	if err != nil {
		return err
	}
	p.Stack = p.Bettor.Stack
	p.CurrentBet = p.Bettor.CurrentBet
	p.Folded = p.Bettor.Folded
	p.AllIn = p.Bettor.AllIn
	p.Contribution += p.CurrentBet - before
	t.Log = append(t.Log, fmt.Sprintf("%s %s%s", p.Name, action, amountText(action, p.CurrentBet)))
	delete(t.needs, p.ID)
	if res.FullRaise {
		for _, other := range t.Players {
			if other.ID != p.ID && !other.Folded && !other.AllIn {
				t.needs[other.ID] = true
			}
		}
	} else if p.CurrentBet > before && t.round.CurrentBet > before {
		for _, other := range t.Players {
			if !other.Folded && !other.AllIn && other.CurrentBet < t.round.CurrentBet {
				t.needs[other.ID] = true
			}
		}
		delete(t.needs, p.ID)
	}
	if t.notFolded() == 1 {
		t.finishUncontested()
		return nil
	}
	if t.roundDone() {
		return t.advanceStreet()
	}
	t.setAction(t.nextNeeding(t.action))
	return nil
}

func amountText(a poker.Action, n int) string {
	if a == poker.Bet || a == poker.Raise || a == poker.AllIn {
		return fmt.Sprintf(" to %d", n)
	}
	return ""
}
func (t *Table) roundDone() bool {
	for _, p := range t.Players {
		if t.needs[p.ID] && !p.Folded && !p.AllIn {
			return false
		}
	}
	return true
}

func (t *Table) advanceStreet() error {
	for _, p := range t.Players {
		p.CurrentBet = 0
		p.Bettor.CurrentBet = 0
		p.Bettor.Acted = false
		p.Bettor.RaiseEpoch = 0
	}
	t.round = poker.BettingRound{BigBlind: t.BigBlind}
	t.needs = map[string]bool{}
	switch t.Phase {
	case Preflop:
		t.Phase = Flop
		t.Community = append(t.Community, t.draw(), t.draw(), t.draw())
	case Flop:
		t.Phase = Turn
		t.Community = append(t.Community, t.draw())
	case Turn:
		t.Phase = River
		t.Community = append(t.Community, t.draw())
	case River:
		return t.showdown()
	}
	for _, p := range t.Players {
		if !p.Folded && !p.AllIn {
			t.needs[p.ID] = true
		}
	}
	if len(t.needs) == 0 {
		return t.advanceStreet()
	}
	t.setAction(t.nextNeeding(t.indexSeat(t.DealerSeat)))
	return nil
}

func (t *Table) finishUncontested() {
	var winner *Player
	for _, p := range t.Players {
		if !p.Folded {
			winner = p
			break
		}
	}
	pot := t.pot()
	winner.Stack += pot
	t.Result = &HandResult{Winners: []Winner{{winner.ID, pot, "Uncontested"}}, RevealedHands: []RevealedHand{}}
	t.Status = "hand_complete"
	t.action = -1
	t.Log = append(t.Log, fmt.Sprintf("%s wins %d uncontested", winner.Name, pot))
}

func (t *Table) showdown() error {
	t.Phase = Showdown
	t.action = -1
	values := map[string]poker.HandValue{}
	revealed := []RevealedHand{}
	for _, p := range t.Players {
		if !p.Folded {
			v, err := poker.Evaluate(append(append([]poker.Card{}, p.Hole...), t.Community...))
			if err != nil {
				return err
			}
			values[p.ID] = v
			revealed = append(revealed, RevealedHand{p.ID, []string{string(p.Hole[0]), string(p.Hole[1])}})
		}
	}
	wins := map[string]*Winner{}
	for _, pot := range t.sidePots() {
		best := poker.HandValue{Category: -1}
		ids := []string{}
		for _, id := range pot.EligiblePlayerIDs {
			v := values[id]
			cmp := v.Compare(best)
			if cmp > 0 {
				best = v
				ids = []string{id}
			} else if cmp == 0 {
				ids = append(ids, id)
			}
		}
		share, rem := pot.Amount/len(ids), pot.Amount%len(ids)
		sort.Slice(ids, func(i, j int) bool { return t.player(ids[i]).Seat < t.player(ids[j]).Seat })
		for i, id := range ids {
			won := share
			if i < rem {
				won++
			}
			t.player(id).Stack += won
			if wins[id] == nil {
				w := Winner{id, 0, best.Description()}
				wins[id] = &w
			}
			wins[id].AmountWon += won
		}
	}
	result := &HandResult{RevealedHands: revealed}
	for _, p := range t.Players {
		if w := wins[p.ID]; w != nil {
			result.Winners = append(result.Winners, *w)
		}
	}
	t.Result = result
	t.Status = "hand_complete"
	return nil
}

func (t *Table) sidePots() []poker.SidePot {
	cs := []poker.Contribution{}
	for _, p := range t.Players {
		cs = append(cs, poker.Contribution{PlayerID: p.ID, Amount: p.Contribution, Folded: p.Folded})
	}
	return poker.BuildSidePots(cs)
}
func (t *Table) pot() int {
	n := 0
	for _, p := range t.Players {
		n += p.Contribution
	}
	return n
}
func (t *Table) State() State {
	s := State{LobbyID: t.LobbyID, HandNumber: t.HandNumber, Status: t.Status, Phase: t.Phase, CommunityCards: []string{}, Pot: t.pot(), SidePots: t.sidePots(), CurrentBetToMatch: t.round.CurrentBet, MinRaiseTo: t.round.CurrentBet + max(t.round.LastRaise, t.BigBlind), DealerSeat: t.DealerSeat, SmallBlind: t.SmallBlind, BigBlind: t.BigBlind, StartingStack: t.StartingStack, RebuysAllowed: t.RebuysAllowed, LastHandResult: t.Result, ActionLog: append([]string{}, t.Log...)}
	for _, c := range t.Community {
		s.CommunityCards = append(s.CommunityCards, string(c))
	}
	for i, p := range t.Players {
		left := 0
		if i == t.action {
			left = max(0, int((time.Until(t.deadline)+time.Second-1)/time.Second))
		}
		s.Players = append(s.Players, PlayerState{p.ID, p.Name, p.Seat, p.Stack, p.CurrentBet, p.Folded, p.AllIn, p.Connected, p.IsDealer, i == t.action, left})
	}
	if t.action >= 0 {
		id := t.Players[t.action].ID
		s.ActionOnPlayerID = &id
	}
	return s
}
func (t *Table) HoleCards(id string) []string {
	p := t.player(id)
	if p == nil {
		return nil
	}
	out := []string{}
	for _, c := range p.Hole {
		out = append(out, string(c))
	}
	return out
}
func (t *Table) SetConnected(id string, v bool) {
	if p := t.player(id); p != nil {
		p.Connected = v
	}
}
func (t *Table) TimedOut() bool { return t.action >= 0 && !time.Now().Before(t.deadline) }
func (t *Table) AutoAct() error {
	if t.action < 0 {
		return nil
	}
	p := t.Players[t.action]
	if p.CurrentBet < t.round.CurrentBet {
		return t.Act(p.ID, poker.Fold, 0)
	}
	return t.Act(p.ID, poker.Check, 0)
}
func (t *Table) CurrentPlayerID() string {
	if t.action < 0 {
		return ""
	}
	return t.Players[t.action].ID
}
func (t *Table) setAction(i int) {
	for _, p := range t.Players {
		p.IsTurn = false
	}
	t.action = i
	if i >= 0 {
		t.Players[i].IsTurn = true
		t.deadline = time.Now().Add(time.Duration(t.TurnSeconds) * time.Second)
	}
}
func (t *Table) draw() poker.Card { c := t.deck[t.deckPos]; t.deckPos++; return c }
func (t *Table) player(id string) *Player {
	for _, p := range t.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}
func (t *Table) notFolded() int {
	n := 0
	for _, p := range t.Players {
		if !p.Folded {
			n++
		}
	}
	return n
}
func (t *Table) indexSeat(seat int) int {
	for i, p := range t.Players {
		if p.Seat == seat {
			return i
		}
	}
	return -1
}
func (t *Table) nextFundedSeat(seat int) int {
	start := t.indexSeat(seat)
	if start < 0 {
		start = len(t.Players) - 1
	}
	for n := 1; n <= len(t.Players); n++ {
		p := t.Players[(start+n)%len(t.Players)]
		if p.Stack > 0 {
			return p.Seat
		}
	}
	return -1
}
func (t *Table) nextCanPlay(i int) int {
	for n := 1; n <= len(t.Players); n++ {
		j := (i + n) % len(t.Players)
		if !t.Players[j].Folded {
			return j
		}
	}
	return -1
}
func (t *Table) nextCanAct(i int) int {
	for n := 1; n <= len(t.Players); n++ {
		j := (i + n) % len(t.Players)
		p := t.Players[j]
		if !p.Folded && !p.AllIn {
			return j
		}
	}
	return -1
}
func (t *Table) nextNeeding(i int) int {
	for n := 1; n <= len(t.Players); n++ {
		j := (i + n) % len(t.Players)
		p := t.Players[j]
		if t.needs[p.ID] && !p.Folded && !p.AllIn {
			return j
		}
	}
	return -1
}
func (t *Table) orderAfterSeat(seat int) []int {
	out := []int{}
	i := t.indexSeat(seat)
	for n := 1; n <= len(t.Players); n++ {
		out = append(out, (i+n)%len(t.Players))
	}
	return out
}
