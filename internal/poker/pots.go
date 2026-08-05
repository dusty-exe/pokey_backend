package poker

import "sort"

type Contribution struct {
	PlayerID string
	Amount   int
	Folded   bool
}

type SidePot struct {
	Amount            int      `json:"amount"`
	EligiblePlayerIDs []string `json:"eligiblePlayerIds"`
}

// BuildSidePots partitions all committed chips into contribution tiers.
func BuildSidePots(contributions []Contribution) []SidePot {
	levelsMap := map[int]bool{}
	for _, c := range contributions {
		if c.Amount > 0 {
			levelsMap[c.Amount] = true
		}
	}
	levels := make([]int, 0, len(levelsMap))
	for level := range levelsMap {
		levels = append(levels, level)
	}
	sort.Ints(levels)
	previous := 0
	pots := make([]SidePot, 0, len(levels))
	for _, level := range levels {
		contributors := 0
		eligible := []string{}
		for _, c := range contributions {
			if c.Amount >= level {
				contributors++
				if !c.Folded {
					eligible = append(eligible, c.PlayerID)
				}
			}
		}
		amount := (level - previous) * contributors
		if amount > 0 {
			pots = append(pots, SidePot{Amount: amount, EligiblePlayerIDs: eligible})
		}
		previous = level
	}
	return pots
}
