package agents

import (
	"fmt"
	"math/rand"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type Role int

const (
	ChairRole            Role = iota //Phase 1
	VoterRole                        //Phase 1
	ControllerLeaderRole             //Phase 2 and 3
	DictatorRole                     //Phase 2 and 3
	ControllerRole                   //Phase 2 and 3
)

var RoleName = map[Role]string{
	ChairRole:            "chair",
	VoterRole:            "voter",
	ControllerLeaderRole: "controller_leader",
	DictatorRole:         "dictator",
	ControllerRole:       "controller",
}

type BaseGameAgent struct {
	// embed functionality of package
	*agent.BaseAgent[IGameAgent]
	hero        hero.IHero
	MovementDir infra.Direction
	Action      infra.Action
	Name        string
	Role        Role

	// 2 assigned actions at start of Phase 3
	AssignedActions []infra.Action

	// TODO: Implement these placeholder attributes
	// Rename and rewrite if doesn't match required logic
	// ValidActions []infra.Action 			// array of 8 actions, with boolean values indicating valid actions to take this turn, updated start of every turn by the server
	// ActionExecutedThisTurn infra.Action 	// stores resulting action executed for this round (after voting and refuse/accept)
	// Refuse bool 							// boolean field to store agent accept/refuse status

	// For phase 1 and 2
	VotingRules string

	ChairCountMap         map[string]int
	ChairCountVoteReplies int
	ChairCountNumAgents   int
	ChairResults          []string
	ChairPhase1Ready      int

	TeamLeaderVoteRuleOptions [3]string
	TeamLeaderVoteRuleTally   [3]int
	TeamLeaderVoteReplies     [4]int
	TeamLeaderPhase2Ready     bool

	TeamLeaderLootOptions [3]string
	TeamLeaderLootTally   [3]int

	TeamLeaderPenaltyOptions [3]string
	TeamLeaderPenaltyTally   [3]int

	// Borda voting for meta-vote
	TeamLeaderVoteRuleBordaScores  [3]int
	TeamLeaderVoteRuleBordaReplies int

	// Borda voting for loot distribution (ranked choice)
	TeamLeaderLootBordaScores  [3]int
	TeamLeaderLootBordaReplies int

	// Borda voting for penalty (ranked choice)
	TeamLeaderPenaltyBordaScores  [3]int
	TeamLeaderPenaltyBordaReplies int

	// Dictatorship election
	TeamLeaderDictatorBordaScores  map[string]int
	TeamLeaderDictatorBordaReplies int
	ElectedDictator                string

	// For phase 3
	ChairExpectedActionProposals int
	ChairReceiveActionProposals  int
	ChairActionScoreMap          map[string]int
	ChairActionByKey             map[string]RoundAction
	ChairPhase3Ready             bool

	// Memory and strategy
	KnownExits       []infra.Position // Known exit positions
	KnownShops       []infra.Position // Known shop positions (all shops)
	LootedShopMemory map[infra.Position]bool
	TargetExit       *infra.Position // Current target exit
	TargetShop       *infra.Position // Current target shop (if energy low)
}

func (bga *BaseGameAgent) SetAssignedActions(actions []infra.Action) {
	bga.AssignedActions = actions
}

func (bga *BaseGameAgent) GetAssignedActions() []infra.Action {
	if bga.AssignedActions == nil {
		return []infra.Action{}
	}
	return bga.AssignedActions
}

func (bga *BaseGameAgent) GetRequestRoundProposalsMessage() *RequestRoundProposalsMessage {
	return &RequestRoundProposalsMessage{
		BaseMessage: bga.CreateBaseMessage(),
	}
}

func (bga *BaseGameAgent) GetRequestRoundActionMessage(proposedActions []RoundAction) *RequestRoundActionMessage {
	return &RequestRoundActionMessage{
		BaseMessage:          bga.CreateBaseMessage(),
		ProposedRoundActions: proposedActions,
	}
}

func (bga *BaseGameAgent) GetReplyConfirmedRoundActionMessage(confirmedAction RoundAction) *ReplyConfirmedRoundActionMessage {
	return &ReplyConfirmedRoundActionMessage{
		BaseMessage:          bga.CreateBaseMessage(),
		ConfirmedRoundAction: confirmedAction,
	}
}

// small helper to create a stable map key for a RoundAction
func (bga *BaseGameAgent) roundActionKey(s RoundAction) string {
	return fmt.Sprintf("A=%v|D=%v|H=%v", s.Action, s.Dir, s.HeroType)
}

func (bga *BaseGameAgent) HandleRequestRoundProposalsMessage(msg *RequestRoundProposalsMessage) {
	// Placeholder for any handling logic when a RequestRoundProposalsMessage is received
	fmt.Printf("Agent %s: Received RequestRoundProposalsMessage for new round.\n", bga.GetID())
	// Create proposal for this round
	proposals := bga.buildProposalsFor(bga.GetHeroType())
	req := bga.GetRequestRoundActionMessage(proposals)

	// Now broadcast a synchornous message to all agents about your proposal
	bga.BroadcastSynchronousMessage(req)
}

func (bga *BaseGameAgent) HandleRequestRoundActionMessage(msg *RequestRoundActionMessage) {

	// Only the Team Leader tallies and decides
	if bga.Role != ControllerLeaderRole {
		return
	}

	fmt.Printf("Agent %s: Proposed Actions (ranked):\n", msg.GetSender())
	for i, Action := range msg.ProposedRoundActions {
		fmt.Printf("  #%d -> Action=%v, Dir=%v, Hero=%v\n",
			i+1, infra.ActionName[Action.Action], infra.MovementName[Action.Dir], hero.HeroName[Action.HeroType])
	}

	// Ensure chair-side state is initialised
	if bga.ChairActionScoreMap == nil {
		bga.ChairActionScoreMap = make(map[string]int)
	}
	if bga.ChairActionByKey == nil {
		bga.ChairActionByKey = make(map[string]RoundAction)
	}

	// Borda-style scoring: top ranked gets highest points
	n := len(msg.ProposedRoundActions)
	for i, Action := range msg.ProposedRoundActions {
		key := bga.roundActionKey(Action)
		bga.ChairActionScoreMap[key] += (n - i)
		// remember the struct for this key
		if _, ok := bga.ChairActionByKey[key]; !ok {
			bga.ChairActionByKey[key] = Action
		}
	}

	bga.ChairReceiveActionProposals++

	// When all proposals are in, decide the winning Action and broadcast
	if bga.ChairReceiveActionProposals == bga.ChairExpectedActionProposals {
		// find max-scoring Action
		bestKey := ""
		bestScore := -1
		for k, v := range bga.ChairActionScoreMap {
			if v > bestScore {
				bestScore = v
				bestKey = k
			}
		}
		confirmed := bga.ChairActionByKey[bestKey]
		fmt.Printf("Chair %s: All proposals received. Winning Action (score=%d): Action=%v, Dir=%v, Hero=%v\n",
			bga.GetID(), bestScore, infra.ActionName[confirmed.Action], infra.MovementName[confirmed.Dir], hero.HeroName[confirmed.HeroType])

		// Broadcast confirmed round Action
		confirmMsg := bga.GetReplyConfirmedRoundActionMessage(confirmed)
		bga.BroadcastSynchronousMessage(confirmMsg)
		bga.SignalMessagingComplete()
		bga.ChairPhase3Ready = true
	}
}

func (bga *BaseGameAgent) HandleReplyConfirmedRoundActionMessage(msg *ReplyConfirmedRoundActionMessage) {
	Action := msg.ConfirmedRoundAction
	// Everyone logs what the chair decided.
	fmt.Printf("Agent %s: Confirmed round Action -> Action=%v, Dir=%v, Hero=%v\n",
		bga.GetID(), infra.ActionName[Action.Action], infra.MovementName[Action.Dir], hero.HeroName[Action.HeroType])
}

func (bga *BaseGameAgent) ResetRoundChairStatus(candidatesCnt int) {
	bga.ChairReceiveActionProposals = 0
	bga.ChairActionScoreMap = nil
	bga.ChairActionByKey = nil
	bga.ChairExpectedActionProposals = candidatesCnt
}

func (bga *BaseGameAgent) GetHeroType() hero.HeroType {
	if bga.hero == nil {
		return hero.Dwarf // default
	} else {
		return bga.hero.GetHeroType()
	}
}

func (bga *BaseGameAgent) SetHeroType(ht hero.IHero) {
	bga.hero = ht
}

func (bga *BaseGameAgent) SetRoundRole(role Role) {
	bga.Role = role
}

func (bga *BaseGameAgent) GetRoundRole() Role {
	return bga.Role
}

// constructor for BaseGameAgent
func GetBaseGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], name string, role Role) *BaseGameAgent {
	return &BaseGameAgent{
		BaseAgent:                 agent.CreateBaseAgent(funcs),
		Name:                      name,
		Role:                      role,
		AssignedActions:           []infra.Action{},
		ChairCountMap:             make(map[string]int),
		ChairCountVoteReplies:     0,
		ChairCountNumAgents:       0,
		ChairResults:              []string{},
		ChairPhase1Ready:          0,
		TeamLeaderVoteRuleOptions: [3]string{"simple_majority", "ranked_choice", "dictatorship"},
		TeamLeaderVoteRuleTally:   [3]int{0, 0, 0},
		TeamLeaderVoteReplies:     [4]int{0, 0, 0, 0},
		TeamLeaderPhase2Ready:     false,

		TeamLeaderLootOptions:    [3]string{"evenly_split", "keep_own_loot", "proportional_to_contribution"},
		TeamLeaderLootTally:      [3]int{0, 0, 0},
		TeamLeaderPenaltyOptions: [3]string{"skip_next_vote", "three_strikes_ban", "lose_10percent_loot"},
		TeamLeaderPenaltyTally:   [3]int{0, 0, 0},

		TeamLeaderVoteRuleBordaScores:  [3]int{0, 0, 0},
		TeamLeaderVoteRuleBordaReplies: 0,
		TeamLeaderDictatorBordaScores:  make(map[string]int),
		TeamLeaderDictatorBordaReplies: 0,
		ElectedDictator:                "",

		ChairExpectedActionProposals: 4, // default to 4 agents
		ChairReceiveActionProposals:  0,
		ChairActionScoreMap:          nil,
		ChairActionByKey:             nil,
		ChairPhase3Ready:             false,
	}
}

