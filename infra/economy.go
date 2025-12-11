package infra

// Economy configuration and helpers.
// Loot is persistent across games, while energy is reset each match.
// Conversion rates are kept configurable so they can be tuned later.

const (
	// DefaultInitialLoot is the starting amount of loot each agent owns.
	DefaultInitialLoot = 10000
	// DefaultEntryCost is the loot that must be paid to join a match in Phase 2.
	DefaultEntryCost = 200
	// LootToEnergyRate controls how much energy an agent receives per loot paid to enter.
	LootToEnergyRate = 1
	// EnergyToLootRate controls how much loot an agent receives per leftover energy at settlement.
	EnergyToLootRate = 1
)

func ConvertLootToEnergy(loot int) int {
	if loot <= 0 {
		return 0
	}
	return loot * LootToEnergyRate
}

func ConvertEnergyToLoot(energy int) int {
	if energy <= 0 {
		return 0
	}
	return energy * EnergyToLootRate
}
