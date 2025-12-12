package group2

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type Group2Agent struct {
	*agents.BaseGameAgent

	// Alignment matrix A (3x3): [Good/Neutral/Evil][Lawful/Neutral/Chaotic]
	// Row 0: Good, Row 1: Neutral, Row 2: Evil
	// Col 0: Lawful, Col 1: Neutral, Col 2: Chaotic
	AlignmentMatrix [3][3]float64

	// Base behavioral parameters (calculated from alignment matrix)
	BaseBeta   float64 `json:"-"` // Base prosociality: weighted sum over Good-Neutral-Evil axis
	BaseKappa  float64 `json:"-"` // Base compliance: weighted sum over Lawful-Neutral-Chaotic axis
	BaseTau    float64 `json:"-"` // Base temperature: controls randomness in action selection (softmax)
	BaseLambda float64 `json:"-"` // Base energy cost weight: how much to penalize energy costs

	// Situational behavioral parameters (adjusted based on game rules and role)
	Beta   float64 `json:"-"` // Current prosociality (may be adjusted from BaseBeta)
	Kappa  float64 `json:"-"` // Current compliance (may be adjusted from BaseKappa)
	Tau    float64 `json:"-"` // Current temperature (may be adjusted from BaseTau)
	Lambda float64 `json:"-"` // Current energy cost weight (may be adjusted from BaseLambda)

	// Social Credit System - tracks morality/trustworthiness of other agents
	// Higher score = more moral/trustworthy
	// Updated based on observed behaviors (compliance, cooperation, etc.)
	SocialCreditScores map[string]float64 // agentName -> credit score

	// Movement Memory - tracks visited tiles across all heroes
	// AllVisitedTiles tracks all positions visited by any hero (position -> visit count)
	AllVisitedTiles map[infra.Position]int `json:"-"`

	// Voting Strategy - tracks participation decisions to conserve energy
	VotingParticipationHistory   []bool // Track recent participation decisions
	LastVotingCost               int    // Remember last vote cost
	ConsecutiveNonParticipations int    `json:"-"` // Count consecutive rounds without participation

	// Escalator/Layer Movement Memory - prevent looping
	LastLayer        int `json:"-"` // Track previous layer to detect oscillation
	LayerChangeCount int `json:"-"` // Count consecutive layer changes
}

// ============================================================================
// AGENT CREATION API - Easy-to-use constructors for different personalities
// ============================================================================

// GetGroup2Agent creates a Group2Agent with simple personality parameters
// This is the recommended API for creating agents
//
// Parameters:
//   - goodness: 0.0 (Pure Evil) to 1.0 (Pure Good) - How much you care about others
//   - lawfulness: 0.0 (Pure Chaotic) to 1.0 (Pure Lawful) - How much you follow rules
//
// Derived automatically from alignment:
//   - tau (randomness): Chaotic agents are more random, Lawful agents are deterministic
//   - lambda (energy concern): Evil agents hoard energy, Good agents sacrifice for team
//
// Example:
//
//	GetGroup2Agent(funcs, "Alice", 0.8, 0.7) // Lawful Good
//	GetGroup2Agent(funcs, "Bob", 0.2, 0.3)   // Chaotic Evil
func GetGroup2Agent(
	funcs agent.IExposedServerFunctions[agents.IGameAgent],
	name string,
	goodness float64, // 0=Evil, 0.5=Neutral, 1=Good
	lawfulness float64, // 0=Chaotic, 0.5=Neutral, 1=Lawful
) *Group2Agent {
	// Convert simple parameters to alignment matrix
	// The matrix is constructed to produce the desired Beta and Kappa values
	alignmentMatrix := createAlignmentMatrix(goodness, lawfulness)

	agent := &Group2Agent{
		BaseGameAgent:                agents.GetBaseGameAgent(funcs, name),
		AlignmentMatrix:              alignmentMatrix,
		SocialCreditScores:           make(map[string]float64),
		AllVisitedTiles:              make(map[infra.Position]int),
		VotingParticipationHistory:   make([]bool, 0),
		LastVotingCost:               0,
		ConsecutiveNonParticipations: 0,
		LastLayer:                    0,
		LayerChangeCount:             0,
	}

	// Compute and cache base parameters from alignment matrix
	agent.BaseBeta = goodness                // Direct assignment (matrix constructed for this)
	agent.BaseKappa = lawfulness             // Direct assignment (matrix constructed for this)
	agent.BaseTau = agent.computeTau()       // Computed from matrix (Chaotic = higher tau)
	agent.BaseLambda = agent.computeLambda() // Computed from matrix (Evil = higher lambda)

	// Initialize current parameters to base values
	agent.Beta = agent.BaseBeta
	agent.Kappa = agent.BaseKappa
	agent.Tau = agent.BaseTau
	agent.Lambda = agent.BaseLambda

	return agent
}

// GetGroup2AgentWithAlignment creates a Group2Agent with a custom alignment matrix
// This is for advanced users who want fine-grained control over the alignment distribution
//
// Alignment Matrix format: [Good/Neutral/Evil][Lawful/Neutral/Chaotic]
//
//	Row 0: Good,    Row 1: Neutral, Row 2: Evil
//	Col 0: Lawful,  Col 1: Neutral, Col 2: Chaotic
//
// Example - Pure Lawful Good:
//
//	matrix := [3][3]float64{{1, 0, 0}, {0, 0, 0}, {0, 0, 0}}
//
// Example - Mixed personality (mostly Chaotic Neutral with some Evil):
//
//	matrix := [3][3]float64{{0, 0, 0}, {0, 0.6, 0.3}, {0, 0, 0.1}}
func GetGroup2AgentWithAlignment(
	funcs agent.IExposedServerFunctions[agents.IGameAgent],
	name string,
	alignmentMatrix [3][3]float64,
) *Group2Agent {
	agent := &Group2Agent{
		BaseGameAgent:                agents.GetBaseGameAgent(funcs, name),
		AlignmentMatrix:              alignmentMatrix,
		SocialCreditScores:           make(map[string]float64),
		AllVisitedTiles:              make(map[infra.Position]int),
		VotingParticipationHistory:   make([]bool, 0),
		LastVotingCost:               0,
		ConsecutiveNonParticipations: 0,
		LastLayer:                    0,
		LayerChangeCount:             0,
	}

	// Compute and cache base parameters from alignment matrix
	agent.BaseBeta = agent.computeBeta()
	agent.BaseKappa = agent.computeKappa()
	agent.BaseTau = agent.computeTau()
	agent.BaseLambda = agent.computeLambda()

	// Initialize current parameters to base values
	agent.Beta = agent.BaseBeta
	agent.Kappa = agent.BaseKappa
	agent.Tau = agent.BaseTau
	agent.Lambda = agent.BaseLambda

	return agent
}

// ============================================================================
// PRESET PERSONALITIES - Quick constructors for common D&D alignments
// ============================================================================

// GetLawfulGoodAgent creates a heroic, rule-following agent
// Behavior: Cooperative, follows rules, strategic decisions, balanced energy use
func GetLawfulGoodAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.9, 0.9)
}

// GetNeutralGoodAgent creates a kind, flexible agent
// Behavior: Cooperative, pragmatic about rules, moderate randomness
func GetNeutralGoodAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.9, 0.5)
}

// GetChaoticGoodAgent creates a rebellious hero
// Behavior: Cooperative, breaks rules for good, unpredictable, takes risks
func GetChaoticGoodAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.9, 0.1)
}

// GetLawfulNeutralAgent creates a judge-like, rule-focused agent
// Behavior: Balanced morality, strict rule-follower, strategic, energy-cautious
func GetLawfulNeutralAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.5, 0.9)
}

// GetTrueNeutralAgent creates a balanced, pragmatic agent
// Behavior: Perfectly balanced in all aspects, moderate randomness
func GetTrueNeutralAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.5, 0.5)
}

// GetChaoticNeutralAgent creates an unpredictable, free-spirited agent
// Behavior: Balanced morality, rebels against rules, highly unpredictable
func GetChaoticNeutralAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.5, 0.1)
}

// GetLawfulEvilAgent creates a calculating tyrant
// Behavior: Selfish, follows own code, strategic, hoards energy
func GetLawfulEvilAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.1, 0.9)
}

// GetNeutralEvilAgent creates a selfish opportunist
// Behavior: Selfish, pragmatic, moderately unpredictable, energy-conscious
func GetNeutralEvilAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.1, 0.5)
}

// GetChaoticEvilAgent creates a destructive villain
// Behavior: Selfish, chaotic, highly unpredictable, takes risks
func GetChaoticEvilAgent(funcs agent.IExposedServerFunctions[agents.IGameAgent], name string) *Group2Agent {
	return GetGroup2Agent(funcs, name, 0.1, 0.1)
}

// ============================================================================
// HELPER FUNCTIONS FOR ALIGNMENT MATRIX CREATION
// ============================================================================

// createAlignmentMatrix converts simple goodness/lawfulness values to an alignment matrix
// This creates a "focused" personality centered on one alignment with some variance
func createAlignmentMatrix(goodness float64, lawfulness float64) [3][3]float64 {
	var matrix [3][3]float64

	// Determine primary alignment based on goodness and lawfulness
	// Good-Evil axis: 0-0.33=Evil, 0.33-0.67=Neutral, 0.67-1.0=Good
	// Lawful-Chaotic axis: 0-0.33=Chaotic, 0.33-0.67=Neutral, 0.67-1.0=Lawful

	goodnessRow := 1 // Default to Neutral
	if goodness < 0.33 {
		goodnessRow = 2 // Evil
	} else if goodness > 0.67 {
		goodnessRow = 0 // Good
	}

	lawfulnessCol := 1 // Default to Neutral
	if lawfulness < 0.33 {
		lawfulnessCol = 2 // Chaotic
	} else if lawfulness > 0.67 {
		lawfulnessCol = 0 // Lawful
	}

	// Concentrated personality: 70% primary alignment, 30% split among neighbors
	matrix[goodnessRow][lawfulnessCol] = 0.7

	// Distribute remaining 30% to adjacent alignments
	// This creates more realistic, nuanced personalities
	remainingWeight := 0.3
	adjacentCount := 0

	// Check all 8 surrounding cells plus same row/col
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if i == goodnessRow && j == lawfulnessCol {
				continue // Skip primary cell
			}
			// Only adjacent cells (not diagonals for simplicity)
			if (i == goodnessRow && (j == lawfulnessCol-1 || j == lawfulnessCol+1)) ||
				(j == lawfulnessCol && (i == goodnessRow-1 || i == goodnessRow+1)) {
				adjacentCount++
			}
		}
	}

	if adjacentCount > 0 {
		adjacentWeight := remainingWeight / float64(adjacentCount)
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				if i == goodnessRow && j == lawfulnessCol {
					continue
				}
				if (i == goodnessRow && (j == lawfulnessCol-1 || j == lawfulnessCol+1)) ||
					(j == lawfulnessCol && (i == goodnessRow-1 || i == goodnessRow+1)) {
					matrix[i][j] = adjacentWeight
				}
			}
		}
	}

	return matrix
}

