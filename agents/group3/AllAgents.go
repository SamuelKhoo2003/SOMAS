package group3

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
)

// Define all the agents in group 3
// Keep the function signature the same
// You can change the function to return all the agents you need
func GetAllGroupGameAgents(funcs agent.IExposedServerFunctions[agents.IGameAgent]) []agents.IGameAgent {

	// Add Agents to the slice here
	allAgents := []agents.IGameAgent{
		&Group3Agent{
			BaseGameAgent:   agents.GetBaseGameAgent(funcs, "Group3Agent1"),
			heroToAgentID:   make(map[hero.HeroType]string),
			prevAgentToHero: make(map[string]hero.IHero),
			agentScores:     make(map[string]int),

			// ML
			Impact:                make(map[string][]float64),
			Outlook:               make(map[string]float64),
			LastTurnContributions: make(map[string]float64),

			Params: LearningParams{
				Alpha:                 0.4,
				Beta:                  0.4,
				Eta:                   0.1,
				Kappa:                 0.3,
				Gamma:                 0.4,
				Eps:                   0.2,
				VoteWeight:            0.3,
				ExecuteWeight:         0.7,
				CustodianWeight:       0.3,
				FriendlinessThreshold: 0.6,
			},
		},
	}

	// DO NOT MODIFY BELOW THIS LINE
	for _, agent := range allAgents {
		agent.SetSelf(agent)
	}

	return allAgents
}
