package group1

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
)

var groupSelfishness = 0.4

// SetSelfishness overrides the default selfishness for all newly created Group1 agents.
func SetSelfishness(value float64) {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	groupSelfishness = value
}

// GetAllGroupGameAgents returns all agents for group1.
func GetAllGroupGameAgents(funcs agent.IExposedServerFunctions[agents.IGameAgent]) []agents.IGameAgent {
	makeAdvanced := func(name string) *Group1Agent {
		return &Group1Agent{
			BaseGameAgent: agents.GetBaseGameAgent(funcs, name),
			// default selfishness (0 = very fair, 1 = very selfish)
			Selfishness:       groupSelfishness,
			PrevRole:          agents.VoterRole,
			ExplorationBias:   0.5, // moderate exploration
			TimeAltruism:      0.8, // fairly willing to use time tiles
			ExitGreediness:    0.5, // balanced: not too sticky, not too rushy
			RiskAversion:      0.5, // moderate vetoing of bad moves
			Phase1ExploreProb: 0.7, // quite likely to explore in phase 1

			// Initialise maps
			TrustScores: make(map[string]float64),
			PastGoals:   make(map[hero.HeroType][][]HeroGoal),
		}
	}

	allAgents := []agents.IGameAgent{
		makeAdvanced("Group1AdvancedA"),
		makeAdvanced("Group1AdvancedB"),
		//makeAdvanced("Group1AdvancedC"),
		//makeAdvanced("Group1AdvancedD"),
		//makeAdvanced("Group1AdvancedE"),
		//makeAdvanced("Group1AdvancedF"),
		//makeAdvanced("Group1AdvancedG"),
		//makeAdvanced("Group1AdvancedH"),
		//makeAdvanced("Group1AdvancedI"),
		//makeAdvanced("Group1AdvancedJ"),
	}

	// IMPORTANT: wire Self for messaging and polymorphic overrides
	for _, ag := range allAgents {
		ag.SetSelf(ag)
	}

	return allAgents
}
