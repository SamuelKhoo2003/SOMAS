package group2

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
)

// Define all the agents in group 2
// Keep the function signature the same
// You can change the function to return all the agents you need
func GetAllGroupGameAgents(funcs agent.IExposedServerFunctions[agents.IGameAgent]) []agents.IGameAgent {
	// Add Agents to the slice here
	// Using the new API to create agents with proper alignment initialization
	allAgents := []agents.IGameAgent{
		GetLawfulGoodAgent(funcs, "Group2Agent1"),
	}

	// DO NOT MODIFY BELOW THIS LINE
	for _, agents := range allAgents {
		agents.SetSelf(agents)
	}

	return allAgents

}
