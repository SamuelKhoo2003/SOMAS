package infra

// TileType represents different types of tiles in the mall
type TileType int

const (
	NormalTile TileType = iota
	ExitTile
	LootShopTile
	SearchTile //New
)

var TileTypeName = map[TileType]string{
	NormalTile:   "Normal",
	ExitTile:     "Exit",
	LootShopTile: "LootShop",
	SearchTile:   "SearchTile",
}

// Tile represents a tile in the mall grid
type Tile struct {
	Type      TileType
	LootValue int // For LootShopTile: how much loot can be collected here (0 for others)
}

// Metadata for one 4x4 Subgrid inside the 12x12 mall
type Region struct {
	GX, GY   int //Region Coordinates in the 3x3 super-grid.
	Unlocked bool
}

//(GX,GY)
//(0,0) (1,0) (2,0)
//(0,1) (1,1) (2,1)
//(0,2) (1,2) (2,2)

// Environment represents the game environment
type Environment struct {
	Grid        map[Position]Tile
	Exits       []Position
	Shops       []Position
	LootedShops map[Position]bool              // Track which shops have been looted
	SearchLinks map[Position][2]int            // Store which search tile unlocks which region
	Regions     [RegionSize][RegionSize]Region // 3x3 grid of regions
}
