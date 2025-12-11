package agents

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
)

const (
	// Base cost of a single vote step (evaluating one option).
	baseVoteOperationEnergy = 1
)

// create messages
func (bca *BaseGameAgent) GetRequestNominatePlayerMessage(agentNames []string) *RequestNominatePlayerMessage {
	return &RequestNominatePlayerMessage{
		BaseMessage: bca.CreateBaseMessage(),
		AgentNames:  agentNames,
	}
}

func (bca *BaseGameAgent) GetReplyPlayerNominationMessage(nominatedControllerNames []string) *ReplyPlayerNominationMessage {
	return &ReplyPlayerNominationMessage{
		BaseMessage:              bca.CreateBaseMessage(),
		NominatedControllerNames: nominatedControllerNames,
	}
}

func (bca *BaseGameAgent) GetReplyConfirmedTeamMessage(confirmedControllerNames []string) *ReplyConfirmedTeamMessage {
	return &ReplyConfirmedTeamMessage{
		BaseMessage:              bca.CreateBaseMessage(),
		ConfirmedControllerNames: confirmedControllerNames,
	}
}

func (bca *BaseGameAgent) GetRequestVoteMessage(voteType string, voteOptions []string) *RequestVoteMessage {
	return &RequestVoteMessage{
		BaseMessage: bca.CreateBaseMessage(),
		VoteType:    voteType,
		VoteOptions: voteOptions,
	}
}

func (bca *BaseGameAgent) GetReplyVoteMessage(voteType string, voteOption int) *ReplyVoteMessage {
	return &ReplyVoteMessage{
		BaseMessage: bca.CreateBaseMessage(),
		VoteType:    voteType,
		VoteOption:  voteOption,
		OptedOut:    false,
	}
}

func (bca *BaseGameAgent) GetReplyVoteOptOutMessage(voteType string) *ReplyVoteMessage {
	return &ReplyVoteMessage{
		BaseMessage: bca.CreateBaseMessage(),
		VoteType:    voteType,
		VoteOption:  -1,
		OptedOut:    true,
	}
}

func (bca *BaseGameAgent) GetRequestBordaRankingMessage(voteType string, voteOptions []string) *RequestVoteMessage {
	return &RequestVoteMessage{
		BaseMessage: bca.CreateBaseMessage(),
		VoteType:    voteType,
		VoteOptions: voteOptions,
	}
}

func (bca *BaseGameAgent) GetReplyBordaRankingMessage(voteType string, ranking []int) *CustomMessage {
	// Using CustomMessage to send ranking as a string
	rankingStr := fmt.Sprintf("%v", ranking)
	return &CustomMessage{
		BaseMessage: bca.CreateBaseMessage(),
		Payload:     fmt.Sprintf("%s:%s", voteType, rankingStr),
	}
}

func (bca *BaseGameAgent) GetAcknowledgeMessage(ackType string) *AcknowledgeMessage {
	return &AcknowledgeMessage{
		BaseMessage: bca.CreateBaseMessage(),
		Type:        ackType,
	}
}

func (bca *BaseGameAgent) GetCustomMessage(payload string) *CustomMessage {
	return &CustomMessage{
		BaseMessage: bca.CreateBaseMessage(),
		Payload:     payload,
	}
}

// === Energy helpers for voting ===
// Default opt-out logic; can be overridden via IGameAgent.ShouldParticipate
func (bca *BaseGameAgent) defaultShouldParticipate(cost int) bool {
	if bca.hero == nil || bca.hero.HasExited() {
		return false
	}
	energy := bca.GetEnergyBalance()
	if energy < cost {
		return false
	}
	// Keep at least 1 energy buffer so agents can still act.
	return (energy - cost) >= 1
}

// ShouldParticipate can be overridden by concrete agents to implement custom opt-out logic.
func (bca *BaseGameAgent) ShouldParticipate(cost int) bool {
	return bca.defaultShouldParticipate(cost)
}

func (bca *BaseGameAgent) spendEnergyForVote(voteType string, producedCount int) bool {
	cost := producedCount * baseVoteOperationEnergy

	participate := bca.defaultShouldParticipate(cost)
	if bca.Self != nil {
		participate = bca.Self.ShouldParticipate(cost)
	}
	if !participate {
		fmt.Printf("Agent %s opts out of %s to conserve energy (need %d, have %d)\n", bca.Name, voteType, cost, bca.GetEnergyBalance())
		return false
	}
	if !bca.SpendEnergy(cost) {
		fmt.Printf("Agent %s could not spend %d energy for %s (remaining %d)\n", bca.Name, cost, voteType, bca.GetEnergyBalance())
		return false
	}
	fmt.Printf("Agent %s spent %d energy for %s (remaining %d)\n", bca.Name, cost, voteType, bca.GetEnergyBalance())
	return true
}

// Dictator decisions must always be taken; spend energy if possible, otherwise burn what's left.
func (bca *BaseGameAgent) spendEnergyForDictatorDecision(voteType string, producedCount int) {
	cost := producedCount * baseVoteOperationEnergy

	current := bca.GetEnergyBalance()
	if current >= cost && bca.SpendEnergy(cost) {
		fmt.Printf("Dictator %s: spent %d energy for %s (remaining %d)\n", bca.Name, cost, voteType, bca.GetEnergyBalance())
	} else if current > 0 {
		// Force spend remaining energy even if below the nominal cost
		bca.SetEnergyBalance(0)
		fmt.Printf("Dictator %s: insufficient energy (%d/%d) for %s; spent remaining energy, now 0\n", bca.Name, current, cost, voteType)
	} else {
		fmt.Printf("Dictator %s: no energy left for %s; proceeding with decision (remaining 0)\n", bca.Name, voteType) //should never happen
	}
}

func (bca *BaseGameAgent) voteRepliesExpected() int {
	expected := len(bca.ChairResults)
	if expected == 0 {
		expected = 4 // default to original team size
	}
	if expected > 0 {
		expected-- // exclude the leader who will add their own vote later
	}
	return expected
}

func (bca *BaseGameAgent) sendOptOutCustom(voteType string) {
	msg := bca.GetCustomMessage(fmt.Sprintf("optout:%s", voteType))
	bca.BroadcastSynchronousMessage(msg)
}

