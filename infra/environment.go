package infra

import (
	"math/rand"
	"time"
)

const (
	NumAgents      = 4
	StartingEnergy = 100

	RegionSize = 4                     // Region is a 4x4 Tile
	MallSize   = 3                     // Mall is a 3x3 Region
	GridWidth  = RegionSize * MallSize // 12
	GridHeight = RegionSize * MallSize // 12

	DefaultShopCount   = 8
	DefaultShopLootMin = 1
	DefaultShopLootMax = 3
)

// CreateRegionedEnvironment builds a 12x12 mall partitioned into 3x3 regions (4x4 each).
// Only the center region (1,1) starts unlocked. Search tiles unlock other regions.
// numShops controls how many loot shops to place, each receiving a random loot value in [lootMin, lootMax].
func CreateRegionedEnvironment(numShops, lootMin, lootMax int) *Environment {
	env := &Environment{
		Grid:        make(map[Position]Tile),
		Exits:       []Position{},
		Shops:       []Position{},
		LootedShops: make(map[Position]bool),
		SearchLinks: make(map[Position][2]int),
	}

	// 1) Init all tiles as Normal
	for y := 0; y < GridHeight; y++ {
		for x := 0; x < GridWidth; x++ {
			env.Grid[Position{X: x, Y: y}] = Tile{Type: NormalTile}
		}
	}

	// 2) Init regions: all locked by default
	for gx := 0; gx < MallSize; gx++ {
		for gy := 0; gy < MallSize; gy++ {
			env.Regions[gx][gy] = Region{GX: gx, GY: gy, Unlocked: false}
		}
	}
	// Center (1,1) starts unlocked
	env.Regions[1][1].Unlocked = true

	rng := rand.New(rand.NewSource(time.Now().UnixNano())) /// (rand.NewSource(1) for deterministic)

	// 3) Exits randomly positioned on each edge (retries avoid corners/collisions)
	exitPositions := generateExitPositions(GridWidth, GridHeight, rng)
	for _, e := range exitPositions {
		env.Grid[e] = Tile{Type: ExitTile}
		env.Exits = append(env.Exits, e)
	}

	// 4) Place search tiles and wire which region each unlocks (reserve their tiles)
	placeSearchNetwork(env)

	// 5) Populate loot shops with random loot values
	placeShops(env, numShops, lootMin, lootMax, rng)

	return env
}

// placeShops randomly places numShops loot shops in the environment grid.
// Each shop is assigned a random loot value in [lootMin, lootMax].
func placeShops(env *Environment, numShops, lootMin, lootMax int, rng *rand.Rand) {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	if numShops <= 0 || GridWidth == 0 || GridHeight == 0 {
		return
	}
	if lootMin > lootMax {
		lootMin, lootMax = lootMax, lootMin
	}
	if lootMin < 0 {
		lootMin = 0
	}

	usedPositions := make(map[Position]bool)
	for pos, tile := range env.Grid {
		if tile.Type != NormalTile {
			usedPositions[pos] = true
		}
	}

	placed := 0
	maxAttempts := GridWidth * GridHeight * 3
	attempts := 0

	nextLootValue := func() int {
		if lootMax <= lootMin {
			return lootMin
		}
		return lootMin + rng.Intn(lootMax-lootMin+1)
	}

	tryPlace := func(pos Position) bool {
		if usedPositions[pos] {
			return false
		}
		env.Grid[pos] = Tile{Type: LootShopTile, LootValue: nextLootValue()}
		env.Shops = append(env.Shops, pos)
		usedPositions[pos] = true
		placed++
		return true
	}

	for placed < numShops && attempts < maxAttempts {
		pos := Position{X: rng.Intn(GridWidth), Y: rng.Intn(GridHeight)}
		if tryPlace(pos) {
			continue
		}
		attempts++
	}

	if placed >= numShops {
		return
	}

	for y := 0; y < GridHeight && placed < numShops; y++ {
		for x := 0; x < GridWidth && placed < numShops; x++ {
			pos := Position{X: x, Y: y}
			tryPlace(pos)
		}
	}
}

