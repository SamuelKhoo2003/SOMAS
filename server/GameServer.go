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
}

// This function executes Phase 3 of a iteration, where each call of runRound happens at
func (serv *GameServer) runRound() {
	// Clear teleport action tracking for this round
	serv.usedTeleportThisRound = make(map[hero.HeroType]bool)

	// Execute any pending actions from the previous round (e.g. search tiles)
	serv.RunActionTurn()

	// This function should invoke all agents and make them decide on a movement direction / action
	serv.RunMovementTurn()

	// After movement, determine whether anyone should queue a search action for next round
	serv.AssignSearchActions()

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

	// Shuffle hero assignements
	allAgents := serv.GetAgentMap() // Get all agents (fixed thruout the game)
	heroTypes := []hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}
	rand.Shuffle(len(heroTypes), func(i, j int) {
		heroTypes[i], heroTypes[j] = heroTypes[j], heroTypes[i]
	})

	// Reassign shuffled heroes to fixed agents
	fmt.Println("=== HERO REASSIGNMENTS ===")
	i := 0
	for _, agent := range allAgents {
		if uga, ok := agent.(*agents.UserGameAgent); ok {
			oldHero := serv.heroes[uga.GetHeroType()]
			newHero := serv.heroes[heroTypes[i]]
			uga.SetHero(newHero)
			fmt.Printf("Agent #%d: %s -> %s\n", i+1, oldHero.GetName(), newHero.GetName())
			i++
		}
	}
	fmt.Println("=== REASSIGNMENTS COMPLETE ===")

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
				tile := infra.GetTile(layer, pos)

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

