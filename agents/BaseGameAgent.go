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
	hero          hero.IHero
	WinningAction infra.Action
	Name          string
	Role          Role

	// 2 assigned actions at start of Phase 3
	AssignedActions []infra.Action

	ValidActions map[hero.HeroType][]infra.Action // map of heroes to actions indicating whether they're valid this turn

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

	LastConfirmedAction      *RoundAction ///// this is needde for the confirm do action pahse3
	IsControllerOfLastAction bool
	AcceptWinningAction      bool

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

func (bga *BaseGameAgent) SetValidActions(validActions map[hero.HeroType][]infra.Action) {
	bga.ValidActions = validActions
}

func (bga *BaseGameAgent) GetValidActions() map[hero.HeroType][]infra.Action {
	return bga.ValidActions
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

// Helper function to create a unique key for a RoundAction
func (bga *BaseGameAgent) roundActionKey(s RoundAction) string {
	return fmt.Sprintf("A=%v|H=%v", s.Action, s.HeroType)
}

func (bga *BaseGameAgent) HandleRequestRoundProposalsMessage(msg *RequestRoundProposalsMessage) {
	fmt.Printf("%s: Received RequestRoundProposalsMessage for new round.\n", bga.Name)
	// Create proposal for this round (Only proposes for own hero type currently)
	proposals := bga.BuildProposalsFor(bga.GetHeroType())
	req := bga.GetRequestRoundActionMessage(proposals)

	bga.BroadcastSynchronousMessage(req)
}

func (bga *BaseGameAgent) HandleRequestRoundActionMessage(msg *RequestRoundActionMessage) {

	// Only the Team Leader tallies and decides
	if (bga.Role != ControllerLeaderRole && bga.Role != DictatorRole) || (bga.Role == ControllerLeaderRole && bga.VotingRules == "dictatorship") {
		return
	}

	// Debug print all proposal actions rankings
	fmt.Printf("Agent %s: Proposed Actions (ranked):\n", msg.GetSender())
	for i, action := range msg.ProposedRoundActions {
		fmt.Printf("  #%d -> Action=%v, Hero=%v\n",
			i+1,
			infra.ActionName[action.Action],
			hero.HeroName[action.HeroType])
	}

	// Ensure chair-side variables for keeping track of vote count is initialised
	if bga.ChairActionScoreMap == nil {
		bga.ChairActionScoreMap = make(map[string]int)
	}
	if bga.ChairActionByKey == nil {
		bga.ChairActionByKey = make(map[string]RoundAction)
	}

	// === NEW: different behaviour depending on voting rule ===
	switch bga.VotingRules {
	case "simple_majority":
		// Each agent's TOP choice (index 0) counts as 1 vote.
		if len(msg.ProposedRoundActions) > 0 {
			top := msg.ProposedRoundActions[0]
			key := bga.roundActionKey(top)

			// Count one vote for this action
			bga.ChairActionScoreMap[key] += 1

			// Remember the actual RoundAction for this key
			if _, exists := bga.ChairActionByKey[key]; !exists {
				bga.ChairActionByKey[key] = top
			}
		}

	default:
		// Ranked/Borda scoring (existing behaviour)
		n := len(msg.ProposedRoundActions)
		for i, action := range msg.ProposedRoundActions {
			key := bga.roundActionKey(action)

			// Borda: top gets n points, second gets n-1, etc.
			bga.ChairActionScoreMap[key] += (n - i)

			// Store representative action for this key
			if _, exists := bga.ChairActionByKey[key]; !exists {
				bga.ChairActionByKey[key] = action
			}
		}
	}

	bga.ChairReceiveActionProposals++
	// When all proposals are in, decide the winning Action and broadcast it
	fmt.Printf("Chair %s: Received %d/%d action proposals.\n",
		bga.Name,
		bga.ChairReceiveActionProposals,
		bga.ChairExpectedActionProposals,
	)
	if bga.ChairReceiveActionProposals == bga.ChairExpectedActionProposals {
		if len(bga.ChairActionByKey) == 0 {
			fmt.Printf("Chair %s: No valid proposals received this round; skipping action.\n", bga.Name)
			bga.SignalMessagingComplete()
			bga.ChairPhase3Ready = true
			return
		}

		var confirmed RoundAction

		if bga.VotingRules == "simple_majority" {
			// === Simple majority using existing DecideMajority helper ===

			// Map keys -> slice indices so we can reuse DecideMajority
			keys := make([]string, 0, len(bga.ChairActionScoreMap))
			tallies := make([]int, 0, len(bga.ChairActionScoreMap))

			for k, v := range bga.ChairActionScoreMap {
				keys = append(keys, k)
				tallies = append(tallies, v)
			}

			// Use existing Phase-2 majority helper.
			// voteType "actions" will go through the default branch of ResolveTie (random).
			winnerIdx := bga.DecideMajority("actions", tallies)
			bestKey := keys[winnerIdx]

			confirmed = bga.ChairActionByKey[bestKey]

			fmt.Printf("Chair %s: All proposals received. Winning Action (simple majority, votes=%d): Action=%v, Hero=%v\n",
				bga.Name, tallies[winnerIdx],
				infra.ActionName[confirmed.Action],
				hero.HeroName[confirmed.HeroType],
			)

		} else {
			// === Existing Borda logic for ranked_choice / dictatorship ===
			bestKey := ""
			bestScore := -1
			for k, v := range bga.ChairActionScoreMap {
				if v > bestScore {
					bestScore = v
					bestKey = k
				}
			}

			confirmed = bga.ChairActionByKey[bestKey]

			fmt.Printf("Chair %s: All proposals received. Winning Action (Borda score=%d): Action=%v, Hero=%v\n",
				bga.Name, bestScore,
				infra.ActionName[confirmed.Action],
				hero.HeroName[confirmed.HeroType],
			)
		}

		// Broadcast the FINAL winning action to everyone
		confirmMsg := bga.GetReplyConfirmedRoundActionMessage(confirmed)
		bga.BroadcastSynchronousMessage(confirmMsg)
		// Ensure the controller leader (or dictator) processes the confirmation as well.
		bga.SendSynchronousMessage(confirmMsg, bga.GetID())
		bga.SignalMessagingComplete()

		// Phase 3 is ready from the chair's perspective
		bga.ChairPhase3Ready = true

	}
}

// Function to handle receiving the confirmed round action from the chair(team leader)
func (bga *BaseGameAgent) HandleReplyConfirmedRoundActionMessage(msg *ReplyConfirmedRoundActionMessage) {
	action := msg.ConfirmedRoundAction

	// Everyone logs what the chair decided.
	fmt.Printf("%s: Confirmed round Action -> Action=%v, Hero=%v\n",
		bga.Name,
		infra.ActionName[action.Action],
		hero.HeroName[action.HeroType],
	)

	// Store the winning action globally so the server can later ask us about it.
	bga.LastConfirmedAction = &action

	// Mark the agent that is assigned the hero in the winning action using a boolean variable that the server can query later.

	// check if agents assigned actions is matches actions.dir and action.action
	// TODO: change ot reflect the new aciton struct.

	// Check if action.Action is included in the list of assignedActions
	bga.IsControllerOfLastAction = false
	for i := range 2 {
		if action.Action == bga.AssignedActions[i] {
			bga.IsControllerOfLastAction = true
		}
	}

	// Everyone other than the winning agent keeps the action/direction decided upon from the completed vote
	if bga.IsControllerOfLastAction {
		bga.WinningAction = action.Action
	} else {
		bga.WinningAction = infra.NoAction
	}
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

func (bga *BaseGameAgent) GetVotingRules() string {
	return bga.VotingRules
}

func (bga *BaseGameAgent) ResetStartRound() {
	// Reset last round's winning action info
	bga.LastConfirmedAction = nil
	bga.IsControllerOfLastAction = false

	// Reset chair-side state for new round
	if bga.Role == ControllerLeaderRole || bga.Role == DictatorRole {
		bga.ChairReceiveActionProposals = 0
		bga.ChairActionScoreMap = nil
		bga.ChairActionByKey = nil
		bga.ChairPhase3Ready = false
	}
}

// constructor for BaseGameAgent
func GetBaseGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], name string, role Role) *BaseGameAgent {
	return &BaseGameAgent{
		BaseAgent:                 agent.CreateBaseAgent(funcs),
		Name:                      name,
		Role:                      role,
		AssignedActions:           []infra.Action{},
		ValidActions:              make(map[hero.HeroType][]infra.Action),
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

		AcceptWinningAction: true, //////////// for user to use strategy and tell do or ont action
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
		// Don't do anything if voting rule is dictatorship
		if bga.VotingRules == "dictatorship" {
			return
		}

		// If role is ControllerLeader, broadcast synchronous messages to all agents to get their proposals
		bga.BroadcastSynchronousMessage(bga.GetRequestRoundProposalsMessage())

		// Team leader (chair) builds their own proposals
		proposal := bga.BuildProposalsFor(bga.GetHeroType())
		req := bga.GetRequestRoundActionMessage(proposal)

		// Broadcast the chair's own proposal as well (so it's counted in Borda)
		bga.BroadcastSynchronousMessage(req)
		bga.SendSynchronousMessage(req, bga.GetID())

		return
	case DictatorRole:
		// Dictator creates its own proposals and sends to self only (only its own proposals count)
		proposal := bga.BuildProposalsFor(bga.GetHeroType())
		req := bga.GetRequestRoundActionMessage(proposal)

		bga.SendSynchronousMessage(req, bga.GetID())
		return
	default:
		return
	}
}

