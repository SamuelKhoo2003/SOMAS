package group3

import (
	"fmt"
	"math/rand"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
)

var VOTING_RULES = [][]int{
	{1, 0, 2}, // ranked_choice > simple_majority > dictatorship
	{0, 1, 2}, // simple_majority > ranked_choice > dictatorship
	{2, 0, 1}, // dictatorship > simple_majority > ranked_choice
}

var LOOT_DISTRIBUTION = [][]int{
	{0, 2, 1}, // evenly_split > proportional_to_contribution > keep_own_loot
	{2, 1, 0}, // proportional_to_contribution > keep_own_loot > evenly_split
	{1, 2, 0}, // keep_own_loot > proportional_to_contribution > evenly_split
	{1},       // if dictator: keep_own_loot
}

var PENALTY = [][]int{
	{0, 2, 1}, // skip_next_vote > lose_10percent_loot > three_strikes_ban
	{1, 2, 0}, // three_strikes_ban > lose_10percent_loot > skip_next_vote
	{0, 1, 2}, // skip_next_vote > three_strikes_ban > lose_10percent_loot
	{2},       // if dictator: lose_10percent_loot
}

func (bca *Group3Agent) getVotingIndex(voteType string) int {
	friendlyAgents := bca.GetNumberOfFriendlyAgents()

	// If I'm dictator, I can pick the best choice
	if (voteType == "loot_distribution" || voteType == "penalty") && bca.Role == agents.DictatorRole {
		return 3
	}

	if friendlyAgents >= 3 {
		return 2
	} else if friendlyAgents == 0 {
		return 0
	} else {
		return 1
	}
}

func (bca *Group3Agent) DecideRulesMajority(voteType string, options []string) int {
	// voteType: "", "loot_distribution", "penalty"
	// Default: random choice among options
	switch voteType {
	case "loot_distribution":
		return LOOT_DISTRIBUTION[bca.getVotingIndex(voteType)][0]
	case "penalty":
		return PENALTY[bca.getVotingIndex(voteType)][0]
	default:
		// randomly pick an option
		return rand.Intn(len(options))
	}
}
func (bca *Group3Agent) DecideRulesRanked(voteType string, voteoptions []string) []int {
	// voteType: "loot_distribution", "penalty" "voting_rules_borda"
	// Default: random ranking for 3 voting rules
	switch voteType {
	case "loot_distribution":
		return LOOT_DISTRIBUTION[bca.getVotingIndex(voteType)]
	case "penalty":
		return PENALTY[bca.getVotingIndex(voteType)]
	case "voting_rules_borda":
		return VOTING_RULES[bca.getVotingIndex(voteType)]
	default:
		ranking := []int{0, 1, 2}
		rand.Shuffle(len(ranking), func(i, j int) {
			ranking[i], ranking[j] = ranking[j], ranking[i]
		})
		return ranking
	}
}
func (bca *Group3Agent) ResolveDictatorTie(tiedCandidates []string) string {
	return bca.NominatePlayers(tiedCandidates)[0]
}

// Helper Function to resolve ties by Team Leader, tied options are indicated by their indices
func (bca *Group3Agent) ResolveTie(voteType string, tiedOptions []int) int {
	// voteType: "voting_rules_borda", "loot_distribution", "penalty"
	var prefOrder []int

	switch voteType {
	case "loot_distribution":
		prefOrder = LOOT_DISTRIBUTION[bca.getVotingIndex(voteType)]
	case "penalty":
		prefOrder = PENALTY[bca.getVotingIndex(voteType)]
	case "voting_rules_borda":
		prefOrder = VOTING_RULES[bca.getVotingIndex(voteType)]
	default:
		// fallback to random if unknown vote type
		return tiedOptions[rand.Intn(len(tiedOptions))]
	}

	// Return the tied option that comes first in your preference order
	for _, pref := range prefOrder {
		for _, tie := range tiedOptions {
			if tie == pref {
				return tie
			}
		}
	}

	// fallback just in case
	return tiedOptions[0]
}

func (bca *Group3Agent) DecideDictatorWinner(voteType string, options []string) int {
	// In a dictatorship, only the dictator (controller leader or "Dictator") decides.
	// voteType: "loot_distribution", "penalty"
	// Default: random choice among options
	switch voteType {
	case "loot_distribution":
		return LOOT_DISTRIBUTION[3][0]
	case "penalty":
		return PENALTY[3][0]
	default:
		winner := rand.Intn(len(options))
		fmt.Printf("Dictator %s: Chose option %d (%s)\n", bca.Name, winner, options[winner])
		return winner
	}
}
func (bca *Group3Agent) RankDictatorCandidates(candidates []string) []int {
	ranking := []int{}
	candidateMap := make(map[string]int)
	for i, candidate := range candidates {
		candidateMap[candidate] = i
	}

	nameRanking := bca.NominatePlayers(candidates)
	for _, name := range nameRanking {
		ranking = append(ranking, candidateMap[name])
	}

	return ranking
}
