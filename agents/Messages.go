package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/message"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type RoundStep struct {
	Action   infra.Action
	Dir      infra.Direction
	HeroType hero.HeroType
}

// phase 3
type RequestRoundStepMessage struct {
	// send from players to chair - private
	message.BaseMessage
	// MVP: rank list of proposed actions for the round
	ProposedRoundSteps []RoundStep
}

type ReplyConfirmedRoundStepMessage struct {
	// chair informs players the step for the round - broadcast
	message.BaseMessage
	ConfirmedRoundStep RoundStep
}

func (cm *RequestRoundStepMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleRequestRoundStepMessage(cm)
}

func (cm *ReplyConfirmedRoundStepMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleReplyConfirmedRoundStepMessage(cm)
}
