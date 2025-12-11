import argparse
import json
import socket
import pygame
import subprocess
import os
import sys
from pathlib import Path

# ---------------------------
# Assert CI mode
# ---------------------------
CI_MODE = os.environ.get("CI", "false").lower() == "true"

parser = argparse.ArgumentParser()
parser.add_argument("--show-loot", action="store_true", help="Render agent loot balances without running a match")
parser.add_argument("--quiet", action="store_true", help="Suppress console output (Python + Go child process)")
args = parser.parse_args()


# ---------------------------
# Logging helper (respect quiet flag)
# ---------------------------
def log(*msg, **kwargs):
    if not args.quiet:
        print(*msg, **kwargs)


# ---------------------------
# Pygame setup
# ---------------------------
pygame.init()
GRID_SIZE = 12
CELL_SIZE = 60
SIDEBAR_SIZE = 220
SIDEBAR_PADDING = 16
SCREEN_SIZE = GRID_SIZE * CELL_SIZE
ARROW_PADDING = 30
screen = pygame.display.set_mode((SCREEN_SIZE + SIDEBAR_SIZE, SCREEN_SIZE))
pygame.display.set_caption("Manic Maell-Strom")
clock = pygame.time.Clock()
font = pygame.font.SysFont("monospace", 24, bold=True)
button_font = pygame.font.SysFont("monospace", 18, bold=True)
sidebar_font = pygame.font.SysFont("monospace", 16)

# ---------------------------
# Load assets
# ---------------------------
ASSETS_DIR = Path("pygame_assets") / "textures"
TILE_IMAGES = {}
HERO_IMAGES = {}

def load_scaled_image(path, size):
    img = pygame.image.load(path).convert_alpha()
    return pygame.transform.scale(img, size)

# Tile textures
for name in ["floor", "portal", "shop", "search", "time", "warp", "escalator_up", "escalator_down"]:
    TILE_IMAGES[name] = load_scaled_image(ASSETS_DIR / f"{name}.png", (CELL_SIZE, CELL_SIZE))

TILE_MAP = {
    "empty": "floor",
    "exit": "portal",
    "shop": "shop",
    "search": "search",
    "time": "time",
    "warp": "warp",
    "escalator_up": "escalator_up",
    "escalator_down": "escalator_down"
}

# Hero textures
for name in ["dwarf", "elf", "troll", "orc"]:
    HERO_IMAGES[name[0].upper()] = load_scaled_image(ASSETS_DIR / f"{name}.png", (CELL_SIZE, CELL_SIZE))

# Create a semi-transparent overlay once
LOCKED_OVERLAY = pygame.Surface((CELL_SIZE, CELL_SIZE), pygame.SRCALPHA)
LOCKED_OVERLAY.fill((0, 0, 0, 200))  # RGBA: black with alpha (0-255)

DIM_TILE_IMAGES = {}


def get_dimmed_texture(texture_key):
    """Return a cached darkened copy of a tile texture to show it has been used/looted."""
    if texture_key in DIM_TILE_IMAGES:
        return DIM_TILE_IMAGES[texture_key]
    base = TILE_IMAGES.get(texture_key)
    if not base:
        return None
    dim = base.copy()
    shade = pygame.Surface(dim.get_size(), pygame.SRCALPHA)
    shade.fill((0, 0, 0, 200))  # multiply to desaturate towards black
    dim.blit(shade, (0, 0), special_flags=pygame.BLEND_RGBA_MULT)
    DIM_TILE_IMAGES[texture_key] = dim
    return dim

# Easy-access floor image
floor_image = TILE_IMAGES["floor"]

# ---------------------------
# Socket listener setup
# ---------------------------
HOST = "127.0.0.1"
PORT = 5001

if args.show_loot:
    loot_output = subprocess.check_output(["./SOMAS-CW-2025", "--show-loot"]).decode("utf-8")
    loot_entries = []
    for line in loot_output.splitlines():
        stripped = line.strip()
        if stripped.startswith("- "):
            body = stripped[2:]
            if ":" in body:
                name_part, rest = body.split(":", 1)
                loot_token = rest.split("loot=")
                if len(loot_token) > 1:
                    loot_value = loot_token[1].split()[0]
                    loot_entries.append((name_part.strip(), loot_value))

    running = True
    while running:
        for event in pygame.event.get():
            if event.type == pygame.QUIT:
                running = False
        screen.fill((30, 30, 30))
        title = font.render("Agent Loot Balances", True, (255, 255, 255))
        screen.blit(title, (40, 40))
        for idx, entry in enumerate(loot_entries):
            line = font.render(f"{entry[0]}: {entry[1]} loot", True, (255, 255, 0))
            screen.blit(line, (40, 100 + idx * 40))
        pygame.display.flip()
        clock.tick(30)
        if CI_MODE:
            break
    pygame.quit()
    sys.exit(0)

sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
sock.bind((HOST, PORT))
sock.listen(1)
log(f"Listening on {HOST}:{PORT} ...")

go_proc = subprocess.Popen(
    ["./SOMAS-CW-2025"],
    stdout=subprocess.DEVNULL if args.quiet else None,
    stderr=subprocess.DEVNULL if args.quiet else None,
)
log("Launched Go game...")

conn, addr = sock.accept()
log(f"Connected by {addr}")

# ---------------------------
# Read incoming JSON lines
# ---------------------------
grids = []
with conn:
    buffer = ""
    while True:
        data = conn.recv(4096)
        if not data:
            break
        buffer += data.decode("utf-8")
        while "\n" in buffer:
            line, buffer = buffer.split("\n", 1)
            try:
                grid = json.loads(line.strip())
                grids.append(grid)
            except json.JSONDecodeError:
                continue

log(f"Received {len(grids)} game states.")
conn.close()
sock.close()

if grids:
    first = grids[0]
    if "layers" in first:
        first_board = first.get("layers", [])[0]
    else:
        first_board = first.get("board")
    if first_board:
        GRID_SIZE = len(first_board)
        SCREEN_SIZE = GRID_SIZE * CELL_SIZE
        screen = pygame.display.set_mode((SCREEN_SIZE + SIDEBAR_SIZE, SCREEN_SIZE))

# ---------------------------
# Helper functions
# ---------------------------
def draw_arrow(rect, direction="left", color=(255, 153, 0)):
    x, y, w, h = rect
    if direction == "left":
        points = [(x + w, y), (x + w, y + h), (x, y + h / 2)]
    elif direction == "right":
        points = [(x, y), (x, y + h), (x + w, y + h / 2)]
    elif direction == "up":
        points = [(x + w / 2, y), (x, y + h), (x + w, y + h)]
    elif direction == "down":
        points = [(x, y), (x + w, y), (x + w / 2, y + h)]
    else:
        # default to right if unknown
        points = [(x, y), (x, y + h), (x + w, y + h / 2)]
    pygame.draw.polygon(screen, color, points)

def arrow_clicked(rect, mouse_pos):
    x, y, w, h = rect
    return x <= mouse_pos[0] <= x + w and y <= mouse_pos[1] <= y + h

