package gameServer

import (
	"encoding/json"
	"fmt"

	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// JSONTile represents a single tile for output
type JSONTile struct {
	Type      string `json:"type"`
	Name      string `json:"name,omitempty"`
	TileType  string `json:"tileType,omitempty"` // Underlying tile type when hero is present
	LootValue int    `json:"lootValue,omitempty"`
	Looted    bool   `json:"looted,omitempty"`
}

// HeroStats for output
type HeroStats struct {
	Name   string `json:"name"`
	Energy int    `json:"energy"`
	Loot   int    `json:"loot"`
}

// GameIteration represents a single frame/output
type GameIteration struct {
	Iteration int          `json:"iteration"`
	Turn      int          `json:"turn"`
	Board     [][]JSONTile `json:"board"`
	Heroes    []HeroStats  `json:"heroes"`
}

// StreamGameIteration outputs the current game state as JSON
func StreamGameIteration(serv *GameServer, iteration, turn int) error {
	// Check socket
	if serv.conn == nil {
		return fmt.Errorf("no active socket connection")
	}

	// Build tile grid
	gridLookup := make(map[infra.Position]hero.IHero)
	for _, hero := range serv.heroes {
		if !hero.HasExited() {
			gridLookup[hero.GetPos()] = hero
		}
	}

	board := make([][]JSONTile, serv.GridHeight())
	for y := 0; y < serv.GridHeight(); y++ {
		row := make([]JSONTile, serv.GridWidth())
		for x := 0; x < serv.GridWidth(); x++ {
			pos := infra.Position{X: x, Y: y}

			// Always get the underlying tile information
			var tileType string
			var lootValue int
			var looted bool

			if !serv.Environment().IsRegionUnlockedAt(pos) {
				tileType = "locked"
			} else {
				tile := serv.Environment().GetTile(pos)
				switch tile.Type {
				case infra.ExitTile:
					tileType = "exit"
				case infra.SearchTile:
					tileType = "search"
				case infra.LootShopTile:
					looted = serv.Environment().IsShopLooted(pos)
					lootValue = serv.Environment().GetShopLoot(pos)
					if looted {
						tileType = "looted_shop"
					} else {
						tileType = "shop"
					}
				default:
					tileType = "empty"
				}
			}

			// Check if hero is at this position
			if hero, ok := gridLookup[pos]; ok {
				heroChar := []rune(hero.GetName())[0]
				row[x] = JSONTile{
					Type:      "hero",
					Name:      string(heroChar),
					TileType:  tileType,
					LootValue: lootValue,
					Looted:    looted,
				}
			} else {
				row[x] = JSONTile{
					Type:      tileType,
					LootValue: lootValue,
					Looted:    looted,
				}
			}
		}
		board[y] = row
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

	GameIteration := GameIteration{
		Iteration: iteration,
		Turn:      turn,
		Board:     board,
		Heroes:    heroes,
	}

	output, err := json.Marshal(GameIteration)
	if err != nil {
		return err
	}

	output = append(output, '\n')
	_, err = serv.conn.Write(output)
	return err
}