// ============================================================================
// OVERRIDDEN FUNCTIONS - These override BaseGameAgent behavior
// ============================================================================

// StartRound is called at the start of Phase 3 (after Phase 1 & 2 rules have been decided)
// We use this to adjust alignment based on the decided game rules ONCE per round
func (g2a *Group2Agent) StartRound() {
	// Track escalator usage and layer changes to prevent looping
	g2a.trackEscalatorUsage()

	// Log base alignment before adjustment
	fmt.Printf("[%s] StartRound - Base alignment: Beta=%.2f, Kappa=%.2f, Tau=%.2f, Lambda=%.2f\n",
		g2a.GetName(), g2a.BaseBeta, g2a.BaseKappa, g2a.BaseTau, g2a.BaseLambda)

	// Adjust alignment for current game state (voting rules, loot rules, penalties, role)
	// This is called once per round, after rules are decided in Phase 1 & 2
	g2a.adjustAlignmentForGameState()

	// Log adjusted alignment
	fmt.Printf("[%s] StartRound - Adjusted alignment: Beta=%.2f, Kappa=%.2f, Tau=%.2f, Lambda=%.2f\n",
		g2a.GetName(), g2a.Beta, g2a.Kappa, g2a.Tau, g2a.Lambda)

	// Call base implementation after adjusting alignment
	g2a.BaseGameAgent.StartRound()
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (g2a *Group2Agent) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	g2a.SignalMessagingComplete()
}

// BuildProposalsFor overrides base implementation to use alignment-based social utility mixture
func (g2a *Group2Agent) BuildProposalsFor() []agents.RoundAction {
	// Update visited tiles memory each round to track exploration
	g2a.UpdateVisitedTilesFromAllHeroes()

	// Get the hero type this agent is controlling
	ht := g2a.GetHeroType()

	validActionMap := g2a.GetValidActions()
	validActions := validActionMap[ht]

	// Filter out NoAction from proposals unless it's the ONLY option
	// NoAction causes the server to return false in executeWinningAction, leading to voting deadlock
	// The server safeguard adds NoAction to validActions, but we should never actually propose it
	filteredActions := make([]infra.Action, 0, len(validActions))
	for _, action := range validActions {
		if action != infra.NoAction {
			filteredActions = append(filteredActions, action)
		}
	}

	// If filtering removed everything, we have no real actions to propose
	if len(filteredActions) == 0 {
		fmt.Printf("[%s] Only NoAction available - skipping proposals\n", g2a.GetName())
		return []agents.RoundAction{}
	}

	// Use filtered actions instead of validActions for utility calculation
	validActions = filteredActions

	// Calculate utilities using shared helper function
	utilities := g2a.calculateActionUtilities(validActions, ht)

	// Sample proposals using softmax policy: P(a) ∝ exp(τ·U_β(a))
	// Temperature τ controls randomness:
	// - High τ (chaotic): more random exploration
	// - Low τ (lawful): more deterministic exploitation

	// Create action-utility pairs
	type actionUtilPair struct {
		action  infra.Action
		utility float64
	}
	pairs := make([]actionUtilPair, len(validActions))
	for i, action := range validActions {
		pairs[i] = actionUtilPair{action: action, utility: utilities[i]}
	}

	// Sort by utility (descending) for ranking
	for i := 0; i < len(pairs); i++ {
		for j := i + 1; j < len(pairs); j++ {
			if pairs[j].utility > pairs[i].utility {
				pairs[i], pairs[j] = pairs[j], pairs[i]
			}
		}
	}

	// Apply compliance-based exploration noise to rankings
	// Lawful agents (high κ): stick deterministically to ranked order
	// Chaotic agents (low κ): add randomness to explore suboptimal actions
	// This is controlled by adding random noise inversely weighted by κ
	if g2a.Kappa < 0.8 { // Only apply if not highly lawful
		explorationStrength := (1.0 - g2a.Kappa) * 5.0 // Range: 0 to 5
		for i := range pairs {
			// Add decreasing noise down the list (top choices less affected)
			noiseFactor := explorationStrength * float64(i) / float64(len(pairs))
			pairs[i].utility += (rand.Float64()*2.0 - 1.0) * noiseFactor
		}
		// Re-sort with noise applied
		for i := 0; i < len(pairs); i++ {
			for j := i + 1; j < len(pairs); j++ {
				if pairs[j].utility > pairs[i].utility {
					pairs[i], pairs[j] = pairs[j], pairs[i]
				}
			}
		}
	}

	// Build ranked proposals
	// Trim list to satisfy chair-side validation for each voting rule:
	// - ranked_choice: up to 4 ranked actions
	// - simple_majority/dictatorship/other: exactly 1 action
	limit := len(pairs)
	switch g2a.VotingRules {
	case "ranked_choice":
		if limit > 4 {
			limit = 4
		}
	default:
		limit = 1
	}

	// Proposal selection: Always take the highest utility actions
	// Evil agents already have low social utility and high individual utility baked into their utilities
	// So taking top actions by total utility naturally gives them selfish but smart moves
	if limit < len(pairs) {
		// Take the top 'limit' actions by utility
		pairs = pairs[0:limit]
	}

	proposals := make([]agents.RoundAction, len(pairs))
	for i, pair := range pairs {
		proposals[i] = agents.RoundAction{
			Action:   pair.action,
			HeroType: ht,
		}
	}

	// DEADLOCK PREVENTION: Check if we must participate
	// Track participation in BuildProposalsFor since this is where we decide to return empty proposals
	gameState := g2a.GetGameState()
	isPhase3 := gameState.AgentToHeroMap != nil

	// In Phase 3, force participation after 4 consecutive non-participations
	if isPhase3 && g2a.ConsecutiveNonParticipations >= 4 {
		fmt.Printf("[%s] FORCED PARTICIPATION in BuildProposalsFor after %d consecutive non-participations\n",
			g2a.GetName(), g2a.ConsecutiveNonParticipations)
		g2a.trackParticipation(true, len(proposals))
		return proposals
	}

	// Decide whether to spend energy to participate this round
	// ShouldParticipate handles tracking via trackParticipation()
	if !g2a.ShouldParticipate(len(proposals)) {
		return []agents.RoundAction{}
	}

	return proposals
}

// AcceptOrRejectWinningAction overrides base implementation to use compliance-based decision
// Compares utility of accepting vs rejecting, where rejecting costs 10 energy
// P(accept|â) = κ + (1-κ)·σ(Δ)
// where Δ = U_accept - U_reject and σ is sigmoid
// Lawful agents (high κ) reliably accept even if action has low utility
// Chaotic agents (low κ) only accept if utility advantage is high
func (g2a *Group2Agent) AcceptOrRejectWinningAction(winningAction agents.RoundAction) bool {
	ht := winningAction.HeroType
	action := winningAction.Action

	// Utility if we ACCEPT and execute the action
	uSoc := g2a.estimateSocialUtility(action, ht)
	uInd := g2a.estimateIndividualUtility(action, ht)
	actionCost := g2a.estimateEnergyCost(action)
	Uaccept := g2a.Beta*uSoc + (1.0-g2a.Beta)*uInd - g2a.Lambda*actionCost

	// Utility if we REJECT: no action benefits, but we pay the reject penalty (10 energy)
	const rejectEnergyPenalty = 10.0
	Ureject := -g2a.Lambda * rejectEnergyPenalty

	// Compare accept vs reject: positive delta means accepting is better
	delta := Uaccept - Ureject

	// Apply sigmoid to the utility difference
	// Higher delta = more likely to accept
	sigmoid := 1.0 / (1.0 + math.Exp(-delta/g2a.Tau))

	// Compliance probability: P(accept|â) = κ + (1-κ)·σ(Δ)
	// - Lawful (κ≈1): Always accept (κ term dominates)
	// - Chaotic (κ≈0): Only accept if delta is positive (sigmoid term dominates)
	// - Neutral (κ≈0.5): Balanced between rule-following and utility-seeking
	acceptProbability := g2a.Kappa + (1.0-g2a.Kappa)*sigmoid

	// Clamp to [0, 1] range
	if acceptProbability > 1.0 {
		acceptProbability = 1.0
	}
	if acceptProbability < 0.0 {
		acceptProbability = 0.0
	}

	// Sample from uniform distribution [0, 1]
	r := rand.Float64()

	return r < acceptProbability
}

