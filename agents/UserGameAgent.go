package agents

import (
	"fmt"
	"math"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameAgent..
// ... and add 'user specific' fields
type UserGameAgent struct {
	*BaseGameAgent

	// TODO: Remove these 3 fields
	// Already defined in BaseGameAgent, should not exist in UserGameAgent
	hero        hero.IHero
	MovementDir infra.Direction
	Action      infra.Action
	// Memory and strategy
	KnownExits []*infra.Tile // Known exit positions
	KnownShops []*infra.Tile // Known shop positions (all shops)
	TargetExit *infra.Tile   // Current target exit
	TargetShop *infra.Tile   // Current target shop (if energy low)
}

// TODO: move to BaseGameAgent
func (uga *UserGameAgent) SetAction(action infra.Action) {
	uga.Action = action
}

// TODO: move to BaseGameAgent
func (uga *UserGameAgent) GetAction() infra.Action {
	return uga.Action
}

// TODO: move to BaseGameAgent
func (uga *UserGameAgent) SetMovementDir(direction infra.Direction) {
	uga.MovementDir = direction
}

// TODO: move to BaseGameAgent
func (uga *UserGameAgent) GetMovementDir() infra.Direction {
	return uga.MovementDir
}

// TODO: move to BaseGameAgent
func (uga *UserGameAgent) DoAction() {
	// MVP: Actions are disabled (explore mall is not used)
	// No action execution needed
}

// DecideMovementDirection decides the best direction to move based on strategy
func (uga *UserGameAgent) DecideMovementDirection() infra.Direction {
	if uga.hero.HasExited() {
		return infra.NoDirection
	}

	var targetTile *infra.Tile
	if uga.hero.GetLootAmount() == 0 {
		// Priority 1: If we haven't collected loot yet, head to the nearest known unlooted shop.
		if nearestShop := uga.FindNearestUnlootedShop(); nearestShop != nil {
			uga.TargetShop = nearestShop
			targetTile = nearestShop
		}
	} else if uga.hero.GetLootAmount() > 0 && len(uga.KnownExits) > 0 {
		// Priority 2: If we already carry loot, head to the nearest known exit.
		if nearestExit := uga.FindNearestTile(uga.KnownExits); nearestExit != nil {
			uga.TargetExit = nearestExit
			targetTile = nearestExit
		}
	} else if len(uga.KnownExits) > 0 {
		// Priority 3: Even without loot, gravitate toward the closest exit we know.
		if nearestExit := uga.FindNearestTile(uga.KnownExits); nearestExit != nil {
			uga.TargetExit = nearestExit
			targetTile = nearestExit
		}
	} else if len(uga.KnownShops) > 0 {
		// Priority 4: Fallback - if we don't know exits but we do know shops, head to the nearest shop.
		if nearestShop := uga.FindNearestUnlootedShop(); nearestShop != nil {
			uga.TargetShop = nearestShop
			targetTile = nearestShop
		}
	}

	// If we have a target, move towards it
	if targetTile != nil {
		return uga.tileDirection(targetTile)
	}

	// For MVP, just move in a consistent pattern (North, then East, then South, then West)
	// This will be replaced by random if server needs fallback
	return infra.NoDirection // Server will use random fallback
}

// DecideAction decides what action to perform
func (uga *UserGameAgent) DecideAction() infra.Action {
	return infra.NoAction
}

// Helper: Find nearest position from a list
func (uga *UserGameAgent) FindNearestTile(tiles []*infra.Tile) *infra.Tile {
	if len(tiles) == 0 {
		return nil
	}

	myPos := uga.hero.GetPos()
	nearest := tiles[0]
	minDist := math.MaxInt
	for _, tile := range tiles {
		dist := uga.distance(myPos, tile.Pos)
		if dist < minDist {
			minDist = dist
			nearest = tile
		}
	}

	return nearest
}

func (uga *UserGameAgent) FindNearestUnlootedShop() *infra.Tile {
	unlootedShops := []*infra.Tile{}
	for _, shop := range uga.KnownShops {
		if shop.LootValue > 0 {
			unlootedShops = append(unlootedShops, shop)
		}
	}
	return uga.FindNearestTile(unlootedShops)
}

// Helper: Calculate Manhattan distance
func (uga *UserGameAgent) distance(pos1, pos2 infra.Position) int {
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

// Helper: Get direction towards target
func (uga *UserGameAgent) tileDirection(target *infra.Tile) infra.Direction {
	if target == nil {
		return infra.NoDirection
	}

	dx := target.Pos.X - uga.hero.GetPos().X
	dy := target.Pos.Y - uga.hero.GetPos().Y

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

// Helper
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// AddKnownExit adds an exit to memory
func (uga *UserGameAgent) AddKnownExit(tile *infra.Tile) {
	// Check if already known
	for _, knownExit := range uga.KnownExits {
		if tile == knownExit {
			return
		}
	}
	uga.KnownExits = append(uga.KnownExits, tile)
	// Update target
	uga.TargetExit = uga.FindNearestTile(uga.KnownExits)
}

// AddKnownShop adds a shop to memory
func (uga *UserGameAgent) AddKnownShop(shop *infra.Tile) {
	// Check if already known
	for _, known := range uga.KnownShops {
		if shop == known {
			return
		}
	}
	uga.KnownShops = append(uga.KnownShops, shop)
	// Update target
	uga.TargetShop = uga.FindNearestUnlootedShop()
}

// ProcessDiscovery processes discoveries from explorations
// NOTICE: THIS MUST BE UPDATED TO ACCEPT TILE OBJECTS - NOT POSITION
// IT CURRENTLY ASSUMES POSITION IS THE SAME LAYER AS uga.hero
func (uga *UserGameAgent) ProcessDiscovery(discoveries []string) {
	for _, discovery := range discoveries {
		// Parse discovery string (format: "Exit at (x,y)" or "Loot Shop at (x,y)")
		var pos infra.Position
		var n int
		mall := uga.hero.GetTile().ParentRegion.ParentMall
		if n, _ = fmt.Sscanf(discovery, "Exit at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			uga.AddKnownExit(mall.GetTile(pos))
		} else if n, _ = fmt.Sscanf(discovery, "Loot Shop at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			uga.AddKnownShop(mall.GetTile(pos))
		}
	}
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (uga *UserGameAgent) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	uga.SignalMessagingComplete()
}

// TODO: Remove, already exists in BaseGameAgent
func (uga *UserGameAgent) GetHeroType() hero.HeroType {
	return uga.hero.GetHeroType()
}

// TODO: Remove, refactor to use `SetHeroType` instead
// SetHero updates the hero assigned to this agent
func (uga *UserGameAgent) SetHero(newHero hero.IHero) {
	// TODO: Only need to update BaseGameAgent's hero field after moving to BaseGameAgent
	uga.hero = newHero
	uga.BaseGameAgent.hero = newHero // Tmp bugfix: also update BaseGameAgent's hero field
}

// constructor for UserGameAgent
func GetUserGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], hero_ hero.IHero, name string, role Role) *UserGameAgent {
	return &UserGameAgent{
		BaseGameAgent: GetBaseGameAgent(funcs, name, role),

		// TODO: Remove, already declared in BaseGameAgent
		hero:          hero_,
		MovementDir:   infra.NoDirection,
		Action:        infra.NoAction,
		
		KnownExits:    []*infra.Tile{},
		KnownShops:    []*infra.Tile{},
		TargetExit:    nil,
		TargetShop:    nil,
	}
}

// TODO: move to BaseGameAgent
// ResetPerGameMemory clears round-specific targets and looted shop assumptions between games.
func (uga *UserGameAgent) ResetPerGameMemory() {
	uga.TargetExit = nil
	uga.TargetShop = nil
}

// TODO: move to BaseGameAgent
// ResetKnowledge replaces the agent's view of exits and shops to match a freshly generated mall layout.
func (uga *UserGameAgent) ResetKnowledge(exits, shops []*infra.Tile) {
	uga.KnownExits = exits
	uga.KnownShops = shops
}
