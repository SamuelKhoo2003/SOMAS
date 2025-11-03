package gameServer

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/server"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type GameServer struct {
	// embed functionality from package...
	// ...and tell BaseServer we're using IGameController
	*server.BaseServer[infra.IGameController]

	gridWidth, gridHeight int
	grid                  map[infra.Position]infra.IGameController
}

// RunTurn implementation - Move, show grid, and then Message
func (serv *GameServer) RunTurn(i, j int) {
	fmt.Printf("\n====================[ ITERATION %d, TURN %d ]====================\n", i, j)
	serv.SetRandomMovementDirections()
	serv.RunMovementTurn()
	fmt.Println("===GRID===:")
	serv.PrintGrid()
	fmt.Println("===MESSAGING===:")
	serv.RunMessagingTurn()
}

// just implement GameRunner
func (serv *GameServer) RunStartOfIteration(int) {
	fmt.Print("\n====================[ ITERATION BEGINNING ]====================\n")
	serv.SetRandomActions()
	for _, gc := range serv.GetAgentMap() {
		gc.ResetEnergy()
	}
	serv.PrintAgentStats()
}

// just implement GameRunner
func (serv *GameServer) RunEndOfIteration(int) {
	fmt.Print("\n====================[ ITERATION OVER ]====================\n")
	serv.PrintAgentStats()
}

func (serv *GameServer) SetRandomMovementDirections() {
	movements := []infra.Direction{infra.North, infra.South, infra.West, infra.East}
	for _, gc := range serv.GetAgentMap() {
		// set random movement direction for this controller
		index := rand.Intn(len(movements))
		gc.SetMovementDir(movements[index])

		// delete this direction from the list, so it cannot be re-assigned this turn
		movements[index] = movements[len(movements)-1]
		movements = movements[:len(movements)-1]
	}
}

func (serv *GameServer) SetRandomActions() {
	actions := []infra.Action{infra.ExploreMall, infra.UseEscalator, infra.Warp, infra.ActivateTimer}
	for _, gc := range serv.GetAgentMap() {
		// set random movement direction for this controller
		index := rand.Intn(len(actions))
		gc.SetAction(actions[index])

		// delete this direction from the list, so it cannot be re-assigned this turn
		actions[index] = actions[len(actions)-1]
		actions = actions[:len(actions)-1]
	}
}

// make all agents move
func (serv *GameServer) RunMovementTurn() {
	for _, gc := range serv.GetAgentMap() {
		gc.DoMovement()
	}
}

// make all agents message
func (serv *GameServer) RunMessagingTurn() {
	for _, gc := range serv.GetAgentMap() {
		gc.DoMessaging()
	}
}

// output current grid of agents
func (serv *GameServer) PrintGrid() {
	fmt.Println("Current Grid State:")

	// Build a quick lookup from reported positions
	gridLookup := make(map[infra.Position]infra.IGameController)
	for _, gc := range serv.GetAgentMap() {
		gridLookup[gc.GetPos()] = gc
	}

	for y := 0; y < serv.gridHeight; y++ {
		for x := 0; x < serv.gridWidth; x++ {
			pos := infra.Position{X: x, Y: y}
			if gc, ok := gridLookup[pos]; ok {
				fmt.Printf("%c ", gc.GetName()[0])
			} else {
				fmt.Print(". ")
			}
		}
		fmt.Println()
	}
	fmt.Println()
}

func (serv *GameServer) PrintAgentStats() {
	for _, gc := range serv.GetAgentMap() {
		fmt.Printf("[%s]\t\tDirection: %s\t\tAction: %s\t\tEnergy=(%d/%d)\n", gc.GetName(), infra.MovementName[gc.GetMovementDir()], infra.ActionName[gc.GetAction()], gc.GetEnergy(), infra.StartingEnergy)
	}
}

// override start
func (serv *GameServer) Start() {
	// steal method from package...
	serv.BaseServer.Start()

	// ...and add some more functionality for after the game
	fmt.Println("Game Over!")
}

// constructor for GameServer
func MakeGameServer(iterations, turns int) *GameServer {
	// embed BaseServer: maxTimeout = 10ms, maxThreads = 100
	serv := &GameServer{
		BaseServer: server.CreateBaseServer[infra.IGameController](iterations, turns, 10*time.Millisecond, 100),
		gridWidth:  infra.StartingGridWidth,
		gridHeight: infra.StartingGridHeight,
		grid:       make(map[infra.Position]infra.IGameController),
	}
	// set GameRunner to bind RunTurn to BaseServer
	serv.SetGameRunner(serv)

	names := [4]string{"Dwarf", "Elf", "Troll", "Orc"}
	for i := 0; i < infra.NumControllers; i++ {
		pos := infra.Position{
			X: rand.Intn(serv.gridWidth),
			Y: rand.Intn(serv.gridHeight),
		}

		var gc infra.IGameController = agents.GetUserGameController(serv, pos, names[i])

		serv.grid[pos] = gc
		serv.AddAgent(gc)
	}

	return serv
}
