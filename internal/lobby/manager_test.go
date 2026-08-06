package lobby

import "testing"

func TestHandHistoryRollsAndReturnsNewestFirst(t *testing.T) {
	m := NewManager()
	credentials, err := m.Create(Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	if err != nil {
		t.Fatal(err)
	}
	l, ok := m.Lookup(credentials.LobbyID)
	if !ok {
		t.Fatal("created lobby not found")
	}
	for handNumber := 1; handNumber <= MaxHandHistory+2; handNumber++ {
		l.AddHandHistory(HandHistory{
			HandNumber: handNumber,
			Winners:    []HandWinner{{PlayerID: "a", AmountWon: handNumber}},
			RevealedHands: []RevealedHand{{
				PlayerID: "a", Cards: []string{"As", "Ks"},
			}},
		})
	}

	history, err := m.History(credentials.LobbyID, MaxHandHistory)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != MaxHandHistory || history[0].HandNumber != MaxHandHistory+2 || history[len(history)-1].HandNumber != 3 {
		t.Fatalf("unexpected rolling history: first=%d last=%d count=%d", history[0].HandNumber, history[len(history)-1].HandNumber, len(history))
	}

	history[0].RevealedHands[0].Cards[0] = "changed"
	again, err := m.History(credentials.LobbyID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if again[0].RevealedHands[0].Cards[0] != "As" {
		t.Fatal("returned history mutated stored history")
	}
}
