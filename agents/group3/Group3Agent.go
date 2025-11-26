package group3

import (
	"fmt"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type Group3Agent struct {
	*agents.BaseGameAgent
	// Used to test persistence
	Counter int
}

func (uga *Group3Agent) BuildProposalsFor(ht hero.HeroType) []agents.RoundAction {
	uga.Counter++
	fmt.Println("Group3Agent BuildProposalsFor called, counter:", uga.Counter)
	return uga.BaseGameAgent.BuildProposalsFor(uga.GetHeroType())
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
