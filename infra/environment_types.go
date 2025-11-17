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
	EscalatorTile
)

var TileTypeName = map[TileType]string{
	NormalTile:    "empty",
	ExitTile:      "exit",
	LootShopTile:  "shop",
	SearchTile:    "search",
	TimeTile:      "time",
	WarpTile:      "warp",
	EscalatorTile: "escalator",
}

// Tile represents a tile in the mall grid
type Tile struct {
	Type          TileType
	LootValue     int // Loot available (only applicable when LootShopTile Type)
	Occupied      bool
	SearchLink    *Region
	WarpLink      *Tile
	EscalatorLink *Tile // Tiles are layer-agnostic

	ParentRegion *Region
	Pos          Position
	Layer        int
}

// Struct for one region of the mall grid
type Region struct {
	Tiles    [RegionSize][RegionSize]*Tile
	Unlocked bool

	ParentMall *Mall
	Pos        Position
	Layer      int
}

// Concatenation of tile regions to form a single layer mall
type Mall struct {
	Regions        [MallSize][MallSize]*Region
	Exits          []Position
	Shops          []Position
	SearchTiles    []Position
	TimeTiles      []Position
	WarpTiles      []Position
	EscalatorTiles []Position
	LayerNum       int
}

// Environment represents the game environment
type Environment struct {
	Layers []*Mall // Multiple layers of Mall to form a 3D environment
}
