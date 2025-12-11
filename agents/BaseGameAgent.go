package agents

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/google/uuid"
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
	*agent.BaseAgent[IGameAgent] `json:"-"`
	hero                         hero.IHero   `json:"-"`
	WinningAction                infra.Action `json:"-"`
	Name                         string
	Role                         Role `json:"-"`
	Loot                         int
	HeroEnergies                 map[hero.HeroType]int            `json:"-"`
	HeroPositions                map[hero.HeroType]infra.Position `json:"-"`

	Self IGameAgent `json:"-"`

	experimentConfig *ExperimentConfig `json:"-"`

	gameState GameState `json:"-"`

	// 2 assigned actions at start of Phase 3
	AssignedActions []infra.Action `json:"-"`

	ValidActions map[hero.HeroType][]infra.Action `json:"-"` // map of heroes to actions indicating whether they're valid this turn

	// For phase 1 and 2
	VotingRules string `json:"-"`
	LootRule    string `json:"-"`
	PenaltyRule string `json:"-"`

	ChairCountMap         map[string]int `json:"-"`
	ChairCountVoteReplies int            `json:"-"`
	ChairCountNumAgents   int            `json:"-"`
	ChairResults          []string       `json:"-"`
	ChairPhase1Ready      int            `json:"-"`

	TeamLeaderVoteRuleOptions [3]string `json:"-"`
	TeamLeaderVoteRuleTally   [3]int    `json:"-"`
	TeamLeaderVoteReplies     [4]int    `json:"-"`

	TeamLeaderLootOptions [3]string `json:"-"`
	TeamLeaderLootTally   [3]int    `json:"-"`

	TeamLeaderPenaltyOptions [3]string `json:"-"`
	TeamLeaderPenaltyTally   [3]int    `json:"-"`

	// Borda voting for meta-vote
	TeamLeaderVoteRuleBordaScores  [3]int `json:"-"`
	TeamLeaderVoteRuleBordaReplies int    `json:"-"`

	// Borda voting for loot distribution (ranked choice)
	TeamLeaderLootBordaScores  [3]int `json:"-"`
	TeamLeaderLootBordaReplies int    `json:"-"`

	// Borda voting for penalty (ranked choice)
	TeamLeaderPenaltyBordaScores  [3]int `json:"-"`
	TeamLeaderPenaltyBordaReplies int    `json:"-"`

	// Dictatorship election
	TeamLeaderDictatorBordaScores  map[string]int `json:"-"`
	TeamLeaderDictatorBordaReplies int            `json:"-"`
	ElectedDictator                string         `json:"-"`

	// For phase 3
	ChairExpectedActionProposals int                    `json:"-"`
	ChairReceiveActionProposals  int                    `json:"-"`
	ChairActionScoreMap          map[string]int         `json:"-"`
	ChairActionByKey             map[string]RoundAction `json:"-"`
	ChairPhase3Ready             bool                   `json:"-"`

	IsControllerOfLastAction bool `json:"-"`

	// Penalty tracking
	SkippedAgent     uuid.UUID         `json:"-"`
	StrikeCount      map[uuid.UUID]int `json:"-"`
	StrikedOutAgents []uuid.UUID       `json:"-"`

	// DO NOT ACCESS THESE FIELDS DIRECTLY IN YOUR STRATEGY, USE THEIR HELPER FUNCTIONS
	previousRoundAgentProposals       map[string][]RoundAction `json:"-"`
	privateCurrentRoundAgentProposals map[string][]RoundAction `json:"-"`

	LastConfirmedAction             *RoundAction `json:"-"` // Needed for Phase 3 confirm action
	LastConfirmedActionAccepted     bool         `json:"-"` // whether the agent accepted the last confirmed action
	WhomControlsLastConfirmedAction string       `json:"-"` // name of agent who has control over the last confirmed action

	RoundsRemaining int                  `json:"-"` // Timer: number of rounds remaining
	AgentUUIDtoName map[uuid.UUID]string `json:"-"` // map of agent UUIDs to names
}