// handle messages
func (bca *BaseGameAgent) HandleRequestNominatePlayerMessage(msg *RequestNominatePlayerMessage) {
	agentNames := msg.AgentNames
	agentNames = bca.Self.NominatePlayers(agentNames)
	// send reply with agentNames
	fmt.Printf("Agent %s: Nominating players: %v\n", bca.Name, agentNames)
	replyMsg := bca.GetReplyPlayerNominationMessage(agentNames)
	bca.BroadcastSynchronousMessage(replyMsg)
}

func (bca *BaseGameAgent) HandleReplyPlayerNominationMessage(msg *ReplyPlayerNominationMessage) {

	// If Chair, tally votes
	if bca.Role == ChairRole {
		// tally votes via Borda count
		for i, name := range msg.NominatedControllerNames {
			bca.ChairCountMap[name] += len(msg.NominatedControllerNames) - i
		}
		bca.ChairCountVoteReplies++

		// if voting is complete, tally votes and get top 4
		if bca.ChairCountVoteReplies == bca.ChairCountNumAgents {
			// tally votes
			type kv struct {
				Key   string
				Value int
			}
			var ss []kv
			for k, v := range bca.ChairCountMap {
				ss = append(ss, kv{k, v})
			}
			// sort by value
			sort.Slice(ss, func(i, j int) bool {
				return ss[i].Value > ss[j].Value
			})
			// get top 4
			bca.ChairResults = []string{}
			for i := 0; i < 4 && i < len(ss); i++ {
				bca.ChairResults = append(bca.ChairResults, ss[i].Key)
			}
			fmt.Printf("Chair %s: Team Nomination Results: %v\n", bca.Name, bca.ChairResults)

			// send confirmed team message
			confirmMsg := bca.GetReplyConfirmedTeamMessage(bca.ChairResults)
			bca.BroadcastSynchronousMessage(confirmMsg)
			bca.SignalMessagingComplete()

			// Change role if chosen as controller leader
			if len(bca.ChairResults) > 0 && bca.ChairResults[0] == bca.Name {
				bca.SetRole(ControllerLeaderRole)
				fmt.Printf("Chair %s: Acknowledged role as controller leader\n", bca.Name)
				bca.ChairPhase1Ready++
			} else {
				// Change role if chosen as controller
				for _, agName := range bca.ChairResults {
					if agName == bca.Name {
						bca.SetRole(ControllerRole)
						fmt.Printf("Chair %s: Acknowledged role as controller\n", bca.Name)
						bca.ChairPhase1Ready++
						break
					}
				}
			}

			// if chairPhase1Ready is 4, signal to server
			if bca.ChairPhase1Ready >= len(bca.ChairResults) {
				fmt.Printf("Chair %s: All controllers have acknowledged their roles.\n", bca.Name)
				// signal to server that nomination phase is complete
				bca.SignalMessagingComplete()
			}
		}
	} else if bca.Role == VoterRole {
		// non-chair agents keep track of others votes if needed
	}
}

func (bca *BaseGameAgent) HandleReplyConfirmedTeamMessage(msg *ReplyConfirmedTeamMessage) {
	// Save controller list for later use
	bca.ChairResults = msg.ConfirmedControllerNames

	// Change role if chosen as controller leader
	if len(msg.ConfirmedControllerNames) > 0 && msg.ConfirmedControllerNames[0] == bca.Name {
		bca.SetRole(ControllerLeaderRole)
		fmt.Printf("Agent %s: Acknowledged role as controller leader\n", bca.Name)

		// inform chair that role has been acknowledged
		ackMsg := bca.GetAcknowledgeMessage("controller_acknowledged")
		bca.SendSynchronousMessage(ackMsg, msg.GetSender())
		bca.SignalMessagingComplete()

	} else {
		// Change role if chosen as controller
		for _, agName := range msg.ConfirmedControllerNames {
			if agName == bca.Name {
				bca.SetRole(ControllerRole)
				fmt.Printf("Agent %s: Acknowledged role as controller\n", bca.Name)

				// inform chair that role has been acknowledged
				ackMsg := bca.GetAcknowledgeMessage("controller_acknowledged")
				bca.SendSynchronousMessage(ackMsg, msg.GetSender())
				bca.SignalMessagingComplete()
				break
			}
		}
	}
}

