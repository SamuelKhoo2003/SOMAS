package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type UserGameAgent struct {
	*BaseGameAgent
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (uga *UserGameAgent) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	uga.SignalMessagingComplete()
}

// constructor for UserGameAgent
func GetAllGroupGameAgents(funcs agent.IExposedServerFunctions[IGameAgent]) []IGameAgent {
	allAgents := []IGameAgent{
		&UserGameAgent{
			BaseGameAgent: GetBaseGameAgent(funcs, "DefaultAgent"),
		},
	}

	for _, agents := range allAgents {
		agents.SetSelf(agents)
	}

	return allAgents
}
