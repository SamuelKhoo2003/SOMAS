package agents

import (
	"fmt"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameController..
// ... and add 'user specific' fields
type UserGameController struct {
	*infra.BaseGameController
	Name        string
	MovementDir infra.Direction
	Action      infra.Action

	// Memory and strategy
	KnownExits       []infra.Position // Known exit positions
	KnownShops       []infra.Position // Known shop positions (all shops)
	LootedShopMemory map[infra.Position]bool
	TargetExit       *infra.Position // Current target exit
	TargetShop       *infra.Position // Current target shop (if energy low)
}

func (ugc *UserGameController) GetName() string {
	return ugc.Name
}

func (ugc *UserGameController) SetAction(action infra.Action) {
	ugc.Action = action
}

func (ugc *UserGameController) GetAction() infra.Action {
	return ugc.Action
}

func (ugc *UserGameController) SetMovementDir(direction infra.Direction) {
	ugc.MovementDir = direction
}

func (ugc *UserGameController) GetMovementDir() infra.Direction {
	return ugc.MovementDir
}

func (ugc *UserGameController) DoMovement() {
	// Skip if already exited
	if ugc.HasExited() {
		return
	}

	delta, ok := infra.Movement[ugc.MovementDir]
	if !ok {
		return
	}

	if ugc.Energy > 0 {
		ugc.Pos.X += delta.X
		ugc.Pos.Y += delta.Y

		// wrap around grid (Pac-Man style)
		ugc.Pos.X = (ugc.Pos.X + infra.GridWidth) % infra.GridWidth
		ugc.Pos.Y = (ugc.Pos.Y + infra.GridHeight) % infra.GridHeight

		ugc.Energy--
	}
}

func (ugc *UserGameController) DoAction() {
	// MVP: Actions are disabled (explore mall is not used)
	// No action execution needed
}

// DecideMovementDirection decides the best direction to move based on strategy
func (ugc *UserGameController) DecideMovementDirection() infra.Direction {
	if ugc.HasExited() {
		return infra.NoDirection
	}

	// Strategy: Prioritize reaching target
	var targetPos *infra.Position

	// Priority 1: If we haven't collected loot yet, head to the nearest known unlooted shop.
	if ugc.GetLootAmount() == 0 {
		if nearestShop := ugc.findNearestUnlootedShop(); nearestShop != nil {
			targetPos = nearestShop
			ugc.TargetShop = nearestShop
		}
	}

	// Priority 2: If we already carry loot, head to the nearest known exit.
	if targetPos == nil && ugc.GetLootAmount() > 0 && len(ugc.KnownExits) > 0 {
		if nearestExit := ugc.findNearestPosition(ugc.KnownExits); nearestExit != nil {
			targetPos = nearestExit
			ugc.TargetExit = nearestExit
		}
	}

	// Priority 3: Even without loot, gravitate toward the closest exit we know.
	if targetPos == nil && len(ugc.KnownExits) > 0 {
		if nearestExit := ugc.findNearestPosition(ugc.KnownExits); nearestExit != nil {
			targetPos = nearestExit
			ugc.TargetExit = nearestExit
		}
	}

	// Priority 4: Fallback - if we don't know exits but we do know shops, head to the nearest shop.
	if targetPos == nil && len(ugc.KnownShops) > 0 {
		if nearestShop := ugc.findNearestPosition(ugc.KnownShops); nearestShop != nil {
			targetPos = nearestShop
			ugc.TargetShop = nearestShop
		}
	}

	// If we have a target, move towards it
	if targetPos != nil {
		return ugc.directionTowards(targetPos)
	}

	// For MVP, just move in a consistent pattern (North, then East, then South, then West)
	// This will be replaced by random if server needs fallback
	return infra.NoDirection // Server will use random fallback
}

// DecideAction decides what action to perform
func (ugc *UserGameController) DecideAction() infra.Action {
	return infra.NoAction
}

// Helper: Find nearest position from a list
func (ugc *UserGameController) findNearestPosition(positions []infra.Position) *infra.Position {
	if len(positions) == 0 {
		return nil
	}

	nearest := positions[0]
	minDist := ugc.distance(ugc.Pos, nearest)

	for _, pos := range positions[1:] {
		dist := ugc.distance(ugc.Pos, pos)
		if dist < minDist {
			minDist = dist
			nearest = pos
		}
	}

	return &nearest
}

func (ugc *UserGameController) findNearestUnlootedShop() *infra.Position {
	if len(ugc.KnownShops) == 0 {
		return nil
	}
	candidates := make([]infra.Position, 0, len(ugc.KnownShops))
	for _, shop := range ugc.KnownShops {
		if ugc.LootedShopMemory[shop] {
			continue
		}
		candidates = append(candidates, shop)
	}
	return ugc.findNearestPosition(candidates)
}

// Helper: Calculate Manhattan distance
func (ugc *UserGameController) distance(pos1, pos2 infra.Position) int {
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
func (ugc *UserGameController) directionTowards(target *infra.Position) infra.Direction {
	if target == nil {
		return infra.NoDirection
	}

	dx := target.X - ugc.Pos.X
	dy := target.Y - ugc.Pos.Y

	// Handle wrap-around (Pac-Man style) - choose shortest path
	// Calculate both direct and wrap-around distances, choose shorter
	dxDirect := abs(dx)
	dxWrap := abs(dx + infra.GridWidth)
	if abs(dx-infra.GridWidth) < dxWrap {
		dxWrap = abs(dx - infra.GridWidth)
	}
	if dxWrap < dxDirect {
		if dx > 0 {
			dx -= infra.GridWidth
		} else {
			dx += infra.GridWidth
		}
	}

	dyDirect := abs(dy)
	dyWrap := abs(dy + infra.GridHeight)
	if abs(dy-infra.GridHeight) < dyWrap {
		dyWrap = abs(dy - infra.GridHeight)
	}
	if dyWrap < dyDirect {
		if dy > 0 {
			dy -= infra.GridHeight
		} else {
			dy += infra.GridHeight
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
func (ugc *UserGameController) AddKnownExit(pos infra.Position) {
	// Check if already known
	for _, known := range ugc.KnownExits {
		if known.X == pos.X && known.Y == pos.Y {
			return
		}
	}
	ugc.KnownExits = append(ugc.KnownExits, pos)
	// Update target
	ugc.TargetExit = ugc.findNearestPosition(ugc.KnownExits)
}

// AddKnownShop adds a shop to memory
func (ugc *UserGameController) AddKnownShop(pos infra.Position) {
	// Check if already known
	for _, known := range ugc.KnownShops {
		if known.X == pos.X && known.Y == pos.Y {
			if _, ok := ugc.LootedShopMemory[pos]; !ok {
				ugc.LootedShopMemory[pos] = false
			}
			return
		}
	}
	ugc.KnownShops = append(ugc.KnownShops, pos)
	ugc.LootedShopMemory[pos] = false
	// Update target
	ugc.TargetShop = ugc.findNearestUnlootedShop()
}

// MarkShopLooted records that a known shop has been looted.
func (ugc *UserGameController) MarkShopLooted(pos infra.Position) {
	ugc.AddKnownShop(pos)
	ugc.LootedShopMemory[pos] = true
	if ugc.TargetShop != nil && ugc.TargetShop.X == pos.X && ugc.TargetShop.Y == pos.Y {
		ugc.TargetShop = nil
	}
}

// IsShopKnownLooted reports whether this controller believes the shop has been looted.
func (ugc *UserGameController) IsShopKnownLooted(pos infra.Position) bool {
	return ugc.LootedShopMemory[pos]
}

// Return true if hero currently carries any loot
func (ugc *UserGameController) HasLoot() bool {
	return ugc.BaseGameController.GetLootAmount() > 0
}

// ProcessDiscovery processes discoveries from exploration
func (ugc *UserGameController) ProcessDiscovery(discoveries []string) {
	for _, discovery := range discoveries {
		// Parse discovery string (format: "Exit at (x,y)" or "Loot Shop at (x,y)")
		var pos infra.Position
		var n int
		if n, _ = fmt.Sscanf(discovery, "Exit at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			ugc.AddKnownExit(pos)
		} else if n, _ = fmt.Sscanf(discovery, "Loot Shop at (%d,%d)", &pos.X, &pos.Y); n == 2 {
			ugc.AddKnownShop(pos)
		}
	}
}

// DoMessaging overrides base implementation to share information with other agents
// Note: Communication with other agents is handled by server in RunMessagingTurn
// The server's ShareInformationBetweenAgents() method coordinates information sharing
func (ugc *UserGameController) DoMessaging() {
	// Agent signals it's ready for communication
	// Server will coordinate information sharing between all agents
	// This allows agents to work with other agents through server coordination
	ugc.SignalMessagingComplete()
}

// constructor for UserGameController
func GetUserGameController(funcs agent.IExposedServerFunctions[infra.IGameController], pos infra.Position, name string) *UserGameController {
	return &UserGameController{
		BaseGameController: infra.GetBaseGameController(funcs, pos),
		Name:               name,
		MovementDir:        infra.NoDirection,
		Action:             infra.NoAction,
		KnownExits:         []infra.Position{},
		KnownShops:         []infra.Position{},
		LootedShopMemory:   make(map[infra.Position]bool),
		TargetExit:         nil,
		TargetShop:         nil,
	}
}
