package poker

import "fmt"

type Action string

const (
	Fold  Action = "fold"
	Check Action = "check"
	Call  Action = "call"
	Bet   Action = "bet"
	Raise Action = "raise"
	AllIn Action = "all_in"
)

type Bettor struct {
	Stack      int
	CurrentBet int
	Folded     bool
	AllIn      bool
	Acted      bool
	// RaiseEpoch records the last full-raise epoch in which this player acted.
	RaiseEpoch int
}

type BettingRound struct {
	CurrentBet int
	LastRaise  int
	BigBlind   int
	RaiseEpoch int
}

type ActionResult struct {
	Paid      int
	FullRaise bool
}

func (r *BettingRound) Apply(p *Bettor, action Action, amount int) (ActionResult, error) {
	if p.Folded || p.AllIn {
		return ActionResult{}, fmt.Errorf("player cannot act")
	}
	toCall := r.CurrentBet - p.CurrentBet
	if toCall < 0 {
		toCall = 0
	}
	result := ActionResult{}
	switch action {
	case Fold:
		p.Folded = true
	case Check:
		if toCall != 0 {
			return result, fmt.Errorf("cannot check facing a bet")
		}
	case Call:
		if toCall == 0 {
			return result, fmt.Errorf("nothing to call")
		}
		result.Paid = min(toCall, p.Stack)
		pay(p, result.Paid)
	case Bet:
		if r.CurrentBet != 0 {
			return result, fmt.Errorf("bet only legal before betting is opened")
		}
		if amount < r.BigBlind || amount <= p.CurrentBet || amount > p.CurrentBet+p.Stack {
			return result, fmt.Errorf("invalid bet amount")
		}
		result.Paid = amount - p.CurrentBet
		pay(p, result.Paid)
		r.CurrentBet = amount
		r.LastRaise = amount
		r.RaiseEpoch++
		result.FullRaise = true
	case Raise:
		if r.CurrentBet == 0 {
			return result, fmt.Errorf("nothing to raise")
		}
		if p.Acted && p.RaiseEpoch == r.RaiseEpoch {
			return result, fmt.Errorf("betting was not reopened")
		}
		minimum := r.CurrentBet + max(r.LastRaise, r.BigBlind)
		if amount < minimum || amount <= r.CurrentBet || amount > p.CurrentBet+p.Stack {
			return result, fmt.Errorf("invalid raise amount; minimum is %d", minimum)
		}
		result.Paid = amount - p.CurrentBet
		pay(p, result.Paid)
		r.LastRaise = amount - r.CurrentBet
		r.CurrentBet = amount
		r.RaiseEpoch++
		result.FullRaise = true
	case AllIn:
		if p.Stack <= 0 {
			return result, fmt.Errorf("no chips")
		}
		newTotal := p.CurrentBet + p.Stack
		result.Paid = p.Stack
		pay(p, result.Paid)
		if newTotal > r.CurrentBet {
			raiseSize := newTotal - r.CurrentBet
			full := r.CurrentBet == 0 && newTotal >= r.BigBlind || r.CurrentBet > 0 && raiseSize >= max(r.LastRaise, r.BigBlind)
			r.CurrentBet = newTotal
			if full {
				r.LastRaise = raiseSize
				r.RaiseEpoch++
				result.FullRaise = true
			}
		}
	default:
		return result, fmt.Errorf("unknown action %q", action)
	}
	p.Acted = true
	p.RaiseEpoch = r.RaiseEpoch
	return result, nil
}

func pay(p *Bettor, amount int) {
	p.Stack -= amount
	p.CurrentBet += amount
	p.AllIn = p.Stack == 0
}
