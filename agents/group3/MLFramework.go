package group3

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// =========
// Structure
// =========

type LearningParams struct {
	// Learning rates & tuning params
	Alpha float64 // weight of social influence
	Beta  float64 // weight of energy cost
	Eta   float64 // learning rate for impact
	Kappa float64 // learning rate for outlook
	Gamma float64 // discount factor for future reward
	Eps   float64 // exploration chance

	// Contribution assessment weights
	VoteWeight      float64 // weight of voting alignment
	ExecuteWeight   float64 // weight of action execution
	CustodianWeight float64 // weight of lending action

	// Friendliness assessment weights
	FriendlinessThreshold float64 // threshold for friendliness (default 0.6)
}

var ActionPreconception = map[infra.Action]int{
	infra.ExploreMall:  2,
	infra.UseEscalator: 1,
	infra.Warp:         1,
	infra.AddTime:      1,
	infra.MoveNorth:    0,
	infra.MoveSouth:    0,
	infra.MoveEast:     0,
	infra.MoveWest:     0,
	infra.NoAction:     -1,
}

// ======================
// Game State Observation
// ======================

// Derive "reward" from a set of inputs.
func (g3a *Group3Agent) ComputeImmediateReward(
	lootDelta int,
	movedTowardExit bool,
	energyCost int,
	causedRisk bool,
) float64 {

	reward := 0.0

	reward += float64(lootDelta) * 2.0

	if movedTowardExit {
		reward += 0.5
	} else {
		reward -= 0.2
	}

	var energyCosts int
	for _, energyCost := range infra.ActionCost {
		energyCosts += energyCost
	}

	avgEnergyCost := energyCosts / len(infra.ActionCost)

	reward += float64(avgEnergyCost) - (float64(energyCost) * g3a.Params.Beta) // Reward for selecting lower energy actions

	if causedRisk {
		reward -= 1.0
	}

	return reward
}

// Assess how every other agent has either aided or prohibited our intention
// 1. Voting alignment: Did the agent vote for actions with high Impact?
// 2. Action execution: Did the agent execute an action with high Impact?
// 3. Custodian lending: Did the agent with custody of an action allow it to be used by another?

func (g3a *Group3Agent) AssessAgentContributions() (map[string]float64, bool) {
	agentContributions := make(map[string]float64)

	// Get information about the last turn
	previousVotes := g3a.GetPreviousRoundVotes()

	// 1. Assess voting alignment: Did this agent vote for actions with high Impact?
	for _, agentID := range g3a.AgentList {
		contrib := 0.0

		agentImpacts := g3a.GetImpacts(agentID)
		if votes, exists := previousVotes[agentID]; exists && len(votes) > 0 {
			voteImpactSum := 0.0

			for _, vote := range votes {
				actionIndex := int(vote.Action)
				voteImpactSum += agentImpacts[actionIndex]
			}

			avgVoteImpact := voteImpactSum / float64(len(votes))
			contrib += g3a.Params.VoteWeight * avgVoteImpact

		} else if exists && len(votes) == 0 {
			// Agent didn't vote - slight penalty (not being constructive)
			contrib -= 0.1
		}
		agentContributions[agentID] = contrib
	}

	// 2. Assess action execution: Did this agent execute an action with high Impact?
	lastAction := g3a.LastConfirmedAction
	if lastAction == nil {
		// No last action, so don't update agentContributions
		return agentContributions, false
	}

	// Determine which agent executed the last action
	lastAgentID := g3a.heroToAgentID[lastAction.HeroType]

	lastAgentImpacts := g3a.GetImpacts(lastAgentID)
	lastActionIndex := int(lastAction.Action)

	lastActionImpact := lastAgentImpacts[lastActionIndex]

	agentContributions[lastAgentID] += g3a.Params.ExecuteWeight * lastActionImpact

	// 3. Assess control sharing: Did the agent in control of the last action allow it to be enacted?
	custodianAgentID := g3a.WhomControlsLastConfirmedAction
	if custodianAgentID != lastAgentID {
		// No custodian contribution if they acted upon themselves
		if g3a.LastConfirmedActionAccepted {
			agentContributions[custodianAgentID] += g3a.Params.CustodianWeight * lastActionImpact
		} else {
			agentContributions[custodianAgentID] -= g3a.Params.CustodianWeight * lastActionImpact
		}
	}

	return agentContributions, true
}

// ================
// Learning Methods
// ================

func (g3a *Group3Agent) ScoreAction(
	agentID string,
	action infra.Action,
) float64 {
	baseImpact := g3a.GetImpacts(agentID)[int(action)]

	// Agent trust term
	globalTrust := 0.0
	for _, trust := range g3a.Outlook {
		// Sum our outlook of all agents, equivalent to global trust
		globalTrust += trust
	}

	// Cost to perform action
	energyCost := float64(infra.ActionCost[action])

	// Final score = learned impact + trust of agents – cost penalty
	score := baseImpact +
		g3a.Params.Alpha*globalTrust -
		g3a.Params.Beta*energyCost

	if agentID == g3a.GetName() {
		score *= 1.5
	}

	return score
}

