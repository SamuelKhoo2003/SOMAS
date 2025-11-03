package infra

import "github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"

type IGameController interface {
	// embed functionality from package
	agent.IAgent[IGameController]
	// perform messaging action
	DoMessaging()
	// get 2D grid pos
	GetPos() Position

	SetAction(action Action)

	GetAction() Action

	SetMovementDir(movement Direction)

	GetMovementDir() Direction

	DoMovement()

	GetName() string

	GetEnergy() int

	ResetEnergy()
}
