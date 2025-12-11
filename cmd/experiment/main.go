package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	"github.com/jfgavin/SOMAS-CW-2025/agents"
	"github.com/jfgavin/SOMAS-CW-2025/agents/group1"
	"github.com/jfgavin/SOMAS-CW-2025/hero"
	gameServer "github.com/jfgavin/SOMAS-CW-2025/server"
)

func main() {
	selfishnessValues := []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0}
	votingRules := []string{"dictatorship", "ranked_choice", "simple_majority"}

	allResults := []gameServer.GameResult{}

	for _, rule := range votingRules {
		for _, selfishness := range selfishnessValues {
			cfg := &agents.ExperimentConfig{
				ForceVotingRule: rule,
				Selfishness:     selfishness,
			}

			group1.SetSelfishness(selfishness)

			serv := gameServer.MakeGameServerForExperiment(10, 1, cfg)

			if err := runSilently(func() {
				serv.Start()
			}); err != nil {
				fmt.Fprintf(os.Stderr, "experiment failed (rule=%s selfishness=%.2f): %v\n", rule, selfishness, err)
				os.Exit(1)
			}

			runResults := serv.GetGameResults()
			for _, r := range runResults {
				if r.VotingRule == "" {
					r.VotingRule = rule
				}
				r.Selfishness = selfishness
				allResults = append(allResults, r)
			}
		}
	}

	if err := writeCSV("experiment_results.csv", allResults); err != nil {
		fmt.Fprintf(os.Stderr, "failed to write experiment results: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Experiment complete: %d games recorded in experiment_results.csv\n", len(allResults))
}

func runSilently(run func()) error {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer devNull.Close()

	origStdout := os.Stdout
	origStderr := os.Stderr
	os.Stdout = devNull
	os.Stderr = devNull
	defer func() {
		os.Stdout = origStdout
		os.Stderr = origStderr
	}()

	run()
	return nil
}

func writeCSV(path string, results []gameServer.GameResult) error {
	_, err := os.Stat(path)
	exists := err == nil

	flags := os.O_WRONLY | os.O_CREATE
	if exists {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}

	f, err := os.OpenFile(path, flags, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{
		"selfishness",
		"voting_rule",
		"loot_rule",
		"penalty_rule",
		"won",
		"iteration",
		"game",
	}

	for _, ht := range hero.HeroTypes {
		name := hero.HeroName[ht]
		header = append(header, fmt.Sprintf("%s_loot", name))
	}
	for _, ht := range hero.HeroTypes {
		name := hero.HeroName[ht]
		header = append(header, fmt.Sprintf("%s_energy", name))
	}

	// Agent name columns (fixed order as requested)
	header = append(header,
		"TrollAgentName",
		"ElfAgentName",
		"OrcAgentName",
		"DwarfAgentName",
	)

	if !exists {
		if err := w.Write(header); err != nil {
			return err
		}
	}

	for _, r := range results {
		row := []string{
			fmt.Sprintf("%.2f", r.Selfishness),
			r.VotingRule,
			r.LootRule,
			r.PenaltyRule,
			strconv.FormatBool(r.Won),
			strconv.Itoa(r.Iteration),
			strconv.Itoa(r.Game),
		}

		for _, ht := range hero.HeroTypes {
			name := hero.HeroName[ht]
			row = append(row, strconv.Itoa(r.HeroLoot[name]))
		}

		for _, ht := range hero.HeroTypes {
			name := hero.HeroName[ht]
			row = append(row, strconv.Itoa(r.HeroEnergy[name]))
		}

		// Agent names for each hero type
		row = append(row,
			r.HeroAgents["Troll"],
			r.HeroAgents["Elf"],
			r.HeroAgents["Orc"],
			r.HeroAgents["Dwarf"],
		)

		if err := w.Write(row); err != nil {
			return err
		}
	}

	return w.Error()
}
