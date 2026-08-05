package poker

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// Card uses the wire format rank+suit (for example, As or Td).
type Card string

var ranks = "23456789TJQKA"
var suits = "shdc"

func NewDeck() []Card {
	deck := make([]Card, 0, 52)
	for _, r := range ranks {
		for _, s := range suits {
			deck = append(deck, Card(string([]rune{r, s})))
		}
	}
	return deck
}

func Shuffle(deck []Card) error {
	for i := len(deck) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		deck[i], deck[n.Int64()] = deck[n.Int64()], deck[i]
	}
	return nil
}

func ValidateCard(c Card) error {
	if len(c) != 2 || !containsByte(ranks, c[0]) || !containsByte(suits, c[1]) {
		return fmt.Errorf("invalid card %q", c)
	}
	return nil
}

func containsByte(s string, b byte) bool {
	for i := range len(s) {
		if s[i] == b {
			return true
		}
	}
	return false
}
