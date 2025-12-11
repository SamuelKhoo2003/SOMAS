package group1

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

// Group1Agent is an advanced agent with multiple tunable parameters.
//
// Selfishness in [0,1]:
//
//	0.0 = fully fair / cooperative
//	0.5 = mixed
//	1.0 = maximally self-serving.
//
// ExplorationBias in [0,1]:
//
//	0.0 = rarely prioritise new tiles
//	1.0 = strongly prioritise exploring unseen tiles.
//
// TimeAltruism in [0,1]:
//
//	0.0 = very cautious about using time tiles
//	1.0 = happy to use time tiles even with low energy.
//
// ExitGreediness in [0,1]:
//
//	0.0 = will stay longer in the mall with loot
//	1.0 = rushes to exits once any loot is acquired.
//
// RiskAversion in [0,1]:
//
//	0.0 = rarely veto winning actions
//	1.0 = very strict about rejecting "bad" moves for our hero.
type Group1Agent struct {
	*agents.BaseGameAgent

	PrevRole    agents.Role `json:"-"`
	Selfishness float64     `json:"-"`

	ExplorationBias   float64 `json:"-"`
	TimeAltruism      float64 `json:"-"`
	ExitGreediness    float64 `json:"-"`
	RiskAversion      float64 `json:"-"`
	Phase1ExploreProb float64 `json:"-"`

	// --- Trust System ---
	TrustScores map[string]float64             `json:"-"` // trust scores for other agents
	PastGoals   map[hero.HeroType][][]HeroGoal `json:"-"` // past inferred goals for our heroes

	// --- Mall navigation memory (local to this agent) ---
	KnownShops map[*infra.Tile]*infra.Tile `json:"-"` // shops we have seen (with their last known loot)
	KnownExits map[*infra.Tile]*infra.Tile `json:"-"` // exits we have seen
	Visited    map[*infra.Tile]bool        `json:"-"` // tiles we've stepped on

	// --- Phase 3 transient cache: actions per goal per hero ---
	ActionsByGoal map[hero.HeroType]map[HeroGoal][]ActionScore `json:"-"`

	// --- Phase 2 agent names ---
	PlayingAgentNames []string `json:"-"`

	// Round counter (per game)
	RoundCounter int `json:"-"`
}

// Reset per-game counters
func (ga *Group1Agent) StartOfIteration() {
	ga.RoundCounter = 0
	ga.BaseGameAgent.StartOfIteration()
}

// High-level goal for a hero in Phase 3.
type HeroGoal int

const (
	GoalExplore HeroGoal = iota
	GoalGetLoot
	GoalEscape
	GoalAddTime
)

func (g HeroGoal) String() string {
	switch g {
	case GoalExplore:
		return "EXPLORE"
	case GoalGetLoot:
		return "GET_LOOT"
	case GoalEscape:
		return "ESCAPE"
	case GoalAddTime:
		return "ADD_TIME"
	default:
		return "UNKNOWN"
	}
}

// GoalScore holds a scored goal option for a hero.
type GoalScore struct {
	Goal   HeroGoal
	Target *infra.Tile
	Score  float64
}

// ActionScore ranks a possible action for a given hero.
type ActionScore struct {
	HeroType hero.HeroType
	Action   infra.Action
	Score    float64
}

// ---------- Role tracking (used for fairness / power rotation) ----------

func (ga *Group1Agent) SetRole(role agents.Role) {
	ga.PrevRole = ga.Role
	ga.BaseGameAgent.SetRole(role)
}

// ---------- helper functions for Phase 1 NominatePlayers and Phase 2 RankCandidates ----------

func deleteMyselfFromList(names []string, myself string) []string {
	result := make([]string, 0, len(names))
	for _, name := range names {
		if name != myself {
			result = append(result, name)
		}
	}
	return result
}

