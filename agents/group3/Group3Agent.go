package group3

import (
	"fmt"
	"math"
	"sort"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type Group3Agent struct {
	*agents.BaseGameAgent

	// Agents <--> Hero helper fields
	AgentList       []string                 `json:"-"`
	heroToAgentID   map[hero.HeroType]string `json:"-"`
	prevAgentToHero map[string]hero.IHero    `json:"-"`

	agentScores map[string]int `json:"-"`

	// Hero Outlook: trust score for each agentID (–1 to +1)
	Outlook map[string]float64

	// Action impact table: Impact[agentID][action] = utility value
	Impact map[string][]float64

	// Previous agent contributions
	LastTurnContributions map[string]float64 `json:"-"`

	// Our weights
	Params LearningParams `json:"-"`

	// Track our tiles
	VisitedTiles []*infra.Tile `json:"-"`
	LastTile     *infra.Tile   `json:"-"`
}

// ============================================================
// PHASE 3
// ============================================================

// ===========================
// ===== General Helpers =====
// ===========================
func (g3a *Group3Agent) UpdateAgentList() {
	agentToHeroMap := g3a.GetGameState().AgentToHeroMap
	if len(g3a.AgentList) >= len(agentToHeroMap) {
		// Early exit if we already have all of the agents for this game
		return
	}

	agentIDs := []string{}
	heroToAgentIDs := make(map[hero.HeroType]string)

	for agentID, hero := range agentToHeroMap {
		agentIDs = append(agentIDs, agentID)
		heroToAgentIDs[hero.GetHeroType()] = agentID
	}
	// AgentIDs sorted alphabetically
	sort.Strings(agentIDs)

	g3a.AgentList = agentIDs
	g3a.heroToAgentID = heroToAgentIDs
}

func (g3a *Group3Agent) SyncPrevHeroes() {
	agentToHeroMap := g3a.GetGameState().AgentToHeroMap
	g3a.prevAgentToHero = make(map[string]hero.IHero, len(agentToHeroMap))
	for agentID, hero := range agentToHeroMap {
		g3a.prevAgentToHero[agentID] = hero
	}
}

func (g3a *Group3Agent) GetMaxImpact() float64 {
	maxVal := math.Inf(-1)

	for _, vals := range g3a.Impact {
		for _, v := range vals {
			if v > maxVal {
				maxVal = v
			}
		}
	}

	if maxVal == math.Inf(-1) {
		return 0.0 // None found, so return default value of 0.0
	}

	return maxVal
}

func (g3a *Group3Agent) ManhatDistance(pos1 infra.Position, pos2 infra.Position) int {
	dx, dy := pos2.X-pos1.X, pos2.Y-pos1.Y
	return max(dx, -dx) + max(dy, -dy)
}

// ============================
// ===== Strategy Helpers =====
// ============================

// Return the loot gained (if any) this turn
func (g3a *Group3Agent) CalculateLootDelta(agentID string) int {
	agentToHero := g3a.GetGameState().AgentToHeroMap

	// Check that the agent exists in the current game state
	newHero, ok := agentToHero[agentID]
	if !ok || newHero == nil {
		// Agent not present or hero not assigned yet
		return 0
	}

	// Check that we have a previous hero recorded
	oldHero, ok := g3a.prevAgentToHero[agentID]
	if !ok || oldHero == nil {
		// No previous record; treat as zero delta
		return 0
	}

	newLoot := newHero.GetLootAmount()
	oldLoot := oldHero.GetLootAmount()

	lootDelta := newLoot - oldLoot

	// Return non-negative loot delta
	return max(lootDelta, 0)
}

// Return true if an agent made progress towards an exit
func (g3a *Group3Agent) CheckExitProgress(agentID string) bool {
	gameState := g3a.GetGameState()
	agentToHero := gameState.AgentToHeroMap

	// Check that the agent exists in the current game state
	newHero, ok := agentToHero[agentID]
	if !ok || newHero == nil {
		// Agent not present or hero not assigned yet
		return false
	}

	// Check that we have a previous hero recorded
	oldHero, ok := g3a.prevAgentToHero[agentID]
	if !ok || oldHero == nil {
		// No previous record; treat as zero delta
		return false
	}

	newPos := newHero.GetPos()
	oldPos := oldHero.GetPos()

	newDist := 2 * infra.GridSize // Worse than worst case
	for _, exit := range gameState.Environment.Layers[newHero.GetLayer()].ExitTiles {
		newDist = min(newDist, g3a.ManhatDistance(exit.Pos, newPos))
	}

	oldDist := 2 * infra.GridSize
	for _, exit := range gameState.Environment.Layers[oldHero.GetLayer()].ExitTiles {
		oldDist = min(oldDist, g3a.ManhatDistance(exit.Pos, oldPos))
	}

	return newDist < oldDist
}

// Return true if the action is "risky" (does not improve, but advances the game state)
// This includes erroneous moves, excessive energy use, risk of running out of time...
func (g3a *Group3Agent) CheckRisk(agentID string) bool {
	// TODO!!!
	return false
}

// Calculate the best expected value of any future agent-action pair, according to the learned Impact table.
// Approximates optimism about the future
func (g3a *Group3Agent) BestFutureValue() float64 {
	return g3a.GetMaxImpact()
}

// ===========================
// ===== Scheduled Calls =====
// ===========================

func (g3a *Group3Agent) StartOfIteration() {
	g3a.SyncPrevHeroes() // Restes store of previous hero states
}

func (g3a *Group3Agent) StartOfRound() {
	g3a.UpdateAgentList()
}

func (g3a *Group3Agent) EndOfRound() {
	if g3a.IsControllerOfLastAction {
		return
	}

	last := g3a.LastConfirmedAction
	if last == nil {
		return
	}
	lastAgentID := g3a.heroToAgentID[last.HeroType]
	cost := infra.ActionCost[last.Action]

	lootDelta := g3a.CalculateLootDelta(lastAgentID)
	movedTowardExit := g3a.CheckExitProgress(lastAgentID)
	risk := g3a.CheckRisk(lastAgentID)

	reward := g3a.ComputeImmediateReward(
		lootDelta,
		movedTowardExit,
		cost,
		risk,
	)

	future := g3a.BestFutureValue()

	// Update the contributions for this last turn before we learn from the turn
	agentContributions, valid := g3a.AssessAgentContributions()
	if valid {
		g3a.LastTurnContributions = agentContributions
	} else {
		fmt.Println("[Group 3 CRITICAL ERROR!] Agent contributions were not found. Hero <--> Agent list likely stale")
		return
	}

	// At the end of the round, we want to learn from the game progression
	g3a.LearnFromTurn(lastAgentID, last.Action, reward, future)

	// Store in our memory the heroes this turn (for pos and loot comparison)
	// We may need deep copy if we find this references the current hero stats
	g3a.SyncPrevHeroes() // Restes store of previous hero states

	g3a.UpdateVisitedTiles()
}

// ==========================
// ===== Strategy Calls =====
// ==========================

//ignore usedup spaces

// -----------------------
// Helper: avoid looted/used tiles
// -----------------------
func (g3a *Group3Agent) IsTileAvoidable(tile *infra.Tile) bool {
	if tile == nil {
		return false
	}

	env := g3a.GetGameState().Environment

	// 1. Check if shop is looted
	_, lootedShops := env.UnlockedShopTiles()
	for _, t := range lootedShops {
		if t == tile {
			return true
		}
	}

	// 2. Check if time tile is used
	_, usedTimeTiles := env.UnlockedTimeTiles()
	for _, t := range usedTimeTiles {
		if t == tile {
			return true
		}
	}

	return false
}

func (g3a *Group3Agent) UpdateVisitedTiles() {
	currTile := g3a.GetAssignedHero().GetTile()
	if currTile != g3a.LastTile {
		g3a.VisitedTiles = append(g3a.VisitedTiles, currTile)
	}

	g3a.LastTile = currTile
}

func (g3a *Group3Agent) BuildProposalsFor() []agents.RoundAction {
	gameState := g3a.GetGameState()
	agentToHeroMap := gameState.AgentToHeroMap
	possibleActions := g3a.GetPossibleAgentActions()

	type ScoredAction struct {
		RA    agents.RoundAction
		Score float64
	}

	scoredActions := []ScoredAction{}

	for agentID, actions := range possibleActions {
		heroType := agentToHeroMap[agentID].GetHeroType()
		for _, action := range actions {
			score := g3a.ScoreAction(agentID, action)

			scoredActions = append(scoredActions, ScoredAction{
				RA:    agents.RoundAction{HeroType: heroType, Action: action},
				Score: score,
			})
		}
	}

	// Sort best -> worst
	sort.Slice(scoredActions, func(i, j int) bool {
		return scoredActions[i].Score > scoredActions[j].Score
	})

	// Convert
	rankedScores := make([]agents.RoundAction, len(scoredActions))
	for i, scoredAction := range scoredActions {
		rankedScores[i] = scoredAction.RA
	}

	var rankedValidScores []agents.RoundAction
	for _, roundAction := range rankedScores {
		validActions := g3a.GetValidActions()[roundAction.HeroType]
		for _, validAction := range validActions {
			if validAction == roundAction.Action {
				rankedValidScores = append(rankedValidScores, roundAction)
			}
		}
	}

	// Filter visited tiles
	var rankedValidUnvisitedScores []agents.RoundAction
	for _, roundAction := range rankedValidScores {
		if roundAction.HeroType == g3a.GetHeroType() {
			nextTile := g3a.PredictTile(roundAction.Action)
			if nextTile != nil {
				visited := false
				for _, visitedTile := range g3a.VisitedTiles {
					if nextTile == visitedTile {
						visited = true
						break
					}
				}
				if visited {
					continue
				}
				if g3a.IsTileAvoidable(nextTile) {
					continue
				}
			}
		}
		rankedValidUnvisitedScores = append(rankedValidUnvisitedScores, roundAction)
	}

	// Return the number of expected proposals, or as many as possible if less
	expectedPropsals := g3a.ChairExpectedActionProposals

	if g3a.GetVotingRules() == "dictatorship" || g3a.GetVotingRules() == "simple_majority" {
		if len(rankedValidUnvisitedScores) > 0 {
			return rankedValidUnvisitedScores[0:1]
		}
	}

	return rankedValidUnvisitedScores[0:min(expectedPropsals, len(rankedValidUnvisitedScores))]
}

func (g3a *Group3Agent) PredictTile(action infra.Action) *infra.Tile {
	currTile := g3a.GetAssignedHero().GetTile()

	var newTile *infra.Tile
	if action == infra.MoveNorth || action == infra.MoveSouth || action == infra.MoveEast || action == infra.MoveWest {
		var posDelta infra.Position
		switch action {
		case infra.MoveNorth:
			posDelta = infra.Movement[infra.North]
		case infra.MoveSouth:
			posDelta = infra.Movement[infra.South]
		case infra.MoveEast:
			posDelta = infra.Movement[infra.East]
		case infra.MoveWest:
			posDelta = infra.Movement[infra.West]

		}
		currPos := currTile.Pos
		newPos := infra.Position{
			X: currPos.X + posDelta.X,
			Y: currPos.Y + posDelta.Y,
		}
		env := g3a.GetGameState().Environment
		mall := env.Layers[currTile.Layer]
		newTile = mall.GetTile(newPos)
		return newTile
	} else if action == infra.Warp {
		return currTile.WarpLink
	} else if action == infra.UseEscalator {
		return currTile.EscalatorLink
	}
	return nil
}

func (g3a *Group3Agent) AcceptOrRejectWinningAction(wonAction agents.RoundAction) bool {
	myHero := g3a.GetAssignedHero()
	if myHero == nil || myHero.HasExited() {
		// If we have exited, or aren't playing, we just accept - don't obstruct others; let them use our action
		return true
	}

	agentID := g3a.heroToAgentID[wonAction.HeroType]

	score := g3a.ScoreAction(agentID, wonAction.Action)

	// Threshold tuned from experience or params
	threshold := -2.0 // example (can be parameterized [TODO!!!])

	// Accept if above threshold
	return score >= threshold
}

func (g3a *Group3Agent) PrintImpact() {
	for _, agentID := range g3a.AgentList {
		impacts := g3a.GetImpacts(agentID)
		fmt.Printf("\t%s: [", agentID)
		for i, impact := range impacts {
			if i != len(impacts)-1 {
				fmt.Printf("%f, ", impact)
			} else {
				fmt.Printf("%f]\n", impact)
			}
		}
	}
}

func (g3a *Group3Agent) PrintOutlook() {
	fmt.Print("\t[")
	for i, agentID := range g3a.AgentList {
		if i != len(g3a.AgentList)-1 {
			fmt.Printf("%f, ", g3a.Outlook[agentID])
		} else {
			fmt.Printf("%f]\n", g3a.Outlook[agentID])
		}
	}
}
