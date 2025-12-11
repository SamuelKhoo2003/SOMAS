package infra

import (
	"math/rand"
	"time"
)

const (
	NumAgents      = 4
	StartingEnergy = 0

	RegionSize        = 4 // Region is a 4x4 Tile
	MallSize          = 3 // Mall is a 3x3 Region
	GridSize          = RegionSize * MallSize
	DefaultLayerCount = 4

	DefaultShopCount     = 8
	DefaultShopLootMin   = 30
	DefaultShopLootMax   = 50
	DefaultTimeTileCount = 6   // Number of time tiles to place
	DefaultTimerRounds   = 100 // Initial number of rounds before timer expires
	TimeTileBonusMin     = 20  // Minimum number of rounds added when using a time tile
	TimeTileBonusMax     = 60  // Maximum number of rounds added when using a time tile

	DefaultWarpPairCount      = 4
	DefaultEscalatorPairCount = 2

	WarpMinTeleportDistance = 10
)

// CreateEnvironment builds a `RegionSize`x`RegionSize` mall partitioned into `MallSize`x`MallSize` regions.
// Only the center-most region starts unlocked. Search tiles unlock other regions.
// numShops controls how many loot shops to place, each receiving a random loot value in [lootMin, lootMax].
func CreateEnvironment() *Environment {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	env := &Environment{
		Layers: []*Mall{NewStartingMall(rng)},
	}
	for layer := range DefaultLayerCount - 1 { // Alteady have one layer, so sub 1
		lowerMall := env.Layers[layer]
		env.Layers = append(env.Layers, NewMall(lowerMall, rng))
	}
	return env
}

func NewNormalTile(parentRegion *Region, pos Position) *Tile {
	return &Tile{
		Type:          NormalTile,
		LootValue:     0,
		Occupied:      false,
		SearchLink:    nil,
		WarpLink:      nil,
		EscalatorLink: nil,

		ParentRegion: parentRegion,
		Pos:          pos,
		Layer:        parentRegion.ParentMall.Layer,
	}
}

func (tile *Tile) ConvertShopTile(loot int) {
	tile.Type = LootShopTile
	tile.LootValue = loot
	tile.SearchLink = nil
	tile.WarpLink = nil
	tile.EscalatorLink = nil
}

func (tile *Tile) ConvertTimeTile(time int) { // We store the time bonus as loot. Maybe change?
	tile.Type = TimeTile
	tile.LootValue = time
	tile.SearchLink = nil
	tile.WarpLink = nil
	tile.EscalatorLink = nil
}

func (tile *Tile) ConvertSearchTile(target *Region) {
	tile.Type = SearchTile
	tile.LootValue = 0
	tile.SearchLink = target
	tile.WarpLink = nil
	tile.EscalatorLink = nil
}

func (tile *Tile) ConvertWarpTile(destTile *Tile) {
	tile.Type = WarpTile
	tile.LootValue = 0
	tile.SearchLink = nil
	tile.WarpLink = destTile
	tile.EscalatorLink = nil
}

func (tile *Tile) ConvertEscalatorTile(destTile *Tile) {
	tile.Type = EscalatorTile
	tile.LootValue = 0
	tile.SearchLink = nil
	tile.WarpLink = nil
	tile.EscalatorLink = destTile
}

func NewRegion(parentMall *Mall, pos Position, unlocked bool) *Region {
	r := &Region{
		Unlocked:   unlocked,
		ParentMall: parentMall,
		Pos:        pos,
		Layer:      parentMall.Layer,
	}

	for i := 0; i < RegionSize; i++ {
		for j := 0; j < RegionSize; j++ {
			tilePos := Position{
				X: pos.X*RegionSize + j,
				Y: pos.Y*RegionSize + i,
			}
			r.Tiles[i][j] = NewNormalTile(r, tilePos)
		}
	}
	return r
}

func NewMall(lowerMall *Mall, rng *rand.Rand) *Mall {
	m := &Mall{}
	if lowerMall == nil {
		return nil
	}
	layer := lowerMall.Layer
	if layer < 0 {
		return nil
	}
	m.Layer = layer + 1

	for i := 0; i < MallSize; i++ {
		for j := 0; j < MallSize; j++ {
			regionPos := Position{
				X: j,
				Y: i,
			}
			m.Regions[i][j] = NewRegion(m, regionPos, false)
		}
	}

	m.SetMallExits()
	m.GenerateSearchTiles(rng)
	m.GenerateEscalatorPairs(lowerMall, rng)
	m.GenerateShops(rng)
	m.GenerateTimeTiles(rng)
	m.GenerateWarpPairs(rng)

	return m
}

