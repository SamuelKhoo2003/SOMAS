package infra

type Action int

const (
	ExploreMall Action = iota
	UseEscalator
	Warp
	ActivateTimer
	AddTime
	NoAction
)

var ActionCost = map[Action]int{
	ExploreMall:   1, // Need to use as currently no energy is being subtracted
	UseEscalator:  2,
	Warp:          3,
	ActivateTimer: 2,
	AddTime:       1,
	NoAction:      0,
}

var ActionName = map[Action]string{
	ExploreMall:   "Explore Mall",
	UseEscalator:  "Use Escalator",
	Warp:          "Warp \t",
	ActivateTimer: "Activate Timer",
	AddTime:       "Add Time",
	NoAction:      "No Action",
}
