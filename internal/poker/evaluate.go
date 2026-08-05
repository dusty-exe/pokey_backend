package poker

import (
	"fmt"
	"sort"
)

const (
	HighCard = iota
	OnePair
	TwoPair
	ThreeKind
	Straight
	Flush
	FullHouse
	FourKind
	StraightFlush
)

var categoryNames = [...]string{"High Card", "Pair", "Two Pair", "Three of a Kind", "Straight", "Flush", "Full House", "Four of a Kind", "Straight Flush"}

// HandValue compares lexicographically by Category then Tiebreak values.
type HandValue struct {
	Category int
	Tiebreak [5]int
}

func (v HandValue) Compare(other HandValue) int {
	if v.Category < other.Category {
		return -1
	}
	if v.Category > other.Category {
		return 1
	}
	for i := range v.Tiebreak {
		if v.Tiebreak[i] < other.Tiebreak[i] {
			return -1
		}
		if v.Tiebreak[i] > other.Tiebreak[i] {
			return 1
		}
	}
	return 0
}

func (v HandValue) Description() string { return categoryNames[v.Category] }

func Evaluate(cards []Card) (HandValue, error) {
	if len(cards) < 5 || len(cards) > 7 {
		return HandValue{}, fmt.Errorf("need 5 to 7 cards, got %d", len(cards))
	}
	seen := make(map[Card]bool, len(cards))
	for _, c := range cards {
		if err := ValidateCard(c); err != nil {
			return HandValue{}, err
		}
		if seen[c] {
			return HandValue{}, fmt.Errorf("duplicate card %s", c)
		}
		seen[c] = true
	}

	best := HandValue{Category: -1}
	for a := 0; a < len(cards)-4; a++ {
		for b := a + 1; b < len(cards)-3; b++ {
			for c := b + 1; c < len(cards)-2; c++ {
				for d := c + 1; d < len(cards)-1; d++ {
					for e := d + 1; e < len(cards); e++ {
						v := evaluateFive([5]Card{cards[a], cards[b], cards[c], cards[d], cards[e]})
						if v.Compare(best) > 0 {
							best = v
						}
					}
				}
			}
		}
	}
	return best, nil
}

func evaluateFive(cards [5]Card) HandValue {
	counts := [15]int{}
	suitCounts := [4]int{}
	for _, c := range cards {
		counts[rankValue(c[0])]++
		suitCounts[suitIndex(c[1])]++
	}
	flush := false
	for _, n := range suitCounts {
		flush = flush || n == 5
	}
	straightHigh := findStraight(counts)
	if flush && straightHigh > 0 {
		return value(StraightFlush, straightHigh)
	}

	var fours, threes, pairs, singles []int
	for r := 14; r >= 2; r-- {
		switch counts[r] {
		case 4:
			fours = append(fours, r)
		case 3:
			threes = append(threes, r)
		case 2:
			pairs = append(pairs, r)
		case 1:
			singles = append(singles, r)
		}
	}
	if len(fours) > 0 {
		return value(FourKind, fours[0], singles[0])
	}
	if len(threes) > 0 && len(pairs) > 0 {
		return value(FullHouse, threes[0], pairs[0])
	}
	if flush {
		return value(Flush, sortedRanks(counts)...)
	}
	if straightHigh > 0 {
		return value(Straight, straightHigh)
	}
	if len(threes) > 0 {
		return value(ThreeKind, append([]int{threes[0]}, singles...)...)
	}
	if len(pairs) >= 2 {
		return value(TwoPair, pairs[0], pairs[1], singles[0])
	}
	if len(pairs) == 1 {
		return value(OnePair, append([]int{pairs[0]}, singles...)...)
	}
	return value(HighCard, singles...)
}

func value(category int, values ...int) HandValue {
	v := HandValue{Category: category}
	copy(v.Tiebreak[:], values)
	return v
}

func sortedRanks(counts [15]int) []int {
	result := make([]int, 0, 5)
	for r := 14; r >= 2; r-- {
		for range counts[r] {
			result = append(result, r)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(result)))
	return result
}

func findStraight(counts [15]int) int {
	if counts[14] > 0 {
		counts[1] = 1
	}
	run := 0
	for r := 1; r <= 14; r++ {
		if counts[r] > 0 {
			run++
			if run >= 5 {
				return r
			}
		} else {
			run = 0
		}
	}
	return 0
}

func rankValue(r byte) int {
	for i := range len(ranks) {
		if ranks[i] == r {
			return i + 2
		}
	}
	return 0
}

func suitIndex(s byte) int {
	for i := range len(suits) {
		if suits[i] == s {
			return i
		}
	}
	return -1
}