func NewStartingMall(rng *rand.Rand) *Mall {
	m := &Mall{}
	m.Layer = 0

	centroid := MallSize / 2
	for i := 0; i < MallSize; i++ {
		for j := 0; j < MallSize; j++ {
			isStartingRegion := i == centroid && j == centroid
			if isStartingRegion {

			}
			regionPos := Position{
				X: j,
				Y: i,
			}
			m.Regions[i][j] = NewRegion(m, regionPos, isStartingRegion)
		}
	}

	m.SetMallExits()
	m.GenerateSearchTiles(rng)
	m.GenerateShops(rng)
	m.GenerateTimeTiles(rng)
	m.GenerateWarpPairs(rng)

	return m
}

func (m *Mall) GetTile(pos Position) *Tile {
	if !pos.WithinGrid() {
		return nil
	}

	rx := pos.X / RegionSize
	ry := pos.Y / RegionSize

	region := m.Regions[ry][rx]
	if region == nil {
		return nil
	}

	tx := pos.X % RegionSize
	ty := pos.Y % RegionSize

	return region.Tiles[ty][tx]
}

func (m *Mall) GetRegionAtPos(pos Position) *Region {
	if !pos.WithinGrid() {
		return nil
	}
	rx, ry := pos.X/RegionSize, pos.Y/RegionSize
	return m.Regions[rx][ry]
}

func (m *Mall) SetMallExits() {
	extrema := [2]int{0, GridSize - 1}

	for _, e1 := range extrema {
		for _, e2 := range extrema {
			pos := Position{
				X: e1,
				Y: e2,
			}
			tile := m.GetTile(pos)
			tile.Type = ExitTile
			m.ExitTiles = append(m.ExitTiles, tile)
		}
	}
}

func (m *Mall) GenerateSearchTiles(rng *rand.Rand) {
	// Direction vectors: (dX, dY)
	directions := []Position{
		{-1, 0}, // left
		{1, 0},  // right
		{0, -1}, // up
		{0, 1},  // down
	}

	max := RegionSize - 1
	seen := make(map[*Tile]struct{})

	for y, row := range m.Regions {
		for x, region := range row {

			for _, d := range directions {
				nx, ny := x+d.X, y+d.Y

				// Check bounds
				if nx < 0 || nx >= MallSize || ny < 0 || ny >= MallSize {
					continue
				}

				neighbor := m.Regions[ny][nx]

				// Determine which tile on this region’s edge connects to the neighbor
				var tile *Tile
				for tile == nil || tile.Type != NormalTile {
					switch {
					case d.X == -1: // neighbor is left
						tile = region.Tiles[rng.Intn(RegionSize)][0]
					case d.X == 1: // right
						tile = region.Tiles[rng.Intn(RegionSize)][max]
					case d.Y == -1: // up
						tile = region.Tiles[0][rng.Intn(RegionSize)]
					case d.Y == 1: // down
						tile = region.Tiles[max][rng.Intn(RegionSize)]
					}
				}
				tile.ConvertSearchTile(neighbor)
				// Track search tiles for easy filtering later
				if _, exists := seen[tile]; !exists {
					m.SearchTiles = append(m.SearchTiles, tile)
					seen[tile] = struct{}{}
				}
			}
		}
	}
}

func (m *Mall) GenerateShops(rng *rand.Rand) {
	placed := 0

	for placed < DefaultShopCount {
		pos := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile := m.GetTile(pos)
		if tile == nil || tile.Type != NormalTile || tile.InStartingRegion() {
			continue
		}

		loot := rng.Intn(DefaultShopLootMax-DefaultShopLootMin+1) + DefaultShopLootMin
		tile.ConvertShopTile(loot)
		m.ShopTiles = append(m.ShopTiles, tile)
		placed++
	}
}

func (m *Mall) GenerateTimeTiles(rng *rand.Rand) {
	placed := 0

	for placed < DefaultTimeTileCount {
		pos := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile := m.GetTile(pos)
		if tile == nil || tile.Type != NormalTile || tile.InStartingRegion() {
			continue
		}

		// LootValue stores the number of rounds this time tile will add (random between min and max)
		// A value of 0 means the tile has been used
		timeBonus := rng.Intn(TimeTileBonusMax-TimeTileBonusMin+1) + TimeTileBonusMin
		tile.ConvertTimeTile(timeBonus)
		m.TimeTiles = append(m.TimeTiles, tile)
		placed++
	}
}

func (m *Mall) GenerateWarpPairs(rng *rand.Rand) {
	placed := 0

	for placed < DefaultWarpPairCount {
		pos1 := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}
		pos2 := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile1 := m.GetTile(pos1)
		tile2 := m.GetTile(pos2)

		dist_x := tile1.Pos.X - tile2.Pos.X
		dist_y := tile1.Pos.Y - tile2.Pos.Y
		dist := max(dist_x, -dist_x) + max(dist_y, -dist_y)

		if tile1 == tile2 ||
			tile1 == nil || tile1.Type != NormalTile ||
			tile2 == nil || tile2.Type != NormalTile ||
			tile1.InStartingRegion() || tile2.InStartingRegion() ||
			dist < WarpMinTeleportDistance {
			continue
		}

		tile1.ConvertWarpTile(tile2)
		tile2.ConvertWarpTile(tile1)
		m.WarpTiles = append(m.WarpTiles, tile1, tile2)
		placed++
	}
}