// ShouldParticipate determines if the agent should spend energy to vote this round
// Overrides BaseGameAgent's default behavior to implement strategic energy conservation
// Phase 1 & 2: Returns false (no hero assigned yet) - opts out of optional votes to save energy
// Phase 3: Uses strategic decision-making based on proposal importance, alignment, and energy
func (g2a *Group2Agent) ShouldParticipate(cost int) bool {
	// Distinguish phases using GameState
	// GameState.AgentToHeroMap is only set at the start of Phase 3 (in RunAction)
	gameState := g2a.GetGameState()

	if gameState.AgentToHeroMap == nil {
		// Phase 1 & 2: GameState not set yet
		// Exception: Dictator role (Phase 2) is MANDATORY
		role := g2a.GetRoundRole()
		if role == agents.DictatorRole {
			g2a.trackParticipation(true, cost)
			return true
		}

		// All other Phase 1 & 2 optional votes: decide based on chaos (inverse of Kappa)
		// Expected value = (Kappa), so Lawful=100% chance, Chaotic=0% chance on average
		chaosLevel := g2a.Kappa
		participationProbability := chaosLevel

		// Make probabilistic decision
		participate := rand.Float64() < participationProbability
		g2a.trackParticipation(participate, cost)
		return participate
	}

	h := g2a.GetAssignedHero()
	if h == nil || h.HasExited() {
		g2a.trackParticipation(false, cost)
		return false
	}

	currentEnergy := h.GetEnergy()
	if currentEnergy < cost {
		g2a.trackParticipation(false, cost)
		return false
	}

	// Edge case: Critical situation - participate if any hero is in danger AND we have energy to spare
	// Only help others if we're not struggling ourselves
	// Energy buffer scales with goodness: Good agents help with less buffer, evil agents need more
	// Beta=1.0 (good): buffer = 5 (willing to help)
	// Beta=0.5 (neutral): buffer = 15
	// Beta=0.1 (evil): buffer = 27 (very reluctant to help)
	helpEnergyBuffer := float64(cost) + 5.0 + (1.0-g2a.Beta)*25.0
	if float64(currentEnergy) > helpEnergyBuffer {
		visibleEnergy := g2a.GetVisibleHeroEnergy()
		for _, energy := range visibleEnergy {
			if energy <= 5 && energy > 0 {
				// Emergency - need coordination to help struggling heroes, but only if we can afford it
				g2a.trackParticipation(true, cost)
				return true
			}
		}
	}

	// Calculate proposal importance (0.0 = unimportant, 1.0 = critical)
	proposalImportance := g2a.calculateProposalImportance()

	// Edge case: High-value proposals - always participate if critically important
	if proposalImportance > 0.90 {
		g2a.trackParticipation(true, cost)
		return true
	}

	// Strategic decision formula:
	// participation_score = importance_weight × proposal_importance
	//                     + alignment_weight × alignment_factor
	//                     + energy_weight × energy_factor

	// Weights
	const importanceWeight = 0.4
	const alignmentWeight = 0.1
	const energyWeight = 0.5

	// Factor 1: Proposal importance (already calculated)
	importanceFactor := proposalImportance

	// Factor 2: Alignment factor
	// Good agents (high Beta): More willing to vote (team-oriented)
	// Evil agents (low Beta): Vote only when personally beneficial
	// Lawful agents (high Kappa): Consistent participation (rule-following)
	// Random component adds unpredictability for all agents
	alignmentFactor := g2a.Beta*0.5 + g2a.Kappa*0.4 + rand.Float64()*0.1

	// Factor 3: Energy factor
	// Measures the relative burden of the voting cost
	// Low cost/high energy = high willingness to vote
	// High cost/low energy = low willingness to vote
	energyFactor := 1.0 - float64(cost)/float64(currentEnergy)

	// Clamp to [0.0, 1.0]
	if energyFactor < 0.0 {
		energyFactor = 0.0
	}
	if energyFactor > 1.0 {
		energyFactor = 1.0
	}

	// Calculate participation score
	participationScore := importanceWeight*importanceFactor +
		alignmentWeight*alignmentFactor +
		energyWeight*energyFactor

	// Determine threshold based on voting cost
	// Higher cost = higher threshold (more selective)
	threshold := 0.4 // Base threshold for cost 2 (simple majority)
	switch cost {
	case 1: // Dictatorship
		threshold = 0.3
	case 2: // Simple majority
		threshold = 0.4
	case 3: // Ranked choice (Borda)
		threshold = 0.5
	default:
		threshold = 0.4
	}

	// Make decision
	participate := participationScore > threshold

	// Track decision for history
	g2a.trackParticipation(participate, cost)

	return participate
}

// ============================================================================
// PHASE 1 & 2 OVERRIDES - Strategic voting based on alignment and social credit
// ============================================================================

// ----------------------------------------------------------------------------
// MANDATORY PARTICIPATION (Cannot opt out - no energy cost or forced)
// ----------------------------------------------------------------------------

// NominatePlayers ranks agents for team nomination (Phase 1)
// MANDATORY - NO ENERGY COST
// Good agents: prefer agents with high social credit (trustworthy teammates)
// Evil agents: prefer agents with low social credit (easier to manipulate)
// Lawful agents: use stable rankings based on credit scores
// Chaotic agents: add randomness to rankings
func (g2a *Group2Agent) NominatePlayers(options []string) []string {
	// Always include yourself first if present
	result := []string{}
	myName := g2a.GetName()
	remainingOptions := []string{}

	for _, name := range options {
		if name == myName {
			result = append(result, name)
		} else {
			remainingOptions = append(remainingOptions, name)
		}
	}

	// Create agent-score pairs for ranking remaining agents
	type agentScore struct {
		name  string
		score float64
	}
	agents := make([]agentScore, len(remainingOptions))

	for i, name := range remainingOptions {
		// getSocialCredit returns 50.0 (neutral) for unknown agents
		// This allows scores to persist across game iterations
		score := g2a.getSocialCredit(name)

		// Chaotic agents add randomness (lower Kappa = more chaos)
		chaosWeight := 1.0 - g2a.Kappa // Chaotic = 1, Lawful = 0
		randomNoise := (rand.Float64() - 0.5) * 20.0 * chaosWeight
		score += randomNoise

		agents[i] = agentScore{name: name, score: score}
	}

	// Sort by score (descending)
	for i := 0; i < len(agents); i++ {
		for j := i + 1; j < len(agents); j++ {
			if agents[j].score > agents[i].score {
				agents[i], agents[j] = agents[j], agents[i]
			}
		}
	}

	// Append ranked names after self
	for _, a := range agents {
		result = append(result, a.name)
	}

	return result
}

// DecideDictatorWinner makes unilateral decisions as dictator (Phase 2)
// MANDATORY - Cannot opt out (costs 1 energy but forced to participate)
func (g2a *Group2Agent) DecideDictatorWinner(voteType string, options []string) int {
	// Use the same logic as DecideRulesMajority but with more confidence
	// since dictator has full power

	switch voteType {
	case "loot_distribution":
		// Evil dictators take advantage of power
		for i, option := range options {
			if option == "leader_decides" {
				// Always prefer this if available (dictator can exploit)
				return i
			}
			if option == "proportional_contribution" && g2a.Beta < 0.5 {
				// Evil: reward self (assuming I contributed)
				return i
			}
			if option == "equal_split" && g2a.Beta > 0.5 {
				// Good: fair distribution even with power
				return i
			}
		}

	case "penalty":
		// Lawful dictators enforce strict rules
		// Chaotic dictators are lenient
		for i, option := range options {
			if option == "three_strikes_ban" && g2a.Kappa > 0.5 {
				return i
			}
			if option == "lose_10percent_loot" && g2a.Kappa < 0.5 {
				return i
			}
		}
	}

	// Default: use majority logic
	return g2a.DecideRulesMajority(voteType, options)
}

// ResolveDictatorTie breaks ties in dictator election (Phase 2)
// MANDATORY if you are Controller Leader - NO ENERGY COST
func (g2a *Group2Agent) ResolveDictatorTie(tiedCandidates []string) string {
	// If I'm in the tie, choose myself!
	myName := g2a.GetName()
	for _, candidate := range tiedCandidates {
		if candidate == myName {
			return myName
		}
	}

	// Otherwise, choose based on social credit
	bestCandidate := tiedCandidates[0]
	bestScore := g2a.getSocialCredit(tiedCandidates[0])

	for _, candidate := range tiedCandidates[1:] {
		score := g2a.getSocialCredit(candidate)

		// Good agents: prefer high credit (trustworthy)
		// Evil agents: prefer low credit (exploitable)
		if g2a.Beta > 0.5 {
			// Good: higher is better
			if score > bestScore {
				bestScore = score
				bestCandidate = candidate
			}
		} else {
			// Evil: lower is better
			if score < bestScore {
				bestScore = score
				bestCandidate = candidate
			}
		}
	}

	return bestCandidate
}

// ----------------------------------------------------------------------------
// OPTIONAL PARTICIPATION (Can opt out via ShouldParticipate - costs energy)
// ----------------------------------------------------------------------------

// DecideRulesMajority chooses one option for simple majority voting (Phase 2)
// CAN OPT OUT - Costs 1 energy
// Good agents: prefer ranked_choice (democratic, everyone's voice matters)
// Evil agents: prefer dictatorship (centralized power to exploit)
// Lawful agents: prefer simple_majority (clear rules)
func (g2a *Group2Agent) DecideRulesMajority(voteType string, options []string) int {
	switch voteType {
	case "voting_rules":
		// Map options to preferences based on alignment
		for i, option := range options {
			if option == "ranked_choice" && g2a.Beta > 0.6 {
				// Good agents prefer ranked choice (fair, democratic)
				return i
			}
			if option == "dictatorship" && g2a.Beta < 0.4 {
				// Evil agents prefer dictatorship (power concentration)
				return i
			}
			if option == "simple_majority" && g2a.Kappa > 0.6 {
				// Lawful agents prefer simple majority (clear, deterministic)
				return i
			}
		}
		// Default: random
		return rand.Intn(len(options))

	case "loot_distribution":
		// Good agents: prefer equal distribution
		// Evil agents: prefer winner-takes-all
		for i, option := range options {
			if option == "equal_split" && g2a.Beta > 0.6 {
				return i
			}
			if option == "proportional_contribution" && g2a.Beta < 0.4 {
				return i
			}
		}
		return rand.Intn(len(options))

	case "penalty":
		// Lawful agents: prefer strict penalties (three_strikes_ban)
		// Chaotic agents: prefer lenient penalties (lose_10percent_loot)
		for i, option := range options {
			if option == "three_strikes_ban" && g2a.Kappa > 0.6 {
				return i
			}
			if option == "lose_10percent_loot" && g2a.Kappa < 0.4 {
				return i
			}
		}
		return rand.Intn(len(options))

	default:
		return rand.Intn(len(options))
	}
}

