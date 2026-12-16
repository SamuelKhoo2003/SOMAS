# SOMAS

SOMAS is a multi-agent simulation built as group coursework. Four agents control a dwarf, an elf, a troll, and an orc in a multi-floor shopping mall. They coordinate to collect loot and get every hero out. The simulation runs in Go, and a Pygame viewer lets you replay the rounds and inspect each floor.

![SOMAS gameplay showing the mall and hero stats](pygame_assets/screenshot/screenshot3.png)

## How the Game Works

1. **Form a team and set the rules.** Agents nominate controllers and choose the voting and loot-sharing rules before play starts.
2. **Choose an action each round.** Each controller starts with one hero and two assigned actions. The team uses its chosen decision rule to select up to one action per round. Heroes can move, explore, take an escalator, warp, or add time.
3. **Collect loot and escape.** The team wins when all four heroes reach an exit. It loses if the timer expires, a hero still inside runs out of energy, or five rounds pass without an action. On a win, the game distributes loot according to the chosen rule.

## My Contributions

- **Multi-floor viewer.** I added floor switching, exposed floor-specific map and hero state through the Go API, and fixed a replay control bug that required a second click. [Floor navigation](https://github.com/jfgavin/SOMAS-CW-2025/pull/28) · [Replay controls](https://github.com/jfgavin/SOMAS-CW-2025/pull/32)
- **Escalators.** I implemented escalator generation, movement between floors, and rendering in the viewer. Josh Gavin co-authored the change and helped align escalators across floors. [Escalator implementation](https://github.com/jfgavin/SOMAS-CW-2025/pull/33)
- **Group 2 voting.** I added proposal limits for different voting rules and an early approach to selecting proposals based on agent alignment. Group 2 later revised the selection to favour the highest-utility actions. [My voting change](https://github.com/jfgavin/SOMAS-CW-2025/pull/98) · [Final revision](https://github.com/jfgavin/SOMAS-CW-2025/pull/105)

Our team built the [Group 2 agent](agents/group2/Group2Agent.go), including individual and team utility scoring, energy-aware voting, and reputation-based nominations. The wider coursework team built the shared simulation and the other agent strategies. [Group 2 integration](https://github.com/jfgavin/SOMAS-CW-2025/pull/94) · [Original coursework repository](https://github.com/jfgavin/SOMAS-CW-2025)

## Run Locally

Requires Go 1.25.3 or newer and Python 3. From the repository root, run the following on macOS or Linux.

```bash
python3 -m venv somas_env
source somas_env/bin/activate
python -m pip install pygame
go build -o SOMAS-CW-2025 .
python game.py
```

Use **Left** and **Right** to step through rounds and **Up** and **Down** to change floors. See the [MVP notes](MVP_README.md) for the early prototype.