// make all agents move - one hero moves per turn to prevent collisions
func (serv *GameServer) RunMovementTurn() {

	agentsMap := serv.GetAgentMap()

	fmt.Printf("=== STARTED MOVEMENT TURN (ROUND) ===\n")

	// TODO: Implement datastrcuture to pass game state to the agents
	for _, ag := range agentsMap {
		ag.StartRound()
	}

	// Loop to check if proposals are finalised and messaging is completed
	// TODO: Communications team help implement same checking loop as phase 1 and 2

	for _, ag := range agentsMap {
		if ag.GetRoundRole() == agents.ControllerLeaderRole || ag.GetRoundRole() == agents.DictatorRole {

			// Ask chair if voting is complete
			// ag.checkIfVotingComplete()
			for {
				if ag.GetChairPhase3Ready() {
					// all replies received
					break
				}
				time.Sleep(10 * time.Millisecond)
			}

			// Get agent who's proposal won
			// winningAgent = some_agent_that_won

		}
	}

	// Look at the proposal, and call a special function in agent who has permission to perform the action
	// action = winningAgent.PerformProposedAction()

	// Perform the action agent decides to do (CAN BE ANYTHING)
	// Use `hero.DoMevement(action)` to perform movement action in server physically

	fmt.Printf("=== MOVEMENT TURN (ROUND) COMPLETE ===\n")

	// Get all non-exited heroes
	var activeHeroes []hero.IHero
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			activeHeroes = append(activeHeroes, hero)
		}
	}

	// Only move one hero per turn (round-robin or first available)
	if len(activeHeroes) > 0 {
		// Try each hero in order until one successfully moves
		for _, hero := range activeHeroes {
			// Skip heroes who used a teleport action this round
			if serv.usedTeleportThisRound[hero.GetHeroType()] {
				continue
			}
			dir := serv.GetGameAgentWithHero(hero.GetHeroType()).GetMovementDir()
			if dir != infra.NoDirection && serv.canMove(hero.GetPos(), dir, hero) {
				hero.DoMovement(dir)
				fmt.Printf("[%s] moved %v to (%d,%d)\n",
					hero.GetName(), dir, hero.GetPos().X, hero.GetPos().Y)
				break // Only one hero moves per turn
			}
		}
	}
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
	heroLayer := movingHero.GetLayer()
	if !infra.IsRegionUnlockedAtPos(serv.env.Layers[heroLayer], next) {
		return false
	}

	// Check if another hero is already at the target position on the same layer
	for _, hero := range serv.heroes {
		if hero.GetHeroType() != movingHero.GetHeroType() && !hero.HasExited() &&
			hero.GetPos() == next && hero.GetLayer() == heroLayer {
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

// getHeroLayerAtPos returns the layer of a hero at the given position, or -1 if no hero is there
func (serv *GameServer) getHeroLayerAtPos(pos infra.Position) int {
	for _, h := range serv.heroes {
		if !h.HasExited() && h.GetPos() == pos {
			return h.GetLayer()
		}
	}
	return -1
}

// might be worth making this something the agent keeps track of instead of game server
func (serv *GameServer) ShouldSearch(pos infra.Position) bool {
	heroLayer := serv.getHeroLayerAtPos(pos)
	if heroLayer < 0 || heroLayer >= len(serv.env.Layers) {
		return false
	}
	heroMall := serv.env.Layers[heroLayer]
	tile := infra.GetTile(heroMall, pos)

	if tile.Type == infra.SearchTile {
		region := tile.SearchLink
		if !region.Unlocked {
			return true
		}
	}
	return false
}

func (serv *GameServer) SearchThisTile(pos infra.Position) bool {
	if !serv.ShouldSearch(pos) {
		return false
	}

	heroLayer := serv.getHeroLayerAtPos(pos)
	heroMall := serv.env.Layers[heroLayer]
	tile := infra.GetTile(heroMall, pos)
	region := tile.SearchLink
	region.Unlocked = true
	return true
}

// AssignSearchActions tags agents that are standing on search tiles so they can unlock adjacent regions next turn.
func (serv *GameServer) AssignSearchActions() {
	for _, ga := range serv.GetAgentMap() {
		hero := serv.heroes[ga.GetHeroType()]
		if hero.HasExited() {
			continue
		}
		pos := hero.GetPos()
		layer := hero.GetLayer()
		heroMall := serv.env.Layers[layer]
		tile := infra.GetTile(heroMall, pos)
		if serv.ShouldSearch(pos) {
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
		} else if tile.Type == infra.WarpTile { // Standing on a warp tile
			if dst, ok := infra.GetWarpDestination(heroMall, pos); ok {
				// Safety checks: unlocked dest, not occupied, energy for cost
				cost := infra.ActionCost[infra.Warp]
				if infra.IsRegionUnlockedAtPos(heroMall, dst) &&
					!serv.IsOccupied(dst, hero.GetLayer()) &&
					hero.GetEnergy() >= cost {

					// Random decision (50% chance). Adjust as you like.
					if rand.Intn(2) == 0 {
						fmt.Printf("[%s] queued WARP at (%d,%d) -> %v\n", hero.GetName(), pos.X, pos.Y, dst)
						ga.SetAction(infra.Warp)
					} else {
						fmt.Printf("[%s] decided NOT to warp at (%d,%d)\n", hero.GetName(), pos.X, pos.Y)
						ga.SetAction(infra.NoAction)
					}
				} else {
					ga.SetAction(infra.NoAction)
				}
			} else {
				ga.SetAction(infra.NoAction)
			}
		} else if tile.Type == infra.EscalatorTile { // Standing on an escalator tile
			// Currently auto queue UseEscalator only if destination is available
			destTile := tile.EscalatorLink
			destRegion := destTile.ParentRegion
			if !destRegion.Unlocked || serv.IsOccupied(destTile.Pos, destTile.Layer) {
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
		hero := serv.heroes[ga.GetHeroType()]
		if hero.HasExited() {
			ga.SetAction(infra.NoAction)
			continue
		}
		switch ga.GetAction() {
		case infra.ExploreMall:
			pos := hero.GetPos()
			layer := hero.GetLayer()
			heroMall := serv.env.Layers[layer]
			region := infra.GetRegionAtPos(heroMall, pos)
			regionPos, regionFound := infra.GetRegionIndex(heroMall, region)
			if !regionFound {
				fmt.Printf("Region not found in Mall Layer %d during Explore Mall\n", layer)
			}

			tile := infra.GetTile(heroMall, pos)
			if tile.Type != infra.SearchTile {
				fmt.Printf("[%s] attempted search at layer %d (%d,%d), but this is not a search tile!\n",
					hero.GetName(), layer, pos.X, pos.Y)
			} else if serv.SearchThisTile(pos) {
				fmt.Printf("[%s] searched at layer %d (%d,%d) and unlocked region (%d,%d)!\n",
					hero.GetName(), layer, pos.X, pos.Y, regionPos.X, regionPos.Y)
			} else {
				fmt.Printf("[%s] searched at layer %d (%d,%d) but the region was already unlocked.\n",
					hero.GetName(), layer, pos.X, pos.Y)
			}
			ga.SetAction(infra.NoAction)
		case infra.AddTime:
			pos := hero.GetPos()
			layer := hero.GetLayer()
			tile := infra.GetTile(serv.env.Layers[layer], pos)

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
			ga.SetAction(infra.NoAction)
		case infra.UseEscalator:
			ga.SetAction(infra.NoAction)
			pos := hero.GetPos()
			srcLayer := hero.GetLayer()
			// Validate tile is escalator on hero's current layer
			srcMall := serv.env.Layers[srcLayer]
			tile := infra.GetTile(srcMall, pos)
			if tile.Type != infra.EscalatorTile {
				fmt.Printf("[%s] attempted to use escalator at (%d,%d) but no escalator here\n", hero.GetName(), pos.X, pos.Y)
				continue
			}
			destTile := tile.EscalatorLink
			destMall := destTile.ParentRegion.ParentMall

			if !infra.IsRegionUnlockedAtPos(destMall, destTile.Pos) {
				fmt.Printf("[%s] attempted to use escalator to locked region at (%d,%d)\n", hero.GetName(), destTile.Pos.X, destTile.Pos.Y)
				ga.SetAction(infra.NoAction)
				continue
			}
			if serv.IsOccupied(destTile.Pos, destTile.Layer) {
				fmt.Printf("[%s] attempted to use escalator to (%d,%d) on layer %d but destination occupied\n", hero.GetName(), destTile.Pos.X, destTile.Pos.Y, destTile.Layer)
				ga.SetAction(infra.NoAction)
				continue
			}
			// energy cost
			cost := infra.ActionCost[infra.UseEscalator]
			if hero.GetEnergy() < cost {
				fmt.Printf("[%s] doesn't have energy to use escalator (need %d)\n", hero.GetName(), cost)
				ga.SetAction(infra.NoAction)
				continue
			}

			hero.AddEnergy(-cost)
			hero.TeleportTo(destTile)
			serv.usedTeleportThisRound[hero.GetHeroType()] = true
			fmt.Printf("[%s] used escalator from layer %d (%d,%d) -> layer %d (%d,%d)\n", hero.GetName(), srcLayer, pos.X, pos.Y, destTile.Layer, destTile.Pos.X, destTile.Pos.Y)
			ga.SetAction(infra.NoAction)
		default:
			ga.SetAction(infra.NoAction)
		}
	}
}

// Check if heroes are on exit tiles and mark them as exited
func (serv *GameServer) CheckExitConditions() {
	for _, hero := range serv.heroes {
		pos := hero.GetPos()
		layer := hero.GetLayer()
		tile := infra.GetTile(serv.env.Layers[layer], pos)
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
			heroPos := hero.GetPos()
			heroLayer := hero.GetLayer()
			heroMall := serv.env.Layers[heroLayer]
			shopTile := infra.GetTile(heroMall, heroPos)

			if shopTile.Type != infra.LootShopTile {
				continue
			}

			lootValue := shopTile.LootValue
			if lootValue == 0 {
				fmt.Printf("[%s] found an empty shop at (%d,%d).\n", hero.GetName(), shopTile.Pos.X, shopTile.Pos.Y)
				if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
					uga.MarkShopLooted(heroPos)
				}
				continue
			} else {
				hero.AddLoot(lootValue)
				hero.AddEnergy(lootValue)
				fmt.Printf("Before looting = %d\n", shopTile.LootValue)
				shopTile.LootValue = 0 // Empty the shop after looting
				newTile := infra.GetTile(heroMall, heroPos)
				fmt.Printf("Tile looted! Now = %d\n", newTile.LootValue)
			}
			if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
				uga.MarkShopLooted(heroPos)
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
				if uga1.IsShopKnownLooted(shop) {
					uga2.MarkShopLooted(shop)
				}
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
			for _, exitPos := range serv.startMall.Exits {
				uga.AddKnownExit(exitPos)
			}
			for _, shopPos := range serv.startMall.Shops {
				uga.AddKnownShop(shopPos)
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
	tile := infra.GetTile(serv.startMall, pos)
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
			uga.ResetKnowledge(serv.startMall.Exits, serv.startMall.Shops)
		}
	}
}

// IsOccupied reports whether any non-exited hero occupies pos.
// If layer is provided, checks only that layer; otherwise defaults to layer 0.
func (serv *GameServer) IsOccupied(pos infra.Position, layer ...int) bool {
	targetLayer := 0
	if len(layer) > 0 {
		targetLayer = layer[0]
	}
	for _, h := range serv.heroes {
		if h.HasExited() || h.GetPos() != pos {
			continue
		}
		if h.GetLayer() == targetLayer {
			return true
		}
	}
	return false
}
