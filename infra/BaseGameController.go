package infra

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
)

type BaseGameController struct {
	// embed functionality of package
	*agent.BaseAgent[IGameController]
	// add additional fields for all agents in simulator
	Pos           Position
	Energy        int
	HasExitedFlag bool
	Loot          int
}

// base implementation of DoMessaging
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

func (bgc *BaseGameController) HasExited() bool {
	return bgc.HasExitedFlag
}

func (bgc *BaseGameController) SetExited(exited bool) {
	bgc.HasExitedFlag = exited
}

func (bgc *BaseGameController) AddEnergy(amount int) {
	bgc.Energy += amount
	if bgc.Energy > StartingEnergy {
		bgc.Energy = StartingEnergy
	}
}

func (bgc *BaseGameController) AddLoot(amount int) {
	if amount <= 0 {
		return
	}
	bgc.Loot += amount
}

func (bgc *BaseGameController) GetLootAmount() int {
	return bgc.Loot
}

func (bgc *BaseGameController) ResetLoot() {
	bgc.Loot = 0
}

// constructor for BaseGameController
func GetBaseGameController(funcs agent.IExposedServerFunctions[IGameController], pos Position) *BaseGameController {
	return &BaseGameController{
		BaseAgent: agent.CreateBaseAgent(funcs),
		Pos:       pos,
		Energy:    StartingEnergy,
		Loot:      0,
	}
}