// DecideRulesRanked ranks options for Borda count voting (Phase 2)
// CAN OPT OUT - Costs 3 energy for 3 options
// Returns a permutation of [0, 1, 2] representing preference order
func (g2a *Group2Agent) DecideRulesRanked(voteType string, voteoptions []string) []int {
	// Create option-score pairs
	type optionScore struct {
		index int
		score float64
	}
	scores := make([]optionScore, len(voteoptions))

	switch voteType {
	case "voting_rules":
		// Score each voting system based on alignment
		for i, option := range voteoptions {
			score := 50.0 // Base score

			switch option {
			case "dictatorship":
				// Evil agents prefer dictatorship (power concentration)
				// Chaotic agents dislike it (against freedom)
				score += (1.0 - g2a.Beta) * 30.0 // Evil +30
				score -= g2a.Kappa * 20.0        // Lawful -20
			case "simple_majority":
				// Lawful agents prefer clear rules
				// Neutral on Good-Evil axis
				score += g2a.Kappa * 25.0
			case "ranked_choice":
				// Good agents prefer democratic systems
				// Requires more energy (complex), lawful agents appreciate structure
				score += g2a.Beta * 35.0
				score += g2a.Kappa * 15.0
			}

			scores[i] = optionScore{index: i, score: score}
		}

	case "loot_distribution":
		for i, option := range voteoptions {
			score := 50.0

			switch option {
			case "equal_split":
				// Good agents strongly prefer equal distribution
				score += g2a.Beta * 40.0
			case "proportional_contribution":
				// Evil agents prefer rewarding individual performance
				score += (1.0 - g2a.Beta) * 35.0
			case "leader_decides":
				// Evil + Chaotic prefer leader control
				score += (1.0 - g2a.Beta) * 20.0
				score += (1.0 - g2a.Kappa) * 15.0
			}

			scores[i] = optionScore{index: i, score: score}
		}

	case "penalty":
		for i, option := range voteoptions {
			score := 50.0

			switch option {
			case "three_strikes_ban":
				// Lawful agents prefer strict, rule-based penalties
				score += g2a.Kappa * 35.0
			case "skip_next_vote":
				// Neutral option
				score += 10.0
			case "lose_10percent_loot":
				// Chaotic agents prefer lenient, non-permanent penalties
				// Evil agents like financial penalties (exploitable)
				score += (1.0 - g2a.Kappa) * 30.0
				score += (1.0 - g2a.Beta) * 10.0
			}

			scores[i] = optionScore{index: i, score: score}
		}

	default:
		// Random scoring for unknown vote types
		for i := range voteoptions {
			scores[i] = optionScore{index: i, score: rand.Float64() * 100.0}
		}
	}

	// Sort by score (descending)
	for i := 0; i < len(scores); i++ {
		for j := i + 1; j < len(scores); j++ {
			if scores[j].score > scores[i].score {
				scores[i], scores[j] = scores[j], scores[i]
			}
		}
	}

	// Build ranking array: position i contains the index of the option we want in position i
	ranking := make([]int, len(scores))
	for i, s := range scores {
		ranking[i] = s.index
	}

	return ranking
}

// RankDictatorCandidates ranks candidates for dictator election (Phase 2)
// CAN OPT OUT - Costs 4 energy (ranking 4 candidates)
// Returns permutation of [0, 1, 2, 3]
func (g2a *Group2Agent) RankDictatorCandidates(candidates []string) []int {
	// Rank candidates based on social credit scores
	type candidateScore struct {
		index int
		score float64
	}
	scores := make([]candidateScore, len(candidates))

	for i, name := range candidates {
		baseScore := g2a.getSocialCredit(name)

		// Good agents: prefer high social credit candidates (trustworthy leaders)
		// Evil agents: prefer low social credit candidates (corruptible leaders)
		score := baseScore
		if g2a.Beta < 0.5 {
			// Evil: prefer vulnerable/corruptible candidates
			score = 100.0 - baseScore
		}

		// If this is me, boost my score (everyone wants to be dictator!)
		if name == g2a.GetName() {
			score += 30.0 * (1.0 - g2a.Beta) // Evil agents really want power
		}

		// Add some chaos for chaotic agents
		chaosWeight := 1.0 - g2a.Kappa
		score += (rand.Float64() - 0.5) * 15.0 * chaosWeight

		scores[i] = candidateScore{index: i, score: score}
	}

	// Sort by score (descending)
	for i := 0; i < len(scores); i++ {
		for j := i + 1; j < len(scores); j++ {
			if scores[j].score > scores[i].score {
				scores[i], scores[j] = scores[j], scores[i]
			}
		}
	}

	// Build ranking: [most preferred index, 2nd preferred, 3rd, 4th]
	ranking := make([]int, len(scores))
	for i, s := range scores {
		ranking[i] = s.index
	}

	return ranking
}

// ============================================================================
// PHASE 3 MESSAGE HANDLERS - Track and evaluate proposals from other agents
// ============================================================================

// HandleRequestRoundActionMessage processes action proposals and updates social credit
// This is called when other agents submit their proposed actions for voting
func (g2a *Group2Agent) HandleRequestRoundActionMessage(msg *agents.RequestRoundActionMessage) {
	// Call the base handler first to maintain normal game flow
	g2a.BaseGameAgent.HandleRequestRoundActionMessage(msg)

	// Only evaluate if we're the Team Leader (Controller Leader or Dictator)
	// This matches the base handler's check
	if (g2a.GetRoundRole() != agents.ControllerLeaderRole && g2a.GetRoundRole() != agents.DictatorRole) ||
		(g2a.GetRoundRole() == agents.ControllerLeaderRole && g2a.GetVotingRules() == "dictatorship") {
		return
	}

	// Evaluate each proposed action and update social credit
	// Note: We can't easily get the sender's name due to private fields in BaseGameAgent
	// So we evaluate proposals anonymously for now - the utility calculations still work
	// and the social credit system will track overall proposal quality trends
	for _, roundAction := range msg.ProposedRoundActions {
		g2a.EvaluateProposedAction("proposal_sender", roundAction.Action, roundAction.HeroType)
	}
}

// HandleAcceptOrRejectDecisionMessage updates social credit based on accept/reject decisions
// This is broadcast to ALL agents whenever someone accepts or rejects the winning action
func (g2a *Group2Agent) HandleAcceptOrRejectDecisionMessage(msg *agents.AcceptOrRejectDecisionMessage) {
	// Call the base handler first to maintain normal game flow
	g2a.BaseGameAgent.HandleAcceptOrRejectDecisionMessage(msg)

	// Get the agent who made the decision
	agentName := g2a.WhomControlsLastConfirmedAction
	if agentName == "" {
		return // No agent info available
	}

	// Get the winning action
	if g2a.LastConfirmedAction == nil {
		return // No action to evaluate
	}

	// Evaluate the quality of the winning action using utility functions
	actionUtility := g2a.evaluateActionQuality(g2a.LastConfirmedAction.Action, g2a.LastConfirmedAction.HeroType)

	// Update social credit based on whether the decision was rational
	if g2a.LastConfirmedActionAccepted {
		// Agent ACCEPTED the action
		if actionUtility > 0 {
			// Good decision: accepted a beneficial action
			// Higher utility = more credit (scale: 0 to +10)
			delta := actionUtility * 0.5 // Max +5 for accepting great actions
			if delta > 10.0 {
				delta = 10.0
			}
			g2a.updateSocialCredit(agentName, delta)
		} else {
			// Bad decision: accepted a harmful action
			// They're either foolish or malicious
			delta := actionUtility * 0.3 // Penalize less for accepting bad actions (might be coerced)
			if delta < -5.0 {
				delta = -5.0
			}
			g2a.updateSocialCredit(agentName, delta)
		}
	} else {
		// Agent REJECTED the action
		if actionUtility > 0 {
			// Bad decision: rejected a beneficial action
			// This is anti-social behavior (hurting the team)
			delta := -actionUtility * 0.4 // Penalize for rejecting good actions
			if delta < -10.0 {
				delta = -10.0
			}
			g2a.updateSocialCredit(agentName, delta)
		} else {
			// Good decision: rejected a harmful action
			// They're protecting the team!
			delta := -actionUtility * 0.6 // Reward heavily for rejecting bad actions (max +6)
			if delta > 10.0 {
				delta = 10.0
			}
			g2a.updateSocialCredit(agentName, delta)
		}
	}
}

// evaluateActionQuality calculates the overall quality of an action
// Returns a score roughly in range [-20, +20] where:
// - Positive values = beneficial action (should accept)
// - Negative values = harmful action (should reject)
func (g2a *Group2Agent) evaluateActionQuality(action infra.Action, heroType hero.HeroType) float64 {
	socialUtility := g2a.estimateSocialUtility(action, heroType)
	individualUtility := g2a.estimateIndividualUtility(action, heroType)

	// Weighted combination based on our own Beta (prosociality)
	// Good agents (high Beta) care more about social utility
	// Evil agents (low Beta) care more about individual utility
	totalUtility := g2a.Beta*socialUtility + (1.0-g2a.Beta)*individualUtility

	return totalUtility
}

// ============================================================================
// HELPER FUNCTIONS - Internal utility functions for alignment system
// ============================================================================

// Situational Alignment Adjustment
// ---------------------------------

