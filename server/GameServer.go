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
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type GameServer struct {
	// embed functionality from package...
	// ...and tell BaseServer we're using IGameAgent
	*server.BaseServer[agents.IGameAgent]

	env             *infra.Environment
	startMall       *infra.Mall
	conn            net.Conn
	heroes          map[hero.HeroType]hero.IHero
	roundsRemaining int  // Timer: number of rounds remaining
	timerActive     bool // Timer: whether the timer is active
	// Track heroes who used teleport actions (escalator, warp) this round to prevent double-movement
	usedTeleportThisRound map[hero.HeroType]bool
}

// RunTurn now represents a full game inside an iteration.
// Each call executes as many rounds as needed until all heroes escape or someone runs out of energy.
// This is where the game loops (Phase 3). Therefore Phase 1 and 2 NEEDS TO BE COMPLETED by this stage
func (serv *GameServer) RunTurn(iterationIdx, gameIdx int) {
	fmt.Printf("\n====================[ ITERATION %d, GAME %d START ]====================\n", iterationIdx, gameIdx)

	serv.prepareNewGame(iterationIdx, gameIdx)

	round := 0
	if err := StreamGameIteration(serv, iterationIdx, gameIdx, round); err != nil {
		fmt.Fprintf(os.Stderr, "failed to stream initial game state: %v\n", err)
	}

	// Start of Phase 3
	gameWon := false
	for {
		if serv.CheckWinCondition() {
			gameWon = true
			fmt.Println("\n=== VICTORY! All heroes have escaped the mall! ===")
			break
		}

		if serv.HasHeroOutOfEnergy() {
			fmt.Println("\n=== GAME OVER: A hero has run out of energy. Ending game. ===")
			break
		}

		if serv.timerActive && serv.roundsRemaining <= 0 {
			fmt.Println("\n=== GAME OVER: Time has run out! Heroes failed to escape in time. ===")
			break
		}

		fmt.Printf("\n--------------------[ ITERATION %d, GAME %d, ROUND %d ]--------------------\n", iterationIdx, gameIdx, round+1)
		if serv.timerActive {
			fmt.Printf("Rounds remaining: %d\n", serv.roundsRemaining)
		}
		// Tell agents its the start of a round and allow them to decide on an action
		serv.runRound()

		// Decrement timer after the round completes
		if serv.timerActive {
			serv.roundsRemaining--
		}

		round++
		if err := StreamGameIteration(serv, iterationIdx, gameIdx, round); err != nil {
			fmt.Fprintf(os.Stderr, "failed to stream game state: %v\n", err)
		}
	}

	fmt.Printf("\n====================[ GAME %d COMPLETE AFTER %d ROUNDS ]====================\n", gameIdx, round)
	if gameWon {
		fmt.Println("Loot distribution can occur now based on agreed rules.")
	}
}

func (serv *GameServer) prepareNewGame(iterationIdx, gameIdx int) {
	fmt.Printf("Preparing game %d for iteration %d...\n", gameIdx, iterationIdx)
	serv.regenerateMall()
	serv.resetHeroesForNewGame()
	// Initialize timer for the new game
	serv.roundsRemaining = infra.DefaultTimerRounds
	serv.timerActive = true
	fmt.Printf("Timer initialized: %d rounds remaining\n", serv.roundsRemaining)

	// Assign heroes and actions at the start of Phase 3
	serv.assignHeroes()
	serv.assignActions()
}

// Shuffles and assigns a hero to each agent at the start of Phase 3
func (serv *GameServer) assignHeroes() {
	fmt.Printf("----------------------\n")
	fmt.Printf("=== START HERO REASSIGNMENTS ===\n")
	fmt.Printf("----------------------\n")

	// Shuffle hero assignments
	allAgents := serv.GetAgentMap() // Get all agents (fixed throughout the game)
	heroTypes := []hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}
	rand.Shuffle(len(heroTypes), func(i, j int) {
		heroTypes[i], heroTypes[j] = heroTypes[j], heroTypes[i]
	})

	// Reassign shuffled heroes to fixed agents
	i := 0
	for _, agent := range allAgents {
		// TODO: Remove type assertion after moving `SetHero` from UserGameAgent to BaseGameAgent
		if uga, ok := agent.(*agents.UserGameAgent); ok {
			oldHero := serv.heroes[uga.GetHeroType()]
			newHero := serv.heroes[heroTypes[i]]
			uga.SetHero(newHero)
			fmt.Printf("[%s]: %s -> %s\n", agent.GetName(), oldHero.GetName(), newHero.GetName())
			i++
		}
	}
	fmt.Printf("----------------------\n")
	fmt.Printf("=== HERO REASSIGNMENTS COMPLETE ===\n")
	fmt.Printf("----------------------\n")
}

