package agents

import (
	"fmt"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameAgent..
// ... and add 'user specific' fields
type UserGameAgent struct {
	*BaseGameAgent
	hero        hero.IHero
	MovementDir infra.Direction
	Action      infra.Action

	// Memory and strategy
	KnownExits       []infra.Position // Known exit positions
	KnownShops       []infra.Position // Known shop positions (all shops)
	LootedShopMemory map[infra.Position]bool
	TargetExit       *infra.Position // Current target exit
	TargetShop       *infra.Position // Current target shop (if energy low)
}

func (uga *UserGameAgent) SetAction(action infra.Action) {
	uga.Action = action
}

func (uga *UserGameAgent) GetAction() infra.Action {
	return uga.Action
}

func (uga *UserGameAgent) SetMovementDir(direction infra.Direction) {
	uga.MovementDir = direction
}

func (uga *UserGameAgent) GetMovementDir() infra.Direction {
	return uga.MovementDir
}

func (uga *UserGameAgent) DoAction() {
	// MVP: Actions are disabled (explore mall is not used)
	// No action execution needed
}

// DecideMovementDirection decides the best direction to move based on strategy
func (uga *UserGameAgent) DecideMovementDirection() infra.Direction {
	if uga.hero.HasExited() {
		return infra.NoDirection
	}

	// Strategy: Prioritize reaching target
	var targetPos *infra.Position

	// Priority 1: If we haven't collected loot yet, head to the nearest known unlooted shop.
	if uga.hero.GetLootAmount() == 0 {
		if nearestShop := uga.findNearestUnlootedShop(); nearestShop != nil {
			targetPos = nearestShop
			uga.TargetShop = nearestShop
		}
	}

	// Priority 2: If we already carry loot, head to the nearest known exit.
	if targetPos == nil && uga.hero.GetLootAmount() > 0 && len(uga.KnownExits) > 0 {
		if nearestExit := uga.findNearestPosition(uga.KnownExits); nearestExit != nil {
			targetPos = nearestExit
			uga.TargetExit = nearestExit
		}
	}

	// Priority 3: Even without loot, gravitate toward the closest exit we know.
	if targetPos == nil && len(uga.KnownExits) > 0 {
		if nearestExit := uga.findNearestPosition(uga.KnownExits); nearestExit != nil {
			targetPos = nearestExit
			uga.TargetExit = nearestExit
		}
	}

	// Priority 4: Fallback - if we don't know exits but we do know shops, head to the nearest shop.
	if targetPos == nil && len(uga.KnownShops) > 0 {
		if nearestShop := uga.findNearestPosition(uga.KnownShops); nearestShop != nil {
			targetPos = nearestShop
			uga.TargetShop = nearestShop
		}
	}

	// If we have a target, move towards it
	if targetPos != nil {
		return uga.directionTowards(targetPos)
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
func (uga *UserGameAgent) findNearestPosition(positions []infra.Position) *infra.Position {
	if len(positions) == 0 {
		return nil
	}

	nearest := positions[0]
	minDist := uga.distance(uga.hero.GetPos(), nearest)

	for _, pos := range positions[1:] {
		dist := uga.distance(uga.hero.GetPos(), pos)
		if dist < minDist {
			minDist = dist
			nearest = pos
		}
	}

	return &nearest
}

func (uga *UserGameAgent) findNearestUnlootedShop() *infra.Position {
	if len(uga.KnownShops) == 0 {
		return nil
	}
	candidates := make([]infra.Position, 0, len(uga.KnownShops))
	for _, shop := range uga.KnownShops {
		if uga.LootedShopMemory[shop] {
			continue
		}
		candidates = append(candidates, shop)
	}
	return uga.findNearestPosition(candidates)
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
func (uga *UserGameAgent) directionTowards(target *infra.Position) infra.Direction {
	if target == nil {
		return infra.NoDirection
	}

	dx := target.X - uga.hero.GetPos().X
	dy := target.Y - uga.hero.GetPos().Y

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

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// AddKnownExit adds an exit to memory
func (uga *UserGameAgent) AddKnownExit(pos infra.Position) {
	// Check if already known
	for _, known := range uga.KnownExits {
		if known.X == pos.X && known.Y == pos.Y {
			return
		}
	}
	uga.KnownExits = append(uga.KnownExits, pos)
	// Update target
	uga.TargetExit = uga.findNearestPosition(uga.KnownExits)
}

// AddKnownShop adds a shop to memory
func (uga *UserGameAgent) AddKnownShop(pos infra.Position) {
	// Check if already known
	for _, known := range uga.KnownShops {
		if known.X == pos.X && known.Y == pos.Y {
			if _, ok := uga.LootedShopMemory[pos]; !ok {
				uga.LootedShopMemory[pos] = false
			}
			return
		}
	}
	uga.KnownShops = append(uga.KnownShops, pos)
	uga.LootedShopMemory[pos] = false
	// Update target
	uga.TargetShop = uga.findNearestUnlootedShop()
}

// MarkShopLooted records that a known shop has been looted.
func (uga *UserGameAgent) MarkShopLooted(pos infra.Position) {
	uga.AddKnownShop(pos)
	uga.LootedShopMemory[pos] = true
	if uga.TargetShop != nil && uga.TargetShop.X == pos.X && uga.TargetShop.Y == pos.Y {
		uga.TargetShop = nil
	}
}

// IsShopKnownLooted reports whether this agent believes the shop has been looted.
func (uga *UserGameAgent) IsShopKnownLooted(pos infra.Position) bool {
	return uga.LootedShopMemory[pos]
}

// Return true if hero currently carries any loot

// ProcessDiscovery processes discoveries from exploration
func (uga *UserGameAgent) ProcessDiscovery(discoveries []string) {
	for _, discovery := range discoveries {
		// Parse discovery string (format: "Exit at (x,y)" or "Loot Shop at (x,y)")
		var pos infra.Position
		var n int
		if n, _ = fmt.Sscanf(discovery, "Exit at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			uga.AddKnownExit(pos)
		} else if n, _ = fmt.Sscanf(discovery, "Loot Shop at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			uga.AddKnownShop(pos)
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

func (uga *UserGameAgent) GetHeroType() hero.HeroType {
	return uga.hero.GetHeroType()
}

// SetHero updates the hero assigned to this agent
func (uga *UserGameAgent) SetHero(newHero hero.IHero) {
	uga.hero = newHero
}

// constructor for UserGameAgent
func GetUserGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], hero_ hero.IHero, name string, role Role) *UserGameAgent {
	return &UserGameAgent{
		BaseGameAgent:    GetBaseGameAgent(funcs, name, role),
		hero:             hero_,
		MovementDir:      infra.NoDirection,
		Action:           infra.NoAction,
		KnownExits:       []infra.Position{},
		KnownShops:       []infra.Position{},
		LootedShopMemory: make(map[infra.Position]bool),
		TargetExit:       nil,
		TargetShop:       nil,
	}
}

// ResetPerGameMemory clears round-specific targets and looted shop assumptions between games.
func (uga *UserGameAgent) ResetPerGameMemory() {
	uga.TargetExit = nil
	uga.TargetShop = nil
	if uga.LootedShopMemory != nil {
		for pos := range uga.LootedShopMemory {
			uga.LootedShopMemory[pos] = false
		}
	}
}

// ResetKnowledge replaces the agent's view of exits and shops to match a freshly generated mall layout.
func (uga *UserGameAgent) ResetKnowledge(exits, shops []infra.Position) {
	uga.KnownExits = append([]infra.Position(nil), exits...)
	uga.KnownShops = append([]infra.Position(nil), shops...)

	if uga.LootedShopMemory == nil {
		uga.LootedShopMemory = make(map[infra.Position]bool, len(shops))
	} else {
		for pos := range uga.LootedShopMemory {
			delete(uga.LootedShopMemory, pos)
		}
	}
	for _, shop := range shops {
		uga.LootedShopMemory[shop] = false
	}
}