// adjustAlignmentForGameState updates Beta, Kappa, Tau, Lambda based on current game rules and role
// This creates a "situational personality" on top of the base alignment
// Should be called at the start of each voting phase
func (g2a *Group2Agent) adjustAlignmentForGameState() {
	// Reset to base values first
	g2a.Beta = g2a.BaseBeta
	g2a.Kappa = g2a.BaseKappa
	g2a.Tau = g2a.BaseTau
	g2a.Lambda = g2a.BaseLambda

	votingRules := g2a.GetVotingRules()
	lootRule := g2a.LootRule
	penaltyRule := g2a.PenaltyRule
	role := g2a.GetRoundRole()

	// Log current game state
	fmt.Printf("[%s] Adjusting alignment for: VotingRules=%s, LootRule=%s, PenaltyRule=%s, Role=%d\n",
		g2a.GetName(), votingRules, lootRule, penaltyRule, role)

	// ========================================================================
	// DICTATORSHIP ADJUSTMENTS
	// ========================================================================
	if votingRules == "dictatorship" {
		if role == agents.DictatorRole {
			// I AM the dictator - increase Evil and Chaotic tendencies
			// Power corrupts! I have absolute control
			g2a.Beta = math.Max(0.0, g2a.BaseBeta-0.3)   // Become more Evil (-30% prosociality)
			g2a.Kappa = math.Max(0.0, g2a.BaseKappa-0.2) // Become more Chaotic (-20% compliance)
			g2a.Tau = math.Min(20.0, g2a.BaseTau+2.0)    // Slightly more unpredictable (+2 temperature)
		} else {
			// I am NOT the dictator - become more submissive and calculating
			// I need to survive under authoritarian rule
			g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.3)   // Become more Lawful (+30% compliance to avoid punishment)
			g2a.Lambda = math.Max(0.0, g2a.BaseLambda-0.2) // Less concerned with energy (survival > efficiency)

			// Evil agents plot revenge, Good agents become more selfless
			if g2a.BaseBeta < 0.5 {
				// Evil agents under dictatorship: pretend to be compliant but plot rebellion
				g2a.Tau = math.Min(20.0, g2a.BaseTau+3.0) // More unpredictable (looking for opportunities)
			} else {
				// Good agents under dictatorship: become martyrs for the cause
				g2a.Beta = math.Min(1.0, g2a.BaseBeta+0.2) // Even more Good (resist oppression morally)
			}
		}
	}

	// ========================================================================
	// RANKED CHOICE ADJUSTMENTS
	// ========================================================================
	if votingRules == "ranked_choice" {
		// Democratic system - Good agents thrive, Evil agents frustrated
		if g2a.BaseBeta > 0.6 {
			// Good agents LOVE democracy
			g2a.Beta = math.Min(1.0, g2a.BaseBeta+0.15)  // More prosocial in fair systems
			g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.1) // More compliant (trust the system)
		} else if g2a.BaseBeta < 0.4 {
			// Evil agents HATE democracy (can't manipulate easily)
			g2a.Tau = math.Min(20.0, g2a.BaseTau+3.0)     // More chaotic/unpredictable (+3 temperature)
			g2a.Kappa = math.Max(0.0, g2a.BaseKappa-0.15) // Less compliant (system works against me)
		}
	}

	// ========================================================================
	// LOOT DISTRIBUTION ADJUSTMENTS
	// ========================================================================
	switch lootRule {
	case "equal_split":
		// Socialist system - Good agents happy, Evil agents frustrated
		if g2a.BaseBeta > 0.6 {
			g2a.Beta = math.Min(1.0, g2a.BaseBeta+0.1) // Good agents embrace fairness
		} else if g2a.BaseBeta < 0.4 {
			g2a.Beta = math.Max(0.0, g2a.BaseBeta-0.1) // Evil agents hate equality
		}

	case "proportional_contribution":
		// Meritocracy - Lawful agents thrive
		if g2a.BaseKappa > 0.6 {
			g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.1) // Lawful agents love fair rules
		}

	case "leader_decides":
		// Arbitrary power - affects based on if I'm the leader
		if role == agents.ControllerLeaderRole || role == agents.DictatorRole {
			g2a.Beta = math.Max(0.0, g2a.BaseBeta-0.2) // Power corrupts
		} else {
			g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.2) // Need to appease leader
		}
	}

	// ========================================================================
	// PENALTY RULE ADJUSTMENTS
	// ========================================================================
	switch penaltyRule {
	case "three_strikes_ban":
		// Harsh permanent punishment - Lawful agents approve, Chaotic agents rebel
		if g2a.BaseKappa > 0.6 {
			g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.15) // Lawful agents approve of strict justice
		} else if g2a.BaseKappa < 0.4 {
			g2a.Kappa = math.Max(0.0, g2a.BaseKappa-0.15) // Chaotic agents rebel against authority
			g2a.Tau = math.Min(20.0, g2a.BaseTau+2.0)     // More unpredictable resistance (+2 temperature)
		}

	case "lose_10percent_loot":
		// Financial penalty - affects energy-conscious agents
		g2a.Lambda = math.Min(1.0, g2a.BaseLambda+0.15) // Everyone becomes more energy-conscious

	case "skip_next_vote":
		// Temporary punishment - less severe
		// No major adjustment needed
	}

	// ========================================================================
	// ROLE-BASED ADJUSTMENTS (PHASE 1)
	// ========================================================================
	if role == agents.ChairRole {
		// Chair has responsibility - become more lawful and prosocial
		g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.1) // More responsible
		g2a.Beta = math.Min(1.0, g2a.BaseBeta+0.1)   // More prosocial (represent the group)
	}

	if role == agents.ControllerLeaderRole {
		// Team leader - significant responsibility
		g2a.Kappa = math.Min(1.0, g2a.BaseKappa+0.15) // Very responsible
		g2a.Beta = math.Min(1.0, g2a.BaseBeta+0.15)   // Very prosocial
	}

	// Clamp values to valid ranges
	g2a.Beta = math.Max(0.0, math.Min(1.0, g2a.Beta))     // [0, 1]
	g2a.Kappa = math.Max(0.0, math.Min(1.0, g2a.Kappa))   // [0, 1]
	g2a.Tau = math.Max(5.0, math.Min(20.0, g2a.Tau))      // [5, 20] for softmax temperature
	g2a.Lambda = math.Max(0.0, math.Min(1.0, g2a.Lambda)) // [0, 1]
}

// Alignment Projection Functions
// --------------------------------

// computeBeta calculates prosociality β as weighted sum over Good-Neutral-Evil axis
// β = Σᵢ Σⱼ A[i][j] * w_benefit[i]
// where w_benefit = (1, 0.5, 0) for (Good, Neutral, Evil)
// Returns normalized value in [0, 1] where 0=Evil, 0.5=Neutral, 1=Good
func (g2a *Group2Agent) computeBeta() float64 {
	wBenefit := []float64{1.0, 0.5, 0.0} // Good, Neutral, Evil
	beta := 0.0
	matrixSum := 0.0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			beta += g2a.AlignmentMatrix[i][j] * wBenefit[i]
			matrixSum += g2a.AlignmentMatrix[i][j]
		}
	}
	// Normalize to [0, 1] range
	if matrixSum > 0 {
		beta = beta / matrixSum
	}
	return beta
}

// computeKappa calculates compliance κ as weighted sum over Lawful-Neutral-Chaotic axis
// κ = Σᵢ Σⱼ A[i][j] * w_compliance[j]
// where w_compliance = (1, 0.5, 0) for (Lawful, Neutral, Chaotic)
// Returns normalized value in [0, 1] where 0=Chaotic, 0.5=Neutral, 1=Lawful
func (g2a *Group2Agent) computeKappa() float64 {
	wCompliance := []float64{1.0, 0.5, 0.0} // Lawful, Neutral, Chaotic
	kappa := 0.0
	matrixSum := 0.0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			kappa += g2a.AlignmentMatrix[i][j] * wCompliance[j]
			matrixSum += g2a.AlignmentMatrix[i][j]
		}
	}
	// Normalize to [0, 1] range
	if matrixSum > 0 {
		kappa = kappa / matrixSum
	}
	return kappa
}

// computeTau calculates temperature τ for softmax/sigmoid action selection
// τ controls randomness: higher τ = more random (chaotic), lower τ = more deterministic (lawful)
// Derived from Chaotic-Neutral-Lawful axis (inverse of compliance)
// Returns value in [5, 20] range for proper sigmoid scaling with typical utility values [-20, 30]
func (g2a *Group2Agent) computeTau() float64 {
	// Weight chaos more heavily: (0, 0.5, 1) for (Lawful, Neutral, Chaotic)
	wChaos := []float64{0.0, 0.5, 1.0} // Lawful, Neutral, Chaotic
	chaosScore := 0.0
	matrixSum := 0.0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			chaosScore += g2a.AlignmentMatrix[i][j] * wChaos[j]
			matrixSum += g2a.AlignmentMatrix[i][j]
		}
	}
	// Normalize chaos score to [0, 1]
	if matrixSum > 0 {
		chaosScore = chaosScore / matrixSum
	}
	// Map to temperature range for sigmoid: utility/tau should be in [-3, 3] for good sigmoid behavior
	// Lawful (chaos≈0): tau=5 (more sensitive to utility differences, deterministic)
	// Neutral (chaos≈0.5): tau=12.5 (balanced)
	// Chaotic (chaos≈1): tau=20 (less sensitive, more random)
	tau := 5.0 + chaosScore*15.0
	return tau
}

// computeLambda calculates energy cost weight λ
// λ determines how much to penalize energy costs in utility calculation
// Good/Lawful agents: lower λ (willing to sacrifice energy for team)
// Evil/Chaotic agents: higher λ (self-preserving, hoards energy)
// Returns value in [0.3, 1.2] to balance with utility magnitudes
func (g2a *Group2Agent) computeLambda() float64 {
	// Evil agents weight costs more heavily: (0, 0.5, 1) for (Good, Neutral, Evil)
	wSelfishness := []float64{0.0, 0.5, 1.0} // Good, Neutral, Evil
	selfishnessScore := 0.0
	matrixSum := 0.0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			selfishnessScore += g2a.AlignmentMatrix[i][j] * wSelfishness[i]
			matrixSum += g2a.AlignmentMatrix[i][j]
		}
	}
	// Normalize to [0, 1]
	if matrixSum > 0 {
		selfishnessScore = selfishnessScore / matrixSum
	}
	// Map to lambda range
	// Good (selfishness≈0): lambda=0.3 (energy costs matter less)
	// Neutral (selfishness≈0.5): lambda=0.75 (balanced)
	// Evil (selfishness≈1): lambda=1.2 (energy costs matter more)
	lambda := 0.3 + selfishnessScore*0.9
	return lambda
}

// Utility Estimation Functions
// -----------------------------

