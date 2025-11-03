package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// third tier of composition - embed BaseGameController..
// ... and add 'user specific' fields
type UserGameController struct {
	*infra.BaseGameController
	Name        string
	MovementDir infra.Direction
	Action      infra.Action
}

func (ugc *UserGameController) GetName() string {
	return ugc.Name
}

func (ugc *UserGameController) SetAction(action infra.Action) {
	ugc.Action = action
}

func (ugc *UserGameController) GetAction() infra.Action {
	return ugc.Action
}

func (ugc *UserGameController) SetMovementDir(direction infra.Direction) {
	ugc.MovementDir = direction
}

func (ugc *UserGameController) GetMovementDir() infra.Direction {
	return ugc.MovementDir
}

func (ugc *UserGameController) DoMovement() {
	delta, ok := infra.Movement[ugc.MovementDir]
	if !ok {
		return
	}

	if ugc.Energy > 0 {

		ugc.Pos.X += delta.X
		ugc.Pos.Y += delta.Y

		// wrap around grid (Pac-Man style)
		ugc.Pos.X = (ugc.Pos.X + infra.StartingGridWidth) % infra.StartingGridWidth
		ugc.Pos.Y = (ugc.Pos.Y + infra.StartingGridHeight) % infra.StartingGridHeight

		ugc.Energy--
	}
}

// constructor for UserGameController
func GetUserGameController(funcs agent.IExposedServerFunctions[infra.IGameController], pos infra.Position, name string) *UserGameController {
	return &UserGameController{
		BaseGameController: infra.GetBaseGameController(funcs, pos),
		Name:               name,
		MovementDir:        infra.NoDirection,
		Action:             infra.NoAction,
	}
}
