package agents

// ExperimentConfig carries optional overrides used by offline experiment harnesses.
// Leaving fields empty will keep the normal in-game behaviour.
type ExperimentConfig struct {
	ForceVotingRule  string
	ForceLootRule    string
	ForcePenaltyRule string
	Selfishness      float64
}