// Build proposals for round action: pick own hero and a random valid action from the hero's current options.
func (bga *BaseGameAgent) BuildProposalsFor(ht hero.HeroType) []RoundAction {
	validActionMap := bga.GetValidActions()
	validActions := validActionMap[ht]
	if len(validActions) == 0 {
		return []RoundAction{}
	}

	chosenAction := validActions[rand.Intn(len(validActions))]

	return []RoundAction{{
		Action:   chosenAction,
		HeroType: ht,
	}}
}

func (bga *BaseGameAgent) GetChairPhase3Ready() bool {
	// Non-chairs or chairs during dictatorships can never indicate to server everyone else is ready
	if (bga.Role != ControllerLeaderRole && bga.Role != DictatorRole) || (bga.Role == ControllerLeaderRole && bga.VotingRules == "dictatorship") {
		return false
	}

	return bga.ChairPhase3Ready
}

// PerformProposedAction is only called by the SERVER.
// Only the agent which controls the hero in the winning action should
// actually return (action, true). Everyone else returns (_, false).
func (bga *BaseGameAgent) PerformProposedAction() (RoundAction, bool) {
	// If we don't control the winning hero, we cannot perform the action.
	// these vals are set from HandleReplyConfirmedRoundActionMessage

	if bga.LastConfirmedAction == nil || !bga.IsControllerOfLastAction {
		return RoundAction{}, false
	}

	accept := bga.AcceptWinningAction // Placeholder value (always true), UserGameAgent overrides can change this to implement strategy

	if accept {
		fmt.Printf("%s: Server asked me to perform winning action; I ACCEPT. Action=%v, Hero=%v\n",
			bga.Name,
			infra.ActionName[bga.LastConfirmedAction.Action],
			hero.HeroName[bga.LastConfirmedAction.HeroType],
		)
		return *bga.LastConfirmedAction, true // gives the server the action to perform when agent said yes.
	}

	fmt.Printf("%s: Server asked me to perform winning action; I REFUSE.\n", bga.Name)
	return RoundAction{}, false
}