// generateExitPositions returns up to 4 exit positions, one per side of the grid.
// It avoids corners if possible, and ensures no two exits overlap.
func generateExitPositions(width, height int, rng *rand.Rand) []Position {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	type edge int
	const (
		top edge = iota
		right
		bottom
		left
	)

	buildEdge := func(side edge) []Position {
		positions := []Position{}
		switch side {
		case top:
			for x := 0; x < width; x++ {
				positions = append(positions, Position{X: x, Y: 0})
			}
		case right:
			for y := 0; y < height; y++ {
				positions = append(positions, Position{X: width - 1, Y: y})
			}
		case bottom:
			if height == 0 {
				return positions
			}
			for x := 0; x < width; x++ {
				positions = append(positions, Position{X: x, Y: height - 1})
			}
		case left:
			for y := 0; y < height; y++ {
				positions = append(positions, Position{X: 0, Y: y})
			}
		}
		return positions
	}

	choosePosition := func(candidates []Position, used map[Position]bool) (Position, bool) {
		valid := []Position{}
		for _, pos := range candidates {
			if used[pos] {
				continue
			}
			if !isCornerPosition(pos, width, height) {
				valid = append(valid, pos)
			}
		}
		if len(valid) == 0 {
			for _, pos := range candidates {
				if !used[pos] {
					valid = append(valid, pos)
				}
			}
		}
		if len(valid) == 0 {
			return Position{}, false
		}
		return valid[rng.Intn(len(valid))], true
	}

	exits := make([]Position, 0, 4)
	used := make(map[Position]bool)
	for _, side := range []edge{top, right, bottom, left} {
		if width == 0 || height == 0 {
			break
		}
		pos, ok := choosePosition(buildEdge(side), used)
		if !ok {
			continue
		}
		used[pos] = true
		exits = append(exits, pos)
	}

	return exits
}

func isCornerPosition(pos Position, width, height int) bool {
	if width == 0 || height == 0 {
		return false
	}
	lastX, lastY := width-1, height-1
	return (pos.X == 0 || pos.X == lastX) && (pos.Y == 0 || pos.Y == lastY)
}

// GetTile returns the tile at the given position
func (env *Environment) GetTile(pos Position) Tile {
	if tile, ok := env.Grid[pos]; ok {
		return tile
	}
	return Tile{Type: NormalTile}
}

// IsExit checks if the position is an exit
func (env *Environment) IsExit(pos Position) bool {
	return env.GetTile(pos).Type == ExitTile
}

// IsLootShop checks if the position is a loot shop
func (env *Environment) IsLootShop(pos Position) bool {
	return env.GetTile(pos).Type == LootShopTile
}

// MarkShopAsLooted marks a shop as looted
func (env *Environment) MarkShopAsLooted(pos Position) {
	env.LootedShops[pos] = true
}

// IsShopLooted checks if a shop has been looted
func (env *Environment) IsShopLooted(pos Position) bool {
	return env.LootedShops[pos]
}

// GetShopLoot returns the loot value assigned to the shop at the given position (0 if not a shop).
func (env *Environment) GetShopLoot(pos Position) int {
	tile := env.GetTile(pos)
	if tile.Type != LootShopTile {
		return 0
	}
	return tile.LootValue
}

// AllShopsLooted checks if all shops have been looted
func (env *Environment) AllShopsLooted() bool {
	for _, shopPos := range env.Shops {
		if !env.IsShopLooted(shopPos) {
			return false
		}
	}
	return true
}

