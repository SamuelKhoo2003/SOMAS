package gameServer

import (
	"fmt"
	"math/rand"
	"net"
	"os"
	"time"
	"unicode"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/server"
	"github.com/google/uuid"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/agents/group1"
	"github.com/jfgavin/SOMAS-CW-2025/agents/group2"
	"github.com/jfgavin/SOMAS-CW-2025/agents/group3"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type GameServer struct {
	// embed functionality from package...
	// ...and tell BaseServer we're using IGameAgent
	*server.BaseServer[agents.IGameAgent]

	playingAgents   map[uuid.UUID]agents.IGameAgent
	env             *infra.Environment
	startMall       *infra.Mall
	conn            net.Conn
	heroes          map[hero.HeroType]hero.IHero
	roundsRemaining int  // Timer: number of rounds remaining
	timerActive     bool // Timer: whether the timer is active

	initialLoot       int
	entryCost         int
	lootToEnergyRate  int
	energyToLootRate  int
	iterationForfeit  bool
	gamesPerIteration int
	noActionStreak    int // consecutive rounds with no executed action

	// Actions belonging to agents whose hero has exited become free for anyone to execute.
	freeActions map[infra.Action]struct{}

	experimentConfig *agents.ExperimentConfig
	gameResults      []GameResult

	// Roles at end of phase 2
	iterationRoles map[uuid.UUID]agents.Role
}

// RunTurn now represents a full game inside an iteration.
// Each call executes as many rounds as needed until all heroes escape or someone runs out of energy.
// This is where the game loops (Phase 3). Therefore Phase 1 and 2 NEEDS TO BE COMPLETED by this stage
func (serv *GameServer) RunTurn(iterationIdx, gameIdx int) {
	if serv.iterationForfeit {
		fmt.Printf("Iteration %d already forfeited; skipping game %d\n", iterationIdx, gameIdx)
		serv.recordGameResult(false, iterationIdx, gameIdx)
		return
	}
	fmt.Printf("\n====================[ ITERATION %d, GAME %d START ]====================\n", iterationIdx, gameIdx)

	// Reset roles to those assigned at end of phase 2
	for _, ag := range serv.GetPlayingAgentsMap() {
		if role, ok := serv.iterationRoles[ag.GetID()]; ok {
			ag.SetRoundRole(role)
		}
	}

	serv.PrepareNewGame(iterationIdx, gameIdx)

	if !serv.processMatchEntry(iterationIdx, gameIdx) {
		fmt.Println("Entry validation failed. Marking game as lost.")
		serv.finalizeEconomy(false, iterationIdx, gameIdx)
		return
	}

	round := 0
	if err := StreamGameIteration(serv, iterationIdx, gameIdx, round); err != nil {
		fmt.Fprintf(os.Stderr, "failed to stream initial game state: %v\n", err)
	}

	// Start of Phase 3
	gameWon := false
	gameLost := false
	for {
		if serv.CheckWinCondition() {
			gameWon = true
			fmt.Println("\n=== VICTORY! All heroes have escaped the mall! ===")
			break
		}

		if serv.HasHeroOutOfEnergy() {
			fmt.Println("\n=== GAME OVER: A hero has run out of energy. Ending game. ===")
			gameLost = true
			break
		}

		if serv.timerActive && serv.roundsRemaining <= 0 {
			fmt.Println("\n=== GAME OVER: Time has run out! Heroes failed to escape in time. ===")
			gameLost = true
			break
		}

		fmt.Printf("\n--------------------[ ITERATION %d, GAME %d, ROUND %d ]--------------------\n", iterationIdx, gameIdx, round+1)
		if serv.timerActive {
			fmt.Printf("Rounds remaining: %d\n", serv.roundsRemaining)
		}
		// Tell agents its the start of a round and allow them to decide on an action
		actionOccurred := serv.runRound()

		if !actionOccurred {
			serv.noActionStreak++
			fmt.Printf("Server: No action executed this round (streak %d/5).\n", serv.noActionStreak)
			if serv.noActionStreak >= 5 {
				fmt.Println("\n=== GAME OVER: No actions executed for 5 consecutive rounds. ===")
				gameLost = true
				break
			}
		} else {
			serv.noActionStreak = 0
		}

		// Decrement timer after the round completes
		if serv.timerActive {
			serv.roundsRemaining--
		}

		round++
		if err := StreamGameIteration(serv, iterationIdx, gameIdx, round); err != nil {
			fmt.Fprintf(os.Stderr, "failed to stream game state: %v\n", err)
		}
		serv.RunEndOfTurn()
	}

	fmt.Printf("\n====================[ GAME %d COMPLETE AFTER %d ROUNDS ]====================\n", gameIdx, round)
	serv.recordGameResult(gameWon && !gameLost, iterationIdx, gameIdx)
	serv.finalizeEconomy(gameWon && !gameLost, iterationIdx, gameIdx)

	// Prefund again for next game if applicable
	if gameIdx < serv.gamesPerIteration-1 {
		if !serv.fundEnergyForPhase2() {
			fmt.Println("Entry funding for next game failed (insufficient loot); forfeiting iteration.")
			serv.iterationForfeit = true
			return
		}
	}
}

func (serv *GameServer) PrepareNewGame(iterationIdx, gameIdx int) {
	fmt.Printf("Preparing game %d for iteration %d...\n", gameIdx, iterationIdx)
	serv.RegenerateMall()
	serv.ResetHeroesForNewGame()
	serv.noActionStreak = 0
	serv.freeActions = make(map[infra.Action]struct{})
	// Initialize timer for the new game
	serv.roundsRemaining = infra.DefaultTimerRounds
	serv.timerActive = true
	fmt.Printf("Timer initialized: %d rounds remaining\n", serv.roundsRemaining)

	// Assign actions at the start of Phase 3
	serv.AssignActions()

	// Restore carried-over energy from Phase 2 voting if available
	// (Energy set during Phase 2 prefund is left intact.)
}

func (serv *GameServer) processMatchEntry(iterationIdx, gameIdx int) bool {
	fmt.Printf("Processing entry validation for iteration %d game %d\n", iterationIdx, gameIdx)
	for ht, h := range serv.heroes {
		if h == nil {
			continue
		}
		if h.GetEnergy() <= 0 {
			fmt.Printf("Validation failed: %s has no energy to start.\n", hero.HeroName[ht])
			return false
		}
	}
	return true
}

// Shuffles and assigns a hero to each agent at the start of Phase 3
func (serv *GameServer) AssignHeroes() {
	fmt.Printf("----------------------\n")
	fmt.Printf("=== START HERO REASSIGNMENTS ===\n")
	fmt.Printf("----------------------\n")

	// Shuffle hero assignments
	allAgents := serv.GetPlayingAgentsMap() // Get all agents (fixed throughout the game)
	heroTypes := append([]hero.HeroType(nil), hero.HeroTypes...)
	rand.Shuffle(len(heroTypes), func(i, j int) {
		heroTypes[i], heroTypes[j] = heroTypes[j], heroTypes[i]
	})

	// Reassign shuffled heroes to fixed agents
	i := 0
	for _, agent := range allAgents {
		oldHero := serv.heroes[agent.GetHeroType()]
		newHero := serv.heroes[heroTypes[i]]
		agent.SetAssignedHero(newHero)
		fmt.Printf("[%s]: %s -> %s\n", agent.GetName(), oldHero.GetName(), newHero.GetName())
		i++
	}
	fmt.Printf("----------------------\n")
	fmt.Printf("=== HERO REASSIGNMENTS COMPLETE ===\n")
	fmt.Printf("----------------------\n")
}

// Shuffles and assigns 2 actions to each agent at the start of Phase 3
func (serv *GameServer) AssignActions() {
	fmt.Printf("=== START ACTION REASSIGNMENTS (2 per agent) ===\n")
	fmt.Printf("----------------------\n")

	actions := append([]infra.Action(nil), infra.ActionsList...)

	rand.Shuffle(len(actions), func(i, j int) {
		actions[i], actions[j] = actions[j], actions[i]
	})

	// Assign 2 actions per agent
	allAgents := serv.GetPlayingAgentsMap()
	i := 0
	for _, agent := range allAgents {
		assignedActions := actions[i*2 : i*2+2]
		agent.SetAssignedActions(assignedActions)

		actionNames := make([]string, len(assignedActions))
		for j, a := range assignedActions {
			actionNames[j] = infra.ActionName[a]
		}
		heroName := serv.heroes[agent.GetHeroType()].GetName()
		fmt.Printf("[%s] (%s): %v\n", heroName, agent.GetName(), actionNames)
		i++
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("=== ACTION ASSIGNMENTS COMPLETE ===\n")
	fmt.Printf("----------------------\n")
}

func (serv *GameServer) ActiveAgents() []agents.IGameAgent {
	active := []agents.IGameAgent{}
	for _, ag := range serv.GetPlayingAgentsMap() {
		active = append(active, ag)
	}
	return active
}

// This function executes Phase 3 of a iteration, where each call of runRound happens at
func (serv *GameServer) runRound() bool {
	serv.UpdateAgentValidActions()
	actionExecuted := serv.RunAction()

	// Check for loot shop interactions
	serv.CheckLootShopInteractions()

	// Check for exit conditions
	serv.CheckExitConditions()

	fmt.Println("===GRID===:")
	serv.PrintGrid()

	return actionExecuted
}

// UpdateAgentValidActions refreshes each agent's valid action map for the round.
func (serv *GameServer) UpdateAgentValidActions() {
	validActions := make(map[hero.HeroType][]infra.Action, len(serv.heroes))
	energyByHero := make(map[hero.HeroType]int, len(serv.heroes))
	positionsByHero := make(map[hero.HeroType]infra.Position, len(serv.heroes))
	for heroType, hero := range serv.heroes {
		validHeroActions := []infra.Action(nil)
		for _, action := range infra.ActionsList {
			if serv.heroCanPerformAction(hero, action) {
				validHeroActions = append(validHeroActions, action)
			}
		}
		validActions[heroType] = validHeroActions
		if hero != nil {
			energyByHero[heroType] = hero.GetEnergy()
			if !hero.HasExited() {
				positionsByHero[heroType] = hero.GetPos()
			}
		}
		actionNames := []string(nil)
		for _, action := range validHeroActions {
			actionNames = append(actionNames, infra.ActionName[action])
		}
		if hero != nil {
			fmt.Printf("[%s] valid actions this round: %v\n", hero.GetName(), actionNames)
		}
	}

	for _, agent := range serv.GetPlayingAgentsMap() {
		agent.SetValidActions(validActions)
		agent.SetVisibleHeroEnergy(energyByHero)
		agent.SetVisibleHeroPositions(positionsByHero)
	}
}

// eligibleAgentsForEntry returns agents with enough loot to pay the entry cost.
func (serv *GameServer) eligibleAgentsForEntry() []agents.IGameAgent {
	if serv.entryCost <= 0 {
		all := []agents.IGameAgent{}
		for _, ag := range serv.GetAgentMap() {
			all = append(all, ag)
		}
		return all
	}
	result := []agents.IGameAgent{}
	for _, ag := range serv.GetAgentMap() {
		if ag.GetLootBalance() >= serv.entryCost {
			result = append(result, ag)
		}
	}
	return result
}

// just implement GameRunner
func (serv *GameServer) RunStartOfIteration(iterationNum int) {
	fmt.Printf("\n========[ ITERATION %d BEGINNING ]========\n", iterationNum)
	serv.iterationForfeit = false

	// Reset all agents' roles
	for _, ag := range serv.GetAgentMap() {
		ag.SetRole(agents.VoterRole)
	}
	// Energy is per-game; clear it before Phase 1/2. Loot persists.
	for _, h := range serv.heroes {
		h.SetEnergy(0)
		h.SetExited(false)
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("Server: Starting Phase 1: Team Formation\n")
	fmt.Printf("----------------------\n")

	entryEligible := serv.eligibleAgentsForEntry()
	if len(entryEligible) == 0 {
		fmt.Println("No agents have enough loot to enter; iteration forfeited.")
		serv.iterationForfeit = true
		return
	}

	// Convert map to slice of IDs
	agentMap := serv.GetAgentMap()
	agentIDs := make([]uuid.UUID, 0, len(agentMap))
	for id := range agentMap {
		agentIDs = append(agentIDs, id)
	}

	// Choose random chair
	randomIndex := rand.New(rand.NewSource(time.Now().UnixNano())).Intn(len(agentIDs))
	chairID := agentIDs[randomIndex]

	chairAgent := serv.AccessAgentByID(chairID)
	chairAgent.SetRole(agents.ChairRole)

	fmt.Printf("Chosen Chair Agent: %s\n", chairAgent.GetName())
	//get list of names of all agents
	agentNames := []string{}
	for _, ag := range entryEligible {
		agentNames = append(agentNames, ag.GetName())
	}

	// start nomination phase for all agents
	for _, ag := range entryEligible {
		ag.StartPhase1(agentNames, len(entryEligible)-1)
	}

	// in loop, check for state of chairAgent, when count is done, print results
	for {
		// GetChairPhase1Ready() is checking if the agents voted in have acknowledged their role
		if chairAgent.GetChairPhase1Ready() >= 4 {
			serv.setPlayingAgents(chairAgent.GetChairResults())
			serv.AssignHeroes()

			// Debug: check only agents playing remain
			debugAgentNames := []string{}
			for _, ag := range serv.GetPlayingAgentsMap() {
				debugAgentNames = append(debugAgentNames, ag.GetName())
			}
			fmt.Printf("Server: Keeping only the agents playing: %v\n", debugAgentNames)
			// all replies received
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("Server: Phase 1 Complete.\n")
	fmt.Printf("Server: Starting Phase 2: Rule Formation\n")
	fmt.Printf("----------------------\n")

	// Prefund energy for voting by converting loot to energy using entry cost
	if !serv.fundEnergyForPhase2() {
		fmt.Println("Entry funding failed (insufficient loot); forfeiting iteration.")
		serv.iterationForfeit = true
		return
	}

	// start phase 2 for all agents
	for _, ag := range serv.GetPlayingAgentsMap() {
		ag.StartPhase2()
		ag.StartOfIteration()
	}

	// Reset heroes
	for _, hero := range serv.heroes {
		//hero.ResetEnergy()
		hero.ResetLoot()
		// Reset exit status for new iteration
		hero.SetExited(false)
		// Note: Don't reset memory (KnownExits, KnownShops) - agents remember across iterations
	}

	// Save roles
	serv.iterationRoles = make(map[uuid.UUID]agents.Role)
	for _, ag := range serv.GetPlayingAgentsMap() {
		serv.iterationRoles[ag.GetID()] = ag.GetRoundRole()
	}
}

func (serv *GameServer) RunEndOfTurn() {
	var previousRoundVotes map[string][]agents.RoundAction
	var uuid uuid.UUID

	for _, ag := range serv.GetPlayingAgentsMap() {
		role := ag.GetRoundRole()
		if (role != agents.ControllerLeaderRole && role != agents.DictatorRole) || (role == agents.ControllerLeaderRole && ag.GetVotingRules() == "dictatorship") {
			continue
		}

		previousRoundVotes = ag.GetPreviousRoundVotes()
		uuid = ag.GetID()
	}

	for _, ag := range serv.GetPlayingAgentsMap() {
		if ag.GetID() != uuid {
			ag.SetPreviousRoundVotes(previousRoundVotes)
		}
		ag.EndOfRound()
	}
	fmt.Print("\n====================[ ROUND OVER ]====================\n")
}

// just implement GameRunner
func (serv *GameServer) RunEndOfIteration(int) {
	for _, ag := range serv.GetPlayingAgentsMap() {
		ag.EndOfIteration()
	}
	fmt.Print("\n====================[ ITERATION OVER ]====================\n")
}

// output current grid of agents
func (serv *GameServer) PrintGrid() {
	fmt.Println("Legend: Hero on tile shown as [HeroTile], e.g., [dS]=dwarf on Shop, [e?]=edrick on Search")
	fmt.Println("        [d/e/t/o]=hero, [X]=exit, [?]=search, [W]=warp, [S]=shop(unlooted), [$]=shop(looted), [T]=time(unused), [t]=time(used), [^]=escalator up, [v]=escalator down, [.]=normal")

	// Print each layer separately
	for layerIdx := 0; layerIdx < len(serv.env.Layers); layerIdx++ {
		layer := serv.env.Layers[layerIdx]
		fmt.Printf("\n=== LAYER %d ===\n", layerIdx)

		// Build a quick lookup from reported positions for this layer only
		gridLookup := make(map[infra.Position]hero.IHero)
		for _, hero := range serv.heroes {
			if !hero.HasExited() && hero.GetLayer() == layerIdx {
				gridLookup[hero.GetPos()] = hero
			}
		}

		for y := range infra.GridSize {
			for x := range infra.GridSize {
				pos := infra.Position{X: x, Y: y}
				tile := layer.GetTile(pos)

				// Get tile character
				var tileChar rune
				switch tile.Type {
				case infra.ExitTile:
					tileChar = 'X'
				case infra.SearchTile:
					tileChar = '?'
				case infra.WarpTile:
					tileChar = 'W'
				case infra.LootShopTile:
					if tile.LootValue == 0 {
						tileChar = '$'
					} else {
						tileChar = 'S'
					}
				case infra.TimeTile:
					if tile.LootValue > 0 {
						tileChar = 'T' // Unused time tile
					} else {
						tileChar = 't' // Used time tile
					}
				case infra.EscalatorTile:
					destTile := tile.EscalatorLink
					if destTile.Layer > layerIdx {
						tileChar = '^' // Up escalator
					} else {
						tileChar = 'v' // Down escalator
					}
				default:
					tileChar = '.'
				}

				// Check if hero is at this position on this layer
				if hero, ok := gridLookup[pos]; ok {
					// Show hero + tile: e.g., "dS" = dero on shop, "e?" = edrick on search tile
					heroChar := unicode.ToLower([]rune(hero.GetName())[0])
					fmt.Printf("%c%c", heroChar, tileChar)
				} else {
					// No hero - show tile only with space for alignment
					fmt.Printf(" %c", tileChar)
				}
				fmt.Print(" ")
			}
			fmt.Println()
		}
	}
}

func (serv *GameServer) getAgentToHeroMap() map[string]hero.IHero {
	agentToHero := make(map[string]hero.IHero)
	for _, ag := range serv.GetPlayingAgentsMap() {
		agentToHero[ag.GetName()] = serv.heroes[ag.GetHeroType()]
	}
	return agentToHero
}

// RunAction coordinates the team decision phase and executes the agreed action immediately.
// Returns true if an action was executed successfully.
func (serv *GameServer) RunAction() bool {
	agentsMap := serv.GetPlayingAgentsMap()

	fmt.Printf("=== STARTED ACTION TURN (ROUND) ===\n")

	activeCount := len(agentsMap)
	for _, ag := range agentsMap {
		ag.SetRoundsRemaining(serv.roundsRemaining)
		switch ag.GetRoundRole() {
		case agents.DictatorRole:
			ag.SetExpectedActionProposals(1)
		case agents.ControllerLeaderRole:
			ag.SetExpectedActionProposals(activeCount)
		}
	}

	for _, ag := range agentsMap {
		ag.ResetStartRound()
	}

	unlootedShops, lootedShops := serv.env.UnlockedShopTiles()
	unusedTimeTiles, usedTimeTiles := serv.env.UnlockedTimeTiles()
	searchableTiles, unlockedSearchTiles := serv.env.SearchTilesByStatus()

	var newGameState agents.GameState = agents.GameState{
		Environment:    *serv.env,
		AgentToHeroMap: serv.getAgentToHeroMap(),
		Tiles: agents.TileStatusView{
			UnlootedShops:       unlootedShops,
			LootedShops:         lootedShops,
			UnusedTimeTiles:     unusedTimeTiles,
			UsedTimeTiles:       usedTimeTiles,
			SearchableTiles:     searchableTiles,
			UnlockedSearchTiles: unlockedSearchTiles,
		},
	}

	for _, ag := range agentsMap {
		ag.SetGameState(newGameState)
	}

	for _, ag := range agentsMap {
		ag.StartRound()
		ag.StartOfRound() // Schedule override for per-group implementation
	}

	for _, ag := range agentsMap {
		isChair := ag.GetRoundRole() == agents.ControllerLeaderRole && ag.GetVotingRules() != "dictatorship"
		isDictator := ag.GetRoundRole() == agents.DictatorRole
		if !(isChair || isDictator) {
			continue
		}
		for !ag.GetChairPhase3Ready() {
			time.Sleep(10 * time.Millisecond)
		}
	}

	var (
		winningAgent  agents.IGameAgent
		winningAction agents.RoundAction
		accepted      bool
	)

	for _, ag := range agentsMap {
		action, ok := ag.PerformProposedAction()
		if ok {
			winningAgent = ag
			winningAction = action
			accepted = true
			break
		}
	}

	if !accepted {
		fmt.Println("Server: no agent accepted the winning action; no action this round.")
		fmt.Printf("=== ACTION TURN (ROUND) COMPLETE ===\n")
		return false
	}

	fmt.Printf("Server: agent %v accepted winning action: Action=%v, Hero=%v\n",
		winningAgent.GetID(),
		infra.ActionName[winningAction.Action],
		hero.HeroName[winningAction.HeroType],
	)

	if !serv.agentControlsAction(winningAgent, winningAction) {
		fmt.Printf("Server: agent %v is not authorised to execute %v; skipping action.\n",
			winningAgent.GetID(),
			infra.ActionName[winningAction.Action],
		)
		fmt.Printf("=== ACTION TURN (ROUND) COMPLETE ===\n")
		return false
	}

	if !serv.executeWinningAction(winningAction) {
		fmt.Println("Server: winning action could not be executed.")
		fmt.Printf("=== ACTION TURN (ROUND) COMPLETE ===\n")
		return false
	}

	fmt.Printf("=== ACTION TURN (ROUND) COMPLETE ===\n")
	return true
}

func (serv *GameServer) agentControlsAction(agent agents.IGameAgent, winningAction agents.RoundAction) bool {
	for _, allowed := range agent.GetAssignedActions() {
		if allowed == winningAction.Action {
			return true
		}
	}

	// If the hero's owner has exited, the action is free for anyone to execute.
	if _, ok := serv.freeActions[winningAction.Action]; ok {
		return true
	}

	return false
}

func (serv *GameServer) executeWinningAction(winningAction agents.RoundAction) bool {
	h := serv.heroes[winningAction.HeroType]
	if h == nil {
		fmt.Printf("Server: no hero found for type %s\n", hero.HeroName[winningAction.HeroType])
		return false
	}
	if h.HasExited() {
		fmt.Printf("Server: %s has already exited and cannot act.\n", h.GetName())
		return false
	}

	switch winningAction.Action {
	case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:
		return serv.executeMovementAction(h, winningAction.Action)
	case infra.ExploreMall:
		return serv.executeExploreAction(h)
	case infra.AddTime:
		return serv.executeAddTimeAction(h)
	case infra.UseEscalator:
		return serv.executeEscalatorAction(h)
	case infra.Warp:
		return serv.executeWarpAction(h)
	default:
		fmt.Printf("Server: action %v is not supported yet.\n", infra.ActionName[winningAction.Action])
		return false
	}
}

func (serv *GameServer) executeMovementAction(h hero.IHero, action infra.Action) bool {
	dir := actionToDirection(action)
	if dir == infra.NoDirection {
		fmt.Printf("Server: [%s] attempted invalid movement action %v\n", h.GetName(), infra.ActionName[action])
		return false
	}
	if !serv.CanMove(dir, h) {
		fmt.Printf("Server: [%s] cannot move %s from (%d,%d)\n",
			h.GetName(),
			infra.MovementName[dir],
			h.GetPos().X,
			h.GetPos().Y,
		)
		return false
	}

	h.DoMovement(dir)
	fmt.Printf("Server: [%s] moved %s to (%d,%d)\n",
		h.GetName(),
		infra.MovementName[dir],
		h.GetPos().X,
		h.GetPos().Y,
	)
	return true
}

func (serv *GameServer) executeExploreAction(h hero.IHero) bool {
	tile := h.GetTile()
	pos := tile.Pos
	if tile.Type != infra.SearchTile {
		fmt.Printf("[%s] attempted search at layer %d (%d,%d), but this is not a search tile!\n",
			h.GetName(), tile.Layer, pos.X, pos.Y)
		return false
	}
	cost := infra.ActionCost[infra.ExploreMall]
	currentEnergy := h.GetEnergy()
	if !h.SpendEnergy(cost) {
		fmt.Printf("[%s] attempted to explore at (%d,%d), but doesn't have enough energy (need %d, have %d)!\n",
			h.GetName(), pos.X, pos.Y, cost, currentEnergy)
		return false
	}
	region := tile.ParentRegion
	if serv.SearchThisTile(tile) {
		fmt.Printf("[%s] searched at layer %d (%d,%d) and unlocked region (%d,%d)!\n",
			h.GetName(), tile.Layer, pos.X, pos.Y, region.Pos.X, region.Pos.Y)
	} else {
		fmt.Printf("[%s] searched at layer %d (%d,%d) but the region was already unlocked.\n",
			h.GetName(), tile.Layer, pos.X, pos.Y)
	}
	return true
}

func (serv *GameServer) executeAddTimeAction(h hero.IHero) bool {
	tile := h.GetTile()
	pos := tile.Pos
	if tile.Type != infra.TimeTile {
		fmt.Printf("[%s] attempted to add time at (%d,%d), but this is not a time tile!\n",
			h.GetName(), pos.X, pos.Y)
		return false
	}
	if tile.LootValue == 0 {
		fmt.Printf("[%s] attempted to use time tile at (%d,%d), but it has already been used!\n",
			h.GetName(), pos.X, pos.Y)
		return false
	}
	cost := infra.ActionCost[infra.AddTime]
	currentEnergy := h.GetEnergy()
	if !h.SpendEnergy(cost) {
		fmt.Printf("[%s] attempted to use time tile at (%d,%d), but doesn't have enough energy (need %d, have %d)!\n",
			h.GetName(), pos.X, pos.Y, cost, currentEnergy)
		return false
	}
	timeBonus := tile.LootValue
	serv.roundsRemaining += timeBonus
	tile.LootValue = 0
	fmt.Printf("[%s] used time tile at (%d,%d) and added %d rounds! Rounds remaining: %d\n",
		h.GetName(), pos.X, pos.Y, timeBonus, serv.roundsRemaining)
	return true
}

func (serv *GameServer) executeEscalatorAction(h hero.IHero) bool {
	tile := h.GetTile()
	pos := tile.Pos
	if tile.Type != infra.EscalatorTile {
		fmt.Printf("[%s] attempted to use escalator at (%d,%d) but no escalator here\n", h.GetName(), pos.X, pos.Y)
		return false
	}
	destTile := tile.EscalatorLink
	if destTile == nil {
		fmt.Printf("[%s] attempted to use escalator at (%d,%d) but destination missing\n", h.GetName(), pos.X, pos.Y)
		return false
	}
	if !destTile.ParentRegion.Unlocked {
		fmt.Printf("[%s] attempted to use escalator to locked region at (%d,%d)\n",
			h.GetName(), destTile.Pos.X, destTile.Pos.Y)
		return false
	}
	if serv.IsOccupied(destTile) {
		fmt.Printf("[%s] attempted to use escalator to (%d,%d) on layer %d but destination occupied\n",
			h.GetName(), destTile.Pos.X, destTile.Pos.Y, destTile.Layer)
		return false
	}
	cost := infra.ActionCost[infra.UseEscalator]
	currentEnergy := h.GetEnergy()
	if !h.SpendEnergy(cost) {
		fmt.Printf("[%s] doesn't have energy to use escalator (need %d, have %d)\n", h.GetName(), cost, currentEnergy)
		return false
	}

	h.TeleportTo(destTile)
	fmt.Printf("[%s] used escalator from layer %d (%d,%d) -> layer %d (%d,%d)\n",
		h.GetName(), tile.Layer, pos.X, pos.Y, destTile.Layer, destTile.Pos.X, destTile.Pos.Y)
	return true
}

func (serv *GameServer) executeWarpAction(h hero.IHero) bool {
	tile := h.GetTile()
	pos := tile.Pos
	if tile.Type != infra.WarpTile || tile.WarpLink == nil {
		fmt.Printf("[%s] attempted to warp at (%d,%d), but warp link unavailable\n", h.GetName(), pos.X, pos.Y)
		return false
	}
	destTile := tile.WarpLink
	if !destTile.ParentRegion.Unlocked {
		fmt.Printf("[%s] attempted to warp to locked region at (%d,%d)\n", h.GetName(), destTile.Pos.X, destTile.Pos.Y)
		return false
	}
	if serv.IsOccupied(destTile) {
		fmt.Printf("[%s] attempted to warp to (%d,%d) but destination occupied\n", h.GetName(), destTile.Pos.X, destTile.Pos.Y)
		return false
	}
	cost := infra.ActionCost[infra.Warp]
	currentEnergy := h.GetEnergy()
	if !h.SpendEnergy(cost) {
		fmt.Printf("[%s] doesn't have energy to warp (need %d, have %d)\n", h.GetName(), cost, currentEnergy)
		return false
	}

	h.TeleportTo(destTile)
	fmt.Printf("[%s] warped from (%d,%d) -> (%d,%d)\n",
		h.GetName(), pos.X, pos.Y, destTile.Pos.X, destTile.Pos.Y)
	return true
}

func (serv *GameServer) heroCanPerformAction(h hero.IHero, action infra.Action) bool {
	if h == nil || h.HasExited() {
		return false
	}

	tile := h.GetTile()

	switch action {
	case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:
		if h.GetEnergy() <= 0 {
			return false
		}
		dir := actionToDirection(action)
		return dir != infra.NoDirection && serv.CanMove(dir, h)
	case infra.ExploreMall:
		if tile == nil || h.GetEnergy() < infra.ActionCost[infra.ExploreMall] {
			return false
		}
		return serv.ShouldSearch(tile)
	case infra.AddTime:
		if tile == nil || tile.Type != infra.TimeTile || tile.LootValue == 0 {
			return false
		}
		cost := infra.ActionCost[infra.AddTime]
		return h.GetEnergy() >= cost
	case infra.UseEscalator:
		if tile == nil || tile.Type != infra.EscalatorTile || tile.EscalatorLink == nil {
			return false
		}
		destTile := tile.EscalatorLink
		if !destTile.ParentRegion.Unlocked || serv.IsOccupied(destTile) {
			return false
		}
		cost := infra.ActionCost[infra.UseEscalator]
		return h.GetEnergy() >= cost
	case infra.Warp:
		if tile == nil || tile.Type != infra.WarpTile || tile.WarpLink == nil {
			return false
		}
		destTile := tile.WarpLink
		if !destTile.ParentRegion.Unlocked || serv.IsOccupied(destTile) {
			return false
		}
		cost := infra.ActionCost[infra.Warp]
		return h.GetEnergy() >= cost
	default:
		return false
	}
}

func actionToDirection(action infra.Action) infra.Direction {
	switch action {
	case infra.MoveEast:
		return infra.East
	case infra.MoveNorth:
		return infra.North
	case infra.MoveSouth:
		return infra.South
	case infra.MoveWest:
		return infra.West
	default:
		return infra.NoDirection
	}
}

func (serv *GameServer) CanMove(dir infra.Direction, movingHero hero.IHero) bool {
	if dir == infra.NoDirection {
		return false
	}
	nextTile, ok := serv.NextTile(movingHero.GetTile(), dir)
	if !ok {
		return false
	}
	// Check region unlock status on the next tile
	if !nextTile.ParentRegion.Unlocked {
		return false
	}

	// Check if another hero is already at the target tile
	for _, hero := range serv.heroes {
		heroTile := hero.GetTile()
		if hero.GetHeroType() != movingHero.GetHeroType() && !hero.HasExited() &&
			nextTile == heroTile {
			return false // Tile occupied by another active hero
		}
	}

	return true
}

func (serv *GameServer) NextTile(current *infra.Tile, dir infra.Direction) (*infra.Tile, bool) {
	delta, ok := infra.Movement[dir]
	if !ok {
		return current, false
	}
	mall := current.ParentRegion.ParentMall
	pos := current.Pos

	nextPos := (infra.Position{
		X: pos.X + delta.X,
		Y: pos.Y + delta.Y,
	})

	if !nextPos.WithinGrid() {
		return nil, false
	}

	nextTile := mall.GetTile(nextPos)
	return nextTile, nextTile != nil
}

// might be worth making this something the agent keeps track of instead of game server
func (serv *GameServer) ShouldSearch(tile *infra.Tile) bool {
	if tile.Type == infra.SearchTile {
		region := tile.SearchLink
		if region != nil && !region.Unlocked {
			return true
		}
	}
	return false
}

func (serv *GameServer) SearchThisTile(tile *infra.Tile) bool {
	if !serv.ShouldSearch(tile) {
		return false
	}
	newRegion := tile.SearchLink
	newRegion.Unlocked = true
	return true
}

// Check if heroes are on exit tiles and mark them as exited
func (serv *GameServer) CheckExitConditions() {
	for _, hero := range serv.heroes {
		tile := hero.GetTile()
		if !hero.HasExited() && tile.Type == infra.ExitTile {
			hero.SetExited(true)
			fmt.Printf("[%s] has reached an exit and exited!\n", hero.GetName())

			// Check if the exiting hero belongs to the dictator agent
			exitingHeroType := hero.GetHeroType()
			exitingAgent := serv.GetGameAgentWithHero(exitingHeroType)

			// Free this agent's assigned actions for everyone else once their hero exits
			if exitingAgent != nil {
				// Record free actions
				for _, a := range exitingAgent.GetAssignedActions() {
					serv.freeActions[a] = struct{}{}
				}
				// Append freed actions to all remaining agents so anyone can accept/execute them
				for _, ag := range serv.playingAgents {
					current := ag.GetAssignedActions()
					// Build a set for quick lookup to avoid duplicates
					seen := make(map[infra.Action]struct{}, len(current))
					for _, c := range current {
						seen[c] = struct{}{}
					}
					updated := append([]infra.Action{}, current...)
					for a := range serv.freeActions {
						if _, ok := seen[a]; !ok {
							updated = append(updated, a)
						}
					}
					ag.SetAssignedActions(updated)
				}
			}

			if exitingAgent != nil && exitingAgent.GetRoundRole() == agents.DictatorRole {
				fmt.Printf("Dictator agent %s's hero has exited. Selecting new dictator...\n", exitingAgent.GetName())

				// Demote the exiting dictator before reassignment to avoid two dictators in the next round
				exitingAgent.SetRoundRole(agents.VoterRole)
				newDictator := serv.GetNewDictatorAgent(exitingAgent)
				if newDictator != nil {
					newDictator.SetRoundRole(agents.DictatorRole)
					fmt.Printf("New dictator selected: %s\n", newDictator.GetName())
				} else {
					fmt.Printf("Warning: Could not find a new dictator agent!\n")
				}
			}
		}
	}
}

// Check if heroes are on loot shop tiles and allow interaction
func (serv *GameServer) CheckLootShopInteractions() {
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			shopTile := hero.GetTile()
			heroPos := hero.GetPos()

			if shopTile.Type != infra.LootShopTile {
				continue
			}

			lootValue := shopTile.LootValue
			if lootValue == 0 {
				fmt.Printf("[%s] found an empty shop at (%d,%d).\n", hero.GetName(), heroPos.X, heroPos.Y)
				continue
			} else {
				hero.AddLoot(lootValue)
				fmt.Printf("Before looting = %d\n", shopTile.LootValue)
				shopTile.LootValue = 0 // Empty the shop after looting
				fmt.Printf("Tile looted! Now = %d\n", shopTile.LootValue)
			}
			fmt.Printf("[%s] looted a shop at (%d,%d) for %d loot!\n",
				hero.GetName(), heroPos.X, heroPos.Y, lootValue)
		}
	}
}

func (serv *GameServer) finalizeEconomy(gameWon bool, iterationIdx, gameIdx int) {
	if !gameWon {
		fmt.Println("Clearing hero loot and energy after loss (agent balances retained).")
		serv.burnAllEconomy()
		return
	}

	serv.distributeLoot()

	isFinalGame := gameIdx+1 >= serv.gamesPerIteration
	if isFinalGame {
		serv.convertRemainingEnergyToLoot()
	}
}

func (serv *GameServer) burnAllEconomy() {
	for _, ag := range serv.GetPlayingAgentsMap() {
		ag.SetEnergyBalance(0)
		if h := ag.GetAssignedHero(); h != nil {
			h.ResetLoot()
			h.SetEnergy(0) // Just to make sure :)
			h.SetExited(true)
		}
	}
}

func (serv *GameServer) currentLootRule() string {
	for _, ag := range serv.GetPlayingAgentsMap() {
		if rule := ag.GetLootRule(); rule != "" {
			return rule
		}
	}
	return "evenly_split"
}

func (serv *GameServer) currentPenaltyRule() string {
	for _, ag := range serv.GetPlayingAgentsMap() {
		if rule := ag.GetPenaltyRule(); rule != "" {
			return rule
		}
	}
	return ""
}

func (serv *GameServer) currentVotingRule() string {
	for _, ag := range serv.GetPlayingAgentsMap() {
		if rule := ag.GetVotingRules(); rule != "" {
			return rule
		}
	}
	return ""
}

func (serv *GameServer) recordGameResult(gameWon bool, iterationIdx, gameIdx int) {
	if serv.experimentConfig == nil {
		return
	}

	res := GameResult{
		Iteration:    iterationIdx,
		Game:         gameIdx,
		Selfishness:  serv.experimentConfig.Selfishness,
		VotingRule:   serv.experimentConfig.ForceVotingRule,
		LootRule:     serv.currentLootRule(),
		PenaltyRule:  serv.currentPenaltyRule(),
		Won:          gameWon,
		HeroLoot:     make(map[string]int),
		HeroEnergy:   make(map[string]int),
		HeroAgents:   make(map[string]string),
		HeroOrdering: append([]hero.HeroType{}, hero.HeroTypes...),
	}

	if res.VotingRule == "" {
		res.VotingRule = serv.currentVotingRule()
	}

	for _, ht := range hero.HeroTypes {
		name := hero.HeroName[ht]
		heroLoot := 0
		heroEnergy := 0
		if h := serv.heroes[ht]; h != nil {
			if gameWon {
				heroEnergy = h.GetEnergy()
				heroLoot = h.GetLootAmount()
			} else {
				heroEnergy = 0
			}
		}
		res.HeroLoot[name] = heroLoot
		res.HeroEnergy[name] = heroEnergy

		if ag := serv.GetGameAgentWithHero(ht); ag != nil {
			res.HeroAgents[name] = ag.GetName()
		} else {
			res.HeroAgents[name] = ""
		}
	}

	serv.gameResults = append(serv.gameResults, res)
}

func (serv *GameServer) distributeLoot() {
	rule := serv.currentLootRule()
	totalLoot := 0
	heroLoot := make(map[hero.HeroType]int)
	for hType, h := range serv.heroes {
		if h == nil {
			continue
		}
		loot := h.GetLootAmount()
		heroLoot[hType] = loot
		totalLoot += loot
		h.ResetLoot()
	}

	if totalLoot == 0 {
		fmt.Println("No loot to distribute at end of game.")
		return
	}

	switch rule {
	case "keep_own_loot":
		for hType, loot := range heroLoot {
			if ag := serv.GetGameAgentWithHero(hType); ag != nil {
				ag.AdjustLootBalance(loot)
			}
		}
	case "proportional_to_contribution":
		// Approximate contribution by energy spent (initial energy + loot gained - remaining energy)
		startEnergy := infra.ConvertLootToEnergy(serv.entryCost)
		totalContribution := 0
		contrib := make(map[hero.HeroType]int)
		for hType, h := range serv.heroes {
			if h == nil {
				continue
			}
			spent := startEnergy + heroLoot[hType] - h.GetEnergy()
			if spent < 0 {
				spent = 0
			}
			contrib[hType] = spent
			totalContribution += spent
		}
		if totalContribution == 0 {
			receivers := serv.ActiveAgents()
			if len(receivers) == 0 {
				return
			}
			share := totalLoot / len(receivers)
			remainder := totalLoot % len(receivers)
			for i, ag := range receivers {
				add := share
				if i < remainder {
					add++
				}
				ag.AdjustLootBalance(add)
			}
		} else {
			for hType, spent := range contrib {
				ag := serv.GetGameAgentWithHero(hType)
				if ag == nil {
					continue
				}
				portion := int(float64(totalLoot) * (float64(spent) / float64(totalContribution)))
				ag.AdjustLootBalance(portion)
			}
		}
	case "evenly_split":
		receivers := []agents.IGameAgent{}
		for _, ag := range serv.GetPlayingAgentsMap() {
			receivers = append(receivers, ag)
		}
		if len(receivers) == 0 {
			return
		}
		share := totalLoot / len(receivers)
		remainder := totalLoot % len(receivers)
		for i, ag := range receivers {
			add := share
			if i < remainder {
				add++
			}
			ag.AdjustLootBalance(add)
		}
	default:
		// Fallback: treat as keep_own_loot
		for hType, loot := range heroLoot {
			if ag := serv.GetGameAgentWithHero(hType); ag != nil {
				ag.AdjustLootBalance(loot)
			}
		}
	}

	fmt.Printf("Distributed %d loot using rule %s\n", totalLoot, rule)
}

func (serv *GameServer) convertRemainingEnergyToLoot() {
	for hType, h := range serv.heroes {
		if h == nil {
			continue
		}
		energy := h.GetEnergy()
		if energy <= 0 {
			continue
		}
		lootBack := infra.ConvertEnergyToLoot(energy)
		ag := serv.GetGameAgentWithHero(hType)
		if ag != nil {
			ag.AdjustLootBalance(lootBack)
			ag.SetEnergyBalance(0)
			fmt.Printf("Converted %d remaining energy for %s into %d loot for agent %s\n", energy, h.GetName(), lootBack, ag.GetName())
		}
		h.SetEnergy(0)
	}
}

// fundEnergyForPhase2 converts loot to energy for voting using the configured entry cost.
func (serv *GameServer) fundEnergyForPhase2() bool {
	if serv.entryCost <= 0 {
		return true
	}
	insufficient := false
	for _, ag := range serv.GetPlayingAgentsMap() {
		loot := ag.GetLootBalance()
		if loot < serv.entryCost {
			fmt.Printf("Agent %s cannot afford entry cost %d; skipping funding.\n", ag.GetName(), serv.entryCost)
			insufficient = true
			continue
		}
		ag.AdjustLootBalance(-serv.entryCost)
		energy := infra.ConvertLootToEnergy(serv.entryCost)
		ag.SetEnergyBalance(energy)
		fmt.Printf("Prefunded Agent %s with %d energy for Phase 2 (loot remaining %d)\n", ag.GetName(), energy, ag.GetLootBalance())
	}
	// if any agent could not pay, signal failure
	return !insufficient
}

type AgentBalance struct {
	Name   string
	Loot   int
	Energy int
}

func (serv *GameServer) ListAgentBalances() []AgentBalance {
	balances := []AgentBalance{}
	for _, ag := range serv.GetAgentMap() {
		balances = append(balances, AgentBalance{
			Name:   ag.GetName(),
			Loot:   ag.GetLootBalance(),
			Energy: ag.GetEnergyBalance(),
		})
	}
	return balances
}

func (serv *GameServer) ResetAllLoot(value int) {
	if value < 0 {
		value = 0
	}
	for _, ag := range serv.GetAgentMap() {
		ag.SetLootBalance(value)
	}
}

// Check if any hero has run out of energy (game-ending condition)
func (serv *GameServer) HasHeroOutOfEnergy() bool {
	for _, hero := range serv.heroes {
		if !hero.HasExited() && hero.GetEnergy() == 0 {
			return true
		}
	}
	return false
}

// Check win condition: all heroes have exited
func (serv *GameServer) CheckWinCondition() bool {
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			return false
		}
	}
	return true
}

func (serv *GameServer) RegenerateMall() {
	serv.env = infra.CreateEnvironment()
	serv.startMall = serv.env.Layers[0]
}

// Socket
func (serv *GameServer) InitSocket(address string) error {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return fmt.Errorf("failed to connect to Python: %w", err)
	} else {
		fmt.Printf("Socket successfully initialised at %s\n", address)
	}
	serv.conn = conn
	return nil
}

