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
	KnownExits      []infra.Position // Known exit positions
	KnownShops      []infra.Position // Known shop positions (all shops)
	MyShop          *infra.Position  // My own shop position (can only loot this one)
	HasLootedMyShop bool             // Track if hero has looted their own shop
	TargetExit      *infra.Position  // Current target exit
	TargetShop      *infra.Position  // Current target shop (if energy low)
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
		ugc.Pos.X = (ugc.Pos.X + infra.StartingGridWidth) % infra.StartingGridWidth
		ugc.Pos.Y = (ugc.Pos.Y + infra.StartingGridHeight) % infra.StartingGridHeight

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

	// Priority 1: If haven't looted my shop yet, go to my shop first (regardless of energy)
	if !ugc.HasLootedMyShop && ugc.MyShop != nil {
		targetPos = ugc.MyShop
	}

	// Priority 2: If already looted my shop, go to exit (this is the main goal after looting)
	if targetPos == nil && ugc.HasLootedMyShop {
		if len(ugc.KnownExits) > 0 {
			nearestExit := ugc.findNearestPosition(ugc.KnownExits)
			if nearestExit != nil {
				targetPos = nearestExit
			}
		}
	}

	// Priority 3: If no specific target but we know exits, try to reach nearest exit
	if targetPos == nil && len(ugc.KnownExits) > 0 {
		nearestExit := ugc.findNearestPosition(ugc.KnownExits)
		if nearestExit != nil {
			targetPos = nearestExit
		}
	}

	// Priority 4: Fallback - if we don't know our shop but know other shops, try any shop
	if targetPos == nil && ugc.MyShop == nil && len(ugc.KnownShops) > 0 {
		nearestShop := ugc.findNearestPosition(ugc.KnownShops)
		if nearestShop != nil {
			targetPos = nearestShop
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
	if ugc.HasExited() || ugc.Energy <= 0 {
		return infra.NoAction
	}

	// If we don't know any exits or shops, explore
	if len(ugc.KnownExits) == 0 && len(ugc.KnownShops) == 0 {
		if ugc.Energy >= infra.ActionCost[infra.ExploreMall] {
			return infra.ExploreMall
		}
	}

	// If we know exits but energy is low, explore more to find shops
	if len(ugc.KnownExits) > 0 && ugc.Energy <= 2 && len(ugc.KnownShops) == 0 {
		if ugc.Energy >= infra.ActionCost[infra.ExploreMall] {
			return infra.ExploreMall
		}
	}

	// If we have target and enough energy, don't explore (save energy)
	if ugc.TargetExit != nil || ugc.TargetShop != nil {
		return infra.NoAction
	}

	// Default: explore if we have energy
	if ugc.Energy >= infra.ActionCost[infra.ExploreMall] {
		return infra.ExploreMall
	}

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
	dxWrap := abs(dx + infra.StartingGridWidth)
	if abs(dx-infra.StartingGridWidth) < dxWrap {
		dxWrap = abs(dx - infra.StartingGridWidth)
	}
	if dxWrap < dxDirect {
		if dx > 0 {
			dx -= infra.StartingGridWidth
		} else {
			dx += infra.StartingGridWidth
		}
	}

	dyDirect := abs(dy)
	dyWrap := abs(dy + infra.StartingGridHeight)
	if abs(dy-infra.StartingGridHeight) < dyWrap {
		dyWrap = abs(dy - infra.StartingGridHeight)
	}
	if dyWrap < dyDirect {
		if dy > 0 {
			dy -= infra.StartingGridHeight
		} else {
			dy += infra.StartingGridHeight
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
			return
		}
	}
	ugc.KnownShops = append(ugc.KnownShops, pos)
	// Update target
	ugc.TargetShop = ugc.findNearestPosition(ugc.KnownShops)
}

// SetMyShop sets the hero's own shop position (can only loot this one)
func (ugc *UserGameController) SetMyShop(pos infra.Position) {
	ugc.MyShop = &pos
	// Also add to KnownShops for general knowledge
	ugc.AddKnownShop(pos)
}

// Return if hero has looted their shop
func (ugc *UserGameController) HasLoot() bool {
	return ugc.HasLootedMyShop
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
		MyShop:             nil,
		HasLootedMyShop:    false,
		TargetExit:         nil,
		TargetShop:         nil,
	}
}