func (bca *BaseGameAgent) HandleRequestVoteMessage(msg *RequestVoteMessage) {
	// For controller or controller_leader, vote based on type
	if bca.Role == ControllerRole || bca.Role == ControllerLeaderRole {
		switch msg.VoteType {
		case "voting_rules_borda":
			if !bca.spendEnergyForVote(msg.VoteType, len(msg.VoteOptions)) {
				bca.sendOptOutCustom(msg.VoteType)
				bca.SignalMessagingComplete()
				return
			}
			// Rank all 3 options using Borda
			ranking := bca.Self.DecideRulesRanked("voting_rules", msg.VoteOptions)
			fmt.Printf("Controller %s: Borda ranking for voting rules: %v\n", bca.Name, ranking)
			replyMsg := bca.GetReplyBordaRankingMessage(msg.VoteType, ranking)
			bca.BroadcastSynchronousMessage(replyMsg)
			bca.SignalMessagingComplete()
		case "dictator_election_borda":
			// Only non-leader controllers respond - leader will add their own ranking after collecting others
			if bca.Role == ControllerRole {
				if !bca.spendEnergyForVote(msg.VoteType, len(msg.VoteOptions)) {
					bca.sendOptOutCustom(msg.VoteType)
					bca.SignalMessagingComplete()
					return
				}
				// Rank the 4 controllers for dictator election
				ranking := bca.Self.RankDictatorCandidates(msg.VoteOptions)
				fmt.Printf("Controller %s: Borda ranking for dictator: %v\n", bca.Name, ranking)
				replyMsg := bca.GetReplyBordaRankingMessage(msg.VoteType, ranking)
				bca.BroadcastSynchronousMessage(replyMsg)
				bca.SignalMessagingComplete()
			}
		case "loot_distribution":
			if bca.VotingRules == "ranked_choice" {
				if !bca.spendEnergyForVote(msg.VoteType, len(msg.VoteOptions)) {
					bca.sendOptOutCustom("loot_distribution_borda")
					bca.SignalMessagingComplete()
					return
				}
				// Use Borda ranking for ranked choice voting
				ranking := bca.Self.DecideRulesRanked("loot_distribution", msg.VoteOptions)
				fmt.Printf("Controller %s: Borda ranking for loot distribution: %v\n", bca.Name, ranking)
				replyMsg := bca.GetReplyBordaRankingMessage("loot_distribution_borda", ranking)
				bca.BroadcastSynchronousMessage(replyMsg)
			} else {
				if !bca.spendEnergyForVote(msg.VoteType, 1) {
					replyMsg := bca.GetReplyVoteOptOutMessage(msg.VoteType)
					bca.BroadcastSynchronousMessage(replyMsg)
					bca.SignalMessagingComplete()
					return
				}
				// Use simple voting for simple_majority
				voteOption := bca.Self.DecideRulesMajority(msg.VoteType, msg.VoteOptions)
				fmt.Printf("Controller %s: Voting on loot distribution, selected option %d\n", bca.Name, voteOption)
				replyMsg := bca.GetReplyVoteMessage(msg.VoteType, voteOption)
				bca.BroadcastSynchronousMessage(replyMsg)
			}

			bca.SignalMessagingComplete()
		case "penalty":
			if bca.VotingRules == "ranked_choice" {
				if !bca.spendEnergyForVote(msg.VoteType, len(msg.VoteOptions)) {
					bca.sendOptOutCustom("penalty_borda")
					bca.SignalMessagingComplete()
					return
				}
				// Use Borda ranking for ranked choice voting
				ranking := bca.Self.DecideRulesRanked("penalty", msg.VoteOptions)
				fmt.Printf("Controller %s: Borda ranking for penalty: %v\n", bca.Name, ranking)
				replyMsg := bca.GetReplyBordaRankingMessage("penalty_borda", ranking)
				bca.BroadcastSynchronousMessage(replyMsg)
			} else {
				if !bca.spendEnergyForVote(msg.VoteType, 1) {
					replyMsg := bca.GetReplyVoteOptOutMessage(msg.VoteType)
					bca.BroadcastSynchronousMessage(replyMsg)
					bca.SignalMessagingComplete()
					return
				}
				// Use simple voting for simple_majority
				voteOption := bca.Self.DecideRulesMajority(msg.VoteType, msg.VoteOptions)
				fmt.Printf("Controller %s: Voting on penalty, selected option %d\n", bca.Name, voteOption)
				replyMsg := bca.GetReplyVoteMessage(msg.VoteType, voteOption)
				bca.BroadcastSynchronousMessage(replyMsg)
			}
			bca.SignalMessagingComplete()
		default:
			// default: do nothing
		}
	} else if bca.Role == DictatorRole {
		// Dictator decides unilaterally for all votes
		switch msg.VoteType {
		case "loot_distribution":
			bca.spendEnergyForDictatorDecision(msg.VoteType, 1)
			winner := bca.Self.DecideDictatorWinner("loot_distribution", msg.VoteOptions)
			fmt.Printf("Dictator %s: Deciding loot distribution: %s\n", bca.Name, msg.VoteOptions[winner])
			bca.SetLootRule(msg.VoteOptions[winner])
			confirmMsg := bca.GetReplyVoteMessage("loot_distribution_confirm", winner)
			bca.BroadcastSynchronousMessage(confirmMsg)
			bca.SignalMessagingComplete()

		case "penalty":
			bca.spendEnergyForDictatorDecision(msg.VoteType, 1)

			winner := bca.Self.DecideDictatorWinner("penalty", msg.VoteOptions)
			bca.PenaltyRule = msg.VoteOptions[winner]
			fmt.Printf("Dictator %s: Deciding penalty: %s\n", bca.Name, msg.VoteOptions[winner])
			confirmMsg := bca.GetReplyVoteMessage("penalty_confirm", winner)
			bca.BroadcastSynchronousMessage(confirmMsg)
			bca.SignalMessagingComplete()
		default:
			// default: do nothing
		}
	}
}

