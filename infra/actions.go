package infra

type Action int
type Direction int
type Position struct {
	X, Y int
}

const (
	North Direction = iota
	South
	East
	West
	NoDirection
)

var Movement = map[Direction]Position{
	North:       {X: 0, Y: -1},
	South:       {X: 0, Y: 1},
	East:        {X: 1, Y: 0},
	West:        {X: -1, Y: 0},
	NoDirection: {X: 0, Y: 0},
}

var MovementName = map[Direction]string{
	North:       "North",
	South:       "South",
	East:        "East\t",
	West:        "West\t",
	NoDirection: "No Direction",
}

const (
	ExploreMall Action = iota
	UseEscalator
	Warp
	AddTime
	MoveNorth
	MoveSouth
	MoveEast
	MoveWest
	NoAction
)

const moveCost int = 1

var ActionCost = map[Action]int{
	ExploreMall:  1,
	UseEscalator: 2,
	Warp:         3,
	AddTime:      1,
	MoveNorth:    moveCost,
	MoveSouth:    moveCost,
	MoveEast:     moveCost,
	MoveWest:     moveCost,
	NoAction:     0,
}

var ActionName = map[Action]string{
	ExploreMall:  "Explore Mall",
	UseEscalator: "Use Escalator",
	Warp:         "Warp \t",
	AddTime:      "Add Time",
	MoveNorth:    "Move North",
	MoveSouth:    "Move South",
	MoveEast:     "Move East",
	MoveWest:     "Move West",
	NoAction:     "No Action",
}