// placeSearchNetwork populates SearchTiles and connects them to target regions.
// Example layout:
// - Center region (1,1) has 4 search tiles near its edges that unlock (1,0),(2,1),(1,2),(0,1).
// - Each adjacent region has search tiles that unlock the outer corner regions.
func placeSearchNetwork(env *Environment) {
	addLink := func(p Position, targetGX, targetGY int) {
		env.Grid[p] = Tile{Type: SearchTile}
		env.SearchLinks[p] = [2]int{targetGX, targetGY}
	}

	// Center region (1,1)
	cx0, cy0, cx1, cy1 := env.regionBounds(1, 1)
	midX := (cx0 + cx1) / 2
	midY := (cy0 + cy1) / 2

	// Center’s four search tiles → unlock N, E, S, W neighbors
	addLink(Position{X: midX, Y: cy0}, 1, 0) // top edge → unlock (1,0)
	addLink(Position{X: cx1, Y: midY}, 2, 1) // right edge → unlock (2,1)
	addLink(Position{X: midX, Y: cy1}, 1, 2) // bottom edge → unlock (1,2)
	addLink(Position{X: cx0, Y: midY}, 0, 1) // left edge → unlock (0,1)

	// Adjacent region (1,0) → unlock corners (0,0) and (2,0)
	x0, y0, x1, y1 := env.regionBounds(1, 0)
	addLink(Position{X: x0, Y: y0}, 0, 0) // NW
	addLink(Position{X: x1, Y: y0}, 2, 0) // NE

	// Adjacent region (2,1) → unlock (2,0) and (2,2)
	x0, y0, x1, y1 = env.regionBounds(2, 1)
	addLink(Position{X: x0, Y: y0}, 2, 0) // up-left corner
	addLink(Position{X: x0, Y: y1}, 2, 2) // down-left corner

	// Adjacent region (1,2) → unlock (0,2) and (2,2)
	x0, y0, x1, y1 = env.regionBounds(1, 2)
	addLink(Position{X: x0, Y: y1}, 0, 2) // bottom-left
	addLink(Position{X: x1, Y: y1}, 2, 2) // bottom-right

	// Adjacent region (0,1) → unlock (0,0) and (0,2)
	x0, y0, x1, y1 = env.regionBounds(0, 1)
	addLink(Position{X: x1, Y: y0}, 0, 0) // top-right of (0,1)
	addLink(Position{X: x1, Y: y1}, 0, 2) // bottom-right of (0,1)
}

// Geometry helpers:

// converts a tile coordinate (x,y) in the global 12×12 map
// into a region coordinate (gx,gy) in the 3×3 grid of regions.
//
// For example, if RegionSize = 4, and p = (5,7):
//
//	gx = 5 / 4 = 1
//	gy = 7 / 4 = 1
//
// So tile (5,7) lies inside the region at index (1,1).
func (env *Environment) regionOf(p Position) (gx, gy int) {
	return p.X / RegionSize, p.Y / RegionSize
}

// regionBounds returns the inclusive (minX,minY,maxX,maxY)
// coordinate rectangle of the region (gx, gy).
//
// Example: RegionSize = 4
//
//	regionBounds(1,1) -> min=(4,4)  max=(7,7)
//
// So region (1,1) covers tiles:
//
//	X = 4..7,  Y = 4..7
func (env *Environment) regionBounds(gx, gy int) (minX, minY, maxX, maxY int) {
	minX, minY = gx*RegionSize, gy*RegionSize
	maxX, maxY = minX+RegionSize-1, minY+RegionSize-1
	return
}

// IsRegionUnlockedAt checks whether the region containing this tile
// is currently unlocked (i.e., visible and walkable).
//
// Returns true if the tile's region is unlocked; false otherwise.
func (env *Environment) IsRegionUnlockedAt(p Position) bool {
	gx, gy := env.regionOf(p)
	return env.Regions[gx][gy].Unlocked
}

// TryUnlockFrom unlocks the target region linked to this position if:
//   - pos is a SearchTile (has a link in env.SearchLinks), and
//   - that region is not already unlocked.
//
// Returns:
//
//	(gx, gy, true)  -> region (gx,gy) was just unlocked
//	(gx, gy, false) -> there is a link, but the region was already unlocked
//	(0,  0,  false) -> no link here (pos is not a SearchTile or not wired)
func (env *Environment) TryUnlockFrom(pos Position) (int, int, bool) {
	link, ok := env.SearchLinks[pos]
	if !ok {
		return 0, 0, false // no SearchLink at this tile
	}
	gx, gy := link[0], link[1]
	if env.Regions[gx][gy].Unlocked {
		return gx, gy, false // already unlocked earlier
	}
	env.Regions[gx][gy].Unlocked = true
	return gx, gy, true
}

// CanSearchHere is true iff pos is a SearchTile with a valid link.
func (env *Environment) CanSearchHere(pos Position) bool {
	_, ok := env.SearchLinks[pos]
	return ok && env.GetTile(pos).Type == SearchTile
}

//To dos:
//Question for Josh: Does it work when switching from 8x8 --> 12x12?
//Question for Josh: Json mapping for Search Tile
//placeSearchIfFree
//Server must use the new Constructor
//Render should hide locked steps
//Movement should block locked regions
//Implement action to unlock