func (serv *GameServer) CloseSocket() {
	if serv.conn != nil {
		serv.conn.Close()
	}
}

// override start
func (serv *GameServer) Start() {
	// steal method from package...
	serv.BaseServer.Start()

	// add some more functionality for after the game
	// ...and add some more functionality for after the game
	serv.SaveAllAgents()
	fmt.Println("Game Over!")
	serv.CloseSocket()
}

// constructor for GameServer
//func MakeGameServer(iterations, gamesPerIteration int) *GameServer {
//	return makeGameServer(iterations, gamesPerIteration, true)
//}

func makeGameServer(iterations, gamesPerIteration int, connectSocket bool, entryCost int, initialLoot int, resetStorage bool) *GameServer {
	return makeGameServerWithConfig(iterations, gamesPerIteration, connectSocket, entryCost, initialLoot, resetStorage, nil)
}

func makeGameServerWithConfig(iterations, gamesPerIteration int, connectSocket bool, entryCost int, initialLoot int, resetStorage bool, cfg *agents.ExperimentConfig) *GameServer {
	// embed BaseServer: maxTimeout = 10ms, maxThreads = 100
	serv := &GameServer{
		BaseServer:        server.CreateBaseServer[agents.IGameAgent](iterations, gamesPerIteration, 10*time.Millisecond, 100), // treat BaseServer turns as games-per-iteration
		env:               infra.CreateEnvironment(),
		heroes:            make(map[hero.HeroType]hero.IHero),
		initialLoot:       infra.DefaultInitialLoot,
		entryCost:         infra.DefaultEntryCost,
		lootToEnergyRate:  infra.LootToEnergyRate,
		energyToLootRate:  infra.EnergyToLootRate,
		gamesPerIteration: gamesPerIteration,
		freeActions:       make(map[infra.Action]struct{}),
		experimentConfig:  cfg,
	}
	serv.InitialiseEconomy(entryCost, initialLoot)

	serv.startMall = serv.env.Layers[0]

	// set GameRunner to bind RunTurn to BaseServer
	serv.SetGameRunner(serv)

	// Initialise socket
	if connectSocket {
		if err := serv.InitSocket("127.0.0.1:5001"); err != nil {
			fmt.Fprintf(os.Stderr, "Socket init failed: %v\n", err)
		}
	}

	startTiles := make([]*infra.Tile, len(serv.env.GetSpawnTiles()))
	copy(startTiles, serv.env.GetSpawnTiles())
	// Shuffle to assign heroes randomly among the four center tiles
	rand.Shuffle(len(startTiles), func(i, j int) { startTiles[i], startTiles[j] = startTiles[j], startTiles[i] })
	heroNames := [4]hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}

	allAgents := group1.GetAllGroupGameAgents(serv)
	//allAgentsIgnoreTemp := append(allAgents, group2.GetAllGroupGameAgents(serv)...)
	//allAgentsIgnoreTemp = append(allAgents, group3.GetAllGroupGameAgents(serv)...)

	//if len(allAgentsIgnoreTemp) > 4 {
	//	fmt.Println("Temporarily removed for testing")
	//}

	allAgents = append(allAgents, group2.GetAllGroupGameAgents(serv)...)
	allAgents = append(allAgents, group3.GetAllGroupGameAgents(serv)...)

	// Each group returns at least 1 agent
	// If an extra one is required, we take the default agent
	if len(allAgents) < 4 {
		allAgents = append(allAgents, agents.GetAllGroupGameAgents(serv)...)
	}

	for i := 0; i < len(allAgents); i++ {
		// Initialise agent
		var ga agents.IGameAgent = allAgents[i]
		ga.SetExperimentConfig(cfg)
		ga.SetLootBalance(serv.initialLoot)
		serv.AddAgent(ga)

		if i < len(heroNames) {
			tile := startTiles[i]
			var hero hero.IHero = hero.GetBaseHero(tile, heroNames[i])
			serv.heroes[heroNames[i]] = hero
		}
	}

	serv.LoadAllAgents(resetStorage)

	// Set agent UUID to name map for all agents
	agentUUIDtoName := make(map[uuid.UUID]string)
	for _, ag := range serv.GetAgentMap() {
		agentUUIDtoName[ag.GetID()] = ag.GetName()
	}
	for _, ag := range serv.GetAgentMap() {
		ag.SetAgentUUIDtoNameMap(agentUUIDtoName)
	}

	if cfg == nil {
		fmt.Println("===INITIAL GRID===:")
		serv.PrintGrid()
	}

	return serv
}

