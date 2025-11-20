package agents

import (
	"fmt"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameAgent...
// ... and add 'user specific' fields
type UserGameAgent struct {
	*BaseGameAgent
}

// DecideMovementDirection decides the best direction to move based on strategy
func (uga *UserGameAgent) DecideMovementDirection() infra.Direction {
	if uga.GetAssignedHero().HasExited() {
		return infra.NoDirection
	}

	var targetTile *infra.Tile
	if uga.GetAssignedHero().GetLootAmount() == 0 {
		// Priority 1: If we haven't collected loot yet, head to the nearest known unlooted shop.
		if nearestShop := uga.FindNearestUnlootedShop(); nearestShop != nil {
			uga.TargetShop = nearestShop
			targetTile = nearestShop
		}
	} else if uga.GetAssignedHero().GetLootAmount() > 0 && len(uga.KnownExits) > 0 {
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

// ProcessDiscovery processes discoveries from explorations
// NOTICE: THIS MUST BE UPDATED TO ACCEPT TILE OBJECTS - NOT POSITION
// IT CURRENTLY ASSUMES POSITION IS THE SAME LAYER AS uga.hero
func (uga *UserGameAgent) ProcessDiscovery(discoveries []string) {
	for _, discovery := range discoveries {
		// Parse discovery string (format: "Exit at (x,y)" or "Loot Shop at (x,y)")
		var pos infra.Position
		var n int
		hero := uga.GetAssignedHero()
		if hero == nil {
			fmt.Printf("Warning: Assigned hero is nil in ProcessDiscovery\n")
			continue
		}
		tile := hero.GetTile()
		if tile == nil {
			fmt.Printf("Warning: Hero's tile is nil in ProcessDiscovery\n")
			continue
		}
		region := tile.ParentRegion
		if region == nil {
			fmt.Printf("Warning: Tile's ParentRegion is nil in ProcessDiscovery\n")
			continue
		}
		mall := region.ParentMall
		if mall == nil {
			fmt.Printf("Warning: ParentRegion's ParentMall is nil in ProcessDiscovery\n")
			continue
		}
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

// constructor for UserGameAgent
func GetUserGameAgent(funcs agent.IExposedServerFunctions[IGameAgent], name string, role Role) *UserGameAgent {
	return &UserGameAgent{
		BaseGameAgent: GetBaseGameAgent(funcs, name, role),
	}
}
