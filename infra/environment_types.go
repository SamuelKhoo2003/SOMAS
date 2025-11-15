package infra

// TileType represents different types of tiles in the mall
type TileType int

const (
	NormalTile TileType = iota
	ExitTile
	LootShopTile
	SearchTile
	TimeTile
	WarpTile
)

var TileTypeName = map[TileType]string{
	NormalTile:   "empty",
	ExitTile:     "exit",
	LootShopTile: "shop",
	SearchTile:   "search",
	TimeTile:     "time",
	WarpTile:     "warp",
}

// Tile represents a tile in the mall grid
type Tile struct {
	Type       TileType
	LootValue  int // Loot available (only applicable when LootShopTile Type)
	Occupied   bool
	SearchLink *Region
	WarpLink   *Tile
	EscalatorLink *Tile
}

// Struct for one region of the mall grid
type Region struct {
	Tiles    [RegionSize][RegionSize]*Tile
	Unlocked bool
}

// Concatenation of tile regions to form a single layer mall
type Mall struct {
	Regions     [MallSize][MallSize]*Region
	Exits       []Position
	Shops       []Position
	SearchTiles []Position
	TimeTiles   []Position
	WarpTiles   []Position
}

// Environment represents the game environment
type Environment struct {
	Layers []*Mall // Multiple layers of Mall to form a 3D environment
}
