package hero

import "github.com/jfgavin/SOMAS-CW-2025/infra"

type HeroType int

type IHero interface {
	GetName() string

	GetHeroType() HeroType

	GetTile() *infra.Tile
	SetTile(newTile *infra.Tile)

	GetPos() infra.Position

	GetLayer() int

	DoMovement(movementDir infra.Direction)

	// Energy management
	HasExited() bool

	SetExited(exited bool)

	AddEnergy(int)
	SpendEnergy(cost int) bool

	SetEnergy(int)

	GetEnergy() int

	ResetEnergy()

	HasLoot() bool

	AddLoot(int)

	GetLootAmount() int

	ResetLoot()

	TeleportTo(tile *infra.Tile)
}

const (
	Elf HeroType = iota
	Dwarf
	Troll
	Orc
)

var HeroTypes = []HeroType{
	Elf,
	Dwarf,
	Troll,
	Orc,
}

var HeroName = map[HeroType]string{
	Elf:   "Elf",
	Dwarf: "Dwarf",
	Troll: "Troll",
	Orc:   "Orc",
}