func (bga *BaseGameAgent) SetSelf(self IGameAgent) {
	bga.Self = self
}

func (bga *BaseGameAgent) SetExperimentConfig(cfg *ExperimentConfig) {
	bga.experimentConfig = cfg
}

func (bga *BaseGameAgent) GetExperimentConfig() *ExperimentConfig {
	return bga.experimentConfig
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

func (bga *BaseGameAgent) GetAcceptOrRejectDecisionMessage(accept bool) *AcceptOrRejectDecisionMessage {
	return &AcceptOrRejectDecisionMessage{
		BaseMessage: bga.CreateBaseMessage(),
		Accept:      accept,
	}
}

// Helper function to create a unique key for a RoundAction
func (bga *BaseGameAgent) roundActionKey(s RoundAction) string {
	return fmt.Sprintf("A=%v|H=%v", s.Action, s.HeroType)
}

func uniqueRoundActions(actions []RoundAction, keyFn func(RoundAction) string) []RoundAction {
	seen := make(map[string]bool, len(actions))
	result := make([]RoundAction, 0, len(actions))
	for _, act := range actions {
		k := keyFn(act)
		if seen[k] {
			continue
		}
		seen[k] = true
		result = append(result, act)
	}
	return result
}

func (bga *BaseGameAgent) HandleRequestRoundProposalsMessage(msg *RequestRoundProposalsMessage) {
	// Do nothing if the agent is not playing
	if bga.Role != ControllerLeaderRole && bga.Role != DictatorRole && bga.Role != ControllerRole {
		return
	}

	fmt.Printf("%s: Received RequestRoundProposalsMessage for new round.\n", bga.Name)

	// Create proposal for this round (Only proposes for own hero type currently)
	proposals := bga.getValidProposedActions()

	bga.spendEnergyForRoundVote(len(proposals))

	req := bga.GetRequestRoundActionMessage(proposals)

	bga.BroadcastSynchronousMessage(req)
}

func (bga *BaseGameAgent) HandleRequestRoundActionMessage(msg *RequestRoundActionMessage) {

	// Only the Team Leader tallies and decides
	if (bga.Role != ControllerLeaderRole && bga.Role != DictatorRole) || (bga.Role == ControllerLeaderRole && bga.VotingRules == "dictatorship") {
		return
	}

	// Debug print all proposal actions rankings
	fmt.Printf("Agent %s: Proposed Actions (ranked):\n", bga.AgentUUIDtoName[msg.GetSender()])
	for i, action := range msg.ProposedRoundActions {
		fmt.Printf("  #%d -> Action=%v, Hero=%v\n",
			i+1,
			infra.ActionName[action.Action],
			hero.HeroName[action.HeroType])
	}

	if bga.privateCurrentRoundAgentProposals == nil {
		bga.privateCurrentRoundAgentProposals = make(map[string][]RoundAction)
	}

	proposerName := bga.AgentUUIDtoName[msg.GetSender()]

	bga.privateCurrentRoundAgentProposals[proposerName] = msg.ProposedRoundActions

	// Ensure chair-side variables for keeping track of vote count is initialised
	if bga.ChairActionScoreMap == nil {
		bga.ChairActionScoreMap = make(map[string]int)
	}
	if bga.ChairActionByKey == nil {
		bga.ChairActionByKey = make(map[string]RoundAction)
	}

	// Check if proposer is banned from voting
	skip := false
	for _, bannedUUID := range bga.StrikedOutAgents {
		if bannedUUID == msg.GetSender() {
			skip = true
			fmt.Printf("Chair %s: Ignoring proposals from banned agent %s.\n", bga.Name, bga.AgentUUIDtoName[msg.GetSender()])
		}
	}
	if msg.GetSender() == bga.SkippedAgent {
		skip = true
		fmt.Printf("Chair %s: Ignoring proposals from agent %s who is skipped this round.\n", bga.Name, bga.AgentUUIDtoName[msg.GetSender()])
		bga.SkippedAgent = uuid.Nil // reset skip after use
	}

	if !skip {
		invalidLen := true
		if bga.VotingRules == "ranked_choice" {
			if len(msg.ProposedRoundActions) <= 4 && len(msg.ProposedRoundActions) >= 1 {
				invalidLen = false
			}
		} else {
			invalidLen = len(msg.ProposedRoundActions) != 1
		}
		duplicateActions := false
		if bga.VotingRules == "ranked_choice" {
			if len(msg.ProposedRoundActions) > 0 {
				if len(uniqueRoundActions(msg.ProposedRoundActions, bga.roundActionKey)) != len(msg.ProposedRoundActions) {
					duplicateActions = true
				}
			}
		}
		if invalidLen {
			fmt.Printf("Chair %s: Ignoring proposals from %s due to invalid length (%d).\n",
				bga.Name, proposerName, len(msg.ProposedRoundActions))
		}
		if duplicateActions {
			fmt.Printf("Chair %s: Ignoring proposals from %s due to duplicate ranked actions.\n",
				bga.Name, proposerName)
		}

		// === NEW: different behaviour depending on voting rule ===
		switch bga.VotingRules {
		case "simple_majority":
			// Each agent's TOP choice (index 0) counts as 1 vote.
			if len(msg.ProposedRoundActions) > 0 && !invalidLen && !duplicateActions {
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
			if !invalidLen && !duplicateActions {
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

		// move the votes so that they can be used in the next round
		bga.previousRoundAgentProposals = bga.privateCurrentRoundAgentProposals
		bga.privateCurrentRoundAgentProposals = nil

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
	// Do nothing if the agent is not playing
	if bga.Role != ControllerLeaderRole && bga.Role != DictatorRole && bga.Role != ControllerRole {
		return
	}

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

	// Check if action.Action is included in the list of assignedActions, unless the owning hero has exited
	bga.IsControllerOfLastAction = false

	// If the hero that owns this action has already exited, treat this action as free for anyone to execute.
	freeAction := false
	if bga.gameState.AgentToHeroMap != nil {
		for _, h := range bga.gameState.AgentToHeroMap {
			if h != nil && h.GetHeroType() == action.HeroType && h.HasExited() {
				freeAction = true
				break
			}
		}
	}

	if freeAction {
		bga.IsControllerOfLastAction = true
	} else {
		for _, assigned := range bga.AssignedActions {
			if action.Action == assigned {
				bga.IsControllerOfLastAction = true
				break
			}
		}
	}

	// Everyone other than the winning agent keeps the action/direction decided upon from the completed vote
	if bga.IsControllerOfLastAction {
		bga.WinningAction = action.Action
	} else {
		bga.WinningAction = infra.NoAction
	}
}

func (bga *BaseGameAgent) HandleAcceptOrRejectDecisionMessage(msg *AcceptOrRejectDecisionMessage) {
	bga.WhomControlsLastConfirmedAction = bga.AgentUUIDtoName[msg.GetSender()]
	bga.LastConfirmedActionAccepted = msg.Accept

	// Chair tracks who accepted/rejected
	if (bga.Role == ControllerLeaderRole && bga.VotingRules != "dictatorship") || (bga.Role == DictatorRole && bga.VotingRules == "dictatorship") {
		if msg.Accept {
			fmt.Printf("Chair %s: Agent %s ACCEPTED the last confirmed action.\n", bga.Name, bga.WhomControlsLastConfirmedAction)
		} else {
			// Track depending on decided penalty rule
			if bga.PenaltyRule == "skip_next_vote" {
				fmt.Printf("Chair %s: Agent %s REJECTED the last confirmed action. They will SKIP their next vote.\n", bga.Name, bga.WhomControlsLastConfirmedAction)
				// Mark agent to skip next vote
				bga.SkippedAgent = msg.GetSender()
			} else if bga.PenaltyRule == "three_strikes_ban" {
				// Add to count of strikes
				if bga.StrikeCount[msg.GetSender()] == 2 {
					fmt.Printf("Chair %s: Agent %s REJECTED the last confirmed action. They have 3 STRIKES and are BANNED from voting for the rest of the game.\n", bga.Name, bga.WhomControlsLastConfirmedAction)
					bga.StrikedOutAgents = append(bga.StrikedOutAgents, msg.GetSender())
				} else {
					bga.StrikeCount[msg.GetSender()]++
					fmt.Printf("Chair %s: Agent %s REJECTED the last confirmed action. They have %d STRIKE(S).\n", bga.Name, bga.WhomControlsLastConfirmedAction, bga.StrikeCount[msg.GetSender()])
				}
			} else if bga.PenaltyRule == "lose_10percent_loot" {
				// They will lose energy
				fmt.Printf("Chair %s: Agent %s REJECTED the last confirmed action. They will LOSE 10 energy.\n", bga.Name, bga.WhomControlsLastConfirmedAction)
			}
		}
	} else {
		bga.LastConfirmedActionAccepted = false
	}
	fmt.Printf("%s: Acknowledged %s has %s the last confirmed action.\n",
		bga.Name, bga.WhomControlsLastConfirmedAction, map[bool]string{true: "accepted", false: "rejected"}[msg.Accept])
}

func (bga *BaseGameAgent) GetHeroType() hero.HeroType {
	if bga.hero == nil {
		return hero.Dwarf // default
	} else {
		return bga.hero.GetHeroType()
	}
}

func (bga *BaseGameAgent) SetAssignedHero(h hero.IHero) {
	bga.hero = h
}

func (bga *BaseGameAgent) GetAssignedHero() hero.IHero {
	return bga.hero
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

func (bga *BaseGameAgent) GetPenaltyRules() string {
	return bga.PenaltyRule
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

func (bga *BaseGameAgent) GetLootBalance() int {
	return bga.Loot
}

func (bga *BaseGameAgent) SetLootBalance(amount int) {
	if amount < 0 {
		amount = 0
	}
	bga.Loot = amount
}

func (bga *BaseGameAgent) AdjustLootBalance(delta int) {
	bga.Loot += delta
	if bga.Loot < 0 {
		bga.Loot = 0
	}
}

func (bga *BaseGameAgent) GetEnergyBalance() int {
	if bga.hero == nil {
		return 0
	}
	return bga.hero.GetEnergy()
}

func (bga *BaseGameAgent) SetEnergyBalance(amount int) {
	if bga.hero != nil {
		bga.hero.SetEnergy(amount)
	}
}

func (bga *BaseGameAgent) SpendEnergy(cost int) bool {
	if bga.hero == nil {
		return false
	}
	return bga.hero.SpendEnergy(cost)
}

func (bga *BaseGameAgent) spendEnergyForRoundVote(proposalCount int) bool {
	// Cost is linear in proposals contributed, but ranked_choice (Borda) counts half.
	cost := proposalCount

	if bga.VotingRules == "ranked_choice" {
		cost = (proposalCount) / 2
	}

	if cost < 0 {
		cost = 0
	}

	spent := bga.SpendEnergy(cost)
	if spent {
		fmt.Printf("Agent %s spent %d energy for round vote (remaining %d)\n", bga.Name, cost, bga.GetEnergyBalance())
	} else {
		fmt.Printf("Agent %s: did not spend energy for round vote (remaining %d)\n", bga.Name, bga.GetEnergyBalance())
	}
	return spent
}

func (bga *BaseGameAgent) GetLootRule() string {
	return bga.LootRule
}

func (bga *BaseGameAgent) GetPenaltyRule() string {
	return bga.PenaltyRule
}

func (bga *BaseGameAgent) SetLootRule(rule string) {
	bga.LootRule = rule
}

func (bga *BaseGameAgent) SetPenaltyRule(rule string) {
	bga.PenaltyRule = rule
}

func (bga *BaseGameAgent) SetExpectedActionProposals(expected int) {
	if expected < 0 {
		expected = 0
	}
	bga.ChairExpectedActionProposals = expected
}

func (bga *BaseGameAgent) SetRoundsRemaining(rounds int) {
	bga.RoundsRemaining = rounds
}

func (bga *BaseGameAgent) SetVisibleHeroEnergy(energies map[hero.HeroType]int) {
	if energies == nil {
		bga.HeroEnergies = nil
		return
	}
	bga.HeroEnergies = make(map[hero.HeroType]int, len(energies))
	for k, v := range energies {
		bga.HeroEnergies[k] = v
	}
}

func (bga *BaseGameAgent) GetVisibleHeroEnergy() map[hero.HeroType]int {
	return bga.HeroEnergies
}

func (bga *BaseGameAgent) SetVisibleHeroPositions(positions map[hero.HeroType]infra.Position) {
	if positions == nil {
		bga.HeroPositions = nil
		return
	}
	bga.HeroPositions = make(map[hero.HeroType]infra.Position, len(positions))
	for k, v := range positions {
		bga.HeroPositions[k] = v
	}
}

func (bga *BaseGameAgent) GetVisibleHeroPositions() map[hero.HeroType]infra.Position {
	return bga.HeroPositions
}

func (bga *BaseGameAgent) SetAgentUUIDtoNameMap(AgentUUIDtoName map[uuid.UUID]string) {
	bga.AgentUUIDtoName = AgentUUIDtoName
}

// constructor for BaseGameAgent
func GetBaseGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], name string) *BaseGameAgent {
	return &BaseGameAgent{
		BaseAgent:                 agent.CreateBaseAgent(funcs),
		Name:                      name,
		Loot:                      infra.DefaultInitialLoot,
		LootRule:                  "",
		HeroEnergies:              make(map[hero.HeroType]int),
		Role:                      VoterRole,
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

		previousRoundAgentProposals:       nil,
		privateCurrentRoundAgentProposals: nil,

		SkippedAgent:     uuid.Nil,
		StrikeCount:      make(map[uuid.UUID]int),
		StrikedOutAgents: []uuid.UUID{},
	}
}

// SERVER INVOKES THIS EVERY ROUND, PASSES GAME STATE IN HERE SO AGENTS CAN DECIDE
func (bga *BaseGameAgent) StartRound() {

	if bga.hero == nil {
		// Do nothing if inactive; chair/dictator shouldn't block the server loop
		if bga.Role == ControllerLeaderRole || bga.Role == DictatorRole {
			bga.ChairPhase3Ready = true
		}
		return
	}
	// Agents that have left the map still need to coordinate and approve actions they own,
	// so keep them in the round flow even if their hero has exited.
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
		proposal := bga.getValidProposedActions()
		req := bga.GetRequestRoundActionMessage(proposal)

		bga.spendEnergyForRoundVote(len(proposal))
		bga.BroadcastSynchronousMessage(req)
		bga.SendSynchronousMessage(req, bga.GetID())

		return
	case DictatorRole:
		// Dictator creates its own proposals and sends to self only (only its own proposals count)
		proposal := bga.getValidProposedActions()
		req := bga.GetRequestRoundActionMessage(proposal)

		bga.spendEnergyForRoundVote(len(proposal))
		bga.SendSynchronousMessage(req, bga.GetID())
		return
	default:
		return
	}
}

// Build proposals for round action: pick own hero and a random valid action from the hero's current options.
func (bga *BaseGameAgent) BuildProposalsFor() []RoundAction {
	validActionMap := bga.GetValidActions()
	validActions := validActionMap[bga.GetHeroType()]
	if len(validActions) == 0 {
		return []RoundAction{}
	}

	chosenAction := validActions[rand.Intn(len(validActions))]

	return []RoundAction{{
		Action:   chosenAction,
		HeroType: bga.GetHeroType(),
	}}
}

func (bga *BaseGameAgent) GetChairPhase3Ready() bool {
	// Non-chairs or chairs during dictatorships can never indicate to server everyone else is ready
	if (bga.Role != ControllerLeaderRole && bga.Role != DictatorRole) || (bga.Role == ControllerLeaderRole && bga.VotingRules == "dictatorship") {
		return false
	}

	return bga.ChairPhase3Ready
}

// This needs overriding by UserGameAgent to implement strategy
// Default implementation is 50/50 random accept/reject
// This will only be called when the agent is the controller of the winning action
func (bga *BaseGameAgent) AcceptOrRejectWinningAction(winningAction RoundAction) bool {
	// Dictator always accepts
	if bga.Role == DictatorRole {
		return true
	} else {
		// Random 50/50
		return rand.Intn(2) == 0
	}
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

	accept := bga.Self.AcceptOrRejectWinningAction(*bga.LastConfirmedAction)
	acknowledgeMsg := bga.GetAcceptOrRejectDecisionMessage(accept)
	bga.WhomControlsLastConfirmedAction = bga.Name
	bga.LastConfirmedActionAccepted = accept

	if accept {
		fmt.Printf("%s: Server asked me to perform winning action; I ACCEPT. Action=%v, Hero=%v\n",
			bga.Name,
			infra.ActionName[bga.LastConfirmedAction.Action],
			hero.HeroName[bga.LastConfirmedAction.HeroType],
		)
		bga.BroadcastSynchronousMessage(acknowledgeMsg)
		return *bga.LastConfirmedAction, true // gives the server the action to perform when agent said yes.
	}
	fmt.Printf("%s: Server asked me to perform winning action; I REFUSE.\n", bga.Name)
	bga.BroadcastSynchronousMessage(acknowledgeMsg)
	// Lose energy
	if bga.PenaltyRule == "lose_10percent_loot" {
		bga.SpendEnergy(10)
		fmt.Printf("%s: I lost 10 energy due to rejecting the last confirmed action. New energy: %d\n", bga.Name, bga.GetEnergyBalance())
	}

	// If chair, keep track of your own penalty
	if (bga.Role == ControllerLeaderRole && bga.VotingRules != "dictatorship") || (bga.Role == DictatorRole && bga.VotingRules == "dictatorship") {
		if !accept {
			// Track depending on decided penalty rule
			if bga.PenaltyRule == "skip_next_vote" {
				fmt.Printf("Chair %s: I REJECTED the last confirmed action. I will SKIP my next vote.\n", bga.Name)
				// Mark self to skip next vote
				bga.SkippedAgent = bga.GetID()
			} else if bga.PenaltyRule == "three_strikes_ban" {
				// Add to count of strikes
				bga.StrikeCount[bga.GetID()]++
				if bga.StrikeCount[bga.GetID()] >= 3 {
					fmt.Printf("Chair %s: I REJECTED the last confirmed action. I have 3 STRIKES and am BANNED from voting for the rest of the game.\n", bga.Name)
					bga.StrikedOutAgents = append(bga.StrikedOutAgents, bga.GetID())
				} else {
					fmt.Printf("Chair %s: I REJECTED the last confirmed action. I have %d STRIKE(S).\n", bga.Name, bga.StrikeCount[bga.GetID()])
				}
			} else if bga.PenaltyRule == "lose_10percent_loot" {
				fmt.Printf("Chair %s: I REJECTED the last confirmed action. I will LOSE 10 energy.\n", bga.Name)
			}
		}
	}

	return RoundAction{}, false
}

// Helper: Find nearest tile from a list
func (bga *BaseGameAgent) FindNearestTile(tiles []*infra.Tile) *infra.Tile {
	if len(tiles) == 0 {
		return nil
	}

	if bga.hero == nil {
		return nil
	}
	myPos := bga.hero.GetPos()
	nearest := tiles[0]
	minDist := math.MaxInt
	for _, tile := range tiles {
		dist := bga.distance(myPos, tile.Pos)
		if dist < minDist {
			minDist = dist
			nearest = tile
		}
	}

	return nearest
}

// Helper: Calculate Manhattan distance
func (bga *BaseGameAgent) distance(pos1, pos2 infra.Position) int {
	dx := pos1.X - pos2.X
	dy := pos1.Y - pos2.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

// Helper: Get direction towards target tile
func (bga *BaseGameAgent) tileDirection(target *infra.Tile) infra.Direction {
	if target == nil {
		return infra.NoDirection
	}
	if bga.hero == nil {
		return infra.NoDirection
	}

	dx := target.Pos.X - bga.hero.GetPos().X
	dy := target.Pos.Y - bga.hero.GetPos().Y

	// Handle wrap-around (Pac-Man style) - choose shortest path
	// Calculate both direct and wrap-around distances, choose shorter
	dxDirect := abs(dx)
	dxWrap := abs(dx + infra.GridSize)
	if abs(dx-infra.GridSize) < dxWrap {
		dxWrap = abs(dx - infra.GridSize)
	}
	if dxWrap < dxDirect {
		if dx > 0 {
			dx -= infra.GridSize
		} else {
			dx += infra.GridSize
		}
	}

	dyDirect := abs(dy)
	dyWrap := abs(dy + infra.GridSize)
	if abs(dy-infra.GridSize) < dyWrap {
		dyWrap = abs(dy - infra.GridSize)
	}
	if dyWrap < dyDirect {
		if dy > 0 {
			dy -= infra.GridSize
		} else {
			dy += infra.GridSize
		}
	}

	// Prefer horizontal or vertical movement
	if abs(dx) > abs(dy) {
		if dx > 0 {
			return infra.East
		}
		return infra.West
	} else {
		if dy > 0 {
			return infra.South
		}
		return infra.North
	}
}

// Helper: Absolute value
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (bga *BaseGameAgent) GetPreviousRoundVotes() map[string][]RoundAction {
	return bga.previousRoundAgentProposals
}

func (bga *BaseGameAgent) SetPreviousRoundVotes(votes map[string][]RoundAction) {
	bga.previousRoundAgentProposals = votes
}

func (bga *BaseGameAgent) GetGameState() GameState {
	return bga.gameState
}

func (bga *BaseGameAgent) SetGameState(gameState GameState) {
	bga.gameState = gameState
}

func (bga *BaseGameAgent) getValidProposedActions() []RoundAction {
	proposals := bga.Self.BuildProposalsFor()
	filteredProposals := []RoundAction{}

	for _, roundActions := range proposals {
		validActions := bga.GetValidActions()[roundActions.HeroType]
		for _, action := range validActions {
			if action == roundActions.Action {
				filteredProposals = append(filteredProposals, roundActions)
			}
		}
	}

	return filteredProposals
}

func (bga *BaseGameAgent) GetDictatorHeirarchy() []string {
	scores := bga.TeamLeaderDictatorBordaScores

	agentIDs := make([]string, 0, len(scores))

	for agentID := range scores {
		agentIDs = append(agentIDs, agentID)
	}
	sort.SliceStable(agentIDs, func(i, j int) bool {
		return scores[agentIDs[i]] < scores[agentIDs[j]]
	})

	fmt.Println(agentIDs)
	return agentIDs
}

// Scheduler functions
func (bga *BaseGameAgent) StartOfIteration() {}
func (bga *BaseGameAgent) EndOfIteration()   {}
func (bga *BaseGameAgent) StartOfRound()     {}
func (bga *BaseGameAgent) EndOfRound()       {}
