package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

type BaseGameAgent struct {
	// embed functionality of package
	*agent.BaseAgent[IGameAgent]
}

// base implementation of DoMessaging
func (bga *BaseGameAgent) DoMessaging() {
	bga.SignalMessagingComplete()
}

// constructor for BaseGameAgent
func GetBaseGameAgent(funcs agent.IExposedServerFunctions[IGameAgent]) *BaseGameAgent {
	return &BaseGameAgent{
		BaseAgent: agent.CreateBaseAgent(funcs),
	}
}
