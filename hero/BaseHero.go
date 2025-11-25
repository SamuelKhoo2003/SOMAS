package hero

import (
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type BaseHero struct {
	name          HeroType
	tile          *infra.Tile
	energy        int
	loot          int
	hasExitedFlag bool
}

func (h *BaseHero) GetTile() *infra.Tile {
	return h.tile
}

func (h *BaseHero) SetTile(newTile *infra.Tile) {
	h.tile = newTile
}

func (h *BaseHero) GetPos() infra.Position {
	return h.tile.Pos
}

func (h *BaseHero) GetLayer() int {
	return h.tile.Layer
}

func (h *BaseHero) GetHeroType() HeroType {
	return h.name
}

func (h *BaseHero) ResetEnergy() {
	h.energy = infra.StartingEnergy
}

func (h *BaseHero) SetEnergy(amount int) {
	if amount < 0 {
		amount = 0
	}
	h.energy = amount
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
	if h.energy < 0 {
		h.energy = 0
	}
}

func (h *BaseHero) SpendEnergy(cost int) bool {
	if cost <= 0 {
		return true
	}
	if h.energy < cost {
		return false
	}

	h.energy -= cost
	return true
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

	moveCost := infra.ActionCost[infra.MoveNorth] // all movements share the same cost
	if !h.SpendEnergy(moveCost) {
		return
	}

	mall := h.tile.ParentRegion.ParentMall

	newPos := (infra.Position{
		X: h.tile.Pos.X + delta.X,
		Y: h.tile.Pos.Y + delta.Y,
	}).BoundToGrid()

	newTile := mall.GetTile(newPos)

	if newTile.ParentRegion.Unlocked {
		h.tile = newTile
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

func GetBaseHero(tile_ *infra.Tile, name_ HeroType) *BaseHero {
	return &BaseHero{
		tile:          tile_,
		name:          name_,
		energy:        infra.StartingEnergy,
		loot:          0,
		hasExitedFlag: false,
	}
}

// TeleportTo instantly moves the hero to pos (no wrap, no energy change).
func (h *BaseHero) TeleportTo(tile *infra.Tile) {
	if h.HasExited() {
		return
	}
	h.tile = tile
}
