package hero

import (
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type BaseHero struct {
	name          HeroType
	pos           infra.Position
	energy        int
	loot          int
	hasExitedFlag bool
}

func (h *BaseHero) GetPos() infra.Position {
	return h.pos
}

func (h *BaseHero) SetPos(pos infra.Position) {
	h.pos = pos
}

func (h *BaseHero) GetHeroType() HeroType {
	return h.name
}

func (h *BaseHero) ResetEnergy() {
	h.energy = infra.StartingEnergy
}

func (h *BaseHero) HasLoot() bool {
	return h.loot > 0
}

func (h *BaseHero) HasExited() bool {
	return h.hasExitedFlag
}

func (h *BaseHero) SetExited(exited bool) {
	h.hasExitedFlag = exited
}

func (h *BaseHero) GetName() string {
	switch h.name {
	case Elf:
		return "Elf"
	case Dwarf:
		return "Dwarf"
	case Troll:
		return "Troll"
	case Orc:
		return "Orc"
	default:
		return "Unknown Hero"
	}
}

func (h *BaseHero) GetEnergy() int {
	return h.energy
}

func (h *BaseHero) AddEnergy(amount int) {
	h.energy += amount
	if h.energy > infra.StartingEnergy {
		h.energy = infra.StartingEnergy
	}
}

// This should be called in the agent interface
// Gets the hero to move in the direction assigned to the agent (parameter)
func (h *BaseHero) DoMovement(movementDir infra.Direction) {
	// Skip if already exited
	if h.HasExited() {
		return
	}

	delta, ok := infra.Movement[movementDir]
	if !ok {
		return
	}

	if h.energy > 0 {
		h.pos.X += delta.X
		h.pos.Y += delta.Y

		// wrap around grid (Pac-Man style)
		h.pos.X = (h.pos.X + infra.GridSize) % infra.GridSize
		h.pos.Y = (h.pos.Y + infra.GridSize) % infra.GridSize

		h.energy--
	}
}

func (h *BaseHero) AddLoot(amount int) {
	if amount <= 0 {
		return
	}
	h.loot += amount
}

func (h *BaseHero) GetLootAmount() int {
	return h.loot
}

func (h *BaseHero) ResetLoot() {
	h.loot = 0
}

func GetBaseHero(pos_ infra.Position, name_ HeroType) *BaseHero {
	return &BaseHero{
		pos:           pos_,
		name:          name_,
		energy:        infra.StartingEnergy,
		loot:          0,
		hasExitedFlag: false,
	}
}

// TeleportTo instantly moves the hero to pos (no wrap, no energy change).
func (h *BaseHero) TeleportTo(pos infra.Position) {
	if h.HasExited() {
		return
	}
	h.pos = pos
}
