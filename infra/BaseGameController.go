package infra

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

type BaseGameController struct {
	// embed functionality of package
	*agent.BaseAgent[IGameController]
	// add additional fields for all agents in simulator
	Pos    Position
	Energy int
}

// base implementation of DoMessaging (just end straight away)
func (bgc *BaseGameController) DoMessaging() {
	bgc.SignalMessagingComplete()
}

func (bgc *BaseGameController) GetPos() Position {
	return bgc.Pos
}

func (bgc *BaseGameController) GetEnergy() int {
	return bgc.Energy
}

func (bgc *BaseGameController) ResetEnergy() {
	bgc.Energy = StartingEnergy
}

// constructor for BaseGameController
func GetBaseGameController(funcs agent.IExposedServerFunctions[IGameController], pos Position) *BaseGameController {
	return &BaseGameController{
		BaseAgent: agent.CreateBaseAgent(funcs),
		Pos:       pos,
		Energy:    StartingEnergy,
	}
}
