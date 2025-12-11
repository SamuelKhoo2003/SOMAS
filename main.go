package main

import (
	"flag"
	"fmt"

	"github.com/jfgavin/SOMAS-CW-2025/infra"
	gameServer "github.com/jfgavin/SOMAS-CW-2025/server"
)

// "go run ."
func main() {
	iterations := flag.Int("iterations", 1, "Number of iterations to run")
	gamesPerIteration := flag.Int("games", 1, "Games per iteration")
	showLoot := flag.Bool("show-loot", false, "Show agent loot balances and exit")
	listAgents := flag.Bool("agents.list", false, "List all agents and their loot balances")
	resetLoot := flag.Int("agents.reset-loot", -1, "Reset all agent loot to this value and exit")
	entryCost := flag.Int("entry-cost", infra.DefaultEntryCost, "Loot entry cost to join a match")
	initialLoot := flag.Int("initial-loot", infra.DefaultInitialLoot, "Initial loot each agent starts with")
	resetStorage := flag.Bool("reset-storage", false, "Clear the saved storage before starting the game")
	flag.Parse()

	// management-only flags skip the live simulation
	runGame := !(*showLoot || *listAgents || *resetLoot >= 0 || *resetStorage)
	connectSocket := runGame

	serv := gameServer.MakeGameServerWithSocket(*iterations, *gamesPerIteration, connectSocket, *entryCost, *initialLoot, *resetStorage)

	if *resetLoot >= 0 {
		serv.ResetAllLoot(*resetLoot)
	}

	if *listAgents || *showLoot {
		fmt.Println("Agent balances:")
		for _, bal := range serv.ListAgentBalances() {
			fmt.Printf("- %s: loot=%d energy=%d\n", bal.Name, bal.Loot, bal.Energy)
		}
		if *showLoot || *listAgents {
			return
		}
	}

	if !runGame {
		return
	}

	// toggle verbose logging of messaging stats
	serv.ReportMessagingDiagnostics()
	// begin simulator
	serv.Start()
}