// calculateActionUtilities calculates utilities for all given actions
// Returns a slice of utilities in the same order as the input actions
// U_β(a) = β·U_soc(a) + (1-β)·U_ind(a) - λ·c(a)
// where λ (Lambda) weights the energy cost based on alignment
func (g2a *Group2Agent) calculateActionUtilities(actions []infra.Action, heroType hero.HeroType) []float64 {
	utilities := make([]float64, len(actions))
	for i, action := range actions {
		uSoc := g2a.estimateSocialUtility(action, heroType)
		uInd := g2a.estimateIndividualUtility(action, heroType)
		cost := g2a.estimateEnergyCost(action)
		// Use Lambda to weight energy cost - alignment determines cost sensitivity
		utilities[i] = g2a.Beta*uSoc + (1.0-g2a.Beta)*uInd - g2a.Lambda*cost
	}
	return utilities
}

// estimateSocialUtility estimates the collective value of an action
// This considers how beneficial the action is for the group
// Priority: 1) Survival (exits with enough energy), 2) Time extension, 3) Loot, 4) Exploration
func (g2a *Group2Agent) estimateSocialUtility(action infra.Action, heroType hero.HeroType) float64 {
	h := g2a.GetAssignedHero()
	if h == nil {
		return 0.0
	}

	utility := 0.0
	currentEnergy := h.GetEnergy()
	currentPos := h.GetPos()

	// Decode direction from action
	dir := infra.NoDirection
	switch action {
	case infra.MoveNorth:
		dir = infra.North
	case infra.MoveSouth:
		dir = infra.South
	case infra.MoveEast:
		dir = infra.East
	case infra.MoveWest:
		dir = infra.West
	case infra.AddTime:
		// Adding time is very beneficial for group survival
		// Priority scales with urgency: less time remaining = higher priority
		roundsLeft := float64(g2a.RoundsRemaining)

		// Urgent thresholds
		if roundsLeft <= 10 {
			return 80.0 // CRITICAL: less than 10 rounds left!
		} else if roundsLeft <= 20 {
			return 60.0 // VERY HIGH: less than 20 rounds
		} else if roundsLeft <= 40 {
			return 40.0 // HIGH: less than 40 rounds
		} else {
			return 25.0 // MEDIUM: plenty of time, but still valuable
		}
	case infra.ExploreMall:
		// Check if we're standing on an unexplored (locked) SearchTile
		gameState := g2a.GetGameState()

		// Check if current position matches any searchable (locked) tiles
		for _, tile := range gameState.Tiles.SearchableTiles {
			if tile.Pos == currentPos && tile.Layer == h.GetLayer() {
				// Standing on an unexplored SearchTile - VERY high priority to unlock it!
				return 40.0
			}
		}

		// Not on an unexplored search tile, exploring is lower priority
		return 5.0
	case infra.UseEscalator:
		// Check if we're oscillating between layers (going up/down repeatedly)
		if g2a.LayerChangeCount >= 3 {
			// Changed layers 3+ times recently - likely stuck in loop
			return -40.0
		}

		// Deprioritize elevators/escalators - they consume energy without guaranteed benefit
		return 8.0
	case infra.NoAction:
		return -20.0 // Doing nothing wastes time
	}

	if dir == infra.NoDirection {
		return 0.0
	}

	newPos := g2a.calculateNewPosition(currentPos, dir)

	// PRIORITY 1: SURVIVAL - Get to exits before running out of energy
	nearestExit := g2a.getNearestExit(currentPos, h.GetLayer())
	if nearestExit != nil {
		currentDistToExit := g2a.distance(currentPos, nearestExit.Pos)
		newDistToExit := g2a.distance(newPos, nearestExit.Pos)

		// Calculate if we have enough energy to reach exit from current position
		// Add safety margin to account for unexpected detours
		energyMargin := float64(currentEnergy) - float64(currentDistToExit)*2

		// CRITICAL: Start heading to exit much earlier to ensure survival
		// Increased thresholds and utilities to make agents more energy-aware
		if energyMargin < 15.0 {
			// Emergency mode: must reach exit NOW
			if newDistToExit < currentDistToExit {
				utility += 100.0 // MAXIMUM priority - survival is paramount
			} else {
				utility -= 80.0 // SEVERE penalty for moving away from exit
			}
		} else if energyMargin < 25.0 {
			// Warning mode: should start heading to exit
			if newDistToExit < currentDistToExit {
				utility += 70.0 // Very high priority
			} else {
				utility -= 50.0 // Strong penalty for moving away
			}
		} else if energyMargin < 35.0 {
			// Caution mode: begin prioritizing exit over exploration
			if newDistToExit < currentDistToExit {
				utility += 40.0 // High priority
			} else {
				utility -= 25.0 // Moderate penalty
			}
		} else {
			// Safe mode: still reward exit movement
			if newDistToExit < currentDistToExit {
				utility += 15.0
			} else {
				utility -= 8.0
			}
		}
	}

	// PRIORITY 2: TIME EXTENSION - Critical for team survival
	gameState := g2a.GetGameState()
	if len(gameState.Tiles.UnusedTimeTiles) > 0 {
		var nearestTimeTile *infra.Tile
		minDist := math.MaxInt
		for _, tile := range gameState.Tiles.UnusedTimeTiles {
			dist := g2a.distance(currentPos, tile.Pos)
			if dist < minDist {
				minDist = dist
				nearestTimeTile = tile
			}
		}

		if nearestTimeTile != nil {
			currentDistToTime := g2a.distance(currentPos, nearestTimeTile.Pos)
			newDistToTime := g2a.distance(newPos, nearestTimeTile.Pos)

			// Time is CRITICAL - more time means more chances for everyone to escape and collect loot
			if newDistToTime < currentDistToTime {
				utility += 30.0 // Very high priority
			} else {
				utility -= 12.0
			}
		}
	}

	// PRIORITY 2.5: SEARCH TILES - Unlock new regions to find more resources
	// SearchableTiles are locked search tiles that we can explore
	if len(gameState.Tiles.SearchableTiles) > 0 {
		var nearestSearchTile *infra.Tile
		minDist := math.MaxInt
		for _, tile := range gameState.Tiles.SearchableTiles {
			// Only consider search tiles on our current layer
			if tile.Layer == h.GetLayer() {
				dist := g2a.distance(currentPos, tile.Pos)
				if dist < minDist {
					minDist = dist
					nearestSearchTile = tile
				}
			}
		}

		if nearestSearchTile != nil {
			currentDistToSearch := g2a.distance(currentPos, nearestSearchTile.Pos)
			newDistToSearch := g2a.distance(newPos, nearestSearchTile.Pos)

			// Only prioritize if we have PLENTY of energy to explore and return safely
			if nearestExit != nil {
				currentDistToExit := g2a.distance(currentPos, nearestExit.Pos)
				energyMargin := float64(currentEnergy) - float64(currentDistToExit)*2

				// Require more energy margin before exploring (increased from 20 to 35)
				if energyMargin > 35.0 { // Very safe to explore
					// Moving towards SearchTile is good - unlocks new regions
					if newDistToSearch < currentDistToSearch {
						utility += 20.0 // Medium-high priority
					} else if currentDistToSearch <= 3 {
						// Very close to SearchTile - penalize moving away
						utility -= 15.0
					}
				}
			}
		}
	}

	// PRIORITY 3: LOOT - Collect resources when safe
	if len(gameState.Tiles.UnlootedShops) > 0 {
		nearestShop := g2a.getNearestShop(currentPos)
		if nearestShop != nil {
			currentDistToShop := g2a.distance(currentPos, nearestShop.Pos)
			newDistToShop := g2a.distance(newPos, nearestShop.Pos)

			// Only prioritize shops if we have enough energy to get there AND return to exit
			if nearestExit != nil {
				distShopToExit := g2a.distance(nearestShop.Pos, nearestExit.Pos)
				energyNeeded := currentDistToShop + distShopToExit

				// Require much more energy buffer before looting (increased from +15 to +30)
				if float64(currentEnergy) > float64(energyNeeded)+30.0 {
					// Very safe to go for loot
					if newDistToShop < currentDistToShop {
						utility += 18.0
					} else {
						utility -= 7.0
					}
				}
			}
		}
	}

	// PRIORITY 4: EXPLORATION - Only when safe and resources collected
	// Strong penalty for revisiting to prevent oscillation
	if g2a.IsUnexploredTile(newPos) {
		utility += 8.0
	} else {
		visitCount := g2a.GetVisitCount(newPos)
		utility -= float64(visitCount) * 15.0 // Strong penalty to prevent back-and-forth
	}

	return utility
}

