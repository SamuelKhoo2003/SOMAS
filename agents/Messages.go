package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/message"
	"github.com/google/uuid"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type RoundAction struct {
	Action   infra.Action
	HeroType hero.HeroType
}

// phase 1 (team formation)

type RequestNominatePlayerMessage struct {
	// broadcasted by chair
	message.BaseMessage
	AgentNames []string
}

type ReplyPlayerNominationMessage struct {
	// reply from players to chair - private
	message.BaseMessage
	// list of nominated players
	NominatedControllerNames []string
}

type ReplyConfirmedTeamMessage struct {
	// chair informs players of final team - broadcast
	message.BaseMessage
	// list of confirmed team members
	ConfirmedControllerNames []string
}

// chair handles, sends to server

// phase 2 (team has been formed)

// 3 selected respond to leader

type RequestVoteMessage struct {
	// broadcasted by team leader
	message.BaseMessage
	VoteType    string
	VoteOptions []string
}

type ReplyVoteMessage struct {
	// reply from players to team leader
	message.BaseMessage
	VoteType   string
	VoteOption int
	OptedOut   bool
}

// once decided, team leader sends to server

// General use messages

type AcknowledgeMessage struct {
	// acknowledge receipt of message
	message.BaseMessage
	Type string
}

type CustomMessage struct {
	// custom messages between agents
	message.BaseMessage
	Payload string
}

// phase 3

type RequestRoundProposalsMessage struct {
	message.BaseMessage
}

type RequestRoundActionMessage struct {
	// send from players to chair - private
	message.BaseMessage
	ProposerName         string
	ProposedRoundActions []RoundAction
}

type ReplyConfirmedRoundActionMessage struct {
	// chair informs players the Action for the round - broadcast
	message.BaseMessage
	ConfirmedRoundAction RoundAction
}

type AcceptOrRejectDecisionMessage struct {
	message.BaseMessage
	Accept    bool
	AgentName string
	AgentUUID uuid.UUID
}

func (cm *RequestNominatePlayerMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleRequestNominatePlayerMessage(cm)
}

func (cm *ReplyPlayerNominationMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleReplyPlayerNominationMessage(cm)
}

func (cm *ReplyConfirmedTeamMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleReplyConfirmedTeamMessage(cm)
}

func (cm *RequestVoteMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleRequestVoteMessage(cm)
}

func (cm *ReplyVoteMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleReplyVoteMessage(cm)
}

func (cm *AcknowledgeMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleAcknowledgeMessage(cm)
}

func (cm *CustomMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleCustomMessage(cm)
}

func (cm *RequestRoundActionMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleRequestRoundActionMessage(cm)
}

func (cm *ReplyConfirmedRoundActionMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleReplyConfirmedRoundActionMessage(cm)
}

func (cm *RequestRoundProposalsMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleRequestRoundProposalsMessage(cm)
}

func (cm *AcceptOrRejectDecisionMessage) InvokeMessageHandler(agent IGameAgent) {
	agent.HandleAcceptOrRejectDecisionMessage(cm)
}
