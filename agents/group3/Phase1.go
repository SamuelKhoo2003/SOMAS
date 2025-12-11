package group3

func (bca *Group3Agent) NominatePlayers(options []string) []string {
	nominated := []string{}
	// Always include yourself first if present
	for i, candidate := range options {
		if candidate == bca.Name {
			nominated = append(nominated, candidate)
			options = append(options[:i], options[i+1:]...)
			break // only add self once
		}
	}
	// Order the rest based on friendliness
	nominated = append(nominated, bca.GetAllAgentsSortedByFriendliness(options)...)
	return nominated
}
