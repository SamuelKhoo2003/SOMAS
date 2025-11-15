package gameServer

import (
	"encoding/json"
	"fmt"

	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// JSONTile represents a single tile for output
type JSONTile struct {
	Type           string `json:"type"`
	Name           string `json:"name,omitempty"`
	UnderlyingType string `json:"underlyingType,omitempty"` // Underlying tile type when hero is present
	LootValue      int    `json:"lootValue,omitempty"`
	Looted         bool   `json:"looted,omitempty"`
	Locked         bool   `json:"locked"`
}

// HeroStats for output
type HeroStats struct {
	Name   string `json:"name"`
	Energy int    `json:"energy"`
	Loot   int    `json:"loot"`
}

// GameIteration represents a single frame/output
type GameIteration struct {
	Iteration      int            `json:"iteration"`
	Game           int            `json:"game"`
	Round          int            `json:"round"`
	Turn           int            `json:"turn"` // backwards compatibility with the viewer
	LayerIndex     int            `json:"layerIndex"`
	LayerCount     int            `json:"layerCount"`
	Layers         [][][]JSONTile `json:"layers"`
	Heroes         []HeroStats    `json:"heroes"`
	TurnsRemaining int            `json:"turnsRemaining"`
	TimerActive    bool           `json:"timerActive"`
}

// StreamGameIteration outputs the current game state as JSON
func StreamGameIteration(serv *GameServer, iteration, game, round int) error {
	// Check socket
	if serv.conn == nil {
		return fmt.Errorf("no active socket connection")
	}

	// Build tile grids for each layer (allows viewer to switch layers locally)
	layerCount := len(serv.env.Layers)
	layers := make([][][]JSONTile, layerCount)

	for li := 0; li < layerCount; li++ {
		m := serv.env.Layers[li]
		// Build quick lookup of heroes for this layer: only include heroes when this is the active serv.mall
		gridLookup := make(map[infra.Position]hero.IHero)
		if serv.mall == m {
			for _, h := range serv.heroes {
				if !h.HasExited() {
					gridLookup[h.GetPos()] = h
				}
			}
		}

		board := make([][]JSONTile, infra.GridSize)
		for y := 0; y < infra.GridSize; y++ {
			row := make([]JSONTile, infra.GridSize)
			for x := 0; x < infra.GridSize; x++ {
				pos := infra.Position{X: x, Y: y}
				tile := infra.GetTile(m, pos)
				locked := !infra.IsRegionUnlockedAtPos(m, pos)

				if hero, ok := gridLookup[pos]; ok {
					heroChar := []rune(hero.GetName())[0]
					row[x] = JSONTile{
						Type:           "hero",
						Name:           string(heroChar),
						UnderlyingType: infra.TileTypeName[tile.Type],
						LootValue:      tile.LootValue,
						Looted:         tile.LootValue == 0,
						Locked:         locked,
					}
				} else {
					row[x] = JSONTile{
						Type:      infra.TileTypeName[tile.Type],
						LootValue: tile.LootValue,
						Looted:    tile.LootValue == 0,
						Locked:    locked,
					}
				}
			}
			board[y] = row
		}
		layers[li] = board
	}

	// Build hero stats
	var heroes []HeroStats
	for _, hero := range serv.heroes {
		heroes = append(heroes, HeroStats{
			Name:   hero.GetName(),
			Energy: hero.GetEnergy(),
			Loot:   hero.GetLootAmount(),
		})
	}

	// Determine current layer index (index of serv.mall within env.Layers)
	currentLayer := 0
	for i, m := range serv.env.Layers {
		if m == serv.mall {
			currentLayer = i
			break
		}
	}

	GameIteration := GameIteration{
		Iteration:      iteration,
		Game:           game,
		Round:          round,
		Turn:           round,
		LayerIndex:     currentLayer,
		LayerCount:     layerCount,
		Layers:         layers,
		Heroes:         heroes,
		TurnsRemaining: serv.roundsRemaining,
		TimerActive:    serv.timerActive,
	}

	output, err := json.Marshal(GameIteration)
	if err != nil {
		return err
	}

	output = append(output, '\n')
	_, err = serv.conn.Write(output)
	return err
}
