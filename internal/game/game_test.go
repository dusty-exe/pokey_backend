package game

import (
	"pokey/internal/poker"
	"testing"
)

func TestHeadsUpBlindsOrderAndDealerRotation(t *testing.T) {
	table := New("x", 5, 10, 30, []PlayerInput{{ID: "a", Name: "A", Seat: 0, Stack: 100}, {ID: "b", Name: "B", Seat: 1, Stack: 100}})
	if _, err := table.StartHand(); err != nil {
		t.Fatal(err)
	}
	if table.DealerSeat != 0 || table.CurrentPlayerID() != "a" || table.player("a").CurrentBet != 5 || table.player("b").CurrentBet != 10 {
		t.Fatalf("incorrect heads-up setup: %+v", table.State())
	}
	if err := table.Act("a", poker.Fold, 0); err != nil {
		t.Fatal(err)
	}
	if table.Status != "hand_complete" {
		t.Fatal("fold did not complete hand")
	}
	if _, err := table.StartHand(); err != nil {
		t.Fatal(err)
	}
	if table.DealerSeat != 1 || table.CurrentPlayerID() != "b" {
		t.Fatalf("dealer/order did not rotate: %+v", table.State())
	}
}

func TestAllInCreatesSidePots(t *testing.T) {
	table := New("x", 5, 10, 30, []PlayerInput{{ID: "a", Name: "A", Seat: 0, Stack: 50}, {ID: "b", Name: "B", Seat: 1, Stack: 100}, {ID: "c", Name: "C", Seat: 2, Stack: 200}})
	if _, err := table.StartHand(); err != nil {
		t.Fatal(err)
	}
	// Dealer A acts first: short all-in, B calls, C raises to 100, B calls.
	if err := table.Act("a", poker.AllIn, 0); err != nil {
		t.Fatal(err)
	}
	if err := table.Act("b", poker.Call, 0); err != nil {
		t.Fatal(err)
	}
	if err := table.Act("c", poker.Raise, 100); err != nil {
		t.Fatal(err)
	}
	if err := table.Act("b", poker.Call, 0); err != nil {
		t.Fatal(err)
	}
	pots := table.sidePots()
	if len(pots) != 2 || pots[0].Amount != 150 || pots[1].Amount != 100 {
		t.Fatalf("incorrect side pots: %+v", pots)
	}
}

func TestRebuyRules(t *testing.T) {
	table := New("x", 5, 10, 30, []PlayerInput{{ID: "a", Name: "A", Seat: 0, Stack: 0}, {ID: "b", Name: "B", Seat: 1, Stack: 200}})
	table.StartingStack = 100
	table.Status = "finished"

	if err := table.Rebuy("a", 100); err == nil {
		t.Fatal("rebuy succeeded when disabled")
	}
	table.RebuysAllowed = true
	if err := table.Rebuy("a", 101); err == nil {
		t.Fatal("rebuy above starting stack succeeded")
	}
	if err := table.Rebuy("a", 100); err != nil {
		t.Fatal(err)
	}
	if table.player("a").Stack != 100 {
		t.Fatalf("rebuy stack = %d, want 100", table.player("a").Stack)
	}
	if err := table.Rebuy("a", 50); err == nil {
		t.Fatal("non-busted player rebought")
	}

	table.player("a").Stack = 0
	table.Status = "in_progress"
	if err := table.Rebuy("a", 50); err == nil {
		t.Fatal("rebuy during a hand succeeded")
	}
}
