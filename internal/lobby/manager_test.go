package lobby

import (
	"testing"
	"time"
)

func TestHandHistoryRollsAndReturnsCopies(t *testing.T) {
	m := NewManager()
	creds, err := m.Create(Config{HostName: "A", SmallBlind: 5, BigBlind: 10, StartingStack: 100, MaxPlayers: 2})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := m.Lookup(creds.LobbyID)
	for hand := 1; hand <= MaxHandHistory+2; hand++ {
		l.RecordHand(HandHistory{
			HandNumber:    hand,
			Winners:       []HandWinner{{PlayerID: "a", AmountWon: hand}},
			RevealedHands: []RevealedHand{{PlayerID: "a", Cards: []string{"As", "Kd"}}},
			Timestamp:     time.Now(),
		})
	}

	history, err := m.History(creds.LobbyID, MaxHandHistory)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != MaxHandHistory || history[0].HandNumber != MaxHandHistory+2 || history[len(history)-1].HandNumber != 3 {
		t.Fatalf("unexpected rolling history: first=%d last=%d len=%d", history[0].HandNumber, history[len(history)-1].HandNumber, len(history))
	}
	history[0].Winners[0].AmountWon = 0
	history[0].RevealedHands[0].Cards[0] = "changed"
	again, _ := m.History(creds.LobbyID, 1)
	if again[0].Winners[0].AmountWon == 0 || again[0].RevealedHands[0].Cards[0] == "changed" {
		t.Fatal("history returned mutable stored data")
	}
}
