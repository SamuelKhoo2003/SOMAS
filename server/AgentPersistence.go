package gameServer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jfgavin/SOMAS-CW-2025/agents"
)

const agentStorageFilePath = "AgentStorage.json"

// This saves all agents to persistent storage
func (serv *GameServer) SaveAllAgents() {
	agentMap := serv.GetAgentMap()

	// flatten the map to a slice (we don't want the IDs)
	var agentSlice []agents.IGameAgent
	for _, agent := range agentMap {
		agent.SetSelf(nil)
		agentSlice = append(agentSlice, agent)
	}

	data, err := json.MarshalIndent(agentSlice, "", "  ")
	if err != nil {
		fmt.Println("Persistent Storage: Failed to format agents:", err)
		return
	}
	err = os.WriteFile(agentStorageFilePath, data, 0644)
	if err != nil {
		fmt.Println("Persistent Storage: Failed to write agents to file:", err)
		return
	}
}

// This loads all agents from persistent storage
// It is written in place in agentMap
func (serv *GameServer) LoadAllAgents(resetStorage bool) {
	agentMap := serv.GetAgentMap()
	if resetStorage {
		err := os.Remove(agentStorageFilePath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Println("Failed clear the persistant storage", err)
		}
		return
	}

	fileData, err := os.ReadFile(agentStorageFilePath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Println("Failed clear the persistant storage", err)
		}
		return
	}

	nameToAgentMap := GetNameToAgentMap(agentMap)

	var items []json.RawMessage
	if err := json.Unmarshal(fileData, &items); err != nil {
		return
	}

	for _, item := range items {
		var typeProbe struct {
			Name string
		}
		if err := json.Unmarshal(item, &typeProbe); err != nil {
			continue
		}

		emptyAgent, exists := nameToAgentMap[typeProbe.Name]
		if !exists || emptyAgent == nil {
			fmt.Println("Persistent Storage: Failed to find agent with name: ", typeProbe.Name)
			continue
		}

		if err := json.Unmarshal(item, emptyAgent); err != nil {
			fmt.Println("Persistent Storage: Failed to unmarshal agent with name: ", typeProbe.Name, err)
			continue
		}
	}
}

func GetNameToAgentMap(agentMap map[uuid.UUID]agents.IGameAgent) map[string]agents.IGameAgent {
	nameToAgentMap := make(map[string]agents.IGameAgent)
	for _, agent := range agentMap {
		nameToAgentMap[agent.GetName()] = agent
	}
	return nameToAgentMap
}