func (upperMall *Mall) GenerateEscalatorPairs(lowerMall *Mall, rng *rand.Rand) {
	placed := 0

	for placed < DefaultEscalatorPairCount {
		centroid := MallSize / 2
		lowerCentralRegion := lowerMall.Regions[centroid][centroid]
		upperCentralRegion := upperMall.Regions[centroid][centroid]

		randX := rand.Intn(RegionSize)
		randY := rand.Intn(RegionSize)

		lowerTile := lowerCentralRegion.Tiles[randY][randX]
		upperTile := upperCentralRegion.Tiles[randY][randX]

		if lowerTile == upperTile ||
			lowerTile == nil || lowerTile.Type != NormalTile ||
			upperTile == nil || upperTile.Type != NormalTile ||
			lowerTile.InSpawnZone() {
			continue
		}

		// Ensure destination region on the upper layer is accessible
		upperTile.ParentRegion.Unlocked = true

		lowerTile.ConvertEscalatorTile(upperTile)
		upperTile.ConvertEscalatorTile(lowerTile)
		lowerMall.EscalatorTiles = append(lowerMall.EscalatorTiles, lowerTile)
		upperMall.EscalatorTiles = append(upperMall.EscalatorTiles, upperTile)
		placed++
	}
}

func AllShopsLooted(m *Mall) bool {
	for _, shopTile := range m.ShopTiles {
		if shopTile.LootValue > 0 {
			return false
		}
	}
	return true
}

func (tile *Tile) InStartingRegion() bool {
	region := tile.ParentRegion
	mall := region.ParentMall
	centroid := MallSize / 2
	return region == mall.Regions[centroid][centroid] && mall.Layer == 0
}

func (tile *Tile) InSpawnZone() bool {
	mall := tile.ParentRegion.ParentMall
	for _, centre := range mall.CentreFourSpawnTiles() {
		if tile == centre {
			return true
		}
	}
	return false
}

// returns 4 spawn tiles in the 2x2 centre block
func (mall *Mall) CentreFourSpawnTiles() []*Tile {
	tiles := []*Tile{}
	if mall.Layer != 0 {
		return tiles
	}

	centroid := MallSize / 2
	startingRegion := mall.Regions[centroid][centroid]

	tilePos := []Position{
		{X: 1, Y: 1},
		{X: 2, Y: 1},
		{X: 1, Y: 2},
		{X: 2, Y: 2},
	}
	for _, pos := range tilePos {
		tiles = append(tiles, startingRegion.Tiles[pos.Y][pos.X])
	}
	return tiles
}

func (env *Environment) GetSpawnTiles() []*Tile {
	mall := env.Layers[0]
	return mall.CentreFourSpawnTiles()
}

// UnlockedShopTiles returns shop tiles in unlocked regions split by whether they still hold loot.
func (env *Environment) UnlockedShopTiles() (unlooted []*Tile, looted []*Tile) {
	for _, mall := range env.Layers {
		if mall == nil {
			continue
		}
		for _, tile := range mall.ShopTiles {
			if tile == nil || !tile.ParentRegion.Unlocked {
				continue
			}
			if tile.LootValue > 0 {
				unlooted = append(unlooted, tile)
			} else {
				looted = append(looted, tile)
			}
		}
	}
	return
}

// UnlockedTimeTiles returns time tiles in unlocked regions grouped by whether they have been used.
func (env *Environment) UnlockedTimeTiles() (unused []*Tile, used []*Tile) {
	for _, mall := range env.Layers {
		if mall == nil {
			continue
		}
		for _, tile := range mall.TimeTiles {
			if tile == nil || !tile.ParentRegion.Unlocked {
				continue
			}
			if tile.LootValue > 0 {
				unused = append(unused, tile)
			} else {
				used = append(used, tile)
			}
		}
	}
	return
}

// SearchTilesByStatus returns search tiles in unlocked regions split by whether their linked region is still locked.
func (env *Environment) SearchTilesByStatus() (searchable []*Tile, alreadyUnlocked []*Tile) {
	for _, mall := range env.Layers {
		if mall == nil {
			continue
		}
		for _, tile := range mall.SearchTiles {
			if tile == nil || !tile.ParentRegion.Unlocked {
				continue
			}
			if tile.SearchLink == nil || tile.SearchLink.Unlocked {
				alreadyUnlocked = append(alreadyUnlocked, tile)
			} else {
				searchable = append(searchable, tile)
			}
		}
	}
	return
}