func MakeGameServerWithSocket(iterations, gamesPerIteration int, connectSocket bool, entryCost int, initialLoot int, resetStorage bool) *GameServer {
	return makeGameServerWithConfig(iterations, gamesPerIteration, connectSocket, entryCost, initialLoot, resetStorage, nil)
}

func MakeGameServerForExperiment(iterations, gamesPerIteration int, cfg *agents.ExperimentConfig) *GameServer {
	return makeGameServerWithConfig(iterations, gamesPerIteration, false, infra.DefaultEntryCost, infra.DefaultInitialLoot, true, cfg)
}

func (serv *GameServer) InitialiseEconomy(entryCost, initialLoot int) {
	if entryCost > 0 {
		serv.entryCost = entryCost
	}
	if initialLoot >= 0 {
		serv.initialLoot = initialLoot
	}
}

func (serv *GameServer) GetGameAgentWithHero(heroType hero.HeroType) agents.IGameAgent {
	for _, ga := range serv.GetPlayingAgentsMap() {
		if ga.GetHeroType() == heroType {
			return ga
		}
	}
	return nil
}

func (serv *GameServer) IsShopLooted(pos infra.Position) bool {
	tile := serv.startMall.GetTile(pos)
	return tile.LootValue == 0
}

func (serv *GameServer) ResetHeroesForNewGame() {
	startTiles := make([]*infra.Tile, len(serv.env.GetSpawnTiles()))
	copy(startTiles, serv.env.GetSpawnTiles())
	rand.Shuffle(len(startTiles), func(i, j int) { startTiles[i], startTiles[j] = startTiles[j], startTiles[i] })

	heroOrder := append([]hero.HeroType(nil), hero.HeroTypes...)
	for posIdx, heroType := range heroOrder {
		h := serv.heroes[heroType]
		if h == nil {
			continue
		}
		h.SetTile(startTiles[posIdx%len(startTiles)])
		h.ResetLoot()
		h.SetExited(false)
	}
}

