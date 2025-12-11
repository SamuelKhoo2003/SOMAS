package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/google/uuid"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type IGameAgent interface {
	// embed functionality from package
	agent.IAgent[IGameAgent]

	SetSelf(self IGameAgent)

	// Hero assignment
	SetAssignedHero(newHero hero.IHero)
	GetAssignedHero() hero.IHero
	GetHeroType() hero.HeroType

	// Experiment configuration
	SetExperimentConfig(cfg *ExperimentConfig)
	GetExperimentConfig() *ExperimentConfig

	// GameState
	GetGameState() GameState
	SetGameState(gameState GameState)
	StartOfIteration()
	EndOfIteration()
	StartOfRound()
	EndOfRound()

	// Economy
	GetLootBalance() int
	SetLootBalance(amount int)
	AdjustLootBalance(delta int)
	GetEnergyBalance() int
	SetEnergyBalance(amount int)
	SpendEnergy(cost int) bool
	GetLootRule() string
	SetLootRule(rule string)
	GetPenaltyRule() string
	SetPenaltyRule(rule string)
	SetExpectedActionProposals(expected int)
	SetRoundsRemaining(rounds int)
	SetVisibleHeroEnergy(energies map[hero.HeroType]int)
	GetVisibleHeroEnergy() map[hero.HeroType]int
	SetVisibleHeroPositions(positions map[hero.HeroType]infra.Position)
	GetVisibleHeroPositions() map[hero.HeroType]infra.Position

	// Action assignment
	SetAssignedActions(actions []infra.Action)
	GetAssignedActions() []infra.Action
	SetValidActions(actions map[hero.HeroType][]infra.Action)
	GetValidActions() map[hero.HeroType][]infra.Action

	// set round role
	SetRoundRole(role Role)
	GetRoundRole() Role

	// Opt-out logic for voting energy spend
	ShouldParticipate(cost int) bool

	// create messages
	GetRequestRoundProposalsMessage() *RequestRoundProposalsMessage
	GetRequestRoundActionMessage(proposedActions []RoundAction) *RequestRoundActionMessage
	GetReplyConfirmedRoundActionMessage(confirmedAction RoundAction) *ReplyConfirmedRoundActionMessage

	// message handlers
	HandleRequestRoundProposalsMessage(msg *RequestRoundProposalsMessage)
	HandleRequestRoundActionMessage(msg *RequestRoundActionMessage)
	HandleReplyConfirmedRoundActionMessage(msg *ReplyConfirmedRoundActionMessage)
	HandleAcceptOrRejectDecisionMessage(msg *AcceptOrRejectDecisionMessage)

	ResetStartRound()
	StartRound() /// To be invoked by GameServer every round (Movement turn) in phase 3
	GetVotingRules() string
	GetPenaltyRules() string
	GetChairPhase3Ready() bool

	// create messages
	GetRequestNominatePlayerMessage(agentNames []string) *RequestNominatePlayerMessage
	GetReplyPlayerNominationMessage(nominatedControllerNames []string) *ReplyPlayerNominationMessage
	GetReplyConfirmedTeamMessage(confirmedControllerNames []string) *ReplyConfirmedTeamMessage
	GetRequestVoteMessage(voteType string, voteOptions []string) *RequestVoteMessage
	GetReplyVoteMessage(voteType string, voteOption int) *ReplyVoteMessage
	// general use messages
	GetAcknowledgeMessage(ackType string) *AcknowledgeMessage
	GetCustomMessage(payload string) *CustomMessage
	// handle messages
	HandleRequestNominatePlayerMessage(msg *RequestNominatePlayerMessage)
	HandleReplyPlayerNominationMessage(msg *ReplyPlayerNominationMessage)
	HandleReplyConfirmedTeamMessage(msg *ReplyConfirmedTeamMessage)
	HandleRequestVoteMessage(msg *RequestVoteMessage)
	HandleReplyVoteMessage(msg *ReplyVoteMessage)
	HandleAcknowledgeMessage(msg *AcknowledgeMessage)
	HandleCustomMessage(msg *CustomMessage)
	// interact with server
	StartPhase1(agentNames []string, numAgents int)
	StartPhase2()
	GetChairPhase1Ready() int
	GetName() string
	GetChairCountMap() map[string]int
	GetChairResults() []string
	SetRole(role Role)
	SetAgentUUIDtoNameMap(agentUUIDtoName map[uuid.UUID]string)

	// Helper functions
	DecideMajority(voteType string, tally []int) int
	PerformProposedAction() (RoundAction, bool) ///// new for phase 3 ////////
	GetPreviousRoundVotes() map[string][]RoundAction
	SetPreviousRoundVotes(votes map[string][]RoundAction)

	// UserGameAgent overrides to customize behavior
	// Phase 1 & 2
	NominatePlayers(options []string) []string
	DecideRulesMajority(voteType string, options []string) int
	DecideRulesRanked(voteType string, voteoptions []string) []int
	DecideDictatorWinner(voteType string, options []string) int
	RankDictatorCandidates(candidates []string) []int
	ResolveTie(voteType string, tiedOptions []int) int
	ResolveDictatorTie(tiedCandidates []string) string
	// Phase 3
	BuildProposalsFor() []RoundAction
	AcceptOrRejectWinningAction(winningAction RoundAction) bool
	GetDictatorHeirarchy() []string
}

// TileStatusView summarises the visible state of key tiles so agents can quickly reason about remaining resources.
type TileStatusView struct {
	UnlootedShops       []*infra.Tile
	LootedShops         []*infra.Tile
	UnusedTimeTiles     []*infra.Tile
	UsedTimeTiles       []*infra.Tile
	SearchableTiles     []*infra.Tile
	UnlockedSearchTiles []*infra.Tile
}

type GameState struct {
	Environment    infra.Environment
	AgentToHeroMap map[string]hero.IHero
	Tiles          TileStatusView
}
