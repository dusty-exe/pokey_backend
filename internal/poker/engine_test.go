package poker

import "testing"

func cards(values ...string) []Card {
	result := make([]Card, len(values))
	for i, v := range values {
		result[i] = Card(v)
	}
	return result
}

func TestDeckIsCompleteAndUnique(t *testing.T) {
	deck := NewDeck()
	if len(deck) != 52 {
		t.Fatalf("deck length = %d", len(deck))
	}
	seen := map[Card]bool{}
	for _, card := range deck {
		if seen[card] {
			t.Fatalf("duplicate %s", card)
		}
		seen[card] = true
	}
	if err := Shuffle(deck); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateCategoriesAndKickers(t *testing.T) {
	tests := []struct {
		name     string
		hand     []Card
		category int
		tie      [5]int
	}{
		{"wheel straight flush", cards("As", "2s", "3s", "4s", "5s", "Kh", "Kd"), StraightFlush, [5]int{5}},
		{"royal straight flush", cards("As", "Ks", "Qs", "Js", "Ts", "2d", "3c"), StraightFlush, [5]int{14}},
		{"quads kicker", cards("Ah", "Ad", "Ac", "As", "Kd", "2c", "3c"), FourKind, [5]int{14, 13}},
		{"full house chooses best trips", cards("Ah", "Ad", "Ac", "Kh", "Kd", "Kc", "2c"), FullHouse, [5]int{14, 13}},
		{"flush", cards("Ah", "Jh", "9h", "5h", "2h", "Kd", "Qc"), Flush, [5]int{14, 11, 9, 5, 2}},
		{"two pair kicker", cards("Ah", "Ad", "Kh", "Kd", "Qc", "2d", "3s"), TwoPair, [5]int{14, 13, 12}},
		{"pair kickers", cards("Ah", "Ad", "Kh", "Qd", "Jc", "2d", "3s"), OnePair, [5]int{14, 13, 12, 11}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Evaluate(tt.hand)
			if err != nil {
				t.Fatal(err)
			}
			if got.Category != tt.category || got.Tiebreak != tt.tie {
				t.Fatalf("got %+v, want category %d tie %v", got, tt.category, tt.tie)
			}
		})
	}
}

func TestEvaluateComparison(t *testing.T) {
	a, _ := Evaluate(cards("Ah", "Ad", "Kc", "Qd", "Js", "3h", "2c"))
	b, _ := Evaluate(cards("As", "Ac", "Kh", "Qh", "Ts", "4h", "2d"))
	if a.Compare(b) <= 0 {
		t.Fatal("jack kicker should beat ten kicker")
	}
}

func TestBettingLegalityAndUnderRaise(t *testing.T) {
	r := BettingRound{CurrentBet: 20, LastRaise: 10, BigBlind: 10, RaiseEpoch: 1}
	p := Bettor{Stack: 100, CurrentBet: 20, Acted: true, RaiseEpoch: 1}
	short := Bettor{Stack: 5, CurrentBet: 20}
	if _, err := r.Apply(&short, AllIn, 0); err != nil {
		t.Fatal(err)
	}
	if r.CurrentBet != 25 || r.RaiseEpoch != 1 {
		t.Fatalf("under-raise incorrectly reopened: %+v", r)
	}
	if _, err := r.Apply(&p, Raise, 40); err == nil {
		t.Fatal("expected already-acted player not to be reopened")
	}
	if _, err := r.Apply(&p, Call, 0); err != nil {
		t.Fatal(err)
	}
	if p.CurrentBet != 25 {
		t.Fatalf("call resulted in %d", p.CurrentBet)
	}
}

func TestFullRaiseReopensBetting(t *testing.T) {
	r := BettingRound{CurrentBet: 20, LastRaise: 10, BigBlind: 10, RaiseEpoch: 1}
	p := Bettor{Stack: 100, CurrentBet: 20, Acted: true, RaiseEpoch: 1}
	other := Bettor{Stack: 100, CurrentBet: 20}
	if _, err := r.Apply(&other, Raise, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(&p, Raise, 40); err != nil {
		t.Fatalf("full raise should reopen: %v", err)
	}
}

func TestSidePotsIncludeFoldedMoneyButNotEligibility(t *testing.T) {
	got := BuildSidePots([]Contribution{{"a", 50, false}, {"b", 100, false}, {"c", 200, false}, {"d", 200, true}})
	want := []SidePot{{200, []string{"a", "b", "c"}}, {150, []string{"b", "c"}}, {200, []string{"c"}}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i].Amount != want[i].Amount || len(got[i].EligiblePlayerIDs) != len(want[i].EligiblePlayerIDs) {
			t.Fatalf("pot %d got %+v want %+v", i, got[i], want[i])
		}
		for j := range want[i].EligiblePlayerIDs {
			if got[i].EligiblePlayerIDs[j] != want[i].EligiblePlayerIDs[j] {
				t.Fatalf("pot %d got %+v want %+v", i, got[i], want[i])
			}
		}
	}
}
