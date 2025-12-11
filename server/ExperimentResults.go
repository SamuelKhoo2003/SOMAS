package gameServer

import (
	"github.com/jfgavin/SOMAS-CW-2025/hero"
)

// GameResult captures per-game metrics for experiment sweeps.
type GameResult struct {
	Iteration    int
	Game         int
	Selfishness  float64
	VotingRule   string
	LootRule     string
	PenaltyRule  string
	Won          bool
	HeroLoot     map[string]int
	HeroEnergy   map[string]int
	HeroAgents   map[string]string
	HeroOrdering []hero.HeroType
}

// GetGameResults returns all recorded game results (copy).
func (serv *GameServer) GetGameResults() []GameResult {
	results := make([]GameResult, len(serv.gameResults))
	copy(results, serv.gameResults)
	return results
}
