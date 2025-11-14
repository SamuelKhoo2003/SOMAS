package gameServer

import (
	"fmt"
	"math/rand"
	"net"
	"os"
	"time"
	"unicode"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/server"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type GameServer struct {
	// embed functionality from package...
	// ...and tell BaseServer we're using IGameAgent
	*server.BaseServer[agents.IGameAgent]

	env            *infra.Environment
	mall           *infra.Mall
	startPositions []infra.Position
	conn           net.Conn
	heroes         map[hero.HeroType]hero.IHero
	roundsRemaining int  // Timer: number of rounds remaining
	timerActive     bool // Timer: whether the timer is active
}

// RunTurn now represents a full game inside an iteration.
// Each call executes as many rounds as needed until all heroes escape or someone runs out of energy.
func (serv *GameServer) RunTurn(iterationIdx, gameIdx int) {
	fmt.Printf("\n====================[ ITERATION %d, GAME %d START ]====================\n", iterationIdx, gameIdx)

	serv.prepareNewGame(iterationIdx, gameIdx)

	round := 0
	if err := StreamGameIteration(serv, iterationIdx, gameIdx, round); err != nil {
		fmt.Fprintf(os.Stderr, "failed to stream initial game state: %v\n", err)
	}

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
		serv.runRound()
		round++

		// Decrement timer after the round completes
		if serv.timerActive {
			serv.roundsRemaining--
		}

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

func (serv *GameServer) runRound() {
	// Execute any pending actions from the previous round (e.g. search tiles)
	serv.RunActionTurn()

	// Use intelligent movement strategy (heroes prioritise unlooted shops, then exits)
	serv.SetIntelligentMovementDirections()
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
	fmt.Println("Legend: Hero on tile shown as [HeroTile], e.g., [dS]=dero on Shop, [e?]=edrick on Search")
	fmt.Println("        [d/e/t/o]=hero, [X]=exit, [?]=search, [W]=warp, [S]=shop(unlooted), [$]=shop(looted), [T]=time(unused), [t]=time(used), [.]=normal")
	fmt.Println("Current Grid State:")

	// Build a quick lookup from reported positions
	gridLookup := make(map[infra.Position]hero.IHero)
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			gridLookup[hero.GetPos()] = hero
		}
	}

	for y := range infra.GridSize {
		for x := range infra.GridSize {
			pos := infra.Position{X: x, Y: y}
			tile := infra.GetTile(serv.mall, pos)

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
				if serv.IsShopLooted(pos) {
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
			default:
				tileChar = '.'
			}

			// Check if hero is at this position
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

// ========== INTELLIGENT METHODS ==========
// SetIntelligentMovementDirections - My intelligent strategy for movement
// (Kept for future use - not used in MVP)

func (serv *GameServer) SetIntelligentMovementDirections() {
	for _, ga := range serv.GetAgentMap() {
		hero := serv.heroes[ga.GetHeroType()]
		if !hero.HasExited() {
			pos := hero.GetPos()
			if serv.ShouldSearch(pos) {

				fmt.Printf("[%s] is on search tile at (%d,%d); holding position to attempt unlock.\n",
					hero.GetName(), pos.X, pos.Y)
				ga.SetMovementDir(infra.NoDirection)
				continue
			}
			if uga, ok := ga.(*agents.UserGameAgent); ok {
				direction := uga.DecideMovementDirection()
				if !serv.canMove(pos, direction, hero) {
					direction = serv.pickFallbackDirection(pos, direction, hero)
				}
				ga.SetMovementDir(direction)
			} else {
				ga.SetMovementDir(serv.pickFallbackDirection(pos, infra.NoDirection, hero))
			}
		}
	}
}

// make all agents move - one hero moves per turn to prevent collisions
func (serv *GameServer) RunMovementTurn() {

	// Testing messaging
	fmt.Printf("=== TESTING MESSAGING ===\n")
	serv.TestMessaging()
	fmt.Printf("=== MESSAGING COMPLETE ===\n")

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
	if !infra.IsRegionUnlockedAtPos(serv.mall, next) {
		return false
	}

	// Check if another hero is already at the target position
	for _, hero := range serv.heroes {
		if hero.GetHeroType() != movingHero.GetHeroType() && !hero.HasExited() && hero.GetPos() == next {
			return false // Position occupied by another hero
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

func (serv *GameServer) pickFallbackDirection(current infra.Position, preferred infra.Direction, hero hero.IHero) infra.Direction {
	if preferred != infra.NoDirection && serv.canMove(current, preferred, hero) {
		return preferred
	}
	candidates := make([]infra.Direction, 0, 4)
	for _, dir := range []infra.Direction{infra.North, infra.East, infra.South, infra.West} {
		if serv.canMove(current, dir, hero) {
			candidates = append(candidates, dir)
		}
	}
	if len(candidates) == 0 {
		return infra.NoDirection
	}
	return candidates[rand.Intn(len(candidates))]
}

func (serv *GameServer) ShouldSearch(pos infra.Position) bool {
	tile := infra.GetTile(serv.mall, pos)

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

	tile := infra.GetTile(serv.mall, pos)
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
		tile := infra.GetTile(serv.mall, pos)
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
			if dst, ok := infra.GetWarpDestination(serv.mall, pos); ok {
				// Safety checks: unlocked dest, not occupied, energy for cost
				cost := infra.ActionCost[infra.Warp]
				if infra.IsRegionUnlockedAtPos(serv.mall, dst) &&
					!serv.IsOccupied(dst) &&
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

			// ELSE: nothing special this turn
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
			region := infra.GetRegionAtPos(serv.mall, pos)
			regionPos, regionFound := infra.GetRegionIndex(serv.mall, region)
			if !regionFound {
				fmt.Println("Region not found in given Mall Layer during Explore Mall")
			}

			tile := infra.GetTile(serv.mall, pos)
			if tile.Type != infra.SearchTile {
				fmt.Printf("[%s] attempted search at (%d,%d), but this is not a search tile!\n",
					hero.GetName(), pos.X, pos.Y)
			} else if serv.SearchThisTile(pos) {
				fmt.Printf("[%s] searched at (%d,%d) and unlocked region (%d,%d)!\n",
					hero.GetName(), pos.X, pos.Y, regionPos.X, regionPos.Y)
			} else {
				fmt.Printf("[%s] searched at (%d,%d) but the region was already unlocked.\n",
					hero.GetName(), pos.X, pos.Y)
			}
			ga.SetAction(infra.NoAction)
		case infra.AddTime:
			pos := hero.GetPos()
			tile := infra.GetTile(serv.mall, pos)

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
		default:
			ga.SetAction(infra.NoAction)
		}
	}
}

// Check if heroes are on exit tiles and mark them as exited
func (serv *GameServer) CheckExitConditions() {
	for _, hero := range serv.heroes {
		pos := hero.GetPos()
		tile := infra.GetTile(serv.mall, pos)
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
			pos := hero.GetPos()
			shopTile := infra.GetTile(serv.mall, pos)

			if shopTile.Type != infra.LootShopTile {
				continue
			}

			lootValue := shopTile.LootValue
			if lootValue == 0 {
				fmt.Printf("[%s] found an empty shop at (%d,%d).\n", hero.GetName(), pos.X, pos.Y)
				if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
					uga.MarkShopLooted(pos)
				}
				continue
			} else {
				hero.AddLoot(lootValue)
				hero.AddEnergy(lootValue)
				fmt.Printf("Before looting = %d\n", shopTile.LootValue)
				shopTile.LootValue = 0 // Empty the shop after looting
				newTile := infra.GetTile(serv.mall, pos)
				fmt.Printf("Tile looted! Now = %d\n", newTile.LootValue)
			}
			if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
				uga.MarkShopLooted(pos)
			}
			fmt.Printf("[%s] looted a shop at (%d,%d) for %d loot!\n",
				hero.GetName(), pos.X, pos.Y, lootValue)
		}
	}
}

func (serv *GameServer) TestMessaging() {
	agentsMap := serv.GetAgentMap()
	// Grab any agent (we just need one to invoke DetermineChair)
	var any agents.IGameAgent
	for _, ag := range agentsMap {
		any = ag
		break
	}
	if any == nil {
		return
	}

	// 1) Pick a chair and set roles on all agents
	all := make([]agents.IGameAgent, 0, 4)
	for _, ag := range serv.GetAgentMap() {
		all = append(all, ag)
	}

	chair := any.DetermineChair(all)
	if chair == nil {
		return
	}

	// 2) Each broadcasts sends ranked proposals to the chair
	for _, ag := range all {
		props := serv.buildProposalsFor(ag)
		req := ag.GetRequestRoundStepMessage(props)

		if ag == chair {
			// broadcast won't deliver to the sender; ensure chair receives its own proposal
			ag.SendSynchronousMessage(req, chair.GetID())
		} else {
			ag.BroadcastSynchronousMessage(req)
		}
	}
}

func (serv *GameServer) buildProposalsFor(ag agents.IGameAgent) []agents.RoundStep {
	// MVP: propose three directions in a fixed preference order.
	ht := ag.GetHeroType()
	candidates := []infra.Direction{infra.North, infra.East, infra.South, infra.West}

	// Shuffle to simulate each agent’s personal ranking
	rand.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	steps := make([]agents.RoundStep, 0, 3)
	for i := 0; i < 3 && i < len(candidates); i++ {
		steps = append(steps, agents.RoundStep{
			Action:   infra.NoAction, // MVP: keep action neutral
			Dir:      candidates[i],
			HeroType: ht,
		})
	}
	return steps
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
	serv.mall = serv.env.Layers[0]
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

	serv.mall = serv.env.Layers[0]
	serv.startPositions = computeCentralStartPositions()

	// set GameRunner to bind RunTurn to BaseServer
	serv.SetGameRunner(serv)

	// Initialise socket
	if err := serv.InitSocket("127.0.0.1:5001"); err != nil {
		fmt.Fprintf(os.Stderr, "Socket init failed: %v\n", err)
	}

	startPositions := make([]infra.Position, len(serv.startPositions))
	copy(startPositions, serv.startPositions)
	// Shuffle to assign heroes randomly among the four center tiles
	rand.Shuffle(len(startPositions), func(i, j int) { startPositions[i], startPositions[j] = startPositions[j], startPositions[i] })
	names := [4]hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}

	for i := 0; i < infra.NumAgents; i++ {

		pos := startPositions[i]

		// Initialise hero and agent
		// Agent-hero assignment is redundant here
		// Hero assignment is done in RunStartOfIteration
		var hero hero.IHero = hero.GetBaseHero(pos, names[i])
		var ga agents.IGameAgent = agents.GetUserGameAgent(serv, hero)

		if uga, ok := ga.(*agents.UserGameAgent); ok {
			// Heroes know all exits and shops from the start (they can see the mall layout)
			for _, exitPos := range serv.mall.Exits {
				uga.AddKnownExit(exitPos)
			}
			for _, shopPos := range serv.mall.Shops {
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
	tile := infra.GetTile(serv.mall, pos)
	return tile.LootValue == 0
}

func (serv *GameServer) resetHeroesForNewGame() {
	if len(serv.startPositions) == 0 {
		serv.startPositions = computeCentralStartPositions()
	}

	shuffled := make([]infra.Position, len(serv.startPositions))
	copy(shuffled, serv.startPositions)
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	heroOrder := []hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}
	posIdx := 0
	for _, heroType := range heroOrder {
		h := serv.heroes[heroType]
		if h == nil {
			continue
		}
		h.SetPos(shuffled[posIdx%len(shuffled)])
		h.ResetEnergy()
		h.ResetLoot()
		h.SetExited(false)
		posIdx++
	}

	for _, agent := range serv.GetAgentMap() {
		agent.SetAction(infra.NoAction)
		agent.SetMovementDir(infra.NoDirection)
		if uga, ok := agent.(*agents.UserGameAgent); ok {
			uga.ResetPerGameMemory()
			uga.ResetKnowledge(serv.mall.Exits, serv.mall.Shops)
		}
	}
}

func computeCentralStartPositions() []infra.Position {
	cx1, cx2 := infra.GridSize/2-1, infra.GridSize/2
	cy1, cy2 := infra.GridSize/2-1, infra.GridSize/2
	return []infra.Position{
		{X: cx1, Y: cy1},
		{X: cx1, Y: cy2},
		{X: cx2, Y: cy2},
		{X: cx2, Y: cy1},
	}
}

// IsOccupied reports whether any non-exited hero occupies pos.
func (serv *GameServer) IsOccupied(pos infra.Position) bool {
	for _, h := range serv.heroes {
		if !h.HasExited() && h.GetPos() == pos {
			return true
		}
	}
	return false
}
