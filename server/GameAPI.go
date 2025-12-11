package gameServer

import (
	"encoding/json"
	"fmt"

	heroPkg "github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// JSONTile represents a single tile for output
type JSONTile struct {
	Type           string `json:"type"`
	Name           string `json:"name,omitempty"`
	UnderlyingType string `json:"underlyingType,omitempty"` // Underlying tile type when hero is present
	LootValue      int    `json:"lootValue,omitempty"`
	Looted         bool   `json:"looted,omitempty"`
	TimeUsed       bool   `json:"timeUsed,omitempty"`
	SearchUnlocked bool   `json:"searchUnlocked,omitempty"`
	Locked         bool   `json:"locked"`

	// Escalator metadata (optional)
	EscalatorDir int `json:"escalatorDir,omitempty"` // 1 = up, -1 = down
}

// HeroStats for output
type HeroStats struct {
	Name   string `json:"name"`
	Agent  string `json:"agent"`
	Energy int    `json:"energy"`
	Loot   int    `json:"loot"`
	Layer  int    `json:"layer"`
}

// GameIteration represents a single frame/output
type GameIteration struct {
	Iteration      int            `json:"iteration"`
	Game           int            `json:"game"`
	Round          int            `json:"round"`
	Turn           int            `json:"turn"` // backwards compatibility with the viewer
	VoteRule       string         `json:"voteRule"`
	LootRule       string         `json:"lootRule"`
	PenaltyRule    string         `json:"penaltyRule"`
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

	for li, m := range serv.env.Layers {
		// Build quick lookup of heroes for this layer only
		gridLookup := make(map[infra.Position]heroPkg.IHero)
		for _, h := range serv.heroes {
			if !h.HasExited() && h.GetLayer() == li {
				gridLookup[h.GetPos()] = h
			}
		}

		board := make([][]JSONTile, infra.GridSize)
		for y := 0; y < infra.GridSize; y++ {
			row := make([]JSONTile, infra.GridSize)
			for x := 0; x < infra.GridSize; x++ {
				pos := infra.Position{X: x, Y: y}
				tile := m.GetTile(pos)
				locked := !tile.ParentRegion.Unlocked
				lootedShop := tile.Type == infra.LootShopTile && tile.LootValue == 0
				timeUsed := tile.Type == infra.TimeTile && tile.LootValue == 0
				searchUnlocked := tile.Type == infra.SearchTile && tile.SearchLink != nil && tile.SearchLink.Unlocked

				if hero, ok := gridLookup[pos]; ok {
					heroChar := []rune(hero.GetName())[0]
					row[x] = JSONTile{
						Type:           "hero",
						Name:           string(heroChar),
						UnderlyingType: infra.TileTypeName[tile.Type],
						LootValue:      tile.LootValue,
						Looted:         lootedShop,
						TimeUsed:       timeUsed,
						SearchUnlocked: searchUnlocked,
						Locked:         locked,
					}
				} else {
					jt := JSONTile{
						Type:           infra.TileTypeName[tile.Type],
						LootValue:      tile.LootValue,
						Looted:         lootedShop,
						TimeUsed:       timeUsed,
						SearchUnlocked: searchUnlocked,
						Locked:         locked,
					}

					// If this is an escalator, include direction and destination for viewer
					if tile.Type == infra.EscalatorTile {
						destTile := tile.EscalatorLink
						destLayer := destTile.Layer
						// Set direction based on destination layer
						switch {
						case destLayer > li:
							jt.EscalatorDir = 1
						case destLayer < li:
							jt.EscalatorDir = -1
						default:
							jt.EscalatorDir = 0
						}

						jt.Locked = !tile.ParentRegion.Unlocked
					}
					row[x] = jt
				}
			}
			board[y] = row
		}
		layers[li] = board
	}

	// Build hero stats

	var heroes []HeroStats
	for _, agent := range serv.GetPlayingAgentsMap() {
		hero := agent.GetAssignedHero()
		heroes = append(heroes, HeroStats{
			Name:   hero.GetName(),
			Agent:  agent.GetName(),
			Energy: hero.GetEnergy(),
			Loot:   hero.GetLootAmount(),
			Layer:  hero.GetLayer(),
		})
	}

	// Determine current layer index (index of serv.mall within env.Layers)
	currentLayer := 0
	for i, m := range serv.env.Layers {
		if m == serv.startMall {
			currentLayer = i
			break
		}
	}

	// Get rules
	var voteRule, lootRule, penaltyRule string
	for _, agent := range serv.GetPlayingAgentsMap() {
		voteRule = agent.GetVotingRules()
		lootRule = agent.GetLootRule()
		penaltyRule = agent.GetPenaltyRules()
		break // all agents have the same rules
	}

	GameIteration := GameIteration{
		Iteration:      iteration,
		Game:           game,
		Round:          round,
		Turn:           round,
		VoteRule:       voteRule,
		LootRule:       lootRule,
		PenaltyRule:    penaltyRule,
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