// Shuffles and assigns 2 actions to each agent at the start of Phase 3
func (serv *GameServer) assignActions() {
	fmt.Printf("=== START ACTION REASSIGNMENTS (2 per agent) ===\n")
	fmt.Printf("----------------------\n")

	actions := []infra.Action{
		infra.ExploreMall,
		infra.UseEscalator,
		infra.Warp,
		infra.AddTime,
		infra.MoveNorth,
		infra.MoveSouth,
		infra.MoveEast,
		infra.MoveWest,
	}
	rand.Shuffle(len(actions), func(i, j int) {
		actions[i], actions[j] = actions[j], actions[i]
	})

	// Assign 2 actions per agent
	allAgents := serv.GetAgentMap()
	j := 0
	for _, agent := range allAgents {
		assignedActions := actions[j*2 : j*2+2]
		agent.SetAssignedActions(assignedActions)

		actionNames := make([]string, len(assignedActions))
		for i, a := range assignedActions {
			actionNames[i] = infra.ActionName[a]
		}
		heroName := serv.heroes[agent.GetHeroType()].GetName()
		fmt.Printf("[%s] (%s): %v\n", heroName, agent.GetName(), actionNames)
		j++
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("=== ACTION ASSIGNMENTS COMPLETE ===\n")
	fmt.Printf("----------------------\n")
}

// This function executes Phase 3 of a iteration, where each call of runRound happens at
func (serv *GameServer) runRound() {
	// Clear teleport action tracking for this round
	serv.usedTeleportThisRound = make(map[hero.HeroType]bool)
	// ====================================================================================
	// TODO: replace these two functions with one function i.e. RunAction()
	// Idea: this function takes the result from voting (i.e. a string array of hero name, action),
	// loop through all 4 agents, finds the agent that the voted action belongs to,
	// calls that agent's refuse algo function, executes the action if accept and etc if refuse

	// Execute any pending actions from the previous round (e.g. search tiles)
	serv.RunActionTurn()
	// This function should invoke all agents and make them decide on a movement direction / action
	serv.RunMovementTurn()
	// ====================================================================================

	// After movement, determine whether anyone should queue a search action for next round
	// This function is only for MVP visualisation
	serv.AssignSearchActions() // TODO: to be removed

	// Check for loot shop interactions
	serv.CheckLootShopInteractions()

	// Check for exit conditions
	serv.CheckExitConditions()

	fmt.Println("===GRID===:")
	serv.PrintGrid()
}

// just implement GameRunner
func (serv *GameServer) RunStartOfIteration(iterationNum int) {
	fmt.Printf("\n========[ ITERATION %d BEGINNING ]========\n", iterationNum)

	// Reset all agents' roles
	for _, ag := range serv.GetAgentMap() {
		ag.SetRole(agents.VoterRole)
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("Server: Starting Phase 1: Team Formation\n")
	fmt.Printf("----------------------\n")

	agentMap := serv.GetAgentMap()
	// Convert map to slice of IDs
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
	for _, ag := range agentMap {
		agentNames = append(agentNames, ag.GetName())
	}

	// start nomination phase for all agents
	for _, ag := range agentMap {
		ag.StartPhase1(agentNames, len(agentMap)-1)
	}

	// in loop, check for state of chairAgent, when count is done, print results
	for {
		if chairAgent.GetChairPhase1Ready() == 4 {
			// all replies received
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	fmt.Printf("----------------------\n")
	fmt.Printf("Server: Phase 1 Complete.\n")
	fmt.Printf("Server: Starting Phase 2: Rule Formation\n")
	fmt.Printf("----------------------\n")

	// start phase 2 for all agents
	for _, ag := range agentMap {
		ag.StartPhase2()
	}

	// Reset heroes
	for _, hero := range serv.heroes {
		hero.ResetEnergy()
		hero.ResetLoot()
		// Reset exit status for new iteration
		hero.SetExited(false)
		// Note: Don't reset memory (KnownExits, KnownShops) - agents remember across iterations
	}
}

// just implement GameRunner
func (serv *GameServer) RunEndOfIteration(int) {
	fmt.Print("\n====================[ ITERATION OVER ]====================\n")
	// MVP Requirement: No communication during iteration
	// Communication happens between iterations
	fmt.Println("===MESSAGING (Between Iterations)===:")
	serv.RunMessagingTurn()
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

// Make all agents move - one hero moves per turn to prevent collisions
func (serv *GameServer) RunMovementTurn() {

	agentsMap := serv.GetAgentMap()

	fmt.Printf("=== STARTED MOVEMENT TURN (ROUND) ===\n")

	// Reset all agents before starting round
	for _, ag := range agentsMap {
		ag.ResetStartRound()
	}

	for _, ag := range agentsMap {
		ag.StartRound() // tell agent to start round and decide on movement
	}

	// Loop to check if proposals are finalised and messaging is completed
	for _, ag := range agentsMap {
		if (ag.GetRoundRole() == agents.ControllerLeaderRole && ag.GetVotingRules() != "dictatorship") || ag.GetRoundRole() == agents.DictatorRole {

			// Continuously ask chair if voting is complete
			for {
				if ag.GetChairPhase3Ready() {
					// all replies received
					break
				}
				time.Sleep(10 * time.Millisecond)
			}

		}
	}

	// Look at the proposal, and call a special function in agent who has permission to perform the action
	// action = winningAgent.PerformProposedAction()

	// Perform the action agent decides to do (CAN BE ANYTHING)
	// Use `hero.DoMevement(action)` to perform movement action in server physically

	// Get agent who's proposal won
	// info from the winning controller performing the action.
	var (
		winningAgent  agents.IGameAgent
		winningAction agents.RoundAction
		accepted      bool = false
	)

	// Scan all agents; only the one controlling the winning hero will return (action, true)
	for _, ag := range agentsMap {
		action, ok := ag.PerformProposedAction() // Groups can decide to override this function in UserGameAgent to use custom logic
		if ok {
			winningAgent = ag
			winningAction = action
			accepted = true
			break
		}
	}

	if accepted {
		fmt.Printf("Server: agent %v ACCEPTED winning action: Action=%v, Hero=%v\n",
			winningAgent.GetID(),
			infra.ActionName[winningAction.Action],
			hero.HeroName[winningAction.HeroType],
		)

		h := serv.heroes[winningAction.HeroType]

		var winning_action_translated infra.Direction
		// Convert winningAction.Action to a infra.Direction
		switch winningAction.Action {
		case infra.MoveEast:
			winning_action_translated = infra.East
		case infra.MoveNorth:
			winning_action_translated = infra.North
		case infra.MoveSouth:
			winning_action_translated = infra.South
		case infra.MoveWest:
			winning_action_translated = infra.West
		default:
			winning_action_translated = infra.NoDirection
		}

		if h != nil && !h.HasExited() && serv.canMove(h.GetPos(), winning_action_translated, h) {
			h.DoMovement(winning_action_translated)
			fmt.Printf("Server: [%s] moved %v to (%d,%d)\n",
				h.GetName(), winning_action_translated, h.GetPos().X, h.GetPos().Y)
		} else {
			fmt.Println("Server: winning action could not be executed (blocked tile / hero exited).")
		}
	} else {
		fmt.Println("Server: no agent accepted the winning action; no movement this round.")
	}

	fmt.Printf("=== MOVEMENT TURN (ROUND) COMPLETE ===\n")

}

func (serv *GameServer) canMove(current infra.Position, dir infra.Direction, movingHero hero.IHero) bool {
	if dir == infra.NoDirection {
		return false
	}
	next, ok := serv.nextPosition(current, dir)
	if !ok {
		return false
	}
	// Check region unlock status on the hero's current layer, not just layer 0
	heroTile := movingHero.GetTile()
	heroLayer := movingHero.GetLayer()
	if !heroTile.ParentRegion.Unlocked {
		return false
	}

	// Check if another hero is already at the target position on the same layer
	for _, hero := range serv.heroes {
		heroPos := hero.GetPos()
		if hero.GetHeroType() != movingHero.GetHeroType() && !hero.HasExited() &&
			heroPos == next && hero.GetLayer() == heroLayer {
			return false // Position occupied by another hero on same layer
		}
	}

	return true
}

func (serv *GameServer) nextPosition(current infra.Position, dir infra.Direction) (infra.Position, bool) {
	delta, ok := infra.Movement[dir]
	if !ok {
		return current, false
	}
	next := infra.Position{
		X: (current.X + delta.X + infra.GridSize) % infra.GridSize,
		Y: (current.Y + delta.Y + infra.GridSize) % infra.GridSize,
	}
	return next, true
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

// AssignSearchActions tags agents that are standing on search tiles so they can unlock adjacent regions next turn.
func (serv *GameServer) AssignSearchActions() {
	for _, ga := range serv.GetAgentMap() {
		hero := serv.heroes[ga.GetHeroType()]
		if hero.HasExited() {
			continue
		}
		tile := hero.GetTile()
		pos := tile.Pos
		if serv.ShouldSearch(tile) {
			ga.SetAction(infra.ExploreMall)
		} else if tile.Type == infra.TimeTile { // Standing on a time tile
			// Check if the tile is still available (not used) and hero has enough energy
			cost := infra.ActionCost[infra.AddTime]
			if tile.LootValue > 0 && hero.GetEnergy() >= cost {
				fmt.Printf("[%s] queued ADD TIME at (%d,%d)\n", hero.GetName(), pos.X, pos.Y)
				ga.SetAction(infra.AddTime)
			} else if tile.LootValue == 0 {
				fmt.Printf("[%s] is on time tile at (%d,%d), but it has already been used\n", hero.GetName(), pos.X, pos.Y)
				ga.SetAction(infra.NoAction)
			} else {
				fmt.Printf("[%s] is on time tile at (%d,%d), but doesn't have enough energy (need %d, have %d)\n",
					hero.GetName(), pos.X, pos.Y, cost, hero.GetEnergy())
				ga.SetAction(infra.NoAction)
			}
		} else if tile.Type == infra.WarpTile && tile.WarpLink != nil { // Standing on a warp tile
			// Safety checks: unlocked dest, not occupied, energy for cost
			cost := infra.ActionCost[infra.Warp]
			if tile.ParentRegion.Unlocked && !serv.IsOccupied(tile) && hero.GetEnergy() >= cost {
				// Random decision (50% chance). Adjust as you like.
				if rand.Intn(2) == 0 {
					destPos := tile.WarpLink.Pos
					fmt.Printf("[%s] queued WARP at (%d,%d) -> (%d,%d)\n", hero.GetName(), pos.X, pos.Y, destPos.X, destPos.Y)
					ga.SetAction(infra.Warp)
				} else {
					fmt.Printf("[%s] decided NOT to warp at (%d,%d)\n", hero.GetName(), pos.X, pos.Y)
					ga.SetAction(infra.NoAction)
				}
			} else {
				ga.SetAction(infra.NoAction)
			}
		} else if tile.Type == infra.EscalatorTile { // Standing on an escalator tile
			// Currently auto queue UseEscalator only if destination is available
			destTile := tile.EscalatorLink
			if !destTile.ParentRegion.Unlocked || serv.IsOccupied(destTile) {
				fmt.Printf("[%s] escalator destination unavailable; not queuing use\n", hero.GetName())
				ga.SetAction(infra.NoAction)
			} else {
				fmt.Printf("[%s] queued USE ESCALATOR at (%d,%d) -> L%d(%d,%d)\n", hero.GetName(), pos.X, pos.Y, destTile.Layer, destTile.Pos.X, destTile.Pos.Y)
				ga.SetAction(infra.UseEscalator)
			}
		} else {
			ga.SetAction(infra.NoAction)
		}
	}
}

// RunActionTurn executes queued actions (currently search and add time) at the beginning of each turn.
func (serv *GameServer) RunActionTurn() {
	for _, ga := range serv.GetAgentMap() {
		ga.SetAction(infra.NoAction)
		hero := serv.heroes[ga.GetHeroType()]
		tile := hero.GetTile()
		pos := tile.Pos
		if hero.HasExited() {
			continue
		}
		switch ga.GetAction() {
		case infra.ExploreMall:
			region := tile.ParentRegion
			if tile.Type != infra.SearchTile {
				fmt.Printf("[%s] attempted search at layer %d (%d,%d), but this is not a search tile!\n",
					hero.GetName(), tile.Layer, pos.X, pos.Y)
			} else if serv.SearchThisTile(tile) {
				fmt.Printf("[%s] searched at layer %d (%d,%d) and unlocked region (%d,%d)!\n",
					hero.GetName(), tile.Layer, pos.X, pos.Y, region.Pos.X, region.Pos.Y)
			} else {
				fmt.Printf("[%s] searched at layer %d (%d,%d) but the region was already unlocked.\n",
					hero.GetName(), tile.Layer, pos.X, pos.Y)
			}
		case infra.AddTime:
			if tile.Type != infra.TimeTile {
				fmt.Printf("[%s] attempted to add time at (%d,%d), but this is not a time tile!\n",
					hero.GetName(), pos.X, pos.Y)
			} else if tile.LootValue == 0 {
				fmt.Printf("[%s] attempted to use time tile at (%d,%d), but it has already been used!\n",
					hero.GetName(), pos.X, pos.Y)
			} else {
				// Check if hero has enough energy for the action
				cost := infra.ActionCost[infra.AddTime]
				if hero.GetEnergy() >= cost {
					timeBonus := tile.LootValue // Get the bonus from the tile itself
					hero.AddEnergy(-cost)       // Deduct energy cost
					serv.roundsRemaining += timeBonus
					tile.LootValue = 0 // Mark tile as used
					fmt.Printf("[%s] used time tile at (%d,%d) and added %d rounds! Rounds remaining: %d\n",
						hero.GetName(), pos.X, pos.Y, timeBonus, serv.roundsRemaining)
				} else {
					fmt.Printf("[%s] attempted to use time tile at (%d,%d), but doesn't have enough energy (need %d, have %d)!\n",
						hero.GetName(), pos.X, pos.Y, cost, hero.GetEnergy())
				}
			}
		case infra.UseEscalator:
			if tile.Type != infra.EscalatorTile {
				fmt.Printf("[%s] attempted to use escalator at (%d,%d) but no escalator here\n", hero.GetName(), pos.X, pos.Y)
				continue
			}
			destTile := tile.EscalatorLink
			if !destTile.ParentRegion.Unlocked {
				fmt.Printf("[%s] attempted to use escalator to locked region at (%d,%d)\n", hero.GetName(), destTile.Pos.X, destTile.Pos.Y)
				continue
			}
			if serv.IsOccupied(destTile) {
				fmt.Printf("[%s] attempted to use escalator to (%d,%d) on layer %d but destination occupied\n", hero.GetName(), destTile.Pos.X, destTile.Pos.Y, destTile.Layer)
				continue
			}
			// energy cost
			cost := infra.ActionCost[infra.UseEscalator]
			if hero.GetEnergy() < cost {
				fmt.Printf("[%s] doesn't have energy to use escalator (need %d)\n", hero.GetName(), cost)
				continue
			}

			hero.AddEnergy(-cost)
			hero.TeleportTo(destTile)
			serv.usedTeleportThisRound[hero.GetHeroType()] = true
			fmt.Printf("[%s] used escalator from layer %d (%d,%d) -> layer %d (%d,%d)\n", hero.GetName(), tile.Layer, pos.X, pos.Y, destTile.Layer, destTile.Pos.X, destTile.Pos.Y)
		}
	}
}

// Check if heroes are on exit tiles and mark them as exited
func (serv *GameServer) CheckExitConditions() {
	for _, hero := range serv.heroes {
		tile := hero.GetTile()
		if !hero.HasExited() && tile.Type == infra.ExitTile {
			hero.SetExited(true)
			fmt.Printf("[%s] has reached an exit and exited!\n", hero.GetName())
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
				hero.AddEnergy(lootValue)
				fmt.Printf("Before looting = %d\n", shopTile.LootValue)
				shopTile.LootValue = 0 // Empty the shop after looting
				fmt.Printf("Tile looted! Now = %d\n", shopTile.LootValue)
			}
			fmt.Printf("[%s] looted a shop at (%d,%d) for %d loot!\n",
				hero.GetName(), heroPos.X, heroPos.Y, lootValue)
		}
	}
}

// make all agents message
func (serv *GameServer) RunMessagingTurn() {
	// Server-side coordination: Share information between all agents
	// This allows agents to work with other agents through server coordination
	serv.ShareInformationBetweenAgents()
}

// ========== WORK WITH OTHER AGENTS (Communication) ==========
// ShareInformationBetweenAgents shares information between all agents
// This uses GetAllAgents to work with other agents
func (serv *GameServer) ShareInformationBetweenAgents() {
	allAgents := serv.GetAgentMap()

	// Share information between all pairs of agents
	for _, agent1 := range allAgents {
		uga1, ok1 := agent1.(*agents.UserGameAgent)
		if !ok1 {
			continue
		}

		for _, agent2 := range allAgents {
			if agent1 == agent2 {
				continue // Skip self
			}

			uga2, ok2 := agent2.(*agents.UserGameAgent)
			if !ok2 {
				continue
			}

			// Share exits
			for _, exit := range uga1.KnownExits {
				uga2.AddKnownExit(exit)
			}

			// Share shops
			for _, shop := range uga1.KnownShops {
				uga2.AddKnownShop(shop)
			}
		}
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

func (serv *GameServer) regenerateMall() {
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

	// ...and add some more functionality for after the game
	fmt.Println("Game Over!")
	serv.CloseSocket()
}

// constructor for GameServer
func MakeGameServer(iterations, gamesPerIteration int) *GameServer {
	// embed BaseServer: maxTimeout = 10ms, maxThreads = 100
	serv := &GameServer{
		BaseServer: server.CreateBaseServer[agents.IGameAgent](iterations, gamesPerIteration, 10*time.Millisecond, 100), // treat BaseServer turns as games-per-iteration
		env:        infra.CreateEnvironment(),
		heroes:     make(map[hero.HeroType]hero.IHero),
	}

	serv.startMall = serv.env.Layers[0]

	// set GameRunner to bind RunTurn to BaseServer
	serv.SetGameRunner(serv)

	// Initialise socket
	if err := serv.InitSocket("127.0.0.1:5001"); err != nil {
		fmt.Fprintf(os.Stderr, "Socket init failed: %v\n", err)
	}

	startTiles := make([]*infra.Tile, len(serv.env.GetStartTiles()))
	copy(startTiles, serv.env.GetStartTiles())
	// Shuffle to assign heroes randomly among the four center tiles
	rand.Shuffle(len(startTiles), func(i, j int) { startTiles[i], startTiles[j] = startTiles[j], startTiles[i] })
	names := [4]hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}

	for i := 0; i < infra.NumAgents; i++ {
		tile := startTiles[i]

		// Initialise hero and agent
		// Agent-hero assignment is redundant here
		// Hero assignment is done in RunStartOfIteration
		var hero hero.IHero = hero.GetBaseHero(tile, names[i])
		var ga agents.IGameAgent = agents.GetUserGameAgent(serv, hero, fmt.Sprintf("Agent_%d", i), agents.VoterRole)
		ga.SetHeroType(hero)
		if uga, ok := ga.(*agents.UserGameAgent); ok {
			// Heroes know all exits and shops from the start (they can see the mall layout)
			for _, exitTile := range serv.startMall.ExitTiles {
				uga.AddKnownExit(exitTile)
			}
			for _, shopTile := range serv.startMall.ExitTiles {
				uga.AddKnownShop(shopTile)
			}
		}

		serv.AddAgent(ga)
		serv.heroes[names[i]] = hero
	}

	fmt.Println("===INITIAL GRID===:")
	serv.PrintGrid()

	return serv
}

func (serv *GameServer) GetGameAgentWithHero(heroType hero.HeroType) agents.IGameAgent {
	for _, ga := range serv.GetAgentMap() {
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

func (serv *GameServer) resetHeroesForNewGame() {
	startTiles := make([]*infra.Tile, len(serv.env.GetStartTiles()))
	copy(startTiles, serv.env.GetStartTiles())
	rand.Shuffle(len(startTiles), func(i, j int) { startTiles[i], startTiles[j] = startTiles[j], startTiles[i] })

	heroOrder := []hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}
	for posIdx, heroType := range heroOrder {
		h := serv.heroes[heroType]
		if h == nil {
			continue
		}
		h.SetTile(startTiles[posIdx%len(startTiles)])
		h.ResetEnergy()
		h.ResetLoot()
		h.SetExited(false)
	}

	for _, agent := range serv.GetAgentMap() {
		agent.SetAction(infra.NoAction)
		agent.SetMovementDir(infra.NoDirection)
		if uga, ok := agent.(*agents.UserGameAgent); ok {
			uga.ResetPerGameMemory()
			uga.ResetKnowledge(serv.startMall.ExitTiles, serv.startMall.ShopTiles)
		}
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