func (g3a *Group3Agent) GetPossibleAgentActions() map[string][]infra.Action {
	agentActions := make(map[string][]infra.Action)
	for _, agentID := range g3a.AgentList {
		agentActions[agentID] = []infra.Action{}
		for _, action := range infra.ActionsList {
			isActionPossible := true // TODO: determine if this action is really possible in the current game-state
			if isActionPossible {
				agentActions[agentID] = append(agentActions[agentID], action)
			}
		}
	}

	return agentActions
}

func (g3a *Group3Agent) ChooseAction(
	getSupports func(agentID string, action infra.Action) map[string]float64, // Measures agents voting to support us
) (agentID string, action infra.Action) {
	possibleAgentActions := g3a.GetPossibleAgentActions()

	// Exploration: random action/hero
	if rand.Float64() < g3a.Params.Eps {
		randomAgent := g3a.AgentList[rand.Intn(len(g3a.AgentList))]
		possibleActions := possibleAgentActions[randomAgent]
		randomAction := possibleActions[rand.Intn(len(possibleActions))]
		return randomAgent, randomAction
	}

	// Exploitation: choose highest score
	bestScore := math.Inf(-1)

	// Should be set as a fallback
	bestAgent := g3a.AgentList[0]                             // First agent in our list
	bestAction := infra.ActionsList[len(infra.ActionsList)-1] // No action (last elem of enum)
	for _, agentID := range g3a.AgentList {
		for _, action := range possibleAgentActions[agentID] {
			score := g3a.ScoreAction(agentID, action)
			if score > bestScore {
				bestScore = score
				bestAgent = agentID
				bestAction = action
			}
		}
	}

	return bestAgent, bestAction
}

// ==============
// Update Weights
// ==============

func (g3a *Group3Agent) UpdateImpact(
	agentID string,
	action infra.Action,
	immediateReward float64,
	futureEstimate float64,
) {
	if agentID == "" {
		return
	}

	fmt.Println("Old impacts:")
	g3a.PrintImpact()

	actionIndex := int(action)

	// Get or create slice directly in the map
	impacts := g3a.GetImpacts(agentID)

	tdError := (immediateReward + g3a.Params.Gamma*futureEstimate) - impacts[actionIndex]
	impacts[actionIndex] += g3a.Params.Eta * tdError

	fmt.Println("New impacts:")
	g3a.PrintImpact()
}

func (g3a *Group3Agent) ResetImpacts() {
	if len(g3a.AgentList) == 0 {
		fmt.Println("[Group 3 ERROR] No agents in list for Impact reset")
		return
	}
	for _, agentID := range g3a.AgentList {
		g3a.Impact[agentID] = make([]float64, len(infra.ActionsList)) // all values default to 0.0
	}
}

func (g3a *Group3Agent) GetImpacts(agentID string) []float64 {
	impacts, ok := g3a.Impact[agentID]
	if !ok {
		impacts = make([]float64, len(infra.ActionsList))
		for i, action := range infra.ActionsList {
			impacts[i] = 0.05 * float64(ActionPreconception[action])
			if agentID == g3a.GetName() {
				impacts[i] *= 2
			}
		}
		g3a.Impact[agentID] = impacts
	}
	return impacts
}

func (g3a *Group3Agent) UpdateOutlook(
	agentID string,
	contribution float64, // positive or negative
) {

	old := g3a.Outlook[agentID]

	newVal := old + g3a.Params.Kappa*contribution

	// Clamp between -1 and +1
	if newVal > 1.0 {
		newVal = 1.0
	}
	if newVal < -1.0 {
		newVal = -1.0
	}

	g3a.Outlook[agentID] = newVal
	g3a.Outlook[g3a.GetName()] = 1.0
}

// ==============
// Top-level call
// ==============

// Call this with the final agent/action outcome of the turn
func (g3a *Group3Agent) LearnFromTurn(
	agentID string,
	action infra.Action,
	immediateReward float64,
	futureEstimate float64,
) {
	fmt.Printf("Learning for agent %s\n", agentID)

	// Update action impact
	g3a.UpdateImpact(agentID, action, immediateReward, futureEstimate)

	fmt.Print("New outlook:\n")
	g3a.PrintOutlook()

	// Update outlook for each agent that influenced this turn
	for otherID, contrib := range g3a.LastTurnContributions {
		g3a.UpdateOutlook(otherID, contrib)
	}

	fmt.Print("Old outlook:\n")
	g3a.PrintOutlook()
}