func (bca *BaseGameAgent) HandleReplyVoteMessage(msg *ReplyVoteMessage) {
	// For controller leader, tally votes
	if bca.Role == ControllerLeaderRole {
		switch msg.VoteType {
		case "loot_distribution":
			// Tally votes for each option
			if !msg.OptedOut && msg.VoteOption >= 0 {
				bca.TeamLeaderLootTally[msg.VoteOption]++
			}
			bca.TeamLeaderVoteReplies[1]++
			expected := bca.voteRepliesExpected()

			// If all votes received, vote and announce result
			if bca.TeamLeaderVoteReplies[1] >= expected {

				// self vote
				if bca.spendEnergyForVote(msg.VoteType, 1) {
					selfVote := bca.Self.DecideRulesMajority(msg.VoteType, bca.TeamLeaderLootOptions[:])
					bca.TeamLeaderLootTally[selfVote]++
					fmt.Printf("Controller Leader %s: Voting on loot distribution, selected option %d\n", bca.Name, selfVote)
				} else {
					fmt.Printf("Controller Leader %s: Skipping own vote for loot distribution to conserve energy\n", bca.Name)
				}

				fmt.Printf("Controller Leader %s: All votes received for loot distribution. Tally: %v\n", bca.Name, bca.TeamLeaderLootTally)

				// Determine winning option
				winner := bca.DecideMajority(msg.VoteType, bca.TeamLeaderLootTally[:])

				bca.SetLootRule(bca.TeamLeaderLootOptions[winner])
				fmt.Printf("Controller Leader %s: Loot distribution decided: %s\n", bca.Name, bca.TeamLeaderLootOptions[winner])
				// Broadcast result to all controllers
				bca.TeamLeaderVoteReplies[1] = 0 // reset for acknowledgements
				confirmMsg := bca.GetReplyVoteMessage("loot_distribution_confirm", winner)
				bca.BroadcastSynchronousMessage(confirmMsg)
				bca.SignalMessagingComplete()
			}
		case "penalty":
			// Tally votes for each option
			if !msg.OptedOut && msg.VoteOption >= 0 {
				bca.TeamLeaderPenaltyTally[msg.VoteOption]++
			}
			bca.TeamLeaderVoteReplies[2]++
			expected := bca.voteRepliesExpected()

			// If all votes received, vote and announce result
			if bca.TeamLeaderVoteReplies[2] >= expected {

				// self vote
				if bca.spendEnergyForVote(msg.VoteType, 1) {
					selfVote := bca.Self.DecideRulesMajority(msg.VoteType, bca.TeamLeaderPenaltyOptions[:])
					bca.TeamLeaderPenaltyTally[selfVote]++
					fmt.Printf("Controller Leader %s: Voting on penalty, selected option %d\n", bca.Name, selfVote)
				} else {
					fmt.Printf("Controller Leader %s: Skipping own vote for penalty to conserve energy\n", bca.Name)
				}

				fmt.Printf("Controller Leader %s: All votes received for penalty. Tally: %v\n", bca.Name, bca.TeamLeaderPenaltyTally)

				// Determine winning option
				winner := bca.DecideMajority(msg.VoteType, bca.TeamLeaderPenaltyTally[:])
				bca.PenaltyRule = bca.TeamLeaderPenaltyOptions[winner]

				fmt.Printf("Controller Leader %s: Penalty decided: %s\n", bca.Name, bca.TeamLeaderPenaltyOptions[winner])

				// Broadcast result to all controllers
				bca.TeamLeaderVoteReplies[2] = 0 // reset for acknowledgements
				confirmMsg := bca.GetReplyVoteMessage("penalty_confirm", winner)
				bca.BroadcastSynchronousMessage(confirmMsg)
				bca.SignalMessagingComplete()
			}
		default:
			// default: do nothing
		}
	} else {
		// For controllers, receive confirmed vote result
		switch msg.VoteType {
		case "voting_rules_confirm":
			bca.VotingRules = bca.TeamLeaderVoteRuleOptions[msg.VoteOption]
			fmt.Printf("Controller %s: Received confirmed voting rules: %s\n", bca.Name, bca.VotingRules)
			// acknowledge to leader
			ackMsg := bca.GetAcknowledgeMessage("voting_rules_acknowledged")
			bca.SendSynchronousMessage(ackMsg, msg.GetSender())
			bca.SignalMessagingComplete()
		case "loot_distribution_confirm":
			fmt.Printf("Controller %s: Received confirmed loot distribution: %s\n", bca.Name, bca.TeamLeaderLootOptions[msg.VoteOption])
			bca.SetLootRule(bca.TeamLeaderLootOptions[msg.VoteOption])
			// acknowledge to leader
			ackMsg := bca.GetAcknowledgeMessage("loot_distribution_acknowledged")
			bca.SendSynchronousMessage(ackMsg, msg.GetSender())
			bca.SignalMessagingComplete()
		case "penalty_confirm":
			fmt.Printf("Controller %s: Received confirmed penalty: %s\n", bca.Name, bca.TeamLeaderPenaltyOptions[msg.VoteOption])
			bca.PenaltyRule = bca.TeamLeaderPenaltyOptions[msg.VoteOption]
			// acknowledge to leader
			ackMsg := bca.GetAcknowledgeMessage("penalty_acknowledged")
			bca.SendSynchronousMessage(ackMsg, msg.GetSender())
			bca.SignalMessagingComplete()
		default:
			// default: do nothing
		}
	}
}

func (bca *BaseGameAgent) HandleAcknowledgeMessage(msg *AcknowledgeMessage) {
	// for chair, count acknowledgements
	if bca.Role == ChairRole && msg.Type == "controller_acknowledged" {
		bca.ChairPhase1Ready++
	}
	// for controller leader, count acknowledgements
	if bca.Role == ControllerLeaderRole {
		switch msg.Type {
		case "voting_rules_acknowledged":
			bca.TeamLeaderVoteReplies[0]++
			if bca.TeamLeaderVoteReplies[0] >= bca.voteRepliesExpected() {
				fmt.Printf("Controller Leader %s: All controllers have acknowledged voting rules.\n", bca.Name)
			}
		case "loot_distribution_acknowledged":
			bca.TeamLeaderVoteReplies[1]++
			if bca.TeamLeaderVoteReplies[1] >= bca.voteRepliesExpected() {
				fmt.Printf("Controller Leader %s: All controllers have acknowledged loot distribution.\n", bca.Name)
			}
		case "penalty_acknowledged":
			bca.TeamLeaderVoteReplies[2]++
			if bca.TeamLeaderVoteReplies[2] >= bca.voteRepliesExpected() {
				fmt.Printf("Controller Leader %s: All controllers have acknowledged penalty.\n", bca.Name)
			}
		}
	}
}