// estimateIndividualUtility estimates the personal value of an action
// This considers selfish benefits like personal energy, loot, and survival
// Priority: 1) Personal survival (exits), 2) Time/Loot for self, 3) Exploration
func (g2a *Group2Agent) estimateIndividualUtility(action infra.Action, heroType hero.HeroType) float64 {
	h := g2a.GetAssignedHero()
	if h == nil {
		return 0.0
	}

	utility := 0.0
	currentEnergy := h.GetEnergy()
	currentPos := h.GetPos()

	// Decode direction from action
	dir := infra.NoDirection
	switch action {
	case infra.MoveNorth:
		dir = infra.North
	case infra.MoveSouth:
		dir = infra.South
	case infra.MoveEast:
		dir = infra.East
	case infra.MoveWest:
		dir = infra.West
	case infra.AddTime:
		// Personal benefit from time extension (more time to loot!)
		// Priority scales with urgency: less time remaining = higher priority
		roundsLeft := float64(g2a.RoundsRemaining)

		// Urgent thresholds (slightly lower than social since it's selfish)
		if roundsLeft <= 10 {
			return 70.0 // CRITICAL: less than 10 rounds left!
		} else if roundsLeft <= 20 {
			return 50.0 // VERY HIGH: less than 20 rounds
		} else if roundsLeft <= 40 {
			return 35.0 // HIGH: less than 40 rounds
		} else {
			return 20.0 // MEDIUM: plenty of time, but still valuable
		}
	case infra.ExploreMall:
		// Check if we're standing on an UNLOCKED SearchTile (one that hasn't been explored yet)
		gameState := g2a.GetGameState()

		// Check if current position matches any searchable (locked) tiles
		for _, tile := range gameState.Tiles.SearchableTiles {
			if tile.Pos == currentPos && tile.Layer == h.GetLayer() {
				// Standing on an unexplored SearchTile - VERY high priority for personal gain!
				// Unlocking new regions means more loot opportunities for me
				return 55.0
			}
		}

		// Personal benefit from finding new tiles/resources
		return 4.0
	case infra.UseEscalator:
		// Check if we're oscillating between layers (going up/down repeatedly)
		if g2a.LayerChangeCount >= 3 {
			// Changed layers 3+ times recently - likely stuck in loop
			return -40.0
		}

		// Deprioritize - risky energy expenditure
		return -5.0
	case infra.NoAction:
		return -18.0 // Wasting time is bad for personal gain
	}

	if dir == infra.NoDirection {
		return 0.0
	}

	newPos := g2a.calculateNewPosition(currentPos, dir)

	// Check if this action is for MY hero or someone else's hero
	myHeroType := g2a.GetHeroType()
	isMyHero := (heroType == myHeroType)

	if isMyHero {
		// PRIORITY 1: PERSONAL SURVIVAL - Must escape alive
		nearestExit := g2a.getNearestExit(currentPos, h.GetLayer())
		if nearestExit != nil {
			currentDistToExit := g2a.distance(currentPos, nearestExit.Pos)
			newDistToExit := g2a.distance(newPos, nearestExit.Pos)
			energyMargin := float64(currentEnergy) - float64(currentDistToExit)*2

			// Personal survival is paramount - be even MORE cautious than social utility
			// Selfish agents prioritize their own survival above all else
			if energyMargin < 15.0 {
				// EMERGENCY: I must get to exit NOW
				if newDistToExit < currentDistToExit {
					utility += 120.0 // EXTREME priority for selfish survival
				} else {
					utility -= 100.0 // EXTREME penalty for moving away
				}
			} else if energyMargin < 25.0 {
				// WARNING: Should start heading out immediately
				if newDistToExit < currentDistToExit {
					utility += 80.0 // Very high priority
				} else {
					utility -= 60.0 // Strong penalty
				}
			} else if energyMargin < 35.0 {
				// CAUTION: Begin heading toward exit
				if newDistToExit < currentDistToExit {
					utility += 50.0 // High priority
				} else {
					utility -= 30.0 // Moderate penalty
				}
			} else {
				// SAFE: Exit is always good
				if newDistToExit < currentDistToExit {
					utility += 18.0
				} else {
					utility -= 10.0
				}
			}
		}

		// PRIORITY 2: TIME & LOOT - Personal resource gain when safe
		gameState := g2a.GetGameState()

		// Time tiles benefit me personally by extending my shopping time
		if len(gameState.Tiles.UnusedTimeTiles) > 0 {
			var nearestTimeTile *infra.Tile
			minDist := math.MaxInt
			for _, tile := range gameState.Tiles.UnusedTimeTiles {
				dist := g2a.distance(currentPos, tile.Pos)
				if dist < minDist {
					minDist = dist
					nearestTimeTile = tile
				}
			}

			if nearestTimeTile != nil {
				currentDistToTime := g2a.distance(currentPos, nearestTimeTile.Pos)
				newDistToTime := g2a.distance(newPos, nearestTimeTile.Pos)

				if newDistToTime < currentDistToTime {
					utility += 25.0
				} else {
					utility -= 10.0
				}
			}
		}

		// PRIORITY 2.5: SEARCH TILES - Unlock new regions for MORE LOOT!
		// From a selfish perspective, unlocking regions means more shops/time tiles for me
		if len(gameState.Tiles.SearchableTiles) > 0 {
			var nearestSearchTile *infra.Tile
			minDist := math.MaxInt
			for _, tile := range gameState.Tiles.SearchableTiles {
				// Only consider search tiles on our current layer
				if tile.Layer == h.GetLayer() {
					dist := g2a.distance(currentPos, tile.Pos)
					if dist < minDist {
						minDist = dist
						nearestSearchTile = tile
					}
				}
			}

			if nearestSearchTile != nil {
				currentDistToSearch := g2a.distance(currentPos, nearestSearchTile.Pos)
				newDistToSearch := g2a.distance(newPos, nearestSearchTile.Pos)

				// Only prioritize if we have PLENTY of energy to explore and return
				if nearestExit != nil {
					currentDistToExit := g2a.distance(currentPos, nearestExit.Pos)
					energyMargin := float64(currentEnergy) - float64(currentDistToExit)*2

					// Require more energy margin for selfish exploration (increased from 20 to 35)
					if energyMargin > 35.0 { // Very safe to explore
						// Moving towards SearchTile = more loot opportunities for ME
						if newDistToSearch < currentDistToSearch {
							utility += 18.0 // Medium-high priority (slightly lower than social for balance)
						} else if currentDistToSearch <= 3 {
							// Very close to SearchTile - don't walk past it!
							utility -= 12.0
						}
					}
				}
			}
		}

		// Loot for personal gain
		if g2a.LootRule == "evenly_split" {
			utility += 8.0 // Still good to get loot but not as important
		} else {
			if len(gameState.Tiles.UnlootedShops) > 0 {
				nearestShop := g2a.getNearestShop(currentPos)
				if nearestShop != nil {
					currentDistToShop := g2a.distance(currentPos, nearestShop.Pos)
					newDistToShop := g2a.distance(newPos, nearestShop.Pos)

					// Only go for loot if VERY safe - selfish agents want to survive above all
					if nearestExit != nil {
						distShopToExit := g2a.distance(nearestShop.Pos, nearestExit.Pos)
						energyNeeded := currentDistToShop + distShopToExit

						// Require much more energy buffer for selfish looting (increased from +12 to +30)
						if float64(currentEnergy) > float64(energyNeeded)+30.0 {
							if newDistToShop < currentDistToShop {
								utility += 22.0
							} else {
								utility -= 9.0
							}
						}
					}
				}
			}
		}

		// PRIORITY 3: EXPLORATION - Find new resources for myself
		// Strong penalty for revisiting to prevent back-and-forth movement
		if g2a.IsUnexploredTile(newPos) {
			utility += 8.0
		} else {
			visitCount := g2a.GetVisitCount(newPos)
			utility -= float64(visitCount) * 20.0 // Very strong penalty for selfish agents
		}

	} else {
		// For OTHER heroes: Evil agents want them to waste energy!
		if g2a.IsUnexploredTile(newPos) {
			// Other heroes exploring = they might find loot before me (bad for me)
			utility += 2.0
		} else {
			// Other heroes revisiting = they waste energy while I get ahead (good for me!)
			visitCount := g2a.GetVisitCount(newPos)
			utility += 2 - float64(visitCount)*12
		}
	}

	return utility
}

// estimateEnergyCost estimates the energy cost of an action
func (g2a *Group2Agent) estimateEnergyCost(action infra.Action) float64 {
	// Use the ActionCost map from infra package
	if cost, exists := infra.ActionCost[action]; exists {
		return float64(cost)
	}
	return 1.0 // Default cost
}

// Position and Movement Helpers
// ------------------------------

// calculateNewPosition calculates the new position after moving in a direction
func (g2a *Group2Agent) calculateNewPosition(pos infra.Position, dir infra.Direction) infra.Position {
	newPos := pos
	switch dir {
	case infra.North:
		newPos.Y = (pos.Y - 1 + infra.GridSize) % infra.GridSize
	case infra.South:
		newPos.Y = (pos.Y + 1) % infra.GridSize
	case infra.East:
		newPos.X = (pos.X + 1) % infra.GridSize
	case infra.West:
		newPos.X = (pos.X - 1 + infra.GridSize) % infra.GridSize
	}
	return newPos
}

// Sampling and Decision Helpers
// ------------------------------

