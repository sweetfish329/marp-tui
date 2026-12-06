# marp-tui

A terminal-based [Marp](https://marp.app/) presentation viewer written in Go with Bubble Tea v2 and Lip Gloss v2.

Present Markdown slide decks directly in your terminal with theme styling, graphics protocol support (Sixel, Kitty, iTerm2, Half-block), vector font heading rendering, live file reload, and lightweight slide transitions.

## Features

- **Marp Theme Support**: Built-in `default`, `gaia`, and `uncover` palettes (including `invert` / `lead` classes, 16:9 card stage, and fullscreen mode).
- **Terminal Graphics Protocols**: Automatic detection with manual override for **Sixel** (fast parallel encoder), **Kitty / Ghostty**, **iTerm2 / WezTerm**, and **24-bit TrueColor Half-Block** fallback.
- **OS Font Heading Rasterization**: Renders `H1`–`H3` headings with installed OS `.ttf` / `.otf` / `.ttc` fonts (including CJK fonts) when a pixel-layer protocol is active, selectable interactively from the in-app font picker.
- **Marp Directives & Syntax**:
  - Frontmatter (`marp: true`, `theme`, `paginate`, `header`, `footer`, `backgroundColor`, `color`, `_class`, etc.)
  - Fragmented lists (`* ` and `1) `) with step-by-step reveal
  - Background images (`![bg]`, `![bg left]`, `![bg right]`, `fit`, `cover`) with `opacity`, `brightness`, and `blur` filters
  - Syntax-highlighted code blocks (Chroma), GFM tables (`lipgloss/v2/table`), blockquotes, and inline images
- **Lightweight Slide Transitions**: Configurable `none`, `fade`, `slide` (horizontal), and `slide-vertical` transitions with customizable duration.
- **Interactive TUI**: Built-in Markdown file picker, slide overview & jump modal, keyboard shortcut overlay, mouse click & scroll wheel navigation, and live reload on file/image changes.
- **Persistent Configuration**: Interactive Settings modal (`c`) saved to `config.yaml`.

## Installation

Requires Go 1.24+ (built with Go 1.27).

```bash
go install github.com/sweetfish329/marp-tui/cmd/marp-tui@latest
```

Or build from source:

```bash
git clone https://github.com/sweetfish329/marp-tui.git
cd marp-tui
go build -o marp-tui ./cmd/marp-tui
```

## Usage

```bash
# Open the Markdown file selector in the current directory
marp-tui

# Open the file selector in a specific directory
marp-tui ./examples

# Present a specific Marp Markdown file
marp-tui examples/showcase.md

# Present with CLI overrides
marp-tui -t gaia -f --transition slide --transition-duration 350 examples/showcase.md
```

### CLI Flags

| Flag | Short | Description |
| --- | --- | --- |
| `--theme <name>` | `-t` | Override Marp theme (`default`, `gaia`, `uncover`) |
| `--full` | `-f` | Start in fullscreen (fullbleed) mode |
| `--protocol <proto>` | `-p` | Graphics protocol override (`auto`, `sixel`, `kitty`, `iterm2`, `halfblock`) |
| `--font <path>` | | Path to an OS font file (`.ttf`, `.otf`, `.ttc`) for heading rasterization |
| `--transition <mode>` | | Slide transition mode (`none`, `fade`, `slide`, `slide-vertical`) |
| `--transition-duration <ms>` | | Slide transition duration in milliseconds (`50`–`2000`, default `350`) |
| `--version` | `-v` | Print version and exit |

## Controls

| Input | Action |
| --- | --- |
| `→` / `↓` / `l` / `j` / `Space` / `Enter` / `PgDn` / `Scroll↓` / Left Click | Next slide or fragment |
| `←` / `↑` / `h` / `k` / `Backspace` / `PgUp` / `Scroll↑` / Right Click | Previous slide or fragment |
| `g` / `Home` | First slide |
| `G` / `End` | Last slide |
| `o` / `Tab` | Toggle slide overview & jump |
| `b` | Open Markdown file selector |
| `c` | Open Settings & OS font picker modal |
| `t` | Cycle theme (`auto` → `default` → `gaia` → `uncover`) |
| `f` | Toggle 16:9 card / Fullscreen layout |
| `r` | Manual reload (including image cache) |
| `?` | Toggle keyboard shortcuts help |
| `q` / `Esc` / `Ctrl+C` | Quit |

Inside the **Settings** modal (`c`): use `↑`/`↓` to select a row, `←`/`→` to change values, `Enter` to save (or open the OS font picker on `Heading Font`), and `Esc` to close.

## Configuration

Settings are loaded from the OS standard configuration directory:

- **Windows**: `%AppData%\marp-tui\config.yaml`
- **macOS**: `~/Library/Application Support/marp-tui/config.yaml`
- **Linux**: `~/.config/marp-tui/config.yaml`

Example `config.yaml`:

```yaml
theme: gaia
full_screen: false
protocol: auto
heading_image: true
font_path: ""
transition: slide
transition_duration_ms: 350
```

## License

This project is licensed under the MIT License — see [LICENSE](LICENSE) for details.

Third-party library licenses are listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
