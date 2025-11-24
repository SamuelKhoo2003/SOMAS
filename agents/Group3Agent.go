package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type Group3Agent struct {
	*BaseGameAgent
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (uga *Group3Agent) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	uga.SignalMessagingComplete()
}

// constructor for Group3Agent
func GetGroup3Agent(funcs agent.IExposedServerFunctions[IGameAgent], name string, role Role) *Group3Agent {
	return &Group3Agent{
		BaseGameAgent: GetBaseGameAgent(funcs, name, role),
	}
}
