package group3

import (
	"fmt"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type Group3Agent struct {
	*agents.BaseGameAgent
	// Used to test persistence
	Counter int
}

func (uga *Group3Agent) BuildProposalsFor() []agents.RoundAction {
	fmt.Println("Group3Agent: BuildProposalsFor, previous rounds votes:", uga.GetPreviousRoundVotes())
	uga.Counter++
	fmt.Println("Group3Agent: BuildProposalsFor called, counter:", uga.Counter)
	return uga.BaseGameAgent.BuildProposalsFor()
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
