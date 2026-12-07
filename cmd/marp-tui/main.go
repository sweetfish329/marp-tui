package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/pflag"
	"github.com/sweetfish329/marp-tui/internal/config"
	"github.com/sweetfish329/marp-tui/internal/ui"
)

const version = "1.0.0"

func main() {
	var (
		themeFlag              = pflag.StringP("theme", "t", "", "Override Marp theme (default, gaia, uncover)")
		fullFlag               = pflag.BoolP("full", "f", false, "Start in fullscreen mode (fullbleed)")
		protocolFlag           = pflag.StringP("protocol", "p", "", "Graphics protocol override (auto, sixel, kitty, iterm2, halfblock)")
		fontFlag               = pflag.String("font", "", "Path to OS font (.ttf/.otf/.ttc) for heading rasterization")
		transitionFlag         = pflag.String("transition", "", "Slide transition animation (none, fade, slide, slide-vertical)")
		transitionDurationFlag = pflag.Int("transition-duration", 0, "Slide transition duration in milliseconds (50-2000)")
		imageFadeFlag          = pflag.Int("image-fade", -1, "Overlay image fade-in duration in milliseconds (0=off, 50-500)")
		verFlag                = pflag.BoolP("version", "v", false, "Print version and exit")
	)

	pflag.Usage = func() {
		fmt.Fprintf(os.Stderr, "marp-tui v%s - High-fidelity Marp presentation viewer for terminal\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags]                 Select a Markdown file in current directory\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags] <directory>     Select a Markdown file in <directory>\n")
		fmt.Fprintf(os.Stderr, "  marp-tui [flags] <slides.md>     Present <slides.md> (relative or absolute path)\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		pflag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nControls:\n")
		fmt.Fprintf(os.Stderr, "  Right, Down, l, Space, WheelDown  Next slide / fragment\n")
		fmt.Fprintf(os.Stderr, "  Left, Up, h, Backspace, WheelUp   Previous slide / fragment\n")
		fmt.Fprintf(os.Stderr, "  o, Tab                            Slide overview & jump\n")
		fmt.Fprintf(os.Stderr, "  b                                 Open Markdown file selector\n")
		fmt.Fprintf(os.Stderr, "  c                                 Settings & OS font picker\n")
		fmt.Fprintf(os.Stderr, "  t                                 Cycle theme\n")
		fmt.Fprintf(os.Stderr, "  f                                 Toggle 16:9 card / Fullscreen\n")
		fmt.Fprintf(os.Stderr, "  r                                 Reload presentation & images\n")
		fmt.Fprintf(os.Stderr, "  ?                                 Keyboard shortcuts help\n")
		fmt.Fprintf(os.Stderr, "  q, Esc, Ctrl+C                    Quit\n")
	}

	pflag.Parse()

	if *verFlag {
		fmt.Printf("marp-tui version %s\n", version)
		os.Exit(0)
	}

	targetPath := pflag.Arg(0)
	if targetPath == "" {
		targetPath = "."
	}

	if _, err := os.Stat(targetPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: path not found: %s\n", targetPath)
		os.Exit(1)
	}

	appCfg, _ := config.Load()
	if *protocolFlag != "" {
		appCfg.Protocol = *protocolFlag
	}
	if *fontFlag != "" {
		appCfg.FontPath = *fontFlag
	}
	if *transitionFlag != "" {
		appCfg.Transition = *transitionFlag
	}
	if *transitionDurationFlag > 0 {
		appCfg.TransitionDurationMs = *transitionDurationFlag
	}
	if *imageFadeFlag >= 0 {
		appCfg.SetImageFadeMs(*imageFadeFlag)
	}

	cfg := ui.Config{
		FilePath:      targetPath,
		ThemeOverride: *themeFlag,
		FullScreen:    *fullFlag,
		AppConfig:     appCfg,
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
