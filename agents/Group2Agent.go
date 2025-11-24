package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type Group2Agent struct {
	*BaseGameAgent
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (uga *Group2Agent) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	uga.SignalMessagingComplete()
}

// constructor for Group2Agent
func GetGroup2Agent(funcs agent.IExposedServerFunctions[IGameAgent], name string, role Role) *Group2Agent {
	return &Group2Agent{
		BaseGameAgent: GetBaseGameAgent(funcs, name, role),
	}
}
