package infra

// TileType represents different types of tiles in the mall
type TileType int

const (
	NormalTile TileType = iota
	ExitTile
	LootShopTile
)

var TileTypeName = map[TileType]string{
	NormalTile:   "Normal",
	ExitTile:     "Exit",
	LootShopTile: "LootShop",
}

// Tile represents a tile in the mall grid
type Tile struct {
	Type  TileType
	Owner string // Owner name for LootShopTile
}

// Grid represents a GridSize x GridSize section of tiles
type Grid struct {
	Tiles [GridSize][GridSize]Tile
}

// Mall represents a MallSize x MallSize grid of Grids
type Mall struct {
	Grids [MallSize][MallSize]Grid
}

// Environment represents the game environment
type Environment struct {
	Mall        Mall
	Exits       []Position
	Shops       []Position
	LootedShops map[Position]bool // Track which shops have been looted
}
