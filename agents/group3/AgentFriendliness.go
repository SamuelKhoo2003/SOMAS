package group3

import "sort"

func (g3a *Group3Agent) IsAgentFriendly(agentName string) (bool, float64) {
	outlook, exists := g3a.Outlook[agentName]
	if !exists {
		return false, 0.0
	}
	return outlook >= g3a.Params.FriendlinessThreshold, outlook
}

// Get a list of the names of all the friendly agents
func (g3a *Group3Agent) GetFriendlyAgents() []string {
	friendlyAgents := []string{}
	for agentName := range g3a.Outlook {
		if isFriendly, _ := g3a.IsAgentFriendly(agentName); isFriendly {
			friendlyAgents = append(friendlyAgents, agentName)
		}
	}
	return friendlyAgents
}

func (g3a *Group3Agent) GetAllAgentsSortedByFriendliness(candidates []string) []string {
	sorted := append([]string(nil), candidates...)
	sort.Slice(sorted, func(i, j int) bool {
		_, oi := g3a.IsAgentFriendly(sorted[i])
		_, oj := g3a.IsAgentFriendly(sorted[j])
		return oi > oj
	})
	return sorted
}

// Gets Friendly Agent Playing / All Agents Playing
func (g3a *Group3Agent) GetNumberOfFriendlyAgents() int {
	friendlyCount := 0
	for _, agentName := range g3a.ChairResults {
		if isFriendly, _ := g3a.IsAgentFriendly(agentName); isFriendly {
			friendlyCount++
		}
	}
	return friendlyCount
}
