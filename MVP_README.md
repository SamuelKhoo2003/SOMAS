# SOMAS-CW-2025 - Kind of MVP Version

## Overview

A multi-agent simulation system where 4 heroes navigate through a mall grid, loot their designated shops, and find exits to complete the game. Built with Go and the `basePlatformSOMAS` framework.

## Game Mechanics

### Objective
- Each hero must loot their own designated shop
- All heroes must exit the mall
- **Victory Condition**: All shops looted AND all heroes exited

### Game World
- **Grid Size**: 8x8 tiles
- **Exits**: 4 corners `(0,0), (7,0), (0,7), (7,7)`
- **Shops**: Randomly placed, one per hero (cannot overlap or be on exits)
- **Tile Types**: Normal, Exit, Loot Shop

### Heroes
- **4 Controllers**: Dwarf, Elf, Troll, Orc
- **Starting Energy**: 5 per iteration
- **Movement**: North, South, East, West (with wrap-around)
- **Energy Consumption**: 1 energy per movement

### Shop System
- Each hero has a **unique shop** assigned at game start
- Heroes can **only loot their own shop** (no interaction at others' shops)
- Looting restores 1 energy (up to max)
- Shop positions are **randomly generated** each game

## MVP Features

### ✅ Implemented

1. **4 Controllers**
   - Individual hero instances with unique names
   - Energy management system
   - Position tracking on grid

2. **Movement System**
   - Four-directional movement (North, South, East, West)
   - Pac-Man style wrap-around boundaries
   - Energy consumption per move

3. **Environment**
   - Mall tiles (normal floor)
   - Exit tiles at corners
   - Loot shops with ownership system
   - Random shop placement

4. **Game Server**
   - Iteration-based game loop
   - Turn-based execution
   - Energy exhaustion detection (skip iteration if any hero has 0 energy)
   - Communication system (only between iterations, not during)

5. **Intelligent Strategy**
   - Priority-based movement decisions
   - Pathfinding to nearest targets
   - Shop-first, then exit strategy
   - Memory system (known exits/shops)

6. **Win Conditions**
   - All heroes must exit
   - All shops must be looted
   - Both conditions must be satisfied

### ⚠️ Partially Implemented

- **Actions**: `ExploreMall` action is defined but not executed (set to `NoAction` in MVP)

## Game Flow

### Initialization
1. Create 8x8 grid environment
2. Place 4 exits at corners
3. Randomly place 4 shops (one per hero)
4. Spawn 4 heroes at random non-exit positions
5. Assign each hero their shop and known exits

### Each Turn
1. Check energy exhaustion → skip iteration if needed
2. Set intelligent movement directions
3. Execute movement (consume energy)
4. Check shop interactions (loot if at own shop)
5. Check exit conditions (mark as exited)
6. Display grid state
7. Check victory condition

### Between Iterations
- Reset energy to 5
- Reset exit status (but keep memory)
- Communication phase (share known exits/shops)

## Strategy System

### Movement Priority
1. **Priority 1**: If haven't looted own shop → go to own shop
2. **Priority 2**: If looted shop → go to nearest exit
3. **Priority 3**: If know exits → go to nearest exit
4. **Fallback**: Random movement

### Pathfinding
- Uses Manhattan distance
- Considers wrap-around for shortest path
- Prefers horizontal or vertical movement

## Code Structure

```
SOMAS-CW-2025/
├── main.go                    # Entry point
├── infra/                     # Infrastructure layer
│   ├── environment.go        # Environment creation & management
│   ├── environment_types.go  # Tile & Environment types
│   ├── movement.go           # Direction definitions
│   ├── actions.go           # Action types
│   ├── IGameController.go   # Controller interface
│   └── BaseGameController.go # Base controller implementation
├── agents/                    # Agent layer
│   └── UserGameController.go # Hero implementation with strategy
└── server/                    # Server layer
    └── GameServer.go         # Game loop & logic
```

## Running the Game

```bash
go run .
```

**Configuration** (in `main.go`):
- Iterations: 2
- Turns per iteration: 5

## Key Design Decisions

1. **Shop Ownership**: Each hero can only interact with their assigned shop
2. **State Persistence**: Memory (known exits/shops) persists across iterations
3. **Energy Reset**: Energy resets each iteration, but loot status persists
4. **Communication**: Only allowed between iterations (MVP requirement)
5. **Random Shop Placement**: Adds variety to each game run

## MVP Compliance

| Requirement | Status | Notes |
|------------|--------|-------|
| 4 Controllers | ✅ | Fully implemented |
| Energy Management | ✅ | Complete system |
| Movement [4 directions] | ✅ | Working |
| Explore Mall Action | ⚠️ | Defined but not executed |
| Mall Tiles | ✅ | Normal tiles |
| Exits | ✅ | 4 corners |
| Loot Shops | ✅ | Random placement |
| Skip on Energy Out | ✅ | Implemented |
| No Communication During Iteration | ✅ | Communication only at end |
| All Heroes Exit | ✅ | Win condition |

## Future Enhancements (Beyond MVP)

- Execute `ExploreMall` action
- Additional action types
- Escalator system
- Warp mechanics
- Timer activation
- More complex strategies



