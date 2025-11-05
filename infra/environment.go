package infra

import (
	"math/rand"
	"time"
)

const (
	NumControllers     = 4
	StartingEnergy     = 5
	GridSize           = 4                   // Each grid is 4x4 tiles
	MallSize           = 3                   // Mall is 3x3 grids (12x12 tiles total)
	StartingGridWidth  = GridSize * MallSize // 12
	StartingGridHeight = GridSize * MallSize // 12
)

// CreateEnvironment initializes a 12x12 mall (3x3 of 4x4 grids), places exits
// at the four corners, and places one owned loot shop per hero.
// heroNames: list of hero names to assign shops to (each hero gets one shop).
func CreateEnvironment(heroNames []string) *Environment {
	env := newEnvironment()
	initMallTiles(env)
	placeExits(env)
	placeLootShops(env, heroNames)
	return env
}

// newEnvironment constructs an empty Environment with initialized collections.
func newEnvironment() *Environment {
	return &Environment{
		Mall:        Mall{},
		Exits:       []Position{},
		Shops:       []Position{},
		LootedShops: make(map[Position]bool),
	}
}

// initMallTiles sets every tile in the 3x3 mall of 4x4 grids to NormalTile.
func initMallTiles(env *Environment) {
	for gridY := 0; gridY < MallSize; gridY++ {
		for gridX := 0; gridX < MallSize; gridX++ {
			for tileY := 0; tileY < GridSize; tileY++ {
				for tileX := 0; tileX < GridSize; tileX++ {
					env.Mall.Grids[gridY][gridX].Tiles[tileY][tileX] = Tile{Type: NormalTile}
				}
			}
		}
	}
}

// placeExits sets Exit tiles at the four corners of the world (0,0), (W-1,0), (0,H-1), (W-1,H-1)
// and records their positions on the Environment.
func placeExits(env *Environment) {
	totalWidth := MallSize * GridSize
	totalHeight := MallSize * GridSize
	exits := []Position{
		{X: 0, Y: 0},
		{X: totalWidth - 1, Y: 0},
		{X: 0, Y: totalHeight - 1},
		{X: totalWidth - 1, Y: totalHeight - 1},
	}
	for _, exit := range exits {
		env.setTile(exit, Tile{Type: ExitTile})
		env.Exits = append(env.Exits, exit)
	}
}

// placeLootShops randomly places one LootShopTile per hero, ensuring shops do not
// overlap exits or each other. Ownership is recorded on the tile and in Environment.Shops.
func placeLootShops(env *Environment, heroNames []string) {
	totalWidth := MallSize * GridSize
	totalHeight := MallSize * GridSize

	usedPositions := make(map[Position]bool)
	for _, exit := range env.Exits {
		usedPositions[exit] = true
	}

	// Prevent shops from spawning on the four center tiles (e.g., 12x12 → (5,5), (5,6), (6,6), (6,5))
	cx1, cx2 := totalWidth/2-1, totalWidth/2
	cy1, cy2 := totalHeight/2-1, totalHeight/2
	centerTiles := []Position{
		{X: cx1, Y: cy1},
		{X: cx1, Y: cy2},
		{X: cx2, Y: cy2},
		{X: cx2, Y: cy1},
	}
	for _, c := range centerTiles {
		usedPositions[c] = true
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for _, heroName := range heroNames {
		var shop Position
		attempts := 0
		maxAttempts := totalWidth * totalHeight * 2 // Prevent potential infinite loops

		for attempts < maxAttempts {
			shop = Position{X: rng.Intn(totalWidth), Y: rng.Intn(totalHeight)}
			if !usedPositions[shop] {
				usedPositions[shop] = true
				env.setTile(shop, Tile{Type: LootShopTile, Owner: heroName})
				env.Shops = append(env.Shops, shop)
				break
			}
			attempts++
		}

		// Fallback: if randomness failed to find a spot, scan deterministically
		if attempts >= maxAttempts {
			for y := 0; y < totalHeight; y++ {
				for x := 0; x < totalWidth; x++ {
					shop = Position{X: x, Y: y}
					if !usedPositions[shop] {
						usedPositions[shop] = true
						env.setTile(shop, Tile{Type: LootShopTile, Owner: heroName})
						env.Shops = append(env.Shops, shop)
						goto nextHero
					}
				}
			}
		}
	nextHero:
	}
}

// setTile sets a tile at the given position in the mall grid structure
func (env *Environment) setTile(pos Position, tile Tile) {
	gridX := pos.X / GridSize
	gridY := pos.Y / GridSize
	tileX := pos.X % GridSize
	tileY := pos.Y % GridSize

	if gridX >= 0 && gridX < MallSize && gridY >= 0 && gridY < MallSize {
		env.Mall.Grids[gridY][gridX].Tiles[tileY][tileX] = tile
	}
}

// GetTile returns the tile at the given position
func (env *Environment) GetTile(pos Position) Tile {
	gridX := pos.X / GridSize
	gridY := pos.Y / GridSize
	tileX := pos.X % GridSize
	tileY := pos.Y % GridSize

	if gridX >= 0 && gridX < MallSize && gridY >= 0 && gridY < MallSize {
		return env.Mall.Grids[gridY][gridX].Tiles[tileY][tileX]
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

// IsMyLootShop checks if the position is a loot shop owned by the specified hero
func (env *Environment) IsMyLootShop(pos Position, heroName string) bool {
	tile := env.GetTile(pos)
	return tile.Type == LootShopTile && tile.Owner == heroName
}

// GetShopOwner returns the owner of a shop at the given position, or empty string
func (env *Environment) GetShopOwner(pos Position) string {
	return env.GetTile(pos).Owner
}

// MarkShopAsLooted marks a shop as looted
func (env *Environment) MarkShopAsLooted(pos Position) {
	env.LootedShops[pos] = true
}

// IsShopLooted checks if a shop has been looted
func (env *Environment) IsShopLooted(pos Position) bool {
	return env.LootedShops[pos]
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