func (bca *BaseGameAgent) HandleCustomMessage(msg *CustomMessage) {
	// Handle dictator_elected message (all controllers)
	if strings.HasPrefix(msg.Payload, "dictator_elected:") {
		if bca.Role == ControllerRole || bca.Role == ControllerLeaderRole {
			electedName := msg.Payload[17:]
			bca.ElectedDictator = electedName
			fmt.Printf("%s %s: Dictator elected: %s\n", RoleName[bca.Role], bca.Name, electedName)

			// If this agent is the elected dictator, change role
			if electedName == bca.Name {
				bca.SetRole(DictatorRole)
				bca.VotingRules = "dictatorship"
				// The expected number of proposals to be received by a dictator will only be its OWN vote
				bca.ChairExpectedActionProposals = 1
				fmt.Printf("%s %s: I am now the Dictator\n", RoleName[bca.Role], bca.Name)

				// Dictator decides loot distribution unilaterally
				bca.spendEnergyForDictatorDecision("loot_distribution", 1)
				lootWinner := bca.Self.DecideDictatorWinner("loot_distribution", bca.TeamLeaderLootOptions[:])
				fmt.Printf("Dictator %s: Deciding loot distribution: %s\n", bca.Name, bca.TeamLeaderLootOptions[lootWinner])
				bca.SetLootRule(bca.TeamLeaderLootOptions[lootWinner])
				lootConfirmMsg := bca.GetReplyVoteMessage("loot_distribution_confirm", lootWinner)
				bca.BroadcastSynchronousMessage(lootConfirmMsg)

				// Dictator decides penalty unilaterally
				bca.spendEnergyForDictatorDecision("penalty", 1)
				penaltyWinner := bca.Self.DecideDictatorWinner("penalty", bca.TeamLeaderPenaltyOptions[:])
				fmt.Printf("Dictator %s: Deciding penalty: %s\n", bca.Name, bca.TeamLeaderPenaltyOptions[penaltyWinner])
				bca.PenaltyRule = bca.TeamLeaderPenaltyOptions[penaltyWinner]
				penaltyConfirmMsg := bca.GetReplyVoteMessage("penalty_confirm", penaltyWinner)
				bca.BroadcastSynchronousMessage(penaltyConfirmMsg)
			}
			bca.SignalMessagingComplete()
		}
		return
	}

	if bca.Role != ControllerLeaderRole || len(msg.Payload) == 0 {
		return
	}

	if strings.HasPrefix(msg.Payload, "optout:") {
		voteType := strings.TrimPrefix(msg.Payload, "optout:")
		switch voteType {
		case "voting_rules_borda":
			bca.TeamLeaderVoteRuleBordaReplies++
			fmt.Printf("Controller Leader %s: Opt-out received for %s (%d/%d)\n", bca.Name, voteType, bca.TeamLeaderVoteRuleBordaReplies, bca.voteRepliesExpected())
			bca.finalizeVotingRulesBorda()
		case "dictator_election_borda":
			bca.TeamLeaderDictatorBordaReplies++
			fmt.Printf("Controller Leader %s: Opt-out received for %s (%d/%d)\n", bca.Name, voteType, bca.TeamLeaderDictatorBordaReplies, bca.voteRepliesExpected())
			bca.finalizeDictatorElectionBorda()
		case "loot_distribution_borda":
			bca.TeamLeaderLootBordaReplies++
			fmt.Printf("Controller Leader %s: Opt-out received for %s (%d/%d)\n", bca.Name, voteType, bca.TeamLeaderLootBordaReplies, bca.voteRepliesExpected())
			bca.finalizeLootDistributionBorda()
		case "penalty_borda":
			bca.TeamLeaderPenaltyBordaReplies++
			fmt.Printf("Controller Leader %s: Opt-out received for %s (%d/%d)\n", bca.Name, voteType, bca.TeamLeaderPenaltyBordaReplies, bca.voteRepliesExpected())
			bca.finalizePenaltyBorda()
		}
		return
	}

	switch {
	case strings.HasPrefix(msg.Payload, "voting_rules_borda:"):
		rankingStr := strings.TrimPrefix(msg.Payload, "voting_rules_borda:")
		rankingStr = strings.TrimPrefix(rankingStr, "[")
		var r0, r1, r2 int
		if _, err := fmt.Sscanf(rankingStr, "%d %d %d]", &r0, &r1, &r2); err == nil {
			ranking := []int{r0, r1, r2}

			// Process Borda ranking for voting rules
			for i, optionIdx := range ranking {
				if optionIdx < 3 {
					points := 3 - i
					bca.TeamLeaderVoteRuleBordaScores[optionIdx] += points
				}
			}
			bca.TeamLeaderVoteRuleBordaReplies++

			fmt.Printf("Controller Leader %s: Received ranking %v, replies: %d/%d\n", bca.Name, ranking, bca.TeamLeaderVoteRuleBordaReplies, bca.voteRepliesExpected())
			bca.finalizeVotingRulesBorda()
		} else {
			fmt.Printf("Controller Leader %s: Error parsing ranking: %v\n", bca.Name, err)
		}
	case strings.HasPrefix(msg.Payload, "dictator_election_borda:["):
		// Extract ranking from payload for dictator election
		rankingStr := strings.TrimPrefix(msg.Payload, "dictator_election_borda:")
		rankingStr = strings.TrimPrefix(rankingStr, "[")
		var r0, r1, r2, r3 int
		if _, err := fmt.Sscanf(rankingStr, "%d %d %d %d]", &r0, &r1, &r2, &r3); err == nil {
			ranking := []int{r0, r1, r2, r3}

			// ranking[i] is the position where agent i is ranked
			// Lower position = higher preference, so points = 3 - ranking[i]
			for agentIdx, position := range ranking {
				if agentIdx < len(bca.ChairResults) {
					controllerName := bca.ChairResults[agentIdx]
					points := 3 - position
					bca.TeamLeaderDictatorBordaScores[controllerName] += points
				} else {
					fmt.Printf("Controller Leader %s: ERROR - agentIdx %d >= len(ChairResults) %d\n", bca.Name, agentIdx, len(bca.ChairResults))
				}
			}
			bca.TeamLeaderDictatorBordaReplies++

			fmt.Printf("Controller Leader %s: Received dictator ranking %v, replies: %d/%d\n", bca.Name, ranking, bca.TeamLeaderDictatorBordaReplies, bca.voteRepliesExpected())
			bca.finalizeDictatorElectionBorda()
		} else {
			fmt.Printf("Controller Leader %s: Error parsing dictator ranking: %v\n", bca.Name, err)
		}
	case strings.HasPrefix(msg.Payload, "loot_distribution_borda:["):
		// Handle Borda rankings for loot distribution (ranked choice voting)
		rankingStr := strings.TrimPrefix(msg.Payload, "loot_distribution_borda:")
		rankingStr = strings.TrimPrefix(rankingStr, "[")
		var r0, r1, r2 int
		if _, err := fmt.Sscanf(rankingStr, "%d %d %d]", &r0, &r1, &r2); err == nil {
			ranking := []int{r0, r1, r2}

			// Process Borda ranking for loot distribution
			for i, optionIdx := range ranking {
				if optionIdx < 3 {
					points := 3 - i
					bca.TeamLeaderLootBordaScores[optionIdx] += points
				}
			}
			bca.TeamLeaderLootBordaReplies++

			fmt.Printf("Controller Leader %s: Received loot ranking %v, replies: %d/%d\n", bca.Name, ranking, bca.TeamLeaderLootBordaReplies, bca.voteRepliesExpected())
			bca.finalizeLootDistributionBorda()
		} else {
			fmt.Printf("Controller Leader %s: Error parsing loot ranking: %v\n", bca.Name, err)
		}
	case strings.HasPrefix(msg.Payload, "penalty_borda:"):
		// Handle Borda rankings for penalty (ranked choice voting)
		rankingStr := strings.TrimPrefix(msg.Payload, "penalty_borda:")
		rankingStr = strings.TrimPrefix(rankingStr, "[")
		var r0, r1, r2 int
		if _, err := fmt.Sscanf(rankingStr, "%d %d %d]", &r0, &r1, &r2); err == nil {
			ranking := []int{r0, r1, r2}

			// Process Borda ranking for penalty
			for i, optionIdx := range ranking {
				if optionIdx < 3 {
					points := 3 - i
					bca.TeamLeaderPenaltyBordaScores[optionIdx] += points
				}
			}
			bca.TeamLeaderPenaltyBordaReplies++

			fmt.Printf("Controller Leader %s: Received penalty ranking %v, replies: %d/%d\n", bca.Name, ranking, bca.TeamLeaderPenaltyBordaReplies, bca.voteRepliesExpected())
			bca.finalizePenaltyBorda()
		} else {
			fmt.Printf("Controller Leader %s: Error parsing penalty ranking: %v\n", bca.Name, err)
		}
	}
}