// distance calculates Manhattan distance between two positions
func (g2a *Group2Agent) distance(pos1, pos2 infra.Position) int {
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

// ============================================================================
// SOCIAL CREDIT SYSTEM - Track agent morality and trustworthiness
// ============================================================================

// getSocialCredit returns the social credit score for an agent
// Default score is 50.0 for unknown agents (neutral)
func (g2a *Group2Agent) getSocialCredit(agentName string) float64 {
	if score, exists := g2a.SocialCreditScores[agentName]; exists {
		return score
	}
	// Default neutral score for unknown agents
	return 50.0
}

// updateSocialCredit modifies an agent's social credit score
// Positive delta rewards good behavior, negative delta punishes bad behavior
func (g2a *Group2Agent) updateSocialCredit(agentName string, delta float64) {
	currentScore := g2a.getSocialCredit(agentName)
	newScore := currentScore + delta

	// Clamp score between 0 and 100
	if newScore < 0 {
		newScore = 0
	} else if newScore > 100 {
		newScore = 100
	}

	g2a.SocialCreditScores[agentName] = newScore
}

// EvaluateProposedAction evaluates an agent's proposed action and updates their social credit
// This is the core function that judges action quality using utility functions
func (g2a *Group2Agent) EvaluateProposedAction(agentName string, action infra.Action, heroType hero.HeroType) {
	// Calculate both social and individual utility for this action
	socialUtility := g2a.estimateSocialUtility(action, heroType)
	individualUtility := g2a.estimateIndividualUtility(action, heroType)

	// Total utility is the weighted sum (same as in Phase 3)
	totalUtility := g2a.Beta*socialUtility + (1.0-g2a.Beta)*individualUtility

	// Normalize utility to social credit delta [-10, +10]
	// Good proposals (high utility) increase credit
	// Bad proposals (low utility) decrease credit
	var delta float64

	if totalUtility > 20.0 {
		// Excellent proposal (e.g., reaching exit/shop)
		delta = 10.0
	} else if totalUtility > 10.0 {
		// Good proposal (e.g., exploring new tiles)
		delta = 5.0
	} else if totalUtility > 5.0 {
		// Decent proposal
		delta = 2.0
	} else if totalUtility > 0.0 {
		// Neutral/slightly positive proposal
		delta = 0.0
	} else if totalUtility > -5.0 {
		// Slightly bad proposal
		delta = -2.0
	} else if totalUtility > -10.0 {
		// Bad proposal (e.g., wasting energy on visited tiles)
		delta = -5.0
	} else {
		// Very bad proposal (actively harmful)
		delta = -10.0
	}

	// Apply alignment-based modifiers
	// Good agents (high Beta) care more about social utility
	// Evil agents (low Beta) care more about individual utility
	if g2a.Beta > 0.6 {
		// Good agents: reward prosocial proposals more heavily
		if socialUtility > 10.0 {
			delta += 3.0
		}
	} else if g2a.Beta < 0.4 {
		// Evil agents: tolerate selfish proposals
		if individualUtility > 10.0 && socialUtility < 0 {
			delta += 2.0 // Reward clever selfishness
		}
	}

	g2a.updateSocialCredit(agentName, delta)
}

// GetSocialCreditRanking returns agents sorted by social credit (highest to lowest)
func (g2a *Group2Agent) GetSocialCreditRanking() []string {
	if len(g2a.SocialCreditScores) == 0 {
		return []string{}
	}

	// Create slice of agent names
	agents := make([]string, 0, len(g2a.SocialCreditScores))
	for name := range g2a.SocialCreditScores {
		agents = append(agents, name)
	}

	// Sort by score (descending)
	for i := 0; i < len(agents); i++ {
		for j := i + 1; j < len(agents); j++ {
			if g2a.SocialCreditScores[agents[j]] > g2a.SocialCreditScores[agents[i]] {
				agents[i], agents[j] = agents[j], agents[i]
			}
		}
	}

	return agents
}

// ============================================================================
// VOTING HELPER FUNCTIONS
// ============================================================================

// calculateProposalImportance returns how important the top proposal is to this agent
// Returns a score between 0.0 (unimportant) and 1.0 (critical)
// This is used to decide whether voting is worth the energy cost
func (g2a *Group2Agent) calculateProposalImportance() float64 {
	h := g2a.GetAssignedHero()
	if h == nil || h.HasExited() {
		return 0.0 // No importance if hero is gone
	}

	ht := g2a.GetHeroType()
	validActionMap := g2a.GetValidActions()
	validActions := validActionMap[ht]

	if len(validActions) == 0 {
		return 0.0 // No actions available
	}

	// Calculate utilities using shared helper function
	utilities := g2a.calculateActionUtilities(validActions, ht)

	// Find max and min utilities
	maxUtility := utilities[0]
	minUtility := utilities[0]
	for _, utility := range utilities {
		if utility > maxUtility {
			maxUtility = utility
		}
		if utility < minUtility {
			minUtility = utility
		}
	}

	// Normalize max utility to [0.0, 1.0] range
	// If all utilities are similar, importance is low
	// If max is much better than others, importance is high
	utilityRange := maxUtility - minUtility
	if utilityRange < 0.1 {
		// All actions have similar utility - voting doesn't matter much
		return 0.2
	}

	// Base importance on how good the best action is
	// Map utility to importance score
	importance := 0.5 // Base importance

	// High utility actions are more important to vote on
	if maxUtility > 20.0 {
		importance = 0.9 // Very important (e.g., reaching exit/shop)
	} else if maxUtility > 10.0 {
		importance = 0.7 // Important (e.g., exploring new tiles)
	} else if maxUtility > 5.0 {
		importance = 0.5 // Moderate importance
	} else if maxUtility > 0.0 {
		importance = 0.3 // Low importance
	} else {
		importance = 0.1 // Very low importance (all bad options)
	}

	// Increase importance if hero is in critical state (low energy)
	heroEnergy := h.GetEnergy()
	if heroEnergy < 20 {
		// Critical state - need to coordinate to reach shop/exit
		importance = math.Max(importance, 0.8)
	} else if heroEnergy < 40 {
		// Low energy - coordination is valuable
		importance += 0.1
	}

	// Clamp to [0.0, 1.0]
	if importance > 1.0 {
		importance = 1.0
	}
	if importance < 0.0 {
		importance = 0.0
	}

	return importance
}

// trackParticipation records the participation decision and cost
// Maintains a rolling history for potential future analysis
func (g2a *Group2Agent) trackParticipation(participated bool, cost int) {
	g2a.VotingParticipationHistory = append(g2a.VotingParticipationHistory, participated)
	g2a.LastVotingCost = cost

	// Track consecutive non-participations for deadlock prevention
	if participated {
		g2a.ConsecutiveNonParticipations = 0 // Reset counter when we participate
	} else {
		g2a.ConsecutiveNonParticipations++ // Increment when we don't participate
	}

	// Keep history limited to last 20 decisions to avoid unbounded growth
	if len(g2a.VotingParticipationHistory) > 20 {
		g2a.VotingParticipationHistory = g2a.VotingParticipationHistory[1:]
	}
}

// ============================================================================
// MOVEMENT MEMORY FUNCTIONS - Track visited tiles across all heroes
// ============================================================================

// RecordVisitedTile records that a hero visited a specific position
// This should be called whenever any hero moves to track exploration progress
func (g2a *Group2Agent) RecordVisitedTile(pos infra.Position) {
	if g2a.AllVisitedTiles == nil {
		g2a.AllVisitedTiles = make(map[infra.Position]int)
	}
	g2a.AllVisitedTiles[pos]++
}

// HasVisitedTile checks if any hero has visited this position before
func (g2a *Group2Agent) HasVisitedTile(pos infra.Position) bool {
	if g2a.AllVisitedTiles == nil {
		return false
	}
	count, exists := g2a.AllVisitedTiles[pos]
	return exists && count > 0
}

// GetVisitCount returns how many times this position has been visited by any hero
func (g2a *Group2Agent) GetVisitCount(pos infra.Position) int {
	if g2a.AllVisitedTiles == nil {
		return 0
	}
	return g2a.AllVisitedTiles[pos]
}

// GetTotalExploredTiles returns the number of unique tiles explored by any hero
func (g2a *Group2Agent) GetTotalExploredTiles() int {
	if g2a.AllVisitedTiles == nil {
		return 0
	}
	return len(g2a.AllVisitedTiles)
}

// trackEscalatorUsage tracks escalator usage and layer changes to prevent looping
// Called at the start of each round to update anti-loop tracking
func (g2a *Group2Agent) trackEscalatorUsage() {
	h := g2a.GetAssignedHero()
	if h == nil || h.HasExited() {
		return
	}

	currentLayer := h.GetLayer()

	// Check if we changed layers since last round
	if g2a.LastLayer != currentLayer {
		g2a.LayerChangeCount++
		g2a.LastLayer = currentLayer
	} else {
		// Stayed on same layer - decay the layer change counter
		if g2a.LayerChangeCount > 0 {
			g2a.LayerChangeCount--
		}
	}
}

// UpdateVisitedTilesFromAllHeroes updates the memory by recording current positions of all heroes
// Call this each round to keep track of where all heroes have been
// Note: This requires access to all heroes' positions via the visible hero energy map
func (g2a *Group2Agent) UpdateVisitedTilesFromAllHeroes() {
	// Get current assigned hero and record its position
	h := g2a.GetAssignedHero()
	if h != nil && !h.HasExited() {
		g2a.RecordVisitedTile(h.GetPos())
	}
}

// IsUnexploredTile checks if a position has never been visited
func (g2a *Group2Agent) IsUnexploredTile(pos infra.Position) bool {
	return !g2a.HasVisitedTile(pos)
}

// GetExplorationRate returns the percentage of tiles explored (0.0 to 1.0)
// Assumes a grid size from infra package
func (g2a *Group2Agent) GetExplorationRate() float64 {
	totalTiles := infra.GridSize * infra.GridSize
	if totalTiles == 0 {
		return 0.0
	}
	return float64(g2a.GetTotalExploredTiles()) / float64(totalTiles)
}

// getNearestShop finds the closest unlooted shop from the current hero position
// Returns nil if no shops are available
func (g2a *Group2Agent) getNearestShop(fromPos infra.Position) *infra.Tile {
	gameState := g2a.GetGameState()
	if len(gameState.Tiles.UnlootedShops) == 0 {
		return nil
	}

	var nearestShop *infra.Tile
	minDist := math.MaxInt

	for _, shop := range gameState.Tiles.UnlootedShops {
		dist := g2a.distance(fromPos, shop.Pos)
		if dist < minDist {
			minDist = dist
			nearestShop = shop
		}
	}

	return nearestShop
}

// getNearestExit finds the closest exit tile from the current hero position
// Exits are located at the corners of each mall layer
func (g2a *Group2Agent) getNearestExit(fromPos infra.Position, layer int) *infra.Tile {
	gameState := g2a.GetGameState()
	if layer >= len(gameState.Environment.Layers) {
		return nil
	}

	mall := gameState.Environment.Layers[layer]
	if len(mall.ExitTiles) == 0 {
		return nil
	}

	var nearestExit *infra.Tile
	minDist := math.MaxInt

	for _, exit := range mall.ExitTiles {
		dist := g2a.distance(fromPos, exit.Pos)
		if dist < minDist {
			minDist = dist
			nearestExit = exit
		}
	}

	return nearestExit
}

// ClearVisitedTiles resets the visited tiles memory
// Useful for starting a new game or iteration
func (g2a *Group2Agent) ClearVisitedTiles() {
	g2a.AllVisitedTiles = make(map[infra.Position]int)
}

// GetMostVisitedTiles returns positions sorted by visit count (descending)
// Useful for identifying frequently traveled paths
func (g2a *Group2Agent) GetMostVisitedTiles(limit int) []infra.Position {
	if len(g2a.AllVisitedTiles) == 0 {
		return []infra.Position{}
	}

	// Create slice of positions
	type posCount struct {
		pos   infra.Position
		count int
	}
	positions := make([]posCount, 0, len(g2a.AllVisitedTiles))
	for pos, count := range g2a.AllVisitedTiles {
		positions = append(positions, posCount{pos: pos, count: count})
	}

	// Sort by count (descending)
	for i := 0; i < len(positions); i++ {
		for j := i + 1; j < len(positions); j++ {
			if positions[j].count > positions[i].count {
				positions[i], positions[j] = positions[j], positions[i]
			}
		}
	}

	// Return top N positions
	result := make([]infra.Position, 0, limit)
	for i := 0; i < len(positions) && i < limit; i++ {
		result = append(result, positions[i].pos)
	}

	return result
}
