package infra

import (
	"fmt"
	"math/rand"
	"time"
)

const (
	NumAgents      = 4
	StartingEnergy = 100

	RegionSize        = 4 // Region is a 4x4 Tile
	MallSize          = 3 // Mall is a 3x3 Region
	GridSize          = RegionSize * MallSize
	DefaultLayerCount = 4

	DefaultShopCount     = 8
	DefaultShopLootMin   = 1
	DefaultShopLootMax   = 3
	DefaultTimeTileCount = 2  // Number of time tiles to place
	DefaultTimerRounds   = 50 // Initial number of rounds before timer expires
	TimeTileBonusMin     = 5  // Minimum number of rounds added when using a time tile
	TimeTileBonusMax     = 10 // Maximum number of rounds added when using a time tile

	DefaultWarpPairCount      = 2
	DefaultEscalatorPairCount = 2
)

// CreateEnvironment builds a `RegionSize`x`RegionSize` mall partitioned into `MallSize`x`MallSize` regions.
// Only the center-most region starts unlocked. Search tiles unlock other regions.
// numShops controls how many loot shops to place, each receiving a random loot value in [lootMin, lootMax].
func CreateEnvironment() *Environment {
	env := &Environment{
		Layers: []*Mall{NewStartingMall()},
	}
	for layer := range DefaultLayerCount - 1 { // Alteady have one layer, so sub 1
		lowerMall := env.Layers[layer]
		env.Layers = append(env.Layers, NewMall(lowerMall))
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
		Layer:        parentRegion.ParentMall.LayerNum,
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
	r := &Region{Unlocked: unlocked}
	r.Layer = parentMall.LayerNum
	r.Pos = pos
	r.ParentMall = parentMall
	for i := 0; i < RegionSize; i++ {
		for j := 0; j < RegionSize; j++ {
			tilePos := Position{
				X: r.Pos.X*RegionSize + j,
				Y: r.Pos.Y*RegionSize + i,
			}
			r.Tiles[i][j] = NewNormalTile(r, tilePos)
		}
	}
	return r
}

func NewMall(lowerMall *Mall) *Mall {
	m := &Mall{}
	m.LayerNum = lowerMall.LayerNum + 1

	for i := 0; i < MallSize; i++ {
		for j := 0; j < MallSize; j++ {
			regionPos := Position{
				X: j,
				Y: i,
			}
			m.Regions[i][j] = NewRegion(m, regionPos, false)
		}
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	m.Exits = SetMallExits(m)
	m.SearchTiles = GenerateSearchTiles(m, rng)
	if lowerMall != nil {
		lowerEscalators, upperEscalators := GenerateEscalatorPairs(lowerMall, m, rng)
		lowerMall.EscalatorTiles = append(lowerMall.EscalatorTiles, lowerEscalators...)
		m.EscalatorTiles = upperEscalators
	}
	m.Shops = GenerateShops(m, rng)
	m.TimeTiles = GenerateTimeTiles(m, rng)
	m.WarpTiles = GenerateWarpPairs(m, rng)

	return m
}

func NewStartingMall() *Mall {
	m := &Mall{}
	m.LayerNum = 0

	centroid := MallSize / 2
	for i := 0; i < MallSize; i++ {
		for j := 0; j < MallSize; j++ {
			unlocked := i == centroid && j == centroid
			regionPos := Position{
				X: j,
				Y: i,
			}
			m.Regions[i][j] = NewRegion(m, regionPos, unlocked)
		}
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	m.Exits = SetMallExits(m)
	m.SearchTiles = GenerateSearchTiles(m, rng)
	m.Shops = GenerateShops(m, rng)
	m.TimeTiles = GenerateTimeTiles(m, rng)
	m.WarpTiles = GenerateWarpPairs(m, rng)

	return m
}

func GetTile(m *Mall, pos Position) *Tile {
	region := GetRegionAtPos(m, pos)
	if region == nil {
		return nil
	}
	tilePos := Position{
		X: pos.X % RegionSize,
		Y: pos.Y % RegionSize,
	}
	return region.Tiles[tilePos.X][tilePos.Y]
}

func GetTilePos(m *Mall, target *Tile) Position {
	for x := range GridSize {
		for y := range GridSize {
			pos := Position{
				X: x,
				Y: y,
			}
			region := GetRegionAtPos(m, pos)
			tile := region.Tiles[pos.X%RegionSize][pos.Y%RegionSize]
			if tile == target {
				return pos
			}
		}
	}
	fmt.Println("ERROR: Target tile has no position in mall. Terminate binary...")
	return Position{X: -1, Y: -1}
}

func GetRegionAtPos(m *Mall, pos Position) *Region {
	if pos.X < 0 || pos.X >= GridSize || pos.Y < 0 || pos.Y >= GridSize {
		return nil
	}
	rx, ry := pos.X/RegionSize, pos.Y/RegionSize
	return m.Regions[rx][ry]
}

func IsRegionUnlockedAtPos(m *Mall, pos Position) bool {
	r := GetRegionAtPos(m, pos)
	if r == nil {
		return false
	}
	return r.Unlocked
}

func SetMallExits(m *Mall) []Position {
	exits := []Position{}
	extrema := [2]int{0, GridSize - 1}

	for _, e1 := range extrema {
		for _, e2 := range extrema {
			pos := Position{
				X: e1,
				Y: e2,
			}
			exits = append(exits, pos)
			tile := GetTile(m, pos)
			tile.Type = ExitTile
		}
	}

	return exits
}

func GetNeighbouringRegions(m *Mall, pos Position) []*Region {
	dirs := []Position{
		{X: -1, Y: 0}, // west
		{X: 1, Y: 0},  // east
		{X: 0, Y: -1}, // north
		{X: 0, Y: 1},  // south
	}

	neighbours := make([]*Region, 0, len(dirs))
	for _, d := range dirs {
		nPos := Position{X: pos.X + d.X, Y: pos.Y + d.Y}
		if region := GetRegionAtPos(m, nPos); region != nil {
			neighbours = append(neighbours, region)
		}
	}
	return neighbours
}

// accessor by region index
func GetRegionAtIndex(m *Mall, X, Y int) *Region {
	if X < 0 || X >= MallSize || Y < 0 || Y >= MallSize {
		return nil
	}
	return m.Regions[X][Y]
}

func PlaceSearchTileOnEdge(from *Region, to *Region, dx, dy int, rng *rand.Rand) Position {
	maxAttempts := RegionSize
	for attempt := 0; attempt < maxAttempts; attempt++ {
		var lx, ly int
		switch {
		case dx == -1:
			lx = 0
			ly = rng.Intn(RegionSize)
		case dx == 1:
			lx = RegionSize - 1
			ly = rng.Intn(RegionSize)
		case dy == -1:
			lx = rng.Intn(RegionSize)
			ly = 0
		case dy == 1:
			lx = rng.Intn(RegionSize)
			ly = RegionSize - 1
		}

		edgeTile := from.Tiles[lx][ly]
		if edgeTile.Type == NormalTile {
			edgeTile.ConvertSearchTile(to)
			return Position{X: ly, Y: lx}
		}
	}

	// fallback: overwrite one at random
	lx := rng.Intn(RegionSize)
	ly := RegionSize - 1
	from.Tiles[lx][ly].ConvertSearchTile(to)
	return Position{X: ly, Y: lx}
}

type linkKey struct{ from, to *Region }

func GenerateSearchTiles(m *Mall, rng *rand.Rand) []Position {
	dirs := []Position{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	links := make(map[linkKey]bool)
	reachable := make(map[Position]bool)
	searchTilePositions := []Position{}

	center := Position{MallSize / 2, MallSize / 2}
	reachable[center] = true

	// Start from centre
	newTiles := makeRegionLinks(m, center, dirs, links, reachable, rng)
	searchTilePositions = append(searchTilePositions, RegionToGridPos(center, newTiles)...)

	// Prepare all region coords
	all := make([]Position, 0, MallSize*MallSize)
	for i := 0; i < MallSize; i++ {
		for j := 0; j < MallSize; j++ {
			if i == center.X && j == center.Y {
				continue
			}
			all = append(all, Position{i, j})
		}
	}

	// Shuffle for random iteration order
	rng.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	// Keep iterating until all regions reachable
	for {
		progress := false
		for _, c := range all {
			if !reachable[c] {
				continue
			}
			newTiles := makeRegionLinks(m, c, dirs, links, reachable, rng)
			if len(newTiles) > 0 {
				progress = true
				searchTilePositions = append(searchTilePositions, RegionToGridPos(c, newTiles)...)
			}
		}
		if len(reachable) == MallSize*MallSize || !progress {
			break
		}
	}

	return searchTilePositions
}

// Makes monodirectional links from one region to any reachable, unlinked neighbours.
func makeRegionLinks(m *Mall, cur Position, dirs []Position, links map[linkKey]bool, reachable map[Position]bool, rng *rand.Rand) []Position {
	from := GetRegionAtIndex(m, cur.X, cur.Y)
	if from == nil {
		return nil
	}

	searchLocations := []Position{}

	for _, d := range dirs {
		nx, ny := cur.X+d.X, cur.Y+d.Y
		if nx < 0 || nx >= MallSize || ny < 0 || ny >= MallSize {
			continue
		}
		to := GetRegionAtIndex(m, nx, ny)
		if to == nil {
			continue
		}

		key := linkKey{from: from, to: to}
		reverse := linkKey{from: to, to: from}

		if !links[key] && !links[reverse] {
			searchLocation := PlaceSearchTileOnEdge(from, to, d.X, d.Y, rng)
			links[key] = true
			reachable[Position{nx, ny}] = true
			searchLocations = append(searchLocations, searchLocation)
		}
	}
	return searchLocations
}

func GenerateShops(m *Mall, rng *rand.Rand) []Position {
	placed := 0
	locations := []Position{}

	for placed < DefaultShopCount {
		pos := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile := GetTile(m, pos)
		if tile == nil || tile.Type != NormalTile {
			continue
		}

		loot := rng.Intn(DefaultShopLootMax-DefaultShopLootMin+1) + DefaultShopLootMin
		tile.ConvertShopTile(loot)
		locations = append(locations, pos)
		placed++
	}
	return locations
}

func GenerateWarpPairs(m *Mall, rng *rand.Rand) []Position {
	placed := 0
	locations := []Position{}

	for placed < DefaultWarpPairCount {
		pos1 := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}
		pos2 := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile1 := GetTile(m, pos1)
		tile2 := GetTile(m, pos2)
		if tile1 == tile2 || tile1 == nil || tile1.Type != NormalTile || tile2 == nil || tile2.Type != NormalTile {
			continue
		}

		tile1.ConvertWarpTile(tile2)
		tile2.ConvertWarpTile(tile1)
		locations = append(locations, pos1)
		locations = append(locations, pos2)
		placed++
	}
	return locations
}

func GetWarpDestination(m *Mall, pos Position) (Position, bool) {
	tile := GetTile(m, pos)
	if tile.Type != WarpTile {
		return pos, false
	}
	dstTile := tile.WarpLink
	dstPos := GetTilePos(m, dstTile)
	return dstPos, false
}

func GenerateEscalatorPairs(lowerMall *Mall, upperMall *Mall, rng *rand.Rand) ([]Position, []Position) {
	placed := 0
	lowerLocations := []Position{}
	upperLocations := []Position{}

	for placed < DefaultEscalatorPairCount {
		randX, randY := rng.Intn(GridSize), rng.Intn(GridSize)
		lowerPos := Position{
			X: randX,
			Y: randY,
		}
		upperPos := Position{
			X: randX,
			Y: randY,
		}

		lowerTile := GetTile(lowerMall, lowerPos)
		upperTile := GetTile(upperMall, upperPos)
		if lowerTile == upperTile || lowerTile == nil || lowerTile.Type != NormalTile || upperTile == nil || upperTile.Type != NormalTile {
			continue
		}

		lowerTile.ConvertEscalatorTile(upperTile)
		upperTile.ConvertEscalatorTile(lowerTile)
		lowerLocations = append(lowerLocations, lowerPos)
		upperLocations = append(upperLocations, upperPos)
		placed++
	}
	return lowerLocations, upperLocations
}

func RegionToGridPos(regionIdx Position, locals []Position) []Position {
	globals := make([]Position, 0, len(locals))
	for _, p := range locals {
		globalX := regionIdx.X*RegionSize + p.X
		globalY := regionIdx.Y*RegionSize + p.Y
		globals = append(globals, Position{X: globalX, Y: globalY})
	}
	return globals
}

func GetRegionIndex(m *Mall, target *Region) (Position, bool) {
	for x := 0; x < MallSize; x++ {
		for y := 0; y < MallSize; y++ {
			if m.Regions[x][y] == target {
				return Position{X: x, Y: y}, true
			}
		}
	}
	return Position{}, false // not found
}

func AllShopsLooted(m *Mall) bool {
	for _, shopPos := range m.Shops {
		shop := GetTile(m, shopPos)
		if shop.LootValue > 0 {
			return false
		}
	}
	return true
}

func GenerateTimeTiles(m *Mall, rng *rand.Rand) []Position {
	placed := 0
	locations := []Position{}

	for placed < DefaultTimeTileCount {
		pos := Position{
			X: rng.Intn(GridSize),
			Y: rng.Intn(GridSize),
		}

		tile := GetTile(m, pos)
		if tile == nil || tile.Type != NormalTile {
			continue
		}

		// LootValue stores the number of rounds this time tile will add (random between min and max)
		// A value of 0 means the tile has been used
		timeBonus := rng.Intn(TimeTileBonusMax-TimeTileBonusMin+1) + TimeTileBonusMin
		tile.ConvertTimeTile(timeBonus)
		locations = append(locations, pos)
		placed++
	}
	return locations
}

func (env *Environment) GetStartTiles() []*Tile {
	startMall := env.Layers[0]
	centroid := MallSize / 2
	startRegion := startMall.Regions[centroid][centroid]
	startPositions := []Position{
		{
			X: RegionSize / 2,
			Y: RegionSize / 2,
		},
		{
			X: RegionSize / 2,
			Y: RegionSize/2 - 1,
		},
		{
			X: RegionSize/2 - 1,
			Y: RegionSize / 2,
		},
		{
			X: RegionSize/2 - 1,
			Y: RegionSize/2 - 1,
		},
	}

	tiles := []*Tile{}
	for _, pos := range startPositions {
		tile := startRegion.Tiles[pos.X][pos.Y]
		tiles = append(tiles, tile)
	}
	return tiles
}