// interact with server

// phase 1 start
func (bca *BaseGameAgent) StartPhase1(agentNames []string, numAgents int) {
	if bca.Role == ChairRole {
		fmt.Printf("Chair %s: Starting team nominations\n", bca.Name)
		bca.ChairCountNumAgents = numAgents
		bca.ChairCountVoteReplies = 0
		bca.ChairResults = []string{}
		bca.ChairPhase1Ready = 0
		// reset chair count map
		bca.ChairCountMap = make(map[string]int)
		// first create req message
		reqMsg := bca.GetRequestNominatePlayerMessage(agentNames)
		// broadcast to all agents
		bca.BroadcastSynchronousMessage(reqMsg)
		// signal to server that nomination phase is starting
		bca.SignalMessagingComplete()
	} else {
		// non-chair agents do nothing
		bca.SignalMessagingComplete()
	}
}

// phase 2 start
func (bca *BaseGameAgent) StartPhase2() {
	cfg := bca.experimentConfig
	if cfg != nil {
		if cfg.ForceVotingRule != "" {
			bca.VotingRules = cfg.ForceVotingRule
		}
		if cfg.ForceLootRule != "" {
			bca.SetLootRule(cfg.ForceLootRule)
		}
		if cfg.ForcePenaltyRule != "" {
			bca.PenaltyRule = cfg.ForcePenaltyRule
		}
	}

	if bca.Role == ControllerLeaderRole {
		fmt.Printf("Controller Leader %s: Starting phase 2\n", bca.Name)

		// Reset vote tallies and replies
		bca.TeamLeaderVoteRuleTally = [3]int{0, 0, 0}
		bca.TeamLeaderVoteReplies = [4]int{0, 0, 0, 0}
		bca.TeamLeaderLootTally = [3]int{0, 0, 0}
		bca.TeamLeaderPenaltyTally = [3]int{0, 0, 0}

		// Reset Borda counters
		bca.TeamLeaderVoteRuleBordaScores = [3]int{0, 0, 0}
		bca.TeamLeaderVoteRuleBordaReplies = 0
		bca.TeamLeaderLootBordaScores = [3]int{0, 0, 0}
		bca.TeamLeaderLootBordaReplies = 0
		bca.TeamLeaderPenaltyBordaScores = [3]int{0, 0, 0}
		bca.TeamLeaderPenaltyBordaReplies = 0

		// Forced voting rule path for experiments
		if cfg != nil && cfg.ForceVotingRule != "" {
			bca.VotingRules = cfg.ForceVotingRule

			if bca.VotingRules == "dictatorship" {
				dictator := bca.Name
				if len(bca.ChairResults) > 0 {
					dictator = bca.ChairResults[0]
				}
				dictatorMsg := bca.GetCustomMessage(fmt.Sprintf("dictator_elected:%s", dictator))
				bca.BroadcastSynchronousMessage(dictatorMsg)
				// Broadcast does not reach the sender, so explicitly deliver the dictator message
				// to ourselves to ensure the elected dictator applies the role and decides rules.
				bca.SendSynchronousMessage(dictatorMsg, bca.GetID())
			} else {
				lootReqMsg := bca.GetRequestVoteMessage("loot_distribution", bca.TeamLeaderLootOptions[:])
				bca.BroadcastSynchronousMessage(lootReqMsg)

				penaltyReqMsg := bca.GetRequestVoteMessage("penalty", bca.TeamLeaderPenaltyOptions[:])
				bca.BroadcastSynchronousMessage(penaltyReqMsg)
			}

			bca.SignalMessagingComplete()
			return
		}

		// Start with First Vote Item
		// 1. Voting rules in game - using Borda count
		fmt.Printf("Controller Leader %s: Gathering Borda rankings for voting rules...\n", bca.Name)
		bca.TeamLeaderVoteRuleBordaScores = [3]int{0, 0, 0}
		bca.TeamLeaderVoteRuleBordaReplies = 0
		voteRulesReqMsg := bca.GetRequestBordaRankingMessage("voting_rules_borda", bca.TeamLeaderVoteRuleOptions[:])
		bca.BroadcastSynchronousMessage(voteRulesReqMsg)
		if bca.voteRepliesExpected() == 0 {
			bca.finalizeVotingRulesBorda()
		}

		// Note: Loot distribution and penalty votes will be initiated after voting rules are decided
		// If dictatorship wins, the dictator will decide
		// Otherwise, normal voting will proceed

	} else {
		// non-controller leader agents do nothing
	}
}

// Other Server Functions

func (bca *BaseGameAgent) GetChairPhase1Ready() int {
	return bca.ChairPhase1Ready
}

func (bca *BaseGameAgent) GetName() string {
	return bca.Name
}

func (bca *BaseGameAgent) GetChairCountMap() map[string]int {
	return bca.ChairCountMap
}

func (bca *BaseGameAgent) GetChairResults() []string {
	return bca.ChairResults
}

func (bca *BaseGameAgent) SetRole(role Role) {
	bca.Role = role
}

//////////////////////////////////////// Helper function/////////////////////////////////////
// majority helpers

func (bca *BaseGameAgent) DecideMajority(voteType string, tally []int) int {
	maxVotes := -1
	winner := -1
	for i, v := range tally {
		if v > maxVotes {
			maxVotes = v
			winner = i
		}
	}
	// Check and record ties
	tiedOptions := []int{}
	tiecount := 0
	for i, v := range tally {
		if v == maxVotes {
			tiecount++
			tiedOptions = append(tiedOptions, i)
		}
	}
	if tiecount > 1 {
		winner = bca.Self.ResolveTie(voteType, tiedOptions)
		fmt.Printf("Controller Leader %s: Tie detected in majority vote among options, option %d chosen to break tie\n", bca.Name, winner)
	}

	return winner
}

