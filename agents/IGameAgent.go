package agents

import (
	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type IGameAgent interface {
	// embed functionality from package
	agent.IAgent[IGameAgent]

	// perform messaging action
	DoMessaging()

	SetAction(action infra.Action)

	GetAction() infra.Action

	SetMovementDir(movement infra.Direction)

	GetMovementDir() infra.Direction

	// perform action
	DoAction()

	GetHeroType() hero.HeroType
}
