# SOMAS-CW-2025

A multi-agent simulation built as group coursework. Four heroes navigate a multi-level shopping mall, coordinate their actions through votes, and try to collect loot and escape. The simulation runs in Go, with a Pygame viewer for replaying the game.

## Contributions

I’m Samuel Khoo, a member of Group 2. This copy preserves the commit history of the [original coursework repository](https://github.com/jfgavin/SOMAS-CW-2025), where the class built the simulation and the groups developed their own agent strategies.

### My contributions

- **Multi-floor viewer.** I added floor switching to the Pygame viewer and extended the Go API to provide floor-specific map and hero state. I also fixed a bug where the replay arrows required a second click. [Floor navigation](https://github.com/jfgavin/SOMAS-CW-2025/pull/28) · [Replay controls](https://github.com/jfgavin/SOMAS-CW-2025/pull/32)
- **Escalator mechanics.** I implemented escalator generation, server-side movement between floors, and the viewer changes to display escalators and hero floor information. Josh Gavin co-authored the change and helped make escalator placement consistent across floors. [Escalator implementation](https://github.com/jfgavin/SOMAS-CW-2025/pull/33)
- **Group 2 voting.** I added proposal limits for ranked-choice and single-action voting rules and implemented an initial approach that selected actions from the ranked list using the agent’s alignment. Group 2 later revised the utility model and switched selection to the highest-utility actions. [My voting change](https://github.com/jfgavin/SOMAS-CW-2025/pull/98) · [Group 2’s final revision](https://github.com/jfgavin/SOMAS-CW-2025/pull/105)

### Group 2 contributions

Our team developed the [Group 2 agent](agents/group2/Group2Agent.go), including action scoring that balances individual and team outcomes, voting decisions that account for energy costs, and a social credit system for nominations. [Group 2 integration](https://github.com/jfgavin/SOMAS-CW-2025/pull/94) · [Final strategy changes](https://github.com/jfgavin/SOMAS-CW-2025/pull/105)

## Game Rules
Four heroes,a Dwarf, an Elf, a Troll, and an Orc, are inside a multi-level shopping mall, attempting to carry out a co-ordinated heist.
Each hero wants to loot as many shops as possible and then escape the maze before **time** or **energy** runs out.


Heroes start with a limited amount of **energy**, which is spent whenever they perform an action.

The team **wins** if:
- Every hero loots at least one of shop, **and**
- Every hero successfully escapes the mall.

The team **loses** if:
- Time runs out, **or**
- Any hero’s energy is completely depleted.

---
## Controllers and Actions

The game is played by **four controllers**, selected from a pool of agents.  
Each controller is assigned:
- **One hero**, and  
- **Two of the eight possible actions**

### Available Actions
- Move (north, south, east, or west)  
- Search  
- Use escalator  
- Warp  
- Activate timer

---
# Gameplay Structure

Each iteration of the game consists of multiple rounds.  
During each round:

- **Only one hero** performs **one action**  
- Controllers must **coordinate** to decide and vote upon **which hero acts** and **what action they take**

An iteration ends immediately upon a win or loss condition.  
A new iteration then begins with a fresh assignment of controllers, heroes, and action sets.

---

# Loot and Incentives

If an iteration is won, the **loot collected by a controller’s hero** becomes that controller’s personal **currency**.

This creates dual motivations:
- Maintain **collective survival**, since a loss affects everyone  
- Collect **as much loot as possible** to gain advantages in later stages of the game

This balance of cooperation and self-interest forms the strategic core of the experience.

## MVP System


For the Minimum Viable Product (MVP), we implemented a simplified version of the game to validate the core mechanics of movement, searching, and looting, as well as the communication structure between agents.

In this version, four agents spawned on a **central grid** and navigated an **8×8 mall environment** containing exits and randomly placed shops. Each shop was initially **assigned to a specific hero**, meaning that only the corresponding agent could loot it—a constraint that was later removed in the full implementation.

Agents were able to **search** neighbouring tiles using search tiles, **loot shops**, and **move randomly**, allowing us to test the basic interactions within the environment. Movement consumed energy, and the MVP included a simple energy management system to ensure agents could not act indefinitely.

The game server ran the scenario in **iterations**, checking win and loss conditions such as energy depletion and whether all required shops had been looted. Although only a subset of the full action set was implemented, the MVP successfully demonstrated the essential game loop: spawning heroes, exploring the environment, interacting with tiles, looting shops, and attempting to reach exits.

This early version established the structural foundations of the system—grid generation, tile types, turn execution, agent interfaces, and core game logic—upon which the later, more sophisticated behaviour and mechanics were built.


---


## PyGame Setup

This is the GUI for viewing the game. Setup is minimal:

#### Create a virtual environment
1. `cd` to the project root
2. Create the env: `python3 -m venv somas_env`
3. Activate the env: `source somas_env/bin/activate`
4. Install deps: `pip install pygame` 

#### Load the game
1. Compile the game binary from the repository root with `go build -o SOMAS-CW-2025 .`.
2. Run the viewer with `python game.py`.

Running `game.py` will "play" the GoLang binary, allowing you to scroll iterations and get hero stats.

### Gameplay

![Gameplay Screenshot](pygame_assets/screenshot/screenshot3.png)