func (bca *BaseGameAgent) DecideBordaWinner(voteType string, scores [3]int) int {
	winner := 0
	maxScore := scores[0]

	for i := 1; i < len(scores); i++ {
		if scores[i] > maxScore {
			maxScore = scores[i]
			winner = i
		}
	}

	// Check and record ties
	tiedOptions := []int{}
	tiecount := 0
	for i, v := range scores {
		if v == maxScore {
			tiecount++
			tiedOptions = append(tiedOptions, i)
		}
	}
	if tiecount > 1 {
		winner = bca.Self.ResolveTie(voteType, tiedOptions)
		fmt.Printf("Controller Leader %s: Tie detected in Borda count among options, option %d chosen to break tie\n", bca.Name, winner)
	}

	return winner
}

////////////////////////////// FUNCTIONS TO BE DEFINED BY GROUPS //////////////////////////////////////////

// Override these in UserGameAgent to customize voting behavior

func (bca *BaseGameAgent) NominatePlayers(options []string) []string {
	// randomly reorder agent names
	rand.Shuffle(len(options), func(i, j int) {
		options[i], options[j] = options[j], options[i]
	})
	return options
}

func (bca *BaseGameAgent) DecideRulesMajority(voteType string, options []string) int {
	// voteType: "voting_rules", "loot_distribution", "penalty"
	// Default: random choice among options
	switch voteType {
	default:
		// randomly pick an option
		return rand.Intn(len(options))
	}
}

func (bca *BaseGameAgent) DecideRulesRanked(voteType string, voteoptions []string) []int {
	// voteType: "voting_rules", "loot_distribution", "penalty"
	// Default: random ranking for 3 voting rules
	switch voteType {
	default:
		ranking := []int{0, 1, 2}
		rand.Shuffle(len(ranking), func(i, j int) {
			ranking[i], ranking[j] = ranking[j], ranking[i]
		})
		return ranking
	}
}

// dicatorship helpers
func (bca *BaseGameAgent) DecideDictatorWinner(voteType string, options []string) int {
	// In a dictatorship, only the dictator (controller leader or "Dictator") decides.
	// voteType: "loot_distribution", "penalty"
	// Default: random choice among options
	switch voteType {
	default:
		winner := rand.Intn(len(options))
		fmt.Printf("Dictator %s: Chose option %d (%s)\n", bca.Name, winner, options[winner])
		return winner
	}
}

func (bca *BaseGameAgent) RankDictatorCandidates(candidates []string) []int {
	// Default: random ranking for 4 controller candidates
	ranking := []int{0, 1, 2, 3}
	rand.Shuffle(len(ranking), func(i, j int) {
		ranking[i], ranking[j] = ranking[j], ranking[i]
	})
	return ranking
}

// Helper Function to resolve ties by Team Leader, tied options are indicated by their indices
func (bca *BaseGameAgent) ResolveTie(voteType string, tiedOptions []int) int {
	// voteType: "voting_rules", "loot_distribution", "penalty"
	// Default: random choice among tied options
	switch voteType {
	default:
		// randomly pick one of the tied options
		choice := tiedOptions[rand.Intn(len(tiedOptions))]
		return choice
	}
}

func (bca *BaseGameAgent) ResolveDictatorTie(tiedCandidates []string) string {
	// Default: random choice among tied candidates
	choice := tiedCandidates[rand.Intn(len(tiedCandidates))]
	return choice
}

// === Borda finalisers ===
func (bca *BaseGameAgent) finalizeVotingRulesBorda() {
	expected := bca.voteRepliesExpected()
	if bca.TeamLeaderVoteRuleBordaReplies < expected {
		return
	}

	if bca.spendEnergyForVote("voting_rules_borda", len(bca.TeamLeaderVoteRuleOptions)) {
		leaderRanking := bca.DecideRulesRanked("voting_rules", bca.TeamLeaderVoteRuleOptions[:])
		fmt.Printf("Controller Leader %s: Own ranking: %v\n", bca.Name, leaderRanking)
		for i, optionIdx := range leaderRanking {
			points := 3 - i
			bca.TeamLeaderVoteRuleBordaScores[optionIdx] += points
		}
	} else {
		fmt.Printf("Controller Leader %s: Skipping own Borda ranking for voting rules to conserve energy\n", bca.Name)
	}

	fmt.Printf("Controller Leader %s: Borda scores for voting rules: %v\n", bca.Name, bca.TeamLeaderVoteRuleBordaScores)

	winner := bca.DecideBordaWinner("voting_rules", bca.TeamLeaderVoteRuleBordaScores)
	bca.VotingRules = bca.TeamLeaderVoteRuleOptions[winner]

	fmt.Printf("Controller Leader %s: Voting rules decided via Borda: %s\n", bca.Name, bca.VotingRules)

	// Inform all controllers of the voting rule outcome, even if dictatorship was chosen
	confirmMsg := bca.GetReplyVoteMessage("voting_rules_confirm", winner)
	bca.BroadcastSynchronousMessage(confirmMsg)

	if bca.VotingRules == "dictatorship" {
		fmt.Printf("Controller Leader %s: Dictatorship selected! Starting dictator election...\n", bca.Name)

		bca.TeamLeaderDictatorBordaScores = make(map[string]int)
		bca.TeamLeaderDictatorBordaReplies = 0

		dictatorElectionMsg := bca.GetRequestBordaRankingMessage("dictator_election_borda", bca.ChairResults)
		bca.BroadcastSynchronousMessage(dictatorElectionMsg)
	} else {
		fmt.Printf("Controller Leader %s: Starting loot distribution vote...\n", bca.Name)
		lootReqMsg := bca.GetRequestVoteMessage("loot_distribution", bca.TeamLeaderLootOptions[:])
		bca.BroadcastSynchronousMessage(lootReqMsg)

		fmt.Printf("Controller Leader %s: Starting penalty vote...\n", bca.Name)
		penaltyReqMsg := bca.GetRequestVoteMessage("penalty", bca.TeamLeaderPenaltyOptions[:])
		bca.BroadcastSynchronousMessage(penaltyReqMsg)
	}
}

