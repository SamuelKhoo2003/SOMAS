# SOMAS-CW-2025

## Game Rules

_Up for debate_

## MVP System

_Still under development. Please refer to merged PR descriptions for information on implemented system_

## PyGame Setup

This is the GUI for viewing the game. Setup is minimal:

#### Create a virtual environment
1. `cd` to the project root
2. Create the env: `python3 -m venv somas_env`
3. Activate the env: `source somas_env/bin/activate`
4. Install deps: `pip install pygame` 

#### Load the game
1. Compile the game binary: `go build .`
2. Run the game: `python game.py`

Running `game.py` will "play" the GoLang binary, allowing you to scroll iterations and get hero stats.

### Gameplay

![Gameplay Screenshot](pygame_assets/screenshot/screenshot1.png)