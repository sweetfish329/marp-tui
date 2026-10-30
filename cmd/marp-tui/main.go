package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/ui"
)

const version = "1.0.0"

func main() {
	var (
		themeFlag = flag.String("theme", "", "Override Marp theme (default, gaia, uncover)")
		fullFlag  = flag.Bool("full", false, "Start in fullscreen mode (fullbleed)")
		protoFlag = flag.String("image-protocol", "auto", "Image rendering protocol (auto, halfblock, kitty, iterm2, sixel)")
		verFlag   = flag.Bool("version", false, "Print version and exit")
	)

	flag.StringVar(themeFlag, "t", "", "Override Marp theme (shorthand)")
	flag.BoolVar(fullFlag, "f", false, "Start in fullscreen mode (shorthand)")
	flag.StringVar(protoFlag, "p", "auto", "Image protocol (shorthand)")
	flag.BoolVar(verFlag, "v", false, "Print version (shorthand)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "marp-tui v%s - High-fidelity Marp presentation viewer for terminal\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags]                 Select a Markdown file in current directory\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags] <directory>     Select a Markdown file in <directory>\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags] <slides.md>     Present <slides.md> (relative or absolute path)\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nControls:\n")
		fmt.Fprintf(os.Stderr, "  Right, Down, l, Space  Next slide\n")
		fmt.Fprintf(os.Stderr, "  Left, Up, h, Backspace Previous slide\n")
		fmt.Fprintf(os.Stderr, "  o, Tab                 Slide overview & jump\n")
		fmt.Fprintf(os.Stderr, "  b                      Open Markdown file selector\n")
		fmt.Fprintf(os.Stderr, "  t                      Cycle theme\n")
		fmt.Fprintf(os.Stderr, "  f                      Toggle 16:9 card / Fullscreen\n")
		fmt.Fprintf(os.Stderr, "  i                      Toggle image protocol\n")
		fmt.Fprintf(os.Stderr, "  r                      Reload presentation\n")
		fmt.Fprintf(os.Stderr, "  ?                      Keyboard shortcuts help\n")
		fmt.Fprintf(os.Stderr, "  q, Ctrl+C              Quit\n")
	}

	flag.Parse()

	if *verFlag {
		fmt.Printf("marp-tui version %s\n", version)
		os.Exit(0)
	}

	targetPath := flag.Arg(0)
	if targetPath == "" {
		targetPath = "."
	}

	if _, err := os.Stat(targetPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: path not found: %s\n", targetPath)
		os.Exit(1)
	}

	cfg := ui.Config{
		FilePath:      targetPath,
		ThemeOverride: *themeFlag,
		FullScreen:    *fullFlag,
		ImageProtocol: image.Protocol(*protoFlag),
	}

	model, err := ui.NewModel(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing presentation: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running presentation: %v\n", err)
		os.Exit(1)
	}
}