func (bca *BaseGameAgent) finalizeDictatorElectionBorda() {
	expected := bca.voteRepliesExpected()
	if bca.TeamLeaderDictatorBordaReplies < expected {
		return
	}

	if bca.spendEnergyForVote("dictator_election_borda", len(bca.ChairResults)) {
		leaderRanking := bca.RankDictatorCandidates(bca.ChairResults)
		fmt.Printf("Controller Leader %s: Own dictator ranking: %v\n", bca.Name, leaderRanking)
		for agentIdx, position := range leaderRanking {
			if agentIdx < len(bca.ChairResults) {
				controllerName := bca.ChairResults[agentIdx]
				points := 3 - position
				bca.TeamLeaderDictatorBordaScores[controllerName] += points
			}
		}
	} else {
		fmt.Printf("Controller Leader %s: Skipping own dictator ranking to conserve energy\n", bca.Name)
	}

	fmt.Printf("Controller Leader %s: Dictator Borda scores: %v\n", bca.Name, bca.TeamLeaderDictatorBordaScores)

	maxScore := -1
	for name, score := range bca.TeamLeaderDictatorBordaScores {
		if score > maxScore {
			maxScore = score
			bca.ElectedDictator = name
		}
	}

	tieCount := 0
	for _, score := range bca.TeamLeaderDictatorBordaScores {
		if score == maxScore {
			tieCount++
		}
	}
	if tieCount > 1 {
		tiedCandidates := []string{}
		for name, score := range bca.TeamLeaderDictatorBordaScores {
			if score == maxScore {
				tiedCandidates = append(tiedCandidates, name)
			}
		}
		bca.ElectedDictator = bca.ResolveDictatorTie(tiedCandidates)
		fmt.Printf("Controller Leader %s: Tie detected in dictator election among %v. Resolved dictator: %s\n", bca.Name, tiedCandidates, bca.ElectedDictator)
	} else {
		fmt.Printf("Controller Leader %s: Elected dictator: %s\n", bca.Name, bca.ElectedDictator)
	}

	dictatorMsg := bca.GetCustomMessage(fmt.Sprintf("dictator_elected:%s", bca.ElectedDictator))
	bca.BroadcastSynchronousMessage(dictatorMsg)

	if bca.ElectedDictator == bca.Name {
		bca.SetRole(DictatorRole)
		bca.ChairExpectedActionProposals = 1
		fmt.Printf("dictator %s: I am now the Dictator!\n", bca.Name)

		bca.spendEnergyForDictatorDecision("loot_distribution", 1)
		lootWinner := bca.DecideDictatorWinner("loot_distribution", bca.TeamLeaderLootOptions[:])
		fmt.Printf("Dictator %s: Deciding loot distribution: %s\n", bca.Name, bca.TeamLeaderLootOptions[lootWinner])
		bca.SetLootRule(bca.TeamLeaderLootOptions[lootWinner])
		lootConfirmMsg := bca.GetReplyVoteMessage("loot_distribution_confirm", lootWinner)
		bca.BroadcastSynchronousMessage(lootConfirmMsg)

		bca.spendEnergyForDictatorDecision("penalty", 1)
		penaltyWinner := bca.DecideDictatorWinner("penalty", bca.TeamLeaderPenaltyOptions[:])
		fmt.Printf("Dictator %s: Deciding penalty: %s\n", bca.Name, bca.TeamLeaderPenaltyOptions[penaltyWinner])
		bca.PenaltyRule = bca.TeamLeaderPenaltyOptions[penaltyWinner]
		penaltyConfirmMsg := bca.GetReplyVoteMessage("penalty_confirm", penaltyWinner)
		bca.BroadcastSynchronousMessage(penaltyConfirmMsg)
	}

	bca.SignalMessagingComplete()
}

func (bca *BaseGameAgent) finalizeLootDistributionBorda() {
	expected := bca.voteRepliesExpected()
	if bca.TeamLeaderLootBordaReplies < expected {
		return
	}

	if bca.spendEnergyForVote("loot_distribution_borda", len(bca.TeamLeaderLootOptions)) {
		leaderRanking := bca.DecideRulesRanked("loot_distribution", bca.TeamLeaderLootOptions[:])
		fmt.Printf("Controller Leader %s: Own loot ranking: %v\n", bca.Name, leaderRanking)
		for i, optionIdx := range leaderRanking {
			points := 3 - i
			bca.TeamLeaderLootBordaScores[optionIdx] += points
		}
	} else {
		fmt.Printf("Controller Leader %s: Skipping own loot distribution ranking to conserve energy\n", bca.Name)
	}

	fmt.Printf("Controller Leader %s: Loot distribution Borda scores: %v\n", bca.Name, bca.TeamLeaderLootBordaScores)

	winner := bca.DecideBordaWinner("loot_distribution", bca.TeamLeaderLootBordaScores)
	bca.SetLootRule(bca.TeamLeaderLootOptions[winner])

	fmt.Printf("Controller Leader %s: Loot distribution decided: %s\n", bca.Name, bca.TeamLeaderLootOptions[winner])

	confirmMsg := bca.GetReplyVoteMessage("loot_distribution_confirm", winner)
	bca.BroadcastSynchronousMessage(confirmMsg)
}

func (bca *BaseGameAgent) finalizePenaltyBorda() {
	expected := bca.voteRepliesExpected()
	if bca.TeamLeaderPenaltyBordaReplies < expected {
		return
	}

	if bca.spendEnergyForVote("penalty_borda", len(bca.TeamLeaderPenaltyOptions)) {
		leaderRanking := bca.DecideRulesRanked("penalty", bca.TeamLeaderPenaltyOptions[:])
		fmt.Printf("Controller Leader %s: Own penalty ranking: %v\n", bca.Name, leaderRanking)
		for i, optionIdx := range leaderRanking {
			points := 3 - i
			bca.TeamLeaderPenaltyBordaScores[optionIdx] += points
		}
	} else {
		fmt.Printf("Controller Leader %s: Skipping own penalty ranking to conserve energy\n", bca.Name)
	}

	fmt.Printf("Controller Leader %s: Penalty Borda scores: %v\n", bca.Name, bca.TeamLeaderPenaltyBordaScores)

	winner := bca.DecideBordaWinner("penalty", bca.TeamLeaderPenaltyBordaScores)
	bca.PenaltyRule = bca.TeamLeaderPenaltyOptions[winner]

	fmt.Printf("Controller Leader %s: Penalty decided: %s\n", bca.Name, bca.TeamLeaderPenaltyOptions[winner])

	confirmMsg := bca.GetReplyVoteMessage("penalty_confirm", winner)
	bca.BroadcastSynchronousMessage(confirmMsg)
	bca.SignalMessagingComplete()
}