# ---------------------------
# Main display loop
# ---------------------------
current_index = 0
selected_hero = None
selected_layer = 0
running = True
while running:
    mouse = pygame.mouse.get_pos()
    click = False
    layer_delta = 0

    for event in pygame.event.get():
        if event.type == pygame.QUIT:
            running = False
        elif event.type == pygame.MOUSEBUTTONDOWN and event.button == 1:
            click = True
        elif event.type == pygame.KEYDOWN and grids:
            # Single-step navigation
            if event.key in (pygame.K_RIGHT, pygame.K_d):
                current_index = min(current_index + 1, len(grids) - 1)
            elif event.key in (pygame.K_LEFT, pygame.K_a):
                current_index = max(current_index - 1, 0)
            # Jump 10 states at a time
            elif event.key in (pygame.K_PAGEDOWN, pygame.K_PERIOD):
                current_index = min(current_index + 10, len(grids) - 1)
            elif event.key in (pygame.K_PAGEUP, pygame.K_COMMA):
                current_index = max(current_index - 10, 0)
            # Floor navigation
            elif event.key in (pygame.K_UP, pygame.K_w):
                layer_delta = 1
            elif event.key in (pygame.K_DOWN, pygame.K_s):
                layer_delta = -1

    if not grids:
        screen.fill((0, 0, 0))
        pygame.display.flip()
        continue

    grid = grids[current_index]
    screen.fill((77, 77, 77))
    selected_hero = None

    # Choose which board to render: new API provides `layers` (list of boards)
    board = None
    if "layers" in grid:
        layer_count = grid.get("layerCount", len(grid.get("layers", [])))
        # clamp selected_layer to available range
        if selected_layer >= layer_count:
            selected_layer = layer_count - 1
        if selected_layer < 0:
            selected_layer = 0
        if layer_delta != 0:
            selected_layer = min(max(selected_layer + layer_delta, 0), max(0, layer_count - 1))
        board = grid.get("layers", [])[selected_layer]
    else:
        # fallback (if server hasn't provided layers)
        layer_count = 0
        board = grid.get("board")

    for y, row in enumerate(board):
        for x, tile in enumerate(row):
            rect = pygame.Rect(x * CELL_SIZE, y * CELL_SIZE, CELL_SIZE, CELL_SIZE)
            pos = (x * CELL_SIZE, y * CELL_SIZE)
            tile_type = tile.get("type", "empty")
            base_type = tile_type if tile_type != "hero" else tile.get("underlyingType", "empty")
            looted = tile.get("looted", False)
            time_used = tile.get("timeUsed", False)
            search_unlocked = tile.get("searchUnlocked", False)
            locked = tile.get("locked", False)

            # --- Base floor ---
            screen.blit(floor_image, pos)

            # --- Tile texture ---
            if base_type not in ["floor", "escalator"]:
                texture_key = TILE_MAP.get(base_type, "floor")
                img = TILE_IMAGES.get(texture_key)
                if (base_type == "shop" and looted) or (base_type == "time" and time_used) or (base_type == "search" and search_unlocked):
                    dimmed = get_dimmed_texture(texture_key)
                    if dimmed:
                        img = dimmed
                if img:
                    screen.blit(img, pos)

            # -- Escalator Rendering
            if base_type == "escalator":
                # Use escalator direction metadata if present
                dir_val = tile.get("escalatorDir", 0)
                if dir_val >= 0:
                    escalator_img = TILE_IMAGES.get("escalator_up")
                else:
                    escalator_img = TILE_IMAGES.get("escalator_down")
                if escalator_img:
                    screen.blit(escalator_img, pos)

            # --- Loot value text (for shops and time tiles) ---
            loot_value = tile.get("lootValue", 0)
            if loot_value > 0:
                # Different colors for different tile types
                if base_type == "time":
                    text_color = (0, 255, 255)  # Cyan for time tiles
                else:
                    text_color = (255, 255, 0)  # Yellow for shop tiles
                text_surf = font.render(str(loot_value), True, text_color)
                text_rect = text_surf.get_rect(center=rect.center)
                screen.blit(text_surf, text_rect)

            # --- Hero rendering ---
            if tile_type == "hero":
                hero_char = tile.get("name", "?")
                hero_img = HERO_IMAGES.get(hero_char.upper())
                if hero_img:
                    screen.blit(hero_img, pos)

                # Hover for hero stats
                if rect.collidepoint(mouse):
                    for hero in grid["heroes"]:
                        if hero["name"][0].upper() == hero_char.upper():
                            selected_hero = hero

            # --- Locked overlay ---
            if locked:  # now uses separate field
                screen.blit(LOCKED_OVERLAY, pos)

            # --- Tile border ---
            pygame.draw.rect(screen, (50, 50, 50), rect, 1)


    # Game State Arrows
    arrow_w, arrow_h = 40, 40
    left_rect = (SCREEN_SIZE + SIDEBAR_SIZE / 2 - arrow_w - ARROW_PADDING, SCREEN_SIZE - arrow_h - ARROW_PADDING, arrow_w, arrow_h)
    right_rect = (SCREEN_SIZE + SIDEBAR_SIZE / 2 + ARROW_PADDING, SCREEN_SIZE - arrow_h - ARROW_PADDING, arrow_w, arrow_h)
    draw_arrow(left_rect, "left")
    draw_arrow(right_rect, "right")

    # Sidebar
    sidebar_x = SCREEN_SIZE + SIDEBAR_PADDING
    sidebar_y = SIDEBAR_PADDING
    round_value = grid.get("round", grid.get("turn", "?"))
    sidebar_lines = [
        f"Iteration: {grid.get('iteration', '?')}",
        f"Game: {grid.get('game', '?')}",
        f"Round: {round_value}",
        f"Vote R: {grid.get('voteRule', '?')}",
        f"Loot R: {grid.get('lootRule', '?')}",
        f"Pen R: {grid.get('penaltyRule', '?')}"
    ]
    for idx, text in enumerate(sidebar_lines):
        rendered = sidebar_font.render(text, True, (255, 255, 255))
        screen.blit(rendered, (sidebar_x, sidebar_y + idx * SIDEBAR_PADDING))

    # Timer display
    timer_active = grid.get('timerActive', False)
    turns_remaining = grid.get('turnsRemaining', '?')
    timer_y = sidebar_y + len(sidebar_lines) * SIDEBAR_PADDING
    if timer_active:
        timer_color = (255, 69, 0) if turns_remaining != '?' and turns_remaining < 10 else (255, 255, 255)
        timer_text = sidebar_font.render(f"Time Left: {turns_remaining}", True, timer_color)
        screen.blit(timer_text, (sidebar_x, timer_y))

    # Floor display (UI shows "Floor" while API still uses "layers")
    layers_y = timer_y + SIDEBAR_PADDING
    if "layers" in grid:
        layer_text = sidebar_font.render(f"Floor: {selected_layer+1}/{layer_count}", True, (255,255,255))
        screen.blit(layer_text, (sidebar_x, layers_y))


    # Layer arrows (up/down) in sidebar - position inside sidebar for clarity
    layer_w, layer_h = 36, 36
    header_lines = len(sidebar_lines)
    arrows_y_start = SCREEN_SIZE - 6 * ARROW_PADDING
    up_rect = (sidebar_x + 8, arrows_y_start, layer_w, layer_h)
    down_rect = (sidebar_x + 8, arrows_y_start + layer_h + 8, layer_w, layer_h)

    # Draw up/down arrows using draw_arrow helper
    ux, uy, uw, uh = up_rect
    dx, dy, dw, dh = down_rect

    # Determine availability and colours
    up_active = layer_count > 0 and selected_layer < layer_count-1
    down_active = layer_count > 0 and selected_layer > 0
    up_color = (255, 153, 0) if up_active else (100, 100, 100)
    down_color = (255, 153, 0) if down_active else (100, 100, 100)
    draw_arrow(up_rect, "up", up_color)
    draw_arrow(down_rect, "down", down_color)

    # Dynamic labels next to arrows describing the target or state
    if layer_count <= 1:
        label_up_text = "No Other"
        label_down_text = "Floors"
        label_color_up = label_color_down = (180, 180, 180)
    else:
        if up_active:
            # Up moves to the next higher index -> display 1-based target floor
            label_up_text = f"To Floor {selected_layer+2}"
            label_color_up = (255, 255, 255)
        else:
            label_up_text = "Top Floor" if selected_layer == layer_count-1 else "N/A"
            label_color_up = (180, 180, 180)

        if down_active:
            # Down moves to the previous index -> display 1-based target floor
            label_down_text = f"To Floor {selected_layer}"
            label_color_down = (255, 255, 255)
        else:
            label_down_text = "Bottom Floor" if selected_layer == 0 else "N/A"
            label_color_down = (180, 180, 180)

    label_up = sidebar_font.render(label_up_text, True, label_color_up)
    label_down = sidebar_font.render(label_down_text, True, label_color_down)
    screen.blit(label_up, (sidebar_x + 8 + layer_w + 8, uy + (uh - label_up.get_height()) // 2))
    screen.blit(label_down, (sidebar_x + 8 + layer_w + 8, dy + (dh - label_down.get_height()) // 2))

    # Handle all arrow clicks (placed here since clicks for layer labels registered after label logic)
    if click:
        if arrow_clicked(up_rect, mouse) and up_active:
            selected_layer = min(selected_layer + 1, max(0, layer_count-1))
        elif arrow_clicked(down_rect, mouse) and down_active:
            selected_layer = max(selected_layer - 1, 0)
        elif arrow_clicked(left_rect, mouse) and current_index > 0:
            current_index -= 1
        elif arrow_clicked(right_rect, mouse) and current_index < len(grids) - 1:
            current_index += 1

    if selected_hero:
        stats_y = layers_y + 2 * SIDEBAR_PADDING
        for key in ["name", "agent", "energy", "loot", "layer"]:
            if key in selected_hero:
                value = selected_hero[key]
                # Display layer as "Floor X" (1-indexed)
                if key == "layer":
                    text = sidebar_font.render(f"Floor: {value + 1}", True, (255, 255, 255))
                else:
                    text = sidebar_font.render(f"{key.title()}: {value}", True, (255, 255, 255))
                screen.blit(text, (sidebar_x, stats_y))
                stats_y += SIDEBAR_PADDING

    pygame.display.flip()
    clock.tick(30)

    if CI_MODE:
        break

pygame.quit()