func containsString(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

// Rank candidates by trust, in descending order, not including myself
func rankCandidatesByTrust(candidates []string, ga *Group1Agent) []string {
	sortedNames := make([]string, len(candidates))
	copy(sortedNames, candidates)

	sort.Slice(sortedNames, func(i, j int) bool {
		return ga.TrustScores[sortedNames[i]] > ga.TrustScores[sortedNames[j]]
	})
	return sortedNames
}

// Add myself into the ranked candidates based on selfishness and average trust over top (nominationCount) candidates
func addMyselfToRankCandidates(sortedNames []string, ga *Group1Agent, nominationCount int) []string {
	// Compute our own score based on average trust of top (nominationCount) agents and selfishness
	// So if we are not selfish and trust others highly, we rank ourselves lower
	avgTrust := 0.0
	for i := 0; i < nominationCount && i < len(sortedNames); i++ {
		avgTrust += ga.TrustScores[sortedNames[i]]
	}
	avgTrust /= float64(nominationCount)
	selfScore := ga.Selfishness + (1.0-ga.Selfishness)*(1.0-avgTrust)

	// Insert ourselves accordingly into the ranking
	inserted := false
	for i, name := range sortedNames {
		if selfScore < ga.TrustScores[name] {
			sortedNames = append(sortedNames[:i], append([]string{ga.Name}, sortedNames[i:]...)...)
			inserted = true
			break
		}
	}
	if !inserted {
		sortedNames = append(sortedNames, ga.Name)
	}
	return sortedNames
}

// ---------- Phase 1: team formation ----------

func (ga *Group1Agent) NominatePlayers(options []string) []string {

	if len(options) == 0 {
		return options
	}

	nominationCount := 4
	if nominationCount > len(options) {
		nominationCount = len(options)
	}

	// Rank candidates by trust, including myself using selfishness
	optionsWithoutMyself := deleteMyselfFromList(options, ga.Name)
	sortedNames := rankCandidatesByTrust(optionsWithoutMyself, ga)
	sortedNames = addMyselfToRankCandidates(sortedNames, ga, nominationCount)

	// Select nominees
	nominated := make([]string, 0, nominationCount)

	for i := 0; i < nominationCount; i++ {
		if len(sortedNames) == 0 {
			break
		}
		if rand.Float64() < ga.Phase1ExploreProb {
			// With probability of Phase1ExploreProb: pit a random agent from the available options
			chosenIndex := rand.Intn(len(sortedNames))
			nominated = append(nominated, sortedNames[chosenIndex])
			sortedNames = append(sortedNames[:chosenIndex], sortedNames[chosenIndex+1:]...)
		} else {
			// Otherwise, pick the top-ranked (by trust) agent
			nominated = append(nominated, sortedNames[0])
			sortedNames = sortedNames[1:]
		}
	}

	return nominated
}

// ---------- Phase 2: rule choices based on selfishness ----------

func (ga *Group1Agent) SoftmaxRanked(scores map[string]float64, options []string, temperature float64) []int {
	type Item struct {
		Index  int
		Weight float64
	}

	pool := make([]Item, 0, len(options))

	maxScore := -math.MaxFloat64
	for _, v := range scores {
		if v > maxScore {
			maxScore = v
		}
	}

	for i, key := range options {
		score, ok := scores[key]
		if !ok {
			continue
		}
		weight := math.Exp((score - maxScore) / temperature)
		pool = append(pool, Item{Index: i, Weight: weight})
	}

	rankedIndices := make([]int, 0, len(pool))

	for len(pool) > 0 {
		sumExp := 0.0
		for _, item := range pool {
			sumExp += item.Weight
		}
		r := rand.Float64() * sumExp
		currentSum := 0.0
		selectedIndex := -1

		for i, item := range pool {
			currentSum += item.Weight
			if r <= currentSum {
				selectedIndex = i
				rankedIndices = append(rankedIndices, item.Index)
				break
			}
		}

		if selectedIndex == -1 {
			selectedIndex = len(pool) - 1
			rankedIndices = append(rankedIndices, pool[selectedIndex].Index)
		}

		pool[selectedIndex] = pool[len(pool)-1]
		pool = pool[:len(pool)-1]
	}

	return rankedIndices
}

func (ga *Group1Agent) VotingRuleScores() map[string]float64 {
	// U_dict = S+T^2 - 0.5* lambda/energy_left
	// U_simple_majority = T(1-S) - 2*lambda/energy_left
	// U_ranked_choice = 1-T - 3*lambda/energy_left

	// Apply 3 equations individually to each agent
	// Combination rule:
	// For dictatorship: take min
	// For others: take avg

	// Use softmax to combine

	U_dictatorship := make(map[string]float64)
	U_simple_majority := make(map[string]float64)
	U_ranked_choice := make(map[string]float64)

	lambda := 0.1 // penalty factor

	for _, agentName := range ga.PlayingAgentNames {
		T := ga.TrustScores[agentName]
		S := ga.Selfishness
		energyLeft := float64(ga.GetAssignedHero().GetEnergy())

		if energyLeft <= 0 {
			energyLeft = 1.0
		}

		U_dictatorship[agentName] = S + T*T - 0.5*lambda/energyLeft
		U_simple_majority[agentName] = T*(1-S) - 2.0*lambda/energyLeft
		U_ranked_choice[agentName] = 1.0 - T - 3.0*lambda/energyLeft
	}

	// Combine utilities
	final_U_dictatorship := math.MaxFloat64
	for _, u := range U_dictatorship {
		if u < final_U_dictatorship {
			final_U_dictatorship = u
		}
	}

	final_U_simple_majority := 0.0
	for _, u := range U_simple_majority {
		final_U_simple_majority += u
	}
	final_U_simple_majority /= float64(len(U_simple_majority))

	final_U_ranked_choice := 0.0
	for _, u := range U_ranked_choice {
		final_U_ranked_choice += u
	}
	final_U_ranked_choice /= float64(len(U_ranked_choice))

	fmt.Println("Voting rule scores:")
	fmt.Printf("- Dictatorship: %.4f\n", final_U_dictatorship)
	fmt.Printf("- Simple Majority: %.4f\n", final_U_simple_majority)
	fmt.Printf("- Ranked Choice: %.4f\n", final_U_ranked_choice)

	// Softmax selection
	return map[string]float64{
		"dictatorship":    final_U_dictatorship,
		"simple_majority": final_U_simple_majority,
		"ranked_choice":   final_U_ranked_choice,
	}
}

func (ga *Group1Agent) averageTrust() float64 {
	// If we don't know who is playing, fallback
	if len(ga.PlayingAgentNames) == 0 {
		fmt.Printf("[Group1][%s] averageTrust: no PlayingAgentNames set -> return 0\n", ga.Name)
		return 0
	}

	sum := 0.0
	count := 0

	fmt.Printf("[Group1][%s] averageTrust: computing over controllers=%v\n",
		ga.Name, ga.PlayingAgentNames)

	// Loop over all 4 controllers
	for _, name := range ga.PlayingAgentNames {

		if count >= 3 {
			fmt.Printf("[Group1][%s] averageTrust: reached max count=3, stopping\n", ga.Name)
			break
		}

		// skip ourselves
		if name == ga.Name {
			fmt.Printf("[Group1][%s] skipping self (%s)\n", ga.Name, name)
			continue
		}

		// get trust value if exists
		score, ok := ga.TrustScores[name]
		if !ok {
			fmt.Printf("[Group1][%s] WARNING: no trust score for %s, skipping\n",
				ga.Name, name)
			continue
		}

		sum += score
		count++

		fmt.Printf("[Group1][%s] include %s -> trust=%.3f\n",
			ga.Name, name, score)
	}

	// no valid trust entries?
	if count == 0 {
		fmt.Printf("[Group1][%s] averageTrust: no valid trust scores -> return 0\n", ga.Name)
		return 0
	}

	avg := sum / float64(count)

	fmt.Printf("[Group1][%s] averageTrust: sum=%.3f count=%d -> avg=%.3f\n",
		ga.Name, sum, count, avg)

	return avg
}
func (ga *Group1Agent) LootRuleScores(options []string) map[string]float64 {

	S := ga.Selfishness
	T := ga.averageTrust()

	scores := map[string]float64{}

	for _, opt := range options {
		switch opt {
		case "keep_own_loot":
			scores[opt] = S

		case "evenly_split":
			scores[opt] = T * (1 - S)

		case "proportional_to_contribution":
			scores[opt] = (1 - S) * (1 - T)

		default:
			scores[opt] = 0.0
		}
	}

	fmt.Printf("[Group1][%s] LootRuleScores: S=%.3f T=%.3f\n", ga.Name, S, T)
	for _, opt := range options {
		fmt.Printf("   [Group1][%s] loot option=%s -> score=%.4f\n",
			ga.Name, opt, scores[opt])
	}

	return scores
}
func (ga *Group1Agent) PenaltyRuleScores(options []string) map[string]float64 {

	S := ga.Selfishness
	T := ga.averageTrust()

	scores := map[string]float64{}

	for _, opt := range options {

		switch opt {
		case "skip_next_vote":
			scores[opt] = T * (1 - S)

		case "three_strikes_ban":
			scores[opt] = (1 - T) * (1 - S)

		case "lose_10percent_loot":
			scores[opt] = S

		default:
			scores[opt] = 0.0
		}
	}

	fmt.Printf("[Group1][%s] PenaltyRuleScores: S=%.3f T=%.3f\n", ga.Name, S, T)
	for _, opt := range options {
		fmt.Printf("   [Group1][%s] penalty option=%s -> score=%.4f\n",
			ga.Name, opt, scores[opt])
	}

	return scores
}

// override DecideRulesMajority to implement our custom voting rule decision
func (ga *Group1Agent) DecideRulesMajority(voteType string, options []string) int {
	switch voteType {
	case "voting_rules":
		scores := ga.VotingRuleScores()
		rankedResult := ga.SoftmaxRanked(scores, options, 1.0)
		return rankedResult[0]

	case "loot_distribution":
		scores := ga.LootRuleScores(options)
		ranked := ga.SoftmaxRanked(scores, options, 1.0)
		return ranked[0]

	case "penalty":
		scores := ga.PenaltyRuleScores(options)
		ranked := ga.SoftmaxRanked(scores, options, 1.0)
		return ranked[0]
	default:
		// Fallback to random choice
		return rand.Intn(len(options))
	}
}

// override DecideRulesRanked to implement our custom voting rule decision
func (ga *Group1Agent) DecideRulesRanked(voteType string, voteoptions []string) []int {
	switch voteType {
	case "voting_rules":
		scores := ga.VotingRuleScores()
		rankedResult := ga.SoftmaxRanked(scores, voteoptions, 1.0)
		return rankedResult

	case "loot_distribution":
		scores := ga.LootRuleScores(voteoptions)
		ranked := ga.SoftmaxRanked(scores, voteoptions, 1.0)
		//fmt.Println("Loot rule chosen:", voteoptions[ranked[0]]
		return ranked

	case "penalty":
		scores := ga.PenaltyRuleScores(voteoptions)
		ranked := ga.SoftmaxRanked(scores, voteoptions, 1.0)
		//fmt.Println("Penalty rule chosen:", voteoptions[ranked[0]])
		return ranked
	default:
		// Fallback to random ranking
		indices := make([]int, len(voteoptions))
		for i := range voteoptions {
			indices[i] = i
		}
		rand.Shuffle(len(indices), func(i, j int) {
			indices[i], indices[j] = indices[j], indices[i]
		})
		return indices
	}
}

func (ga *Group1Agent) DecideDictatorWinner(voteType string, options []string) int {
	if len(options) == 0 {
		fmt.Printf("[DICTATOR][%s] ERROR: no options for voteType=%s\n", ga.Name, voteType)
		return 0
	}

	idx := ga.DecideRulesMajority(voteType, options)

	valid := idx >= 0 && idx < len(options)

	if !valid {
		oldIdx := idx
		idx = rand.Intn(len(options))

		fmt.Printf("[DICTATOR][%s] WARNING: invalid idx=%d for voteType=%s -> fallback idx=%d\n",
			ga.Name, oldIdx, voteType, idx)
	}

	fmt.Printf("[DICTATOR][%s] voteType=%s | idx=%d | option=\"%s\" | options=%v\n",
		ga.Name, voteType, idx, options[idx], options)

	return idx
	// return ga.DecideRulesMajority(voteType, options)
}

func (ga *Group1Agent) RankDictatorCandidates(candidates []string) []int {
	nominationCount := 4

	originalIndices := make(map[string]int)
	for i, name := range candidates {
		originalIndices[name] = i
	}

	sortedNames := make([]string, 0, len(candidates))

	if _, exists := originalIndices[ga.Name]; !exists {
		// If myself is not in the candidates, just rank by trust
		sortedNames = rankCandidatesByTrust(candidates, ga)
	} else {
		// Remove myself from candidates for ranking
		candidatesWithoutMyself := deleteMyselfFromList(candidates, ga.Name)
		// Rank candidates by trust, excluding myself
		sortedNames = rankCandidatesByTrust(candidatesWithoutMyself, ga)
		// Add myself back into the ranking based on selfishness and average trust over top (nominationCount) candidates
		sortedNames = addMyselfToRankCandidates(sortedNames, ga, nominationCount)
	}

	returnIndices := make([]int, 0, nominationCount)
	for i := 0; i < nominationCount; i++ {
		returnIndices = append(returnIndices, originalIndices[sortedNames[i]])
	}

	return returnIndices
}

func (ga *Group1Agent) ResolveTie(voteType string, tiedOptions []int) int {
	if len(tiedOptions) == 0 {
		return 0
	}

	switch voteType {
	case "voting_rules":
		// reuse voting rule scores to break tie
		scores := ga.VotingRuleScores()
		tiedOptionsStr := make([]string, len(tiedOptions))
		tiedOptionsMap := make(map[int]int)
		for i, idx := range tiedOptions {
			tiedOptionsStr = append(tiedOptionsStr, ga.TeamLeaderVoteRuleOptions[idx])
			tiedOptionsMap[i] = idx
		}
		ranked := ga.SoftmaxRanked(scores, tiedOptionsStr, 1.0)
		return tiedOptionsMap[ranked[0]]
	case "loot_distribution":
		// reuse loot rule scores to break tie
		scores := ga.LootRuleScores(ga.TeamLeaderLootOptions[:])
		tiedOptionsStr := make([]string, len(tiedOptions))
		tiedOptionsMap := make(map[int]int)
		for i, idx := range tiedOptions {
			tiedOptionsStr = append(tiedOptionsStr, ga.TeamLeaderLootOptions[idx])
			tiedOptionsMap[i] = idx
		}
		ranked := ga.SoftmaxRanked(scores, tiedOptionsStr, 1.0)
		return tiedOptionsMap[ranked[0]]
	case "penalty":
		// reuse penalty rule scores to break tie
		scores := ga.PenaltyRuleScores(ga.TeamLeaderPenaltyOptions[:])
		tiedOptionsStr := make([]string, len(tiedOptions))
		tiedOptionsMap := make(map[int]int)
		for i, idx := range tiedOptions {
			tiedOptionsStr = append(tiedOptionsStr, ga.TeamLeaderPenaltyOptions[idx])
			tiedOptionsMap[i] = idx
		}
		ranked := ga.SoftmaxRanked(scores, tiedOptionsStr, 1.0)
		return tiedOptionsMap[ranked[0]]
	default:
		// this default includes voteType == "actions"
		return tiedOptions[rand.Intn(len(tiedOptions))]
	}
}

func (ga *Group1Agent) ResolveDictatorTie(tiedCandidates []string) string {
	// If myself is not in the tiedCandidates, just rank by trust
	if !containsString(tiedCandidates, ga.Name) {
		sortedNames := rankCandidatesByTrust(tiedCandidates, ga)
		return sortedNames[0]
	}
	// If myself is in the candidates, use the same logic as RankDictatorCandidates
	sortedNames := rankCandidatesByTrust(deleteMyselfFromList(tiedCandidates, ga.Name), ga)
	sortedNames = addMyselfToRankCandidates(sortedNames, ga, len(tiedCandidates))
	return sortedNames[0]
}

// ---------- Phase 3: core decision logic ----------

// InferGoalForHero decides a high-level goal for *any* hero (not just our own),
// given the current global hero states and tile status. It returns a scored list
// of possible goals (normalised later) ordered best→worst, plus for each goal
// an optional target tile (shop / exit / time).
func (ga *Group1Agent) InferGoalForHero(
	h hero.IHero,
	allHeroes map[hero.HeroType]hero.IHero,
) []GoalScore {
	// Initialise goal candidates (scores start at 0; we build them up).
	goals := []GoalScore{
		{Goal: GoalExplore, Score: 0},
		{Goal: GoalGetLoot, Score: 0},
		{Goal: GoalEscape, Score: 0},
		{Goal: GoalAddTime, Score: 0},
	}

	ga.ensureMemory()
	state := ga.GetGameState()
	tileView := state.Tiles

	// Helper to find struct index for a specific HeroGoal
	idxFor := func(g HeroGoal) int {
		for i := range goals {
			if goals[i].Goal == g {
				return i
			}
		}
		return -1
	}

	// Loot rule context
	lootRule := ga.GetLootRule()
	pooledLoot := lootRule == "evenly_split"

	// Inactive hero: nothing to infer or propose.
	if h == nil || h.HasExited() {
		return []GoalScore{}
	}

	energy := h.GetEnergy()
	loot := h.GetLootAmount()
	tile := h.GetTile()

	// --- Global hero stats: total / max loot, number of active heroes ---
	maxLoot := 0
	totalLoot := 0
	activeHeroes := 0
	totalEnergy := 0

	for _, other := range allHeroes {
		if other == nil || other.HasExited() {
			continue
		}
		activeHeroes++
		l := other.GetLootAmount()
		e := other.GetEnergy()
		totalLoot += l
		totalEnergy += e
		if l > maxLoot {
			maxLoot = l
		}
	}

	// --- Global mall knowledge ---
	// Use TileStatusView first (authoritative), fall back to our memory for shops/exits.
	shopsLeft := len(tileView.UnlootedShops) > 0 || ga.anyUnlootedShop()
	timeTilesLeft := len(tileView.UnusedTimeTiles) > 0
	exitsKnown := len(ga.KnownExits) > 0

	// --- Nearest targets for THIS hero ---
	// 1) Nearest unlooted shop (from tileView if available)
	nearestShopTile := (*infra.Tile)(nil)
	bestShopDist := 1 << 30
	if shopsLeft {
		// Prefer global view
		for _, s := range tileView.UnlootedShops {
			if s == nil {
				continue
			}
			d, _ := ga.manhattanDistance(tile, s)
			if d < bestShopDist {
				bestShopDist = d
				nearestShopTile = s
			}
		}
		// If global view is empty (e.g. not filled), fall back to memory.
		if nearestShopTile == nil {
			if shop := ga.nearestUnlootedShop(tile); shop != nil {
				nearestShopTile = shop
				bestShopDist, _ = ga.manhattanDistance(tile, nearestShopTile)
			}
		}
	}

	// 2) Nearest unused time tile
	nearestTimeTile := (*infra.Tile)(nil)
	bestTimeDist := 1 << 30
	if timeTilesLeft {
		for _, t := range tileView.UnusedTimeTiles {
			if t == nil || t.Type != infra.TimeTile {
				continue
			}
			d, _ := ga.manhattanDistance(tile, t)
			if d < bestTimeDist {
				bestTimeDist = d
				nearestTimeTile = t
			}
		}
	}

	// 3) Nearest known exit (from our memory)
	nearestExitTile := (*infra.Tile)(nil)
	bestExitDist := 1 << 30
	if exitsKnown {
		if exitTile := ga.nearestExit(tile); exitTile != nil {
			nearestExitTile = exitTile
			bestExitDist, _ = ga.manhattanDistance(tile, nearestExitTile)
		}
	}

	// Basic reachability heuristics (very rough)
	canReachTime := nearestTimeTile != nil && bestTimeDist <= energy
	canReachExit := nearestExitTile != nil && bestExitDist <= energy
	// --- Small base priors for all goals ---
	iExplore := idxFor(GoalExplore)
	iLoot := idxFor(GoalGetLoot)
	iEscape := idxFor(GoalEscape)
	iTime := idxFor(GoalAddTime)

	if iExplore >= 0 {
		goals[iExplore].Score += 0.2
	}
	if shopsLeft && iLoot >= 0 {
		goals[iLoot].Score += 0.2
	}
	if exitsKnown && iEscape >= 0 {
		goals[iEscape].Score += 0.01
	}
	if timeTilesLeft && iTime >= 0 {
		goals[iTime].Score += 0.05
	}

	// --- Case A: Time pressure / AddTime goal ---

	rounds := ga.RoundsRemaining
	// Smooth urgency based on time remaining (higher when timer is low).
	timeUrgency := 0.0
	escapeUrgency := 0.0
	if rounds > 0 {
		timeUrgency = 5 * math.Exp(-float64(rounds)/25.0) // 0.95 at 20 rounds, 2.2 at 10 rounds

		// More heroes remaining -> stronger push to start exiting.
		if activeHeroes > 0 {
			escapeUrgency = 10 * math.Exp((-float64(rounds)+9.0+((float64(activeHeroes-1))*6.0))/6.0)
		}
	}
	// Smooth reachability preference for time tiles.
	//timeReachBias := 0.0
	//if nearestTimeTile == nil {
	//	timeReachBias = math.Exp(-float64(bestTimeDist) / 5.0)
	//}

	if timeTilesLeft {
		if canReachTime {
			goals[iTime].Score += timeUrgency
		}

		// If we can't realistically reach time, nudge escape proportionally instead of hard switches.
		if !canReachTime {
			goals[iEscape].Score += escapeUrgency
		}
	} else if !timeTilesLeft && timeUrgency > 0 {
		goals[iTime].Score += timeUrgency
		goals[iEscape].Score += escapeUrgency
		if !exitsKnown {
			goals[iEscape].Score += escapeUrgency
		}
	}

	///// Not enough time for everyone to get out we just search
	if !timeTilesLeft && rounds > 0 && activeHeroes > 0 {
		// Estimate how many rounds it would take for the slowest hero to reach an exit.
		cornerExitDistance := func(from *infra.Tile) int {
			if from == nil || from.ParentRegion == nil || from.ParentRegion.ParentMall == nil {
				return math.MaxInt32
			}

			corners := []infra.Position{
				{X: 0, Y: 0},
				{X: 0, Y: infra.GridSize - 1},
				{X: infra.GridSize - 1, Y: 0},
				{X: infra.GridSize - 1, Y: infra.GridSize - 1},
			}

			mall := from.ParentRegion.ParentMall
			best := math.MaxInt32

			for _, cornerPos := range corners {
				cornerTile := mall.GetTile(cornerPos)
				if cornerTile == nil {
					continue
				}
				if d, _ := ga.manhattanDistance(from, cornerTile); d < best {
					best = d
				}
			}
			return best
		}

		stepsToExit := func(hero hero.IHero) int {
			if hero == nil || hero.HasExited() {
				return 0
			}
			from := hero.GetTile()
			if from == nil {
				return math.MaxInt32
			}

			bestExit := ga.nearestExit(from)
			bestExitDist := math.MaxInt32
			if bestExit != nil {
				if d, _ := ga.manhattanDistance(from, bestExit); d < bestExitDist {
					bestExitDist = d
				}
			}

			minSteps := math.MaxInt32

			if bestExit != nil && bestExitDist < math.MaxInt32 {
				minSteps = bestExitDist
			} else if cornerSearch := ga.nearestCornerSearchTile(from); cornerSearch != nil {
				if distToCornerSearch, _ := ga.manhattanDistance(from, cornerSearch); distToCornerSearch < math.MaxInt32 {
					exitDist := cornerExitDistance(cornerSearch)
					if exitDist < math.MaxInt32 {
						// +1 to account for the search action that unlocks the corner region.
						minSteps = distToCornerSearch + exitDist + 1
					}
				}
			} else if searchTile := ga.nearestSearchTile(from); searchTile != nil {
				if distToSearch, _ := ga.manhattanDistance(from, searchTile); distToSearch < math.MaxInt32 {
					exitDist := cornerExitDistance(searchTile)
					if exitDist < math.MaxInt32 {
						// 5 is worst case scenario extra steps after a generic search to reach a corner search tile.
						minSteps = distToSearch + 5 + exitDist + 2
					}
				}
			}

			return minSteps
		}

		longestExit := 0
		totalExitSteps := 0
		for _, other := range allHeroes {
			if other == nil || other.HasExited() {
				continue
			}
			if steps := stepsToExit(other); steps < math.MaxInt32 {
				totalExitSteps += steps
				if steps > longestExit {
					longestExit = steps
				}
			}
		}

		// If the slowest hero cannot reach an exit in time, or collectively the group would
		// need more rounds than remain, refocus on finding time tiles.
		if totalExitSteps > rounds {
			goals[iTime].Score += timeUrgency
			if longestExit > rounds {
				goals[iTime].Score += 1000
			}

		}
	}

	// ---------- Case B: Looking to get Loot ----------

	if pooledLoot {
		// 1) Team-pooled loot: assign roles based on distance/global needs.
		if shopsLeft && nearestShopTile != nil {
			// Distance-decayed preference: close heroes lean into loot, far ones drift to explore/time.
			lootBias := 2 * math.Exp(-float64(bestShopDist)/8.0) // ~2 when adjacent, ~0.57 at dist 10
			goals[iLoot].Score += lootBias
			goals[iExplore].Score += (2 - lootBias)
		} else {
			// No obvious shops: explore or add time depending on timer.
			goals[iExplore].Score += 1
		}
		// Coordination tweak: if nobody has loot yet, don't send *every* hero to the same distant shop.
		//if totalLoot == 0 && activeHeroes > 1 && shopsLeft && nearestShopTile != nil && iLoot >= 0 {
		//	threshold := 5 - int(ga.ExplorationBias*2.0) // 5..3
		//	if threshold < 2 {
		//		threshold = 2
		//	}
		//	if bestShopDist > threshold {
		//		// Too far → more exploration.
		//		goals[iLoot].Score -= 0.5
		//		if iExplore >= 0 {
		//			goals[iExplore].Score += 0.7
		//		}
		//	}
		//}
	} else {
		// 2) Individual loot: every hero focuses on *their own* loot.
		if shopsLeft && nearestShopTile != nil {
			// Global greed knob: high Selfishness => everyone more loot-focused.
			greed := 1.0 + ga.Selfishness // 1.0..2.0
			lootBias := 2 * math.Exp(-float64(bestShopDist)/8.0)
			goals[iLoot].Score += lootBias * greed
			// Let distant heroes default to exploring/time rather than chasing far shops.
			goals[iExplore].Score += (2 - lootBias)
		} else {
			// No shops visible: explore
			goals[iExplore].Score += 1
		}
	}

	// ---------- Case C: Low Energy Awareness ----------

	baseSafeEnergyPart1 := 8.0
	baseSafeEnergyPart2 := 5.0

	// Compute how "safe" we want to be before committing to escape.
	// If we have a lot of loot be extra cautious:
	safetyBonus := 0.0
	if loot > 50 || totalLoot > 200 && pooledLoot {
		safetyBonus = 5
	}

	if ga.GetVotingRules() == "ranked_choice" {
	}

	iHaveEnoughLoot := loot >= 200
	// Team-pool heuristic: if most loot is already gathered, steer to exit.
	teamHasEnoughLoot := totalLoot >= 350 // Don't believe we can access entire loot of world, but can use our knowledge.
	// Smooth energy pressure: how far below the "safe" buffer are we?

	// Base escape pressure increases as energy deficit grows.
	escapePressure := 0.0
	if activeHeroes > 0 && ga.GetVotingRules() == "dictatorship" {
		escapePressure = baseSafeEnergyPart1 * math.Exp((-float64(energy)+(float64(ga.RiskAversion)+safetyBonus-float64(ga.ExitGreediness)+baseSafeEnergyPart2))/12.0)
	} else if activeHeroes > 0 && ga.GetVotingRules() == "simple_majority" {
		escapePressure = baseSafeEnergyPart1 * math.Exp((-float64(energy)+(float64(ga.RiskAversion)+safetyBonus-float64(ga.ExitGreediness)+((float64(activeHeroes-1))*6.0)+baseSafeEnergyPart2))/12.0)
	} else if activeHeroes > 0 && ga.GetVotingRules() == "ranked_choice" {
		escapePressure = baseSafeEnergyPart1 * math.Exp((-float64(energy)+(float64(ga.RiskAversion)+safetyBonus-float64(ga.ExitGreediness)+((float64(activeHeroes-1))*17.0)+baseSafeEnergyPart2))/12.0)
	}

	if canReachExit {
		goals[iEscape].Score += escapePressure
	} else {
		// If we can't reach an exit, need to escape faster (explore toward exits).
		goals[iEscape].Score += escapePressure * 1.5
	}
	if energy < 15 {
		goals[iEscape].Score += 20.0 // Get out
	}
	if energy < 30 && ga.GetVotingRules() == "ranked_choice" {
		goals[iEscape].Score += 20.0 // Get Out
	}

	// Loot/exit pressure from global loot state.
	if teamHasEnoughLoot || iHaveEnoughLoot {
		goals[iEscape].Score += 0.5
	}

	// --- Local exploration bonus: low-info / "foggy" area ---
	// If the hero is standing on a search tile that can unlock something,
	// exploration is especially valuable.
	if tile != nil && tile.Type == infra.SearchTile && tile.SearchLink != nil && !tile.SearchLink.Unlocked {
		goals[iExplore].Score += 1
	}

	if nearestTimeTile != nil {
		timeProximity := 2 * math.Exp(-float64(bestTimeDist)/6.0) // 2 very close, ~0.88 at dist 5, 0.37 at dist 10
		goals[iTime].Score += timeProximity
	}

	// If very few tiles are visited overall (early game), exploration is important.
	//if len(ga.Visited) < infra.GridSize {
	//	goals[iExplore].Score += 2 * ga.ExplorationBias
	//}

	// --- Personality + loot-rule shaped adjustments ---

	if !pooledLoot {
		// Under keep_own/proportional_to_contribution, *every* hero is strongly
		// incentivised to get loot and bank it, especially as Selfishness rises.
		getLootBoost := 1 + ga.Selfishness        // 1.3 .. 2.3
		escapeBoost := 1 - ga.Selfishness         // 1.1 .. 1.6
		teamServiceFactor := 1.0 - ga.Selfishness // 1.0 .. 0.7

		if teamServiceFactor < 0.2 {
			teamServiceFactor = 0.2
		}

		for i := range goals {
			switch goals[i].Goal {
			case GoalGetLoot:
				goals[i].Score *= getLootBoost
			case GoalEscape:
				goals[i].Score *= escapeBoost
			case GoalAddTime, GoalExplore:
				goals[i].Score *= teamServiceFactor
			}
		}
	} else {
		// In pooled mode, fair agents slightly boost "team service" goals.
		for i := range goals {
			switch goals[i].Goal {
			case GoalAddTime, GoalExplore:
				goals[i].Score *= (1 + ((1 - ga.Selfishness) / 2))
			}
		}

	}

	// --- Attach targets for each goal ---
	for i := range goals {
		switch goals[i].Goal {
		case GoalGetLoot:
			goals[i].Target = nearestShopTile
		case GoalEscape:
			goals[i].Target = nearestExitTile
		case GoalAddTime:
			goals[i].Target = nearestTimeTile
		case GoalExplore:
			// Prefer an unexplored search tile as the exploration target
			if tile != nil {
				if st := ga.nearestSearchTile(tile); st != nil {
					goals[i].Target = st
				} else {
					goals[i].Target = nil // fallback: pure local exploration
				}
			}
		}
	}

	return normalizeGoalScores(goals)
}

// nearestSearchTile: find the closest "searchable" search tile (i.e. one whose
// linked region is still locked), measured with our multi-layer Manhattan distance.
func (ga *Group1Agent) nearestSearchTile(from *infra.Tile) *infra.Tile {
	if from == nil {
		return nil
	}

	state := ga.GetGameState()
	searchables := state.Tiles.SearchableTiles
	if len(searchables) == 0 {
		return nil
	}

	var best *infra.Tile
	bestDist := math.MaxInt32

	for _, t := range searchables {
		if t == nil {
			continue
		}
		// Optional safety: only care about genuine search tiles
		if t.Type != infra.SearchTile || t.SearchLink == nil || t.SearchLink.Unlocked {
			continue
		}

		d, _ := ga.manhattanDistance(from, t)
		if d < bestDist {
			bestDist = d
			best = t
		}
	}

	// If we found at least one valid search tile, return the closest.
	return best
}

// nearestCornerSearchTile finds the closest locked search tile whose linked region
// is a corner (corners always contain exits).
func (ga *Group1Agent) nearestCornerSearchTile(from *infra.Tile) *infra.Tile {
	if from == nil {
		return nil
	}

	state := ga.GetGameState()
	searchables := state.Tiles.SearchableTiles // locked search tiles
	if len(searchables) == 0 {
		return nil
	}

	var best *infra.Tile
	bestDist := math.MaxInt32

	for _, t := range searchables {
		if t == nil || t.SearchLink == nil || t.SearchLink.Unlocked {
			continue
		}

		// Corner region check: region position at (0 or MallSize-1) for both axes.
		r := t.SearchLink
		if !(r.Pos.X == 0 || r.Pos.X == infra.MallSize-1) {
			continue
		}
		if !(r.Pos.Y == 0 || r.Pos.Y == infra.MallSize-1) {
			continue
		}

		if d, _ := ga.manhattanDistance(from, t); d < bestDist {
			bestDist = d
			best = t
		}
	}

	return best
}

func (ga *Group1Agent) scoreActionsForHero(
	heroType hero.HeroType,
	h hero.IHero,
	goalChoices []GoalScore,
	valid []infra.Action,
) ([]ActionScore, map[HeroGoal][]ActionScore) {
	actionsByGoal := make(map[HeroGoal][]ActionScore)

	// Fallback goal list if none provided.
	if len(goalChoices) == 0 {
		goalChoices = []GoalScore{{Goal: GoalExplore}}
	}

	if len(valid) == 0 {
		return []ActionScore{}, actionsByGoal
	}

	if h == nil || h.HasExited() {
		return []ActionScore{}, actionsByGoal
	}

	// Helper to score all actions for a specific goal/target.
	scoreForGoal := func(goal HeroGoal, target *infra.Tile) []ActionScore {
		actions := make([]ActionScore, 0, len(valid))
		tile := h.GetTile()

		// --- NEW: for EXPLORE with no target, use nearest search tile as a proxy target --- Don't believe this should execute?
		if goal == GoalExplore && target == nil && tile != nil {
			if s := ga.nearestSearchTile(tile); s != nil {
				target = s
			}
		}

		if goal == GoalAddTime && target == nil {
			if s := ga.nearestSearchTile(tile); s != nil {
				target = s
			}
		}

		if goal == GoalEscape && target == nil {
			if s := ga.nearestCornerSearchTile(tile); s != nil {
				target = s
			} else {
				if s := ga.nearestSearchTile(tile); s != nil {
					target = s
				}
			}
		}

		if goal == GoalGetLoot && target == nil {
			if s := ga.nearestSearchTile(tile); s != nil {
				target = s
			}
		}

		for _, act := range valid {
			score := 0.0

			switch act {
			case infra.ExploreMall:
				if tile != nil && tile.Type == infra.SearchTile && tile.SearchLink != nil && !tile.SearchLink.Unlocked {
					if tile == target {
						score += 1.5
					}
					if goal != GoalEscape {
						score += 1.5
					}
				}

			case infra.AddTime:
				if tile != nil && tile.Type == infra.TimeTile && tile.LootValue > 0 {
					// Standing on a fresh time tile is always decent,
					// but especially good if our high-level goal is ADD_TIME.
					if ga.Selfishness < 0.5 {
						score += 1.5
					}
					if goal == GoalAddTime && tile == target {
						score += 1.5
					}
				}

			case infra.Warp:
				// Need a target to measure improvement; skip if none available.
				if tile != nil && tile.Type == infra.WarpTile && target != nil {
					if tile.WarpLink != nil && posManhattanDistance(tile.WarpLink.Pos, target.Pos) <= posManhattanDistance(tile.Pos, target.Pos)-1 {
						score += 3
					}
				}

			case infra.UseEscalator:
				// Need a target to compare distances; skip if none available.
				if tile != nil && tile.Type == infra.EscalatorTile && target != nil {
					d1, _ := ga.manhattanDistance(tile.EscalatorLink, target)
					d2, _ := ga.manhattanDistance(tile, target)
					if tile.EscalatorLink != nil && d1 < d2 {
						score += 3
					}
				}

			case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:

				dest := ga.moveDestinationTile(h, act)
				if dest == nil {
					break
				}

				// 1) Distance-based scoring toward target (shop/exit/time/search)
				if target != nil && tile != nil {
					curDist, warpTarget := ga.manhattanDistance(tile, target)
					if warpTarget != nil {
						target = warpTarget
						curDist, _ = ga.manhattanDistance(tile, target)
					}
					newDist, _ := ga.manhattanDistance(dest, target)

					delta := curDist - newDist

					if delta > 0 {
						// Getting closer = good
						score += 1
					}
				}

				if goal != GoalEscape && dest.Type == infra.ExitTile {
					score = 0
				}

				//// 2) EXTRA logic when our high-level goal is EXPLORE
				//if goal == GoalExplore && ga.Visited != nil {
				//	exploreBonus := 0.0
				//
				//	// (a) Prefer stepping onto unvisited tiles
				//	if !ga.Visited[dest] {
				//		exploreBonus += 1.0 + 2.0*ga.ExplorationBias // 1..3 depending on ExplorationBias
				//	}
				//
				//	// (b) Prefer frontier tiles with many unvisited neighbours
				//	mallLayer := ga.GetGameState().Environment.Layers[dest.Layer]
				//	unvisitedNeighbours := 0
				//	neighbourDirs := []infra.Direction{infra.North, infra.South, infra.East, infra.West}
				//
				//	for _, d := range neighbourDirs {
				//		deltaPos, ok := infra.Movement[d]
				//		if !ok {
				//			continue
				//		}
				//		nPos := (infra.Position{
				//			X: dest.Pos.X + deltaPos.X,
				//			Y: dest.Pos.Y + deltaPos.Y,
				//		}).BoundToGrid()
				//
				//		nTile := mallLayer.GetTile(nPos)
				//		if nTile == nil {
				//			continue
				//		}
				//		if !ga.Visited[nTile] {
				//			unvisitedNeighbours++
				//		}
				//	}
				//
				//	exploreBonus += float64(unvisitedNeighbours) * 0.25
				//
				//	// (c) Tiny randomness so we don't get stuck in perfect symmetry
				//	exploreBonus += rand.Float64() * 0.2
				//
				//	score += exploreBonus
				//}
			}

			//if ga.leadsToExitWithoutLoot(h, act, goal) {
			//	score = 0
			//}

			actions = append(actions, ActionScore{
				HeroType: heroType,
				Action:   act,
				Score:    score,
			})
		}

		return normalizeActionScores(actions)
	}

	// Score actions for every candidate goal.
	for _, g := range goalChoices {
		actionsByGoal[g.Goal] = scoreForGoal(g.Goal, g.Target)
	}

	// Best goal is the first (already ordered best-to-worst).
	bestGoalActions := actionsByGoal[goalChoices[0].Goal]

	return bestGoalActions, actionsByGoal
}

// evaluateAction aggregates scored actions across heroes.
func (ga *Group1Agent) evaluateAction() []ActionScore {

	const timeLowerBound = 20
	const timeMultiplier = 50.0
	const lowEnergyThreshold = 30
	const lowEnergyMultiplier = 4
	const leaveNowEnergy = 15

	ga.refreshKnowledgeFromGameState()
	ownHero := ga.GetAssignedHero()

	heroes := ga.heroesByType()
	for _, h := range heroes {
		ga.updateMemoryFromHero(h)
	}

	goalChoices := ga.scoreGoalsForAllHeroes(heroes)
	actionOptions := ga.ListOfBestActions(goalChoices, heroes)
	ga.printGoalScores(goalChoices, actionOptions)

	flat := []ActionScore{}

	fmt.Println("Agent", ga.Name, "with hero", ownHero.GetHeroType(), "evaluating actions:", actionOptions)

	// create a hero type to agent name map
	HeroTypeToAgentName := make(map[hero.HeroType]string)
	for agentName := range ga.GetGameState().AgentToHeroMap {
		heroType := ga.GetGameState().AgentToHeroMap[agentName].GetHeroType()
		HeroTypeToAgentName[heroType] = agentName
	}

	// Case: Reduce own hero's action scores based on loot + selfishness

	// Get all heroes' loot amounts
	heroLoots := make(map[hero.HeroType]float64)
	for ht, h := range heroes {
		if h != nil {
			heroLoots[ht] = float64(h.GetLootAmount())
		} else {
			heroLoots[ht] = 0.0
		}
	}
	ownLoot := heroLoots[ownHero.GetHeroType()]

	// Find max loot among other heroes
	maxOtherLoot := 0.0
	for ht, loot := range heroLoots {
		if ht == ownHero.GetHeroType() {
			continue
		}
		if loot > maxOtherLoot {
			maxOtherLoot = loot
		}
	}

	// Case handling depends on whether we are dictator
	if ga.Role == agents.DictatorRole {
		// If dictator, be more aggressive in adjusting action scores
		if ownLoot > maxOtherLoot {
			// Deduct based on difference in loot
			actionScores := actionOptions[ownHero.GetHeroType()]
			lootdiffFactor := 0.0
			if ownLoot > 0 {
				lootdiffFactor = (ownLoot - maxOtherLoot) / ownLoot
			}
			fmt.Println("Dictator Agent", ga.Name, "reducing own hero", ownHero.GetHeroType(), " action score due to high loot:", ownLoot, "vs", maxOtherLoot)
			for i := range actionScores {
				if lootdiffFactor > ga.Selfishness {
					actionScores[i].Score *= 0.2
				}
			}
		} else {
			actionScores := actionOptions[ownHero.GetHeroType()]
			fmt.Println("Dictator Agent", ga.Name, "boosting own hero", ownHero.GetHeroType(), " action score due to low loot:", ownLoot, "vs", maxOtherLoot)
			for i := range actionScores {
				lootDiffFactor := 0.0
				if maxOtherLoot > 0 {
					lootDiffFactor = (maxOtherLoot - ownLoot) / maxOtherLoot
				}
				actionScores[i].Score *= (1.0 + ga.Selfishness*lootDiffFactor)
			}
		}

		// Ensure everyone has some loot if loot distribution is not equal
		if ga.LootRule != "evenly_split" {
			for ht, loot := range heroLoots {
				if ht == ownHero.GetHeroType() {
					continue
				}
				if loot == 0 && ownLoot > 0 {
					actionScores := actionOptions[ht]
					fmt.Println("Dictator Agent", ga.Name, "boosting hero", ht, " action score due to zero loot")
					for i := range actionScores {
						actionScores[i].Score *= 10.0
					}
				}
			}
		}

	} else {

		// Loot adjustment depends on loot rules

		if ga.LootRule == "evenly_split" {
			// For evenly_split, lesser need to prioritise own actions
			actionScores := actionOptions[ownHero.GetHeroType()]
			for i := range actionScores {
				actionScores[i].Score *= 0.5
			}
		} else {
			// For other loot rules, apply standard selfishness-based adjustment

			if ownLoot > maxOtherLoot {
				actionScores := actionOptions[ownHero.GetHeroType()]
				fmt.Println("Agent", ga.Name, "reducing own hero", ownHero.GetHeroType(), " action score due to high loot:", ownLoot, "vs", maxOtherLoot)
				for i := range actionScores {
					actionScores[i].Score *= ga.Selfishness
				}
			} else {
				// If own loot is less than others' max loot, boost action scores based on selfishness and loot difference
				actionScores := actionOptions[ownHero.GetHeroType()]
				fmt.Println("Agent", ga.Name, "boosting own hero", ownHero.GetHeroType(), " action score due to low loot:", ownLoot, "vs", maxOtherLoot)
				for i := range actionScores {
					lootDiffFactor := 0.0
					if maxOtherLoot > 0 {
						lootDiffFactor = (maxOtherLoot - ownLoot) / maxOtherLoot
					}
					actionScores[i].Score *= (1.0 + ga.Selfishness*lootDiffFactor)
				}
			}
		}
	}

	// compute new action scores based on trust
	for _, ht := range hero.HeroTypes {
		// Prefer own hero's actions based on selfishness
		if ht != ga.GetAssignedHero().GetHeroType() {
			// multiply the action scores by the trust values
			fmt.Println("Agent", ga.Name, "adjusting hero", ht, " actions by trust score for agent", HeroTypeToAgentName[ht], ":", ga.TrustScores[HeroTypeToAgentName[ht]])
			actionScores := actionOptions[ht]
			for i := range actionScores {
				agentName := HeroTypeToAgentName[ht]
				actionScores[i].Score *= ga.TrustScores[agentName]
			}
		}
	}

	// Special case: if we are low on rounds, prioritise hero closest to time tile
	if ga.RoundsRemaining < timeLowerBound {
		// find hero nearest to time tile
		shortestDistance := 9999
		var chosenHero hero.HeroType = -1
		for ht, h := range heroes {
			if h == nil || h.HasExited() {
				continue
			}
			tile := h.GetTile()
			nearestTimeTile := ga.nearestTimeTile(tile)
			if nearestTimeTile == nil {
				continue
			}
			dist, _ := ga.manhattanDistance(tile, nearestTimeTile)
			if dist > h.GetEnergy() {
				// if hero cannot reach time tile, skip
				continue
			}
			if dist < shortestDistance {
				shortestDistance = dist
				chosenHero = ht
			}
		}
		// if we do find a valid hero, multiply score by a large factor
		if chosenHero != -1 {
			fmt.Println("Agent", ga.Name, "boosting hero", chosenHero, " for time tile usage due to low rounds:", ga.RoundsRemaining)
			actionScores := actionOptions[chosenHero]
			for i := range actionScores {
				actionScores[i].Score *= timeMultiplier
			}
		}
	}

	// Special Case: If hero has low energy, prioritise their actions
	for _, ht := range hero.HeroTypes {
		h := heroes[ht]
		if h != nil && !h.HasExited() && h.GetEnergy() < lowEnergyThreshold {
			fmt.Println("Agent", ga.Name, "boosting hero", ht, " for low energy:", h.GetEnergy())
			actionScores := actionOptions[ht]
			for i := range actionScores {
				actionScores[i].Score *= (lowEnergyMultiplier * (1.0 + (lowEnergyThreshold-float64(h.GetEnergy()))/lowEnergyThreshold))
			}
			if h.GetEnergy() < leaveNowEnergy {
				for i := range actionScores {
					actionScores[i].Score += 10000
				}
			}
		}
	}

	for _, ht := range hero.HeroTypes {
		flat = append(flat, actionOptions[ht]...)
	}

	// sort flat by Score
	sort.SliceStable(flat, func(i, j int) bool {
		if flat[i].Score == flat[j].Score {
			if flat[i].HeroType == flat[j].HeroType {
				return flat[i].Action < flat[j].Action
			}
			return flat[i].HeroType < flat[j].HeroType
		}
		return flat[i].Score > flat[j].Score
	})

	fmt.Println("Agent", ga.Name, "has final action scores:", flat)

	return flat
}

// BuildProposalsFor is called by the server via the IGameAgent interface
// (indirectly through BaseGameAgent.getValidProposedActions).
func (ga *Group1Agent) BuildProposalsFor() []agents.RoundAction {
	ownHero := ga.GetAssignedHero()
	if ownHero == nil || ownHero.HasExited() {
		return []agents.RoundAction{}
	}

	scored := ga.evaluateAction()
	if len(scored) == 0 {
		return []agents.RoundAction{}
	}

	votingRule := ga.GetVotingRules()
	if votingRule == "ranked_choice" {
		limit := 4
		if len(scored) < limit {
			limit = len(scored)
		}

		proposals := make([]agents.RoundAction, 0, limit)
		for i := 0; i < limit; i++ {
			proposals = append(proposals, agents.RoundAction{
				Action:   scored[i].Action,
				HeroType: scored[i].HeroType,
			})
		}
		return proposals
	}

	best := scored[0]

	return []agents.RoundAction{{
		Action:   best.Action,
		HeroType: best.HeroType,
	}}

}

// AcceptOrRejectWinningAction is called ONLY if we control the hero AND the action.
// We can veto actions that obviously hurt our hero's current goal.
func (ga *Group1Agent) AcceptOrRejectWinningAction(a agents.RoundAction) bool {
	h := ga.GetAssignedHero()
	if h == nil || h.HasExited() || a.HeroType != h.GetHeroType() {
		// Not our hero or we're done – doesn't matter to us.
		return true
	}

	tile := h.GetTile()
	if tile == nil {
		// Strange state; be conservative.
		return false
	}

	pos := h.GetPos()
	energy := h.GetEnergy()
	loot := h.GetLootAmount()

	ga.ensureMemory()

	// Recompute our goal/target using same logic as proposals.
	goalChoices := ga.InferGoalForHero(h, ga.heroesByType())
	bestGoal := GoalExplore
	var targetTile *infra.Tile
	if len(goalChoices) > 0 {
		bestGoal = goalChoices[0].Goal
		targetTile = goalChoices[0].Target
	}

	// 1) Hard veto: if this action would prematurely exit with no loot.
	if ga.leadsToExitWithoutLoot(h, a.Action, bestGoal) {
		return false
	}

	// 2) If we stand on an exit with loot, leaving it is suspicious.
	if tile.Type == infra.ExitTile && loot > 0 {
		switch a.Action {
		case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:
			// Highly exit-greedy or risk-averse agents refuse to move off the exit.
			if ga.ExitGreediness > 0.3 || ga.RiskAversion > 0.7 {
				return false
			}
		}
	}

	// --- Always accept clearly good “team” actions on the right tiles ---

	// Explore a locked search tile (unlocks regions for everyone)
	if a.Action == infra.ExploreMall && tile.Type == infra.SearchTile &&
		tile.SearchLink != nil && !tile.SearchLink.Unlocked {
		// Only veto if we are extremely risk-averse and very low energy
		if energy <= 1 && ga.RiskAversion > 0.8 {
			return false
		}
		return true
	}

	// Use a time tile when we still have some energy
	if a.Action == infra.AddTime && tile.Type == infra.TimeTile && tile.LootValue > 0 {
		// Require energy depending on TimeAltruism and RiskAversion
		base := 2
		extra := int((1.0-ga.TimeAltruism)*4.0 + ga.RiskAversion*3.0)
		minEnergy := base + extra
		if minEnergy < 1 {
			minEnergy = 1
		}
		if energy < minEnergy {
			return false
		}
		return true
	}

	// If we have no particular target (pure exploration phase),
	// we are relaxed and accept almost all moves (except premature exits handled above).
	if targetTile == nil {
		return true
	}

	// --- For movement / warp / escalator, check if it helps our goal ---

	nextPos := pos

	switch a.Action {
	case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:
		dir := ga.actionToDirection(a.Action)
		delta, ok := infra.Movement[dir]
		if !ok {
			return false
		}
		nextPos = (infra.Position{
			X: pos.X + delta.X,
			Y: pos.Y + delta.Y,
		}).BoundToGrid()

	case infra.UseEscalator:
		if tile.Type != infra.EscalatorTile || tile.EscalatorLink == nil {
			return false
		}
		nextPos = tile.EscalatorLink.Pos

	case infra.Warp:
		if tile.Type != infra.WarpTile || tile.WarpLink == nil {
			return false
		}
		nextPos = tile.WarpLink.Pos

	default:
		// For other actions (none yet), default to accept.
		return true
	}

	Mall := ga.GetGameState().Environment.Layers[tile.Layer]
	nextTile := Mall.GetTile(nextPos)

	curDist, _ := ga.manhattanDistance(tile, targetTile)
	newDist, _ := ga.manhattanDistance(nextTile, targetTile)

	// If the move clearly improves distance, always accept.
	if newDist < curDist {
		return true
	}

	// Allow small regressions unless we’re very risk-averse.
	tolerance := 1
	if ga.RiskAversion > 0.7 {
		tolerance = 0
	}

	if newDist <= curDist+tolerance {
		return true
	}

	// This looks like a harmful move: moving away from target by more than tolerance.
	// But if we are very relaxed (low RiskAversion), sometimes still accept to avoid stalling.
	if ga.RiskAversion < 0.3 {
		if rand.Float64() < 0.5 {
			return true
		}
	}

	// Reject clearly bad moves.
	return false
}

// ---------- Phase 3 helpers: scoring utilities ----------

func normalizeGoalScores(goals []GoalScore) []GoalScore {
	maxScore := 0.0
	for _, g := range goals {
		if g.Score > maxScore {
			maxScore = g.Score
		}
	}

	if maxScore <= 0 {
		for i := range goals {
			goals[i].Score = 0
		}
	} else {
		for i := range goals {
			ratio := goals[i].Score / maxScore
			goals[i].Score = ratio * ratio
		}
	}

	// Sort best-to-worst (by Score, then by Goal enum for stability)
	sort.SliceStable(goals, func(i, j int) bool {
		if goals[i].Score == goals[j].Score {
			return goals[i].Goal < goals[j].Goal
		}
		return goals[i].Score > goals[j].Score
	})
	return goals
}

func normalizeActionScores(actions []ActionScore) []ActionScore {
	maxScore := 0.0
	for _, a := range actions {
		if a.Score > maxScore {
			maxScore = a.Score
		}
	}

	if maxScore <= 0 {
		for i := range actions {
			actions[i].Score = 0
		}
	} else {
		for i := range actions {
			ratio := actions[i].Score / maxScore
			actions[i].Score = ratio * ratio
		}
	}
	sort.SliceStable(actions, func(i, j int) bool {
		if actions[i].Score == actions[j].Score {
			if actions[i].HeroType == actions[j].HeroType {
				return actions[i].Action < actions[j].Action
			}
			return actions[i].HeroType < actions[j].HeroType
		}
		return actions[i].Score > actions[j].Score
	})
	return actions
}

// ---------- Phase 3 helpers: movement & geometry ----------

func (ga *Group1Agent) actionToDirection(a infra.Action) infra.Direction {
	switch a {
	case infra.MoveEast:
		return infra.East
	case infra.MoveWest:
		return infra.West
	case infra.MoveNorth:
		return infra.North
	case infra.MoveSouth:
		return infra.South
	default:
		return infra.NoDirection
	}
}

// posManhattanDistance returns Manhattan distance between two positions.
func posManhattanDistance(p1, p2 infra.Position) int {
	dx := p1.X - p2.X
	if dx < 0 {
		dx = -dx
	}
	dy := p1.Y - p2.Y
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

// Local Manhattan distance helper (we can't use BaseGameAgent.distance here).
// Returns the shortest single-step cost between tiles on any layer, choosing between
// direct walk/escalator pathing and warp shortcuts. The second return value
// indicates whether a warp was used in the shortest path.
func (ga *Group1Agent) manhattanDistance(t1 *infra.Tile, t2 *infra.Tile) (int, *infra.Tile) {
	if t1 == nil || t2 == nil || t1.ParentRegion == nil || t2.ParentRegion == nil {
		return math.MaxInt32, nil
	}

	// --- 1. Same Layer Case ---
	if t1.Layer == t2.Layer {
		return singleLayerManhattanDistance(t1, t2)
	}

	// --- 2. Multi-Layer Case ---

	distance := 0
	usedWarp := (*infra.Tile)(nil)
	bestEscalatorTile := (*infra.Tile)(nil)
	shortestDistToEscalator := 99999999

	currentTile := t1 // The current position in the path calculation

	// Determine the direction of travel
	startLayer := t1.Layer
	endLayer := t2.Layer
	step := 1 // For going up
	if startLayer > endLayer {
		step = -1 // For going down
	}

	// Iterate layer by layer until the destination layer is reached
	for currentLayer := startLayer; currentLayer != endLayer; currentLayer += step {

		// Find the best escalator on the current layer that goes to the next layer

		nextLayer := currentLayer + step
		if currentLayer == startLayer {
			bestEscalatorTile, shortestDistToEscalator, usedWarp = ga.findBestEscalator(currentTile, currentLayer, nextLayer)
		} else {
			bestEscalatorTile, shortestDistToEscalator, _ = ga.findBestEscalator(currentTile, currentLayer, nextLayer)
		}
		// If no escalator is found, the path is impossible (return a huge number or -1)
		if bestEscalatorTile == nil {
			// Path is currently blocked or impossible to calculate
			return 9999, usedWarp // Or a very large integer to represent infinity
		}

		// a) Add the distance to walk from the current tile to the best escalator
		distance += shortestDistToEscalator

		// b) Add the cost of using the escalator (1 step)
		distance += 1

		// c) The new current position is the tile linked by the escalator
		currentTile = bestEscalatorTile.EscalatorLink
	}

	// --- 3. Final Step: Walk from the last escalator link tile to the destination tile ---
	lastLeg, _ := singleLayerManhattanDistance(currentTile, t2)

	distance += lastLeg

	return distance, usedWarp
}

// findBestEscalator returns the escalator tile and the manhattan distance to it.
func (ga *Group1Agent) findBestEscalator(startTile *infra.Tile, currentLayer, targetLayer int) (*infra.Tile, int, *infra.Tile) {

	// Assume ga.GetGameState() and ga.GetGameState().Environment.Layers are accessible
	currentLayerMall := ga.GetGameState().Environment.Layers[currentLayer]

	bestEscalatorTile := (*infra.Tile)(nil)
	shortestDist := -1
	usedWarp := (*infra.Tile)(nil)

	for _, escalatorTile := range currentLayerMall.EscalatorTiles {

		// Check if the escalator links to the correct target layer (up/down)
		if escalatorTile.EscalatorLink != nil && escalatorTile.EscalatorLink.Layer == targetLayer {

			// Calculate distance from the start tile to this potential escalator
			dist, warpUsed := singleLayerManhattanDistance(startTile, escalatorTile)

			// Check if this is the shortest distance found so far
			if shortestDist == -1 || dist < shortestDist {
				shortestDist = dist
				bestEscalatorTile = escalatorTile
				usedWarp = warpUsed
			}
		}
	}
	return bestEscalatorTile, shortestDist, usedWarp
}

func singleLayerManhattanDistance(t1, t2 *infra.Tile) (int, *infra.Tile) {
	if t1 == nil || t2 == nil || t1.ParentRegion == nil || t2.ParentRegion == nil {
		return math.MaxInt32, nil
	}
	p1 := t1.Pos
	p2 := t2.Pos
	// Calculates |x1 - x2| + |y1 - y2|
	direct := posManhattanDistance(p1, p2)

	// Consider warp shortcuts on this layer; count +1 for taking the warp.
	best := direct
	usedWarp := (*infra.Tile)(nil)
	mall := t1.ParentRegion.ParentMall
	if mall != nil {
		for _, warp := range mall.WarpTiles {
			if warp == nil || warp.WarpLink == nil {
				continue
			}
			if warp.ParentRegion == nil || !warp.ParentRegion.Unlocked {
				continue
			}
			if warp.WarpLink.ParentRegion == nil || !warp.WarpLink.ParentRegion.Unlocked {
				continue
			}
			toWarp := posManhattanDistance(p1, warp.Pos)
			fromWarp := posManhattanDistance(warp.WarpLink.Pos, p2)
			dist := toWarp + 1 + fromWarp
			if dist < best {
				best = dist
				usedWarp = warp
			}
		}
	}

	return best, usedWarp
}

// moveDestinationTile returns the tile we would end up on if we perform action a.
func (ga *Group1Agent) moveDestinationTile(h hero.IHero, a infra.Action) *infra.Tile {
	if h == nil {
		return nil
	}
	tile := h.GetTile()
	if tile == nil {
		return nil
	}
	pos := h.GetPos()

	switch a {
	case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:
		dir := ga.actionToDirection(a)
		delta, ok := infra.Movement[dir]
		if !ok {
			return nil
		}
		nextPos := (infra.Position{
			X: pos.X + delta.X,
			Y: pos.Y + delta.Y,
		})

		if !nextPos.WithinGrid() {
			return nil
		}

		mall := tile.ParentRegion.ParentMall
		return mall.GetTile(nextPos)

	case infra.UseEscalator:
		return tile.EscalatorLink

	case infra.Warp:
		return tile.WarpLink

	default:
		return tile
	}
}

// leadsToExitWithoutLoot checks whether action a would move us onto an exit
// when we don't have any loot under keep_own_loot (other loot rules allow it).
func (ga *Group1Agent) leadsToExitWithoutLoot(h hero.IHero, a infra.Action, goal HeroGoal) bool {
	if h == nil {
		return false
	}
	loot := h.GetLootAmount()
	lootRule := ga.GetLootRule()
	energy := h.GetEnergy()

	// Only veto in keep_own_loot when we currently hold no loot. And we have low energy.
	if lootRule != "keep_own_loot" || loot > 0 || energy > 15 {
		return false
	}

	dest := ga.moveDestinationTile(h, a)
	if dest == nil {
		return false
	}
	if dest.Type != infra.ExitTile {
		return false
	}

	// Otherwise this is "premature exit" behaviour.
	return true
}

// explorationMove: when we don't have a specific target, try to move into
// unvisited tiles, with a bit of randomness so the hero doesn't just
// oscillate back and forth.
func (ga *Group1Agent) explorationMove(
	from *infra.Tile,
	valid map[infra.Action]bool,
) infra.Action {
	moves := []infra.Action{infra.MoveNorth, infra.MoveEast, infra.MoveSouth, infra.MoveWest}

	best := infra.NoAction
	bestScore := -1

	for _, act := range moves {
		if !valid[act] {
			continue
		}
		dir := ga.actionToDirection(act)
		delta, ok := infra.Movement[dir]
		if !ok {
			continue
		}
		next := (infra.Position{
			X: from.Pos.X + delta.X,
			Y: from.Pos.Y + delta.Y,
		}).BoundToGrid()

		// Find Tile at next position
		Mall := ga.GetGameState().Environment.Layers[from.Layer]
		nextTile := Mall.GetTile(next)

		score := 0

		// Strong preference for new territory, scaled by ExplorationBias.
		if ga.Visited != nil && !ga.Visited[nextTile] {
			score += 1 + int(ga.ExplorationBias*3.0) // 1..4 points
		}

		// Small random term so ties don't always pick same direction.
		score += rand.Intn(2)

		if score > bestScore {
			bestScore = score
			best = act
		}
	}

	if best != infra.NoAction {
		return best
	}

	// fallback: pick any valid movement randomly
	candidates := []infra.Action{}
	for _, act := range moves {
		if valid[act] {
			candidates = append(candidates, act)
		}
	}
	if len(candidates) == 0 {
		return infra.NoAction
	}
	return candidates[rand.Intn(len(candidates))]
}

func (ga *Group1Agent) bestMovementTowards(
	from, target *infra.Tile,
	valid map[infra.Action]bool,
) infra.Action {
	moves := []infra.Action{infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest}

	best := infra.NoAction
	bestDist, _ := ga.manhattanDistance(from, target)

	for _, act := range moves {
		if !valid[act] {
			continue
		}
		dir := ga.actionToDirection(act)
		delta, ok := infra.Movement[dir]
		if !ok {
			continue
		}
		next := (infra.Position{
			X: from.Pos.X + delta.X,
			Y: from.Pos.Y + delta.Y,
		}).BoundToGrid()

		// Find Tile at next position
		Mall := ga.GetGameState().Environment.Layers[from.Layer]
		nextTile := Mall.GetTile(next)

		d, _ := ga.manhattanDistance(nextTile, target)
		if d < bestDist {
			bestDist = d
			best = act
		}
	}
	return best
}

// ---------- Phase 3 helpers: memory & knowledge ----------

func (ga *Group1Agent) ensureMemory() {
	if ga.KnownShops == nil {
		ga.KnownShops = make(map[*infra.Tile]*infra.Tile)
	}
	if ga.KnownExits == nil {
		ga.KnownExits = make(map[*infra.Tile]*infra.Tile)
	}
	if ga.Visited == nil {
		ga.Visited = make(map[*infra.Tile]bool)
	}
}

// refreshKnowledgeFromGameState brings KnownShops in sync with the latest visible tiles.
func (ga *Group1Agent) refreshKnowledgeFromGameState() {
	ga.ensureMemory()
	state := ga.GetGameState()
	for pos := range ga.KnownShops {
		delete(ga.KnownShops, pos)
	}
	for pos := range ga.KnownExits {
		delete(ga.KnownExits, pos)
	}
	for _, shop := range state.Tiles.UnlootedShops {
		ga.KnownShops[shop] = shop
	}
	// Seed known exits from environment corners so escape goals have targets even before sighting.
	for _, mall := range state.Environment.Layers {
		if mall == nil {
			continue
		}
		for _, exitTile := range mall.ExitTiles {
			if exitTile != nil {
				ga.KnownExits[exitTile] = exitTile
			}
		}
	}
}

func (ga *Group1Agent) updateMemoryFromHero(h hero.IHero) {
	ga.ensureMemory()
	if h == nil || h.HasExited() {
		return
	}
	tile := h.GetTile()
	if tile == nil {
		return
	}
	ga.Visited[tile] = true
	switch tile.Type {
	case infra.LootShopTile:
		if tile.LootValue > 0 {
			ga.KnownShops[tile] = tile
		} else {
			delete(ga.KnownShops, tile)
		}
	case infra.ExitTile:
		ga.KnownExits[tile] = tile
	}
}

func (ga *Group1Agent) heroesByType() map[hero.HeroType]hero.IHero {
	heroes := make(map[hero.HeroType]hero.IHero)
	if h := ga.GetAssignedHero(); h != nil {
		heroes[h.GetHeroType()] = h
	}
	for _, h := range ga.GetGameState().AgentToHeroMap {
		if h == nil {
			continue
		}
		heroes[h.GetHeroType()] = h
	}
	return heroes
}

// ---------- Phase 3 helpers: tile targeting ----------

// anyUnlootedShop checks our remembered shops and prunes empty ones.
func (ga *Group1Agent) anyUnlootedShop() bool {
	if ga.KnownShops == nil {
		return false
	}
	has := false
	for pos, shop := range ga.KnownShops {
		if shop == nil || shop.LootValue <= 0 {
			delete(ga.KnownShops, pos)
			continue
		}
		has = true
	}
	return has
}

// nearestUnlootedShop: best known shop by Manhattan distance.
func (ga *Group1Agent) nearestUnlootedShop(from *infra.Tile) *infra.Tile {
	if ga.KnownShops == nil {
		return nil
	}
	var best *infra.Tile
	bestDist := 1 << 30

	for _, shop := range ga.KnownShops {
		if shop == nil || shop.LootValue <= 0 {
			continue
		}
		d, _ := ga.manhattanDistance(from, shop)
		if d < bestDist {
			bestDist = d
			best = shop
		}
	}
	return best
}

func (ga *Group1Agent) nearestExit(from *infra.Tile) *infra.Tile {
	best, bestDist := (*infra.Tile)(nil), math.MaxInt32

	// use remembered exits
	for _, exitTile := range ga.KnownExits {
		if exitTile == nil || exitTile.ParentRegion == nil || !exitTile.ParentRegion.Unlocked || exitTile.Layer != from.Layer {
			continue
		}
		if d, _ := ga.manhattanDistance(from, exitTile); d < bestDist {
			bestDist, best = d, exitTile
		}
	}

	// fallback: all exits in the current environment (corners)
	env := ga.GetGameState().Environment
	for _, mall := range env.Layers {
		for _, exitTile := range mall.ExitTiles {
			if exitTile == nil || exitTile.ParentRegion == nil || !exitTile.ParentRegion.Unlocked || exitTile.Layer != from.Layer {
				continue
			}
			if d, _ := ga.manhattanDistance(from, exitTile); d < bestDist {
				bestDist, best = d, exitTile
			}
		}
	}
	return best
}

func (ga *Group1Agent) nearestTimeTile(from *infra.Tile) *infra.Tile {
	var best *infra.Tile
	bestDist := 9999

	state := ga.GetGameState()
	for _, tile := range state.Tiles.UnusedTimeTiles {
		if tile == nil || tile.Type != infra.TimeTile {
			continue
		}
		d, _ := ga.manhattanDistance(from, tile)
		if d < bestDist {
			bestDist = d
			best = tile
		}
	}
	return best
}

// ---------- Phase 3 helpers: goal/action assembly ----------

func (ga *Group1Agent) scoreGoalsForAllHeroes(heroes map[hero.HeroType]hero.IHero) map[hero.HeroType][]GoalScore {
	goals := make(map[hero.HeroType][]GoalScore, len(hero.HeroTypes))
	for _, ht := range hero.HeroTypes {
		goals[ht] = ga.InferGoalForHero(heroes[ht], heroes)
	}
	return goals
}

// printGoalScores logs per-hero goal scores with a stable prefix so output can be filtered.
func (ga *Group1Agent) printGoalScores(
	goalChoices map[hero.HeroType][]GoalScore,
	actionChoices map[hero.HeroType][]ActionScore,
) {
	currentRound := ga.RoundCounter + 1
	fmt.Printf("[Goals][%s][Round %d] Goal scores this round:\n", ga.Name, currentRound)
	for _, ht := range hero.HeroTypes {
		goals := goalChoices[ht]
		if len(goals) == 0 {
			fmt.Printf("[Goals][%s]   %s: no goals\n", ga.Name, hero.HeroName[ht])
		} else {
			for _, g := range goals {
				fmt.Printf("[Goals][%s]   %s -> %s: %.2f\n", ga.Name, hero.HeroName[ht], g.Goal, g.Score)
			}
		}

		actions := actionChoices[ht]
		if len(actions) == 0 {
			fmt.Printf("[Actions][%s]   %s: no actions\n", ga.Name, hero.HeroName[ht])
		} else {
			fmt.Printf("[Actions][%s]   %s actions:\n", ga.Name, hero.HeroName[ht])
			for _, a := range actions {
				name, ok := infra.ActionName[a.Action]
				if !ok {
					name = fmt.Sprintf("Action%d", int(a.Action))
				}
				fmt.Printf("[Actions][%s]  %s: %.2f\n", ga.Name, name, a.Score)
			}
		}
	}
	ga.RoundCounter = currentRound
}

// ListOfBestActions runs goal selection for every hero and returns scored actions per hero.
func (ga *Group1Agent) ListOfBestActions(
	goalChoices map[hero.HeroType][]GoalScore,
	heroes map[hero.HeroType]hero.IHero,
) map[hero.HeroType][]ActionScore {
	validActions := ga.GetValidActions()
	scored := make(map[hero.HeroType][]ActionScore, len(hero.HeroTypes))
	ga.ActionsByGoal = make(map[hero.HeroType]map[HeroGoal][]ActionScore, len(hero.HeroTypes))

	for _, ht := range hero.HeroTypes {
		bestActions, allActions := ga.scoreActionsForHero(ht, heroes[ht], goalChoices[ht], validActions[ht])
		scored[ht] = bestActions
		ga.ActionsByGoal[ht] = allActions
	}

	return scored
}

// keep compiler happy / touch package
func (ga *Group1Agent) _dummy() {
	_ = agents.RoleName
}

// this funciton is to check if the last 3 votes has consistent goal in leading to vote a goal
func (ga *Group1Agent) checkActionAccomplishesGoal(
	h hero.IHero,
	lastVote agents.RoundAction, // Current round's vote
) bool {

	//------------------------------------------
	// 0. basic sanity
	//------------------------------------------
	if h == nil || h.GetTile() == nil {
		return false
	}

	if len(ga.PastGoals[h.GetHeroType()]) == 0 {
		return false
	}

	// We only actually need loot + action here
	loot := h.GetLootAmount()
	action := lastVote.Action

	var goalLast HeroGoal
	var isMeaningful bool

	// determin what the current vote has the goal of doing.
	switch action {

	// Explicit explore/search action
	case infra.ExploreMall:
		goalLast = GoalExplore
		isMeaningful = true

	// Time gain is also a kind of "progress / explore" behaviour
	case infra.AddTime:
		goalLast = GoalAddTime
		isMeaningful = true

	// Movement / teleport actions: need to look at destination tile
	case infra.MoveNorth, infra.MoveSouth, infra.MoveEast, infra.MoveWest:

		dest := ga.moveDestinationTile(h, action)
		if dest == nil {
			return false
		}

		// If they move onto an exit while holding loot, treat as ESCAPE goal
		if dest.Type == infra.ExitTile && loot > 0 {
			goalLast = GoalEscape
			isMeaningful = true

			// If they move onto a loot shop, treat as GET_LOOT goal
		} else if dest.Type == infra.LootShopTile {
			goalLast = GoalGetLoot
			isMeaningful = true
		}

	default:
		// action does not imply a clear escape/loot/explore goal
		return false
	}

	// If last vote is NOT a meaningful high-level goal → skip
	if !isMeaningful {
		return false
	}

	//fmt.Println(ga.Name, ": Proposed Action from hero ", lastVote.HeroType, " implies pursuing goal: ", goalLast)

	// check if history goal matches with current vote goal
	for _, gHist := range ga.PastGoals[lastVote.HeroType] {
		// Return false if goalLast not in []gHist
		isIn := false
		for _, g := range gHist {
			if g == goalLast {
				isIn = true
				break
			}
		}
		if !isIn {
			//fmt.Println(ga.Name, ": Proposed Action from hero ", lastVote.HeroType, " does not match past goals: ", ga.PastGoals[lastVote.HeroType])
			// Clear PastGoals for this hero to avoid repeated penalties
			ga.PastGoals[lastVote.HeroType] = []([]HeroGoal){}

			// TODO: Deduct trust score here

			HeroTypeToAgentName := make(map[hero.HeroType]string)
			for agentName := range ga.GetGameState().AgentToHeroMap {
				heroType := ga.GetGameState().AgentToHeroMap[agentName].GetHeroType()
				HeroTypeToAgentName[heroType] = agentName
			}
			ga.TrustScores[HeroTypeToAgentName[lastVote.HeroType]] -= 0.01
			ga.TrustScores[HeroTypeToAgentName[lastVote.HeroType]] = math.Max(0, ga.TrustScores[HeroTypeToAgentName[lastVote.HeroType]]) // Floor at 0.0

			return false
		}
	}
	fmt.Println(ga.Name, ": Proposed Action from hero ", lastVote.HeroType, " matches past goals.")
	// Clear PastGoals for this hero to avoid repeated rewards
	ga.PastGoals[lastVote.HeroType] = []([]HeroGoal){}
	return true
}

func (ga *Group1Agent) determineSimilarGoal(actionsAgent agents.RoundAction, actionsBest map[HeroGoal][]agents.RoundAction) {
	// determine which goal the action is similar to
	similarGoals := []HeroGoal{}
	for goal, actions := range actionsBest {
		switch goal {
		case GoalAddTime:
			timeTiles := ga.GetGameState().Tiles.UnusedTimeTiles
			if len(timeTiles) == 0 {
				continue
			}
		case GoalGetLoot:
			unlootedShops := ga.GetGameState().Tiles.UnlootedShops
			if len(unlootedShops) == 0 {
				continue
			}
		case GoalEscape:
			if len(ga.KnownExits) == 0 {
				continue
			}
		case GoalExplore:
			searchTiles := ga.GetGameState().Tiles.SearchableTiles
			if len(searchTiles) == 0 {
				continue
			}
		}

		for _, act := range actions {
			if act.Action == actionsAgent.Action {
				similarGoals = append(similarGoals, goal)
				break
			}
		}
	}
	// push to PastGoals, Limit to past 2 goals
	const maxPastGoals = 2
	heroType := actionsAgent.HeroType
	if len(similarGoals) > 0 {
		ga.PastGoals[heroType] = append(ga.PastGoals[heroType], similarGoals)
		if len(ga.PastGoals[heroType]) > maxPastGoals {
			ga.PastGoals[heroType] = ga.PastGoals[heroType][1:]
		}
	}
	//fmt.Println(ga.Name, ": Proposed Action from hero ", actionsAgent.HeroType, " is pursuing these goals: ", similarGoals)
}

// Function to Check Proposed actions from other agents and update trust scores
func (ga *Group1Agent) UpdateTrustScore(proposedAgent string, proposedActions []agents.RoundAction) {
	if ga.Role != agents.DictatorRole {
		ga.DecayTrustScores() //Decay trust scores first, before modifying it
	}

	// Ensure we know which hero this agent controls.
	proposedAgentHero, ok := ga.GetGameState().AgentToHeroMap[proposedAgent]
	if !ok || proposedAgentHero == nil {
		return
	}

	// Best actions for each goal for this agent's hero
	//fmt.Println("Hello I am ", ga.Name, " and I received proposed actions from ", proposedAgent)

	// Check if ActionsByGoal is populated
	if ga.ActionsByGoal == nil {
		return
	}

	// Check if proposedAgent is not ourselves
	if proposedAgent == ga.Name {
		return
	}

	ActionScoresForHero := ga.ActionsByGoal[proposedAgentHero.GetHeroType()]

	// Find Action with highest scores
	for _, actions := range ActionScoresForHero {
		sort.SliceStable(actions, func(i, j int) bool {
			return actions[i].Score > actions[j].Score
		})
	}

	// Create a slice to store all actions with the highest score(s)
	var bestActions map[HeroGoal][]agents.RoundAction = make(map[HeroGoal][]agents.RoundAction)

	for heroGoal, actions := range ActionScoresForHero {
		if len(actions) == 0 {
			continue
		}
		topScore := actions[0].Score

		for _, action := range actions {
			if action.Score == topScore {
				bestAction := agents.RoundAction{
					Action:   action.Action,
					HeroType: action.HeroType,
				}
				bestActions[heroGoal] = append(bestActions[HeroGoal(heroGoal)], bestAction)
			} else {
				break
			}
		}
	}

	//fmt.Println(ga.Name, ": Best Actions for Agent ", proposedAgent, ": ", bestActions)

	// Check for action that corresponds to the agent's hero
	for _, action := range proposedActions {
		if action.HeroType == proposedAgentHero.GetHeroType() {
			// Check if action accomplishes goal

			accomplishGoal := ga.checkActionAccomplishesGoal(proposedAgentHero, action)
			if !accomplishGoal {
				ga.determineSimilarGoal(action, bestActions)
			} else {
				// if accomplished goal, award points

				alignsWithOurBestGoal := false
				bestGoals := ga.InferGoalForHero(ga.GetAssignedHero(), ga.heroesByType())
				if len(bestGoals) == 0 {
					return
				}
				ourBestGoal := bestGoals[0].Goal
				// Make alignsWithOurBestGoal true if the proposed action is in our best goal's best actions
				for _, act := range bestActions[ourBestGoal] {
					if act.Action == action.Action {
						alignsWithOurBestGoal = true
						break
					}
				}
				ga.TrustScores[proposedAgent] += 0.01
				if alignsWithOurBestGoal {
					ga.TrustScores[proposedAgent] += 0.005 // extra reward for aligning with our best goal
				}
				ga.TrustScores[proposedAgent] = math.Min(1.0, ga.TrustScores[proposedAgent]) //Cap at 1.0
				fmt.Println(ga.Name, ": Proposed Action from Agent ", proposedAgent, ": ", action, " accomplishes goal: ", accomplishGoal)
			}
			break
		}
	}
}

// We are overwriting this to track agents proposed actions
// HandleRequestRoundActionMessage
func (ga *Group1Agent) HandleRequestRoundActionMessage(msg *agents.RequestRoundActionMessage) {
	// Update Trust Score if playing game
	proposedAgent := ga.AgentUUIDtoName[msg.GetSender()]
	proposedActions := msg.ProposedRoundActions
	ga.UpdateTrustScore(proposedAgent, proposedActions)
	ga.BaseGameAgent.HandleRequestRoundActionMessage(msg)
}

// Track dictator actions
func (ga *Group1Agent) HandleReplyConfirmedRoundActionMessage(msg *agents.ReplyConfirmedRoundActionMessage) {
	if ga.VotingRules == "dictatorship" && ga.Role != agents.DictatorRole {

		// Need to build best actions
		heroes := ga.heroesByType()
		for _, h := range heroes {
			ga.updateMemoryFromHero(h)
		}

		goalChoices := ga.scoreGoalsForAllHeroes(heroes)
		ga.ListOfBestActions(goalChoices, heroes)

		proposedAgent := ga.AgentUUIDtoName[msg.GetSender()]
		proposedActions := []agents.RoundAction{msg.ConfirmedRoundAction}
		ga.UpdateTrustScore(proposedAgent, proposedActions)
	}
	ga.BaseGameAgent.HandleReplyConfirmedRoundActionMessage(msg)
}

// override this function to track who is playing the game at phase 2
func (ga *Group1Agent) HandleReplyConfirmedTeamMessage(msg *agents.ReplyConfirmedTeamMessage) {
	// who is playing game
	ga.PlayingAgentNames = msg.ConfirmedControllerNames
	ga.BaseGameAgent.HandleReplyConfirmedTeamMessage(msg)
}

func (ga *Group1Agent) HandleAcceptOrRejectDecisionMessage(msg *agents.AcceptOrRejectDecisionMessage) {
	// if rejecting, reduce trust score of proposer (this guy is going against the grp!)
	if !msg.Accept {
		proposedAgent := ga.AgentUUIDtoName[msg.GetSender()]
		ga.TrustScores[proposedAgent] -= 0.01

		ga.TrustScores[proposedAgent] = math.Max(0, ga.TrustScores[proposedAgent]) // Floor at 0.0
		fmt.Println(ga.Name, ": Rejected action proposed by Agent ", proposedAgent, ". Deducting trust score.")
	}
	ga.BaseGameAgent.HandleAcceptOrRejectDecisionMessage(msg)
}

// Function to decay trust scores over time
func (ga *Group1Agent) DecayTrustScores() {
	decayRate := 0.9999
	for agent, score := range ga.TrustScores {
		newScore := score * decayRate
		ga.TrustScores[agent] = newScore
	}
}

// Overwrite StartRound to initialize trust scores
func (ga *Group1Agent) StartPhase1(agentNames []string, numAgents int) {
	// Initialize trust scores for all playing agents
	if len(ga.TrustScores) == 0 {
		for _, name := range agentNames {
			ga.TrustScores[name] = 0.5 // Start at neutral trust
		}
	}
	ga.BaseGameAgent.StartPhase1(agentNames, numAgents)
}
