package group3

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
)

// Define all the agents in group 3
// Keep the function signature the same
// You can change the function to return all the agents you need
func GetAllGroupGameAgents(funcs agent.IExposedServerFunctions[agents.IGameAgent]) []agents.IGameAgent {
	// Add Agents to the slice here
	allAgents := []agents.IGameAgent{
		&Group3Agent{
			BaseGameAgent: agents.GetBaseGameAgent(funcs, "Group3Agent1"),
		},
		&Group3Agent{
			BaseGameAgent: agents.GetBaseGameAgent(funcs, "Group3Agent2"),
		},
		&Group3Agent{
			BaseGameAgent: agents.GetBaseGameAgent(funcs, "Group3Agent3"),
		},
		&Group3Agent{
			BaseGameAgent: agents.GetBaseGameAgent(funcs, "Group3Agent4"),
		},
	}

	// DO NOT MODIFY BELOW THIS LINE
	for _, agents := range allAgents {
		agents.SetSelf(agents)
	}

	return allAgents
}
