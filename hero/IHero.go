package hero

import "github.com/jfgavin/SOMAS-CW-2025/infra"

type HeroType int

type IHero interface {
	GetName() string

	GetHeroType() HeroType

	GetPos() infra.Position
	SetPos(pos infra.Position)

	DoMovement(movementDir infra.Direction)

	HasExited() bool

	SetExited(exited bool)

	AddEnergy(int)

	GetEnergy() int

	ResetEnergy()

	HasLoot() bool

	AddLoot(int)

	GetLootAmount() int

	ResetLoot()

	TeleportTo(pos infra.Position)
}

const (
	Elf HeroType = iota
	Dwarf
	Troll
	Orc
)

var HeroName = map[HeroType]string{
	Elf:   "Elf",
	Dwarf: "Dwarf",
	Troll: "Troll",
	Orc:   "Orc",
}
