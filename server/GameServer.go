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

	gridWidth, gridHeight int
	grid                  map[infra.Position]agents.IGameAgent
	environment           *infra.Environment
	conn                  net.Conn
	heroes                map[hero.HeroType]hero.IHero
}

// RunTurn implementation - Move, show grid, and then Message
func (serv *GameServer) RunTurn(i, j int) {
	fmt.Printf("\n====================[ ITERATION %d, TURN %d ]====================\n", i, j)

	// Check if any hero has run out of energy - skip iteration if so
	if serv.ShouldSkipIteration() {
		fmt.Println("=== SKIPPING ITERATION: A hero has run out of energy ===")
		return
	}

	// Execute any pending actions from the previous turn (e.g. search tiles)
	serv.RunActionTurn()

	// Use intelligent movement strategy (heroes prioritise unlooted shops, then exits)
	serv.SetMyIntelligentMovementDirections()
	serv.RunMovementTurn()

	// After movement, determine whether anyone should queue a search action for next turn
	serv.AssignSearchActions()

	// Check for loot shop interactions
	serv.CheckLootShopInteractions()

	// Check for exit conditions
	serv.CheckExitConditions()

	fmt.Println("===GRID===:")
	serv.PrintGrid()

	// Check win condition
	if serv.CheckWinCondition() {
		fmt.Println("\n=== VICTORY! All heroes have looted the mall and exited! ===")
		// Note: The game will continue until all iterations complete
		// In a full implementation, you might want to stop early
	}

	StreamGameIteration(serv, i, j)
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
	fmt.Println("        [d/e/t/o]=hero, [X]=exit, [?]=search, [S]=shop(unlooted), [$]=shop(looted), [.]=normal")
	fmt.Println("Current Grid State:")

	// Build a quick lookup from reported positions
	gridLookup := make(map[infra.Position]hero.IHero)
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			gridLookup[hero.GetPos()] = hero
		}
	}

	for y := 0; y < serv.gridHeight; y++ {
		for x := 0; x < serv.gridWidth; x++ {
			pos := infra.Position{X: x, Y: y}
			tile := serv.environment.GetTile(pos)

			// Get tile character
			var tileChar rune
			switch tile.Type {
			case infra.ExitTile:
				tileChar = 'X'
			case infra.SearchTile:
				tileChar = '?'
			case infra.LootShopTile:
				if serv.environment.IsShopLooted(pos) {
					tileChar = '$'
				} else {
					tileChar = 'S'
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

// ========== RANDOM METHODS (Original Implementation) ==========
// SetRandomMovementDirections - Original random movement assignment
func (serv *GameServer) SetRandomMovementDirections() {
	movements := []infra.Direction{infra.North, infra.South, infra.West, infra.East}
	for _, gc := range serv.GetAgentMap() {
		hero := serv.heroes[gc.GetHeroType()]
		// set random movement direction for this agent
		index := rand.Intn(len(movements))
		gc.SetMovementDir(serv.pickFallbackDirection(hero.GetPos(), movements[index], hero))

		// delete this direction from the list, so it cannot be re-assigned this turn
		movements[index] = movements[len(movements)-1]
		movements = movements[:len(movements)-1]
	}
}

func (serv *GameServer) SetRandomActions() {
	// MVP: Actions are disabled (explore mall is not used in MVP)
	// Set all actions to NoAction
	for _, gc := range serv.GetAgentMap() {
		gc.SetAction(infra.NoAction)
	}
}

// ========== MY INTELLIGENT METHODS ==========
// SetMyIntelligentMovementDirections - My intelligent strategy for movement
// (Kept for future use - not used in MVP)

func (serv *GameServer) SetMyIntelligentMovementDirections() {
	for _, gc := range serv.GetAgentMap() {
		hero := serv.heroes[gc.GetHeroType()]
		if !hero.HasExited() {
			pos := hero.GetPos()
			if serv.shouldSearch(pos) {

				fmt.Printf("[%s] is on search tile at (%d,%d); holding position to attempt unlock.\n",
					hero.GetName(), pos.X, pos.Y)
				gc.SetMovementDir(infra.NoDirection)
				continue
			}
			if uga, ok := gc.(*agents.UserGameAgent); ok {
				direction := uga.DecideMovementDirection()
				if !serv.canMove(pos, direction, hero) {
					direction = serv.pickFallbackDirection(pos, direction, hero)
				}
				gc.SetMovementDir(direction)
			} else {
				gc.SetMovementDir(serv.pickFallbackDirection(pos, infra.NoDirection, hero))
			}
		}
	}
}

// make all agents move - one hero moves per turn to prevent collisions
func (serv *GameServer) RunMovementTurn() {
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
	if !serv.environment.IsRegionUnlockedAt(next) {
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
		X: (current.X + delta.X + serv.gridWidth) % serv.gridWidth,
		Y: (current.Y + delta.Y + serv.gridHeight) % serv.gridHeight,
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

func (serv *GameServer) shouldSearch(pos infra.Position) bool {
	if !serv.environment.CanSearchHere(pos) {
		return false
	}
	link, ok := serv.environment.SearchLinks[pos]
	if !ok {
		return false
	}
	gx, gy := link[0], link[1]
	if gx < 0 || gy < 0 {
		return false
	}
	if gx >= len(serv.environment.Regions) || gy >= len(serv.environment.Regions[0]) {
		return false
	}
	return !serv.environment.Regions[gx][gy].Unlocked
}

// AssignSearchActions tags agents that are standing on search tiles so they can unlock adjacent regions next turn.
func (serv *GameServer) AssignSearchActions() {
	for _, gc := range serv.GetAgentMap() {
		hero := serv.heroes[gc.GetHeroType()]
		if hero.HasExited() {
			continue
		}
		pos := hero.GetPos()
		if serv.shouldSearch(pos) {
			gc.SetAction(infra.ExploreMall)
		} else {
			gc.SetAction(infra.NoAction)
		}
	}
}

// RunActionTurn executes queued actions (currently search) at the beginning of each turn.
func (serv *GameServer) RunActionTurn() {
	for _, gc := range serv.GetAgentMap() {
		hero := serv.heroes[gc.GetHeroType()]
		if hero.HasExited() {
			gc.SetAction(infra.NoAction)
			continue
		}
		switch gc.GetAction() {
		case infra.ExploreMall:
			pos := hero.GetPos()
			gx, gy, unlocked := serv.environment.TryUnlockFrom(pos)
			if unlocked {
				fmt.Printf("[%s] searched at (%d,%d) and unlocked region (%d,%d)!\n",
					hero.GetName(), pos.X, pos.Y, gx, gy)
			} else if serv.environment.CanSearchHere(pos) {
				fmt.Printf("[%s] searched at (%d,%d) but the region was already unlocked.\n",
					hero.GetName(), pos.X, pos.Y)
			}
			gc.SetAction(infra.NoAction)
		default:
			gc.SetAction(infra.NoAction)
		}
	}
}

// Check if heroes are on exit tiles and mark them as exited
func (serv *GameServer) CheckExitConditions() {
	for _, hero := range serv.heroes {
		if !hero.HasExited() && serv.environment.IsExit(hero.GetPos()) {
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
			if !serv.environment.IsLootShop(pos) {
				continue
			}

			if serv.environment.IsShopLooted(pos) {
				fmt.Printf("[%s] found an empty shop at (%d,%d).\n", hero.GetName(), pos.X, pos.Y)
				if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
					uga.MarkShopLooted(pos)
				}
				continue
			}

			lootValue := serv.environment.GetShopLoot(pos)
			serv.environment.MarkShopAsLooted(pos)
			if lootValue > 0 {
				hero.AddLoot(lootValue)
				hero.AddEnergy(lootValue)
			}
			if uga, ok := serv.GetGameAgentWithHero(hero.GetHeroType()).(*agents.UserGameAgent); ok {
				uga.MarkShopLooted(pos)
			}
			fmt.Printf("[%s] looted a shop at (%d,%d) for %d loot!\n",
				hero.GetName(), pos.X, pos.Y, lootValue)
		}
	}
}

// make all agents message
func (serv *GameServer) RunMessagingTurn() {
	// Let agents signal they're ready for communication
	for _, gc := range serv.GetAgentMap() {
		gc.DoMessaging()
	}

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

// Check if iteration should be skipped (any hero has 0 energy)
func (serv *GameServer) ShouldSkipIteration() bool {
	for _, hero := range serv.heroes {
		if !hero.HasExited() && hero.GetEnergy() == 0 {
			return true
		}
	}
	return false
}

// Check win condition: all heroes have exited AND all shops have been looted
func (serv *GameServer) CheckWinCondition() bool {
	// Check if all heroes have exited
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			return false
		}
	}
	// Check if all shops have been looted
	if !serv.environment.AllShopsLooted() {
		return false
	}
	return true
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
func MakeGameServer(iterations, turns int) *GameServer {
	// embed BaseServer: maxTimeout = 10ms, maxThreads = 100
	serv := &GameServer{
		BaseServer: server.CreateBaseServer[agents.IGameAgent](iterations, turns, 10*time.Millisecond, 100),
		gridWidth:  infra.GridWidth,
		gridHeight: infra.GridHeight,
		grid:       make(map[infra.Position]agents.IGameAgent),
		heroes:     make(map[hero.HeroType]hero.IHero),
	}

	// Create environment with mall tiles, exits, search tiles, and loot shops
	serv.environment = infra.CreateRegionedEnvironment(
		infra.DefaultShopCount,
		infra.DefaultShopLootMin,
		infra.DefaultShopLootMax,
	)

	// set GameRunner to bind RunTurn to BaseServer
	serv.SetGameRunner(serv)

	// Initialise socket
	if err := serv.InitSocket("127.0.0.1:5001"); err != nil {
		fmt.Fprintf(os.Stderr, "Socket init failed: %v\n", err)
	}
	
	// TODO: move hero position initialiation to RunStartOfIteration
	// Need to reset hero positions back to centre 4 squares every iter
	
	// Determine the four central positions for an even-dimension grid (e.g., 12x12 → (5,5), (5,6), (6,6), (6,5))
	cx1, cx2 := serv.gridWidth/2-1, serv.gridWidth/2
	cy1, cy2 := serv.gridHeight/2-1, serv.gridHeight/2
	startPositions := []infra.Position{
		{X: cx1, Y: cy1},
		{X: cx1, Y: cy2},
		{X: cx2, Y: cy2},
		{X: cx2, Y: cy1},
	}
	// Shuffle to assign heroes randomly among the four center tiles
	rand.Shuffle(len(startPositions), func(i, j int) { startPositions[i], startPositions[j] = startPositions[j], startPositions[i] })
	
	names := [4]hero.HeroType{hero.Dwarf, hero.Elf, hero.Troll, hero.Orc}
	
	for i := 0; i < infra.NumAgents; i++ {
		pos := startPositions[i]

		// Initialise hero and agent
		// Agent-hero assignment is redundant here
		// Hero assignment is done in RunStartOfIteration
		var hero hero.IHero = hero.GetBaseHero(pos, names[i])
		var gc agents.IGameAgent = agents.GetUserGameAgent(serv, hero)

		if uga, ok := gc.(*agents.UserGameAgent); ok {
			// Heroes know all exits and shops from the start (they can see the mall layout)
			for _, exitPos := range serv.environment.Exits {
				uga.AddKnownExit(exitPos)
			}
			for _, shopPos := range serv.environment.Shops {
				uga.AddKnownShop(shopPos)
			}
		}

		serv.grid[pos] = gc
		serv.AddAgent(gc)
		serv.heroes[names[i]] = hero
	}

	fmt.Println("===INITIAL GRID===:")
	serv.PrintGrid()
	if err := StreamGameIteration(serv, -1, -1); err != nil {
		fmt.Fprintf(os.Stderr, "failed to stream initial state: %v\n", err)
	}

	return serv
}

func (serv *GameServer) GetGameAgentWithHero(heroType hero.HeroType) agents.IGameAgent {
	for _, gc := range serv.GetAgentMap() {
		if gc.GetHeroType() == heroType {
			return gc
		}
	}
	return nil
}

// API Exposure

func (serv *GameServer) GridWidth() int {
	return serv.gridWidth
}

func (serv *GameServer) GridHeight() int {
	return serv.gridHeight
}

func (serv *GameServer) Environment() *infra.Environment {
	return serv.environment
}
