package main

import gameServer "github.com/jfgavin/SOMAS-CW-2025/server"

// "go run ."
func main() {
	// create server from constructor
	serv := gameServer.MakeGameServer(1, 1) // 2 iterations, 1 game per iteration
	// toggle verbose logging of messaging stats
	serv.ReportMessagingDiagnostics()
	// begin simulator
	serv.Start()
}