// IsOccupied reports whether any non-exited hero occupies tile.
func (serv *GameServer) IsOccupied(tile *infra.Tile) bool {
	for _, hero := range serv.heroes {
		if !hero.HasExited() && hero.GetTile() == tile {
			return true
		}
	}
	return false
}

func (serv *GameServer) GetPlayingAgentsMap() map[uuid.UUID]agents.IGameAgent {
	return serv.playingAgents
}

func (serv *GameServer) setPlayingAgents(playingAgents []string) {

	setAgentsPlaying := make(map[string]struct{})
	for _, name := range playingAgents {
		setAgentsPlaying[name] = struct{}{}
	}

	serv.playingAgents = make(map[uuid.UUID]agents.IGameAgent)
	for _, agent := range serv.GetAgentMap() {
		if _, isPlaying := setAgentsPlaying[agent.GetName()]; isPlaying {
			serv.playingAgents[agent.GetID()] = agent
		}
	}
}

func (serv *GameServer) GetNewDictatorAgent(oldDictator agents.IGameAgent) agents.IGameAgent {
	oldDictatorName := oldDictator.GetName()

	// Prefer the most complete hierarchy available (controller leader holds the Borda tally).
	bestHierarchy := oldDictator.GetDictatorHeirarchy()
	bestLen := len(bestHierarchy)
	for _, agent := range serv.playingAgents {
		if agent.GetID() == oldDictator.GetID() {
			continue
		}
		hierarchy := agent.GetDictatorHeirarchy()
		if len(hierarchy) > bestLen {
			bestHierarchy = hierarchy
			bestLen = len(hierarchy)
		}
	}

	for _, agentID := range bestHierarchy {
		if oldDictatorName != agentID {
			for _, agent := range serv.playingAgents {
				if agent.GetName() == agentID {
					// Check if this agent's hero has not exited
					agentHero := serv.heroes[agent.GetHeroType()]
					if agentHero != nil && !agentHero.HasExited() {
						return agent
					}
				}
			}
		}
	}

	// Fallback: find any agent whose hero hasn't exited
	for _, agent := range serv.playingAgents {
		if oldDictatorName != agent.GetName() {
			agentHero := serv.heroes[agent.GetHeroType()]
			if agentHero != nil && !agentHero.HasExited() {
				return agent
			}
		}
	}

	return nil
}
