package agents

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/MattSScott/basePlatformSOMAS/v2/pkg/agent"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	"github.com/jfgavin/SOMAS-CW-2025/infra"
)

type BaseGameAgent struct {
	// embed functionality of package
	*agent.BaseAgent[IGameAgent]

	// for phase 3
	RoundRole                  string
	ChairExpectedStepProposals int
	ChairReceiveStepProposals  int
	ChairStepScoreMap          map[string]int
	ChairStepByKey             map[string]RoundStep
}

func (bga *BaseGameAgent) GetRequestRoundStepMessage(proposedSteps []RoundStep) *RequestRoundStepMessage {
	return &RequestRoundStepMessage{
		BaseMessage:        bga.CreateBaseMessage(),
		ProposedRoundSteps: proposedSteps,
	}
}

func (bga *BaseGameAgent) GetReplyConfirmedRoundStepMessage(confirmedStep RoundStep) *ReplyConfirmedRoundStepMessage {
	return &ReplyConfirmedRoundStepMessage{
		BaseMessage:        bga.CreateBaseMessage(),
		ConfirmedRoundStep: confirmedStep,
	}
}

// small helper to create a stable map key for a RoundStep
func (bga *BaseGameAgent) roundStepKey(s RoundStep) string {
	return fmt.Sprintf("A=%v|D=%v|H=%v", s.Action, s.Dir, s.HeroType)
}

func (bga *BaseGameAgent) HandleRequestRoundStepMessage(msg *RequestRoundStepMessage) {

	// Only the CHAIR tallies and decides
	if bga.RoundRole != "chair" {
		return
	}

	fmt.Printf("Agent %s: Proposed steps (ranked):\n", msg.GetSender())
	for i, step := range msg.ProposedRoundSteps {
		fmt.Printf("  #%d -> Action=%v, Dir=%v, Hero=%v\n",
			i+1, infra.ActionName[step.Action], infra.MovementName[step.Dir], hero.HeroName[step.HeroType])
	}

	// Ensure chair-side state is initialised
	if bga.ChairStepScoreMap == nil {
		bga.ChairStepScoreMap = make(map[string]int)
	}
	if bga.ChairStepByKey == nil {
		bga.ChairStepByKey = make(map[string]RoundStep)
	}

	// Borda-style scoring: top ranked gets highest points
	n := len(msg.ProposedRoundSteps)
	for i, step := range msg.ProposedRoundSteps {
		key := bga.roundStepKey(step)
		bga.ChairStepScoreMap[key] += (n - i)
		// remember the struct for this key
		if _, ok := bga.ChairStepByKey[key]; !ok {
			bga.ChairStepByKey[key] = step
		}
	}

	bga.ChairReceiveStepProposals++

	// When all proposals are in, decide the winning step and broadcast
	if bga.ChairReceiveStepProposals == bga.ChairExpectedStepProposals {
		// find max-scoring step
		bestKey := ""
		bestScore := -1
		for k, v := range bga.ChairStepScoreMap {
			if v > bestScore {
				bestScore = v
				bestKey = k
			}
		}
		confirmed := bga.ChairStepByKey[bestKey]
		fmt.Printf("Chair %s: All proposals received. Winning step (score=%d): Action=%v, Dir=%v, Hero=%v\n",
			bga.GetID(), bestScore, infra.ActionName[confirmed.Action], infra.MovementName[confirmed.Dir], hero.HeroName[confirmed.HeroType])

		// Broadcast confirmed round step
		confirmMsg := bga.GetReplyConfirmedRoundStepMessage(confirmed)
		bga.BroadcastSynchronousMessage(confirmMsg)
		bga.SignalMessagingComplete()
	}
}

func (bga *BaseGameAgent) HandleReplyConfirmedRoundStepMessage(msg *ReplyConfirmedRoundStepMessage) {
	step := msg.ConfirmedRoundStep
	// Everyone logs what the chair decided.
	fmt.Printf("Agent %s: Confirmed round step -> Action=%v, Dir=%v, Hero=%v\n",
		bga.GetID(), infra.ActionName[step.Action], infra.MovementName[step.Dir], hero.HeroName[step.HeroType])
}

// DetermineChair selects a chair agent for the next iteration using the voting system's random choice approach.
func (bga *BaseGameAgent) DetermineChair(agents []IGameAgent) IGameAgent {
	if len(agents) == 0 {
		return nil
	}

	// Filter out nil entries
	candidates := make([]IGameAgent, 0, len(agents))
	for _, ag := range agents {
		if ag != nil {
			candidates = append(candidates, ag)
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	// Pick a random agent to be chair
	random := rand.New(rand.NewSource(time.Now().UnixNano()))
	chosen := candidates[random.Intn(len(candidates))]

	// Assign roles
	for _, ag := range candidates {
		if ag == chosen {
			ag.SetRoundRole("chair")
			fmt.Printf("Agent %s has been selected as the new chair of the round\n", ag.GetID())
			ag.ResetRoundChairStatus(len(candidates))
		} else {
			ag.SetRoundRole("player")
		}
	}

	return chosen
}

func (bga *BaseGameAgent) ResetRoundChairStatus(candidatesCnt int) {
	bga.ChairReceiveStepProposals = 0
	bga.ChairStepScoreMap = nil
	bga.ChairStepByKey = nil
	bga.ChairExpectedStepProposals = candidatesCnt
}

func (bga *BaseGameAgent) SetRoundRole(role string) {
	bga.RoundRole = role
}

// constructor for BaseGameAgent
func GetBaseGameAgent(funcs agent.IExposedServerFunctions[IGameAgent]) *BaseGameAgent {
	return &BaseGameAgent{
		BaseAgent: agent.CreateBaseAgent(funcs),
	}
}
