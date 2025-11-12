package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type IGameAgent interface {
	// embed functionality from package
	agent.IAgent[IGameAgent]

	SetAction(action infra.Action)

	GetAction() infra.Action

	SetMovementDir(movement infra.Direction)

	GetMovementDir() infra.Direction

	// perform action
	DoAction()

	GetHeroType() hero.HeroType

	// determine chair agent for iteration
	DetermineChair(agents []IGameAgent) IGameAgent

	// set round role
	SetRoundRole(role string)
	ResetRoundChairStatus(candidatesCnt int)

	// create messages
	GetRequestRoundStepMessage(proposedSteps []RoundStep) *RequestRoundStepMessage
	GetReplyConfirmedRoundStepMessage(confirmedStep RoundStep) *ReplyConfirmedRoundStepMessage

	// message handlers
	HandleRequestRoundStepMessage(msg *RequestRoundStepMessage)
	HandleReplyConfirmedRoundStepMessage(msg *ReplyConfirmedRoundStepMessage)
}