// SERVER INVOKES THIS EVERY ROUND, PASSES GAME STATE IN HERE SO AGENTS CAN DECIDE
func (bga *BaseGameAgent) StartRound() {
	// Debug: Print assigned actions
	if bga.hero != nil && len(bga.AssignedActions) > 0 {
		actionNames := make([]string, len(bga.AssignedActions))
		for i, a := range bga.AssignedActions {
			actionNames[i] = infra.ActionName[a]
		}
		fmt.Printf("[%s] (%s) assigned actions: %v\n", bga.hero.GetName(), bga.Name, actionNames)
	}

	switch bga.Role {
	case ControllerLeaderRole:
		//TODO: If role is Controller, broadcast synchronous messages to all agents to get their proposals
		bga.BroadcastSynchronousMessage(bga.GetRequestRoundProposalsMessage())
		// Team leader (chair) build their proposals
		proposal := bga.buildProposalsFor(bga.GetHeroType())
		req := bga.GetRequestRoundActionMessage(proposal)

		// Now broadcast a synchornous message to all agents about your proposal (to include team leader's own proposal)
		bga.BroadcastSynchronousMessage(req)
		bga.SendSynchronousMessage(req, bga.GetID())

		return
	default:
		// Other roles do nothing for now
		bga.ChairPhase3Ready = true
		return
	}

}

// Build proposals for round action, RANDOM FOR NOW
func (bga *BaseGameAgent) buildProposalsFor(ht hero.HeroType) []RoundAction {
	directions := []infra.Direction{infra.North, infra.East, infra.South, infra.West}
	rand.Shuffle(len(directions), func(i, j int) { directions[i], directions[j] = directions[j], directions[i] })

	proposals := make([]RoundAction, 0, 3)
	for i := 0; i < 3 && i < len(directions); i++ {
		proposals = append(proposals, RoundAction{
			// TODO: Change this to a single action when actions are consolidated to one struct
			Action:   infra.NoAction,
			Dir:      directions[i],
			HeroType: ht,
		})
	}
	return proposals
}

func (bga *BaseGameAgent) GetChairPhase3Ready() bool {
	return bga.ChairPhase3Ready
}
