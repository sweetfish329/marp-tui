package theme

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/sweetfish329/marp-tui/internal/parser"
)

// Palette defines the complete color system for rendering a slide.
type Palette struct {
	Name             string
	IsDark           bool
	Background       string
	Foreground       string
	Primary          string // Primary accent (H1, borders, highlights)
	Secondary        string // Secondary accent (H2, badges)
	Muted            string // Subdued text (header, footer, page number)
	CodeBg           string
	CodeBorder       string
	TableBorder      string
	TableHeaderBg    string
	TableHeaderFg    string
	TableEvenBg      string
	TableOddBg       string
	BlockquoteBg     string
	BlockquoteBorder string
	ChromaTheme      string
	BorderGradient   []string
}

// Built-in theme definitions
var (
	DefaultLight = Palette{
		Name:             "default",
		IsDark:           false,
		Background:       "#FFFFFF",
		Foreground:       "#24292F",
		Primary:          "#0288D1",
		Secondary:        "#0097A7",
		Muted:            "#6E7781",
		CodeBg:           "#F6F8FA",
		CodeBorder:       "#D0D7DE",
		TableBorder:      "#D0D7DE",
		TableHeaderBg:    "#E1F5FE",
		TableHeaderFg:    "#01579B",
		TableEvenBg:      "#FFFFFF",
		TableOddBg:       "#F6F8FA",
		BlockquoteBg:     "#F6F8FA",
		BlockquoteBorder: "#0288D1",
		ChromaTheme:      "github",
		BorderGradient:   []string{"#0288D1", "#26A69A", "#0288D1"},
	}

	DefaultDark = Palette{
		Name:             "default-invert",
		IsDark:           true,
		Background:       "#1E222A",
		Foreground:       "#ECEFF4",
		Primary:          "#4FC3F7",
		Secondary:        "#80CBC4",
		Muted:            "#7E8C9A",
		CodeBg:           "#161920",
		CodeBorder:       "#3B4252",
		TableBorder:      "#3B4252",
		TableHeaderBg:    "#253342",
		TableHeaderFg:    "#81D4FA",
		TableEvenBg:      "#1E222A",
		TableOddBg:       "#252A34",
		BlockquoteBg:     "#252A34",
		BlockquoteBorder: "#4FC3F7",
		ChromaTheme:      "dracula",
		BorderGradient:   []string{"#4FC3F7", "#80CBC4", "#4FC3F7"},
	}

	GaiaLight = Palette{
		Name:             "gaia",
		IsDark:           false,
		Background:       "#FFF8E1",
		Foreground:       "#455A64",
		Primary:          "#00838F",
		Secondary:        "#FF8F00",
		Muted:            "#78909C",
		CodeBg:           "#F5EEDC",
		CodeBorder:       "#CFD8DC",
		TableBorder:      "#CFD8DC",
		TableHeaderBg:    "#FFE082",
		TableHeaderFg:    "#37474F",
		TableEvenBg:      "#FFF8E1",
		TableOddBg:       "#F5EEDC",
		BlockquoteBg:     "#F5EEDC",
		BlockquoteBorder: "#00838F",
		ChromaTheme:      "monokailight",
		BorderGradient:   []string{"#00838F", "#FF8F00", "#00838F"},
	}

	GaiaDark = Palette{
		Name:             "gaia-invert",
		IsDark:           true,
		Background:       "#004D40",
		Foreground:       "#E0F2F1",
		Primary:          "#FFD54F",
		Secondary:        "#80CBC4",
		Muted:            "#80CBC4",
		CodeBg:           "#00332C",
		CodeBorder:       "#00695C",
		TableBorder:      "#00695C",
		TableHeaderBg:    "#00695C",
		TableHeaderFg:    "#FFD54F",
		TableEvenBg:      "#004D40",
		TableOddBg:       "#003D33",
		BlockquoteBg:     "#003D33",
		BlockquoteBorder: "#FFD54F",
		ChromaTheme:      "monokai",
		BorderGradient:   []string{"#FFD54F", "#00897B", "#FFD54F"},
	}

	GaiaLead = Palette{
		Name:             "gaia-lead",
		IsDark:           true,
		Background:       "#0288D1",
		Foreground:       "#FFFFFF",
		Primary:          "#80DEEA",
		Secondary:        "#B2EBF2",
		Muted:            "#E0F7FA",
		CodeBg:           "#0277BD",
		CodeBorder:       "#01579B",
		TableBorder:      "#01579B",
		TableHeaderBg:    "#01579B",
		TableHeaderFg:    "#FFFFFF",
		TableEvenBg:      "#0288D1",
		TableOddBg:       "#0277BD",
		BlockquoteBg:     "#0277BD",
		BlockquoteBorder: "#80DEEA",
		ChromaTheme:      "monokai",
		BorderGradient:   []string{"#80DEEA", "#FFFFFF", "#80DEEA"},
	}

	UncoverLight = Palette{
		Name:             "uncover",
		IsDark:           false,
		Background:       "#FBFBFB",
		Foreground:       "#202228",
		Primary:          "#E91E63",
		Secondary:        "#00BCD4",
		Muted:            "#757575",
		CodeBg:           "#F0F2F5",
		CodeBorder:       "#E0E0E0",
		TableBorder:      "#E0E0E0",
		TableHeaderBg:    "#FCE4EC",
		TableHeaderFg:    "#C2185B",
		TableEvenBg:      "#FBFBFB",
		TableOddBg:       "#F5F5F5",
		BlockquoteBg:     "#F5F5F5",
		BlockquoteBorder: "#E91E63",
		ChromaTheme:      "github",
		BorderGradient:   []string{"#E91E63", "#00BCD4", "#E91E63"},
	}

	UncoverDark = Palette{
		Name:             "uncover-invert",
		IsDark:           true,
		Background:       "#202228",
		Foreground:       "#FBFBFB",
		Primary:          "#00E5FF",
		Secondary:        "#FF4081",
		Muted:            "#9E9E9E",
		CodeBg:           "#16181D",
		CodeBorder:       "#333842",
		TableBorder:      "#333842",
		TableHeaderBg:    "#2C313C",
		TableHeaderFg:    "#00E5FF",
		TableEvenBg:      "#202228",
		TableOddBg:       "#252932",
		BlockquoteBg:     "#252932",
		BlockquoteBorder: "#00E5FF",
		ChromaTheme:      "dracula",
		BorderGradient:   []string{"#00E5FF", "#FF4081", "#00E5FF"},
	}
)

// ResolvePalette resolves the theme palette for a given slide considering directives.
func ResolvePalette(dir parser.Directives, overrideTheme string) Palette {
	themeName := strings.ToLower(dir.Theme)
	if overrideTheme != "" {
		themeName = strings.ToLower(overrideTheme)
	}
	if themeName == "" {
		themeName = "default"
	}

	isInvert := dir.HasClass("invert")
	isLead := dir.HasClass("lead")

	var base Palette
	switch themeName {
	case "gaia":
		if isLead && !isInvert {
			base = GaiaLead
		} else if isInvert {
			base = GaiaDark
		} else {
			base = GaiaLight
		}
	case "uncover":
		if isInvert {
			base = UncoverDark
		} else {
			base = UncoverLight
		}
	default: // "default"
		if isInvert {
			base = DefaultDark
		} else {
			base = DefaultLight
		}
	}

	// Apply custom backgroundColor / color overrides
	if dir.BackgroundColor != "" {
		base.Background = dir.BackgroundColor
		c, err := ParseHexColor(dir.BackgroundColor)
		if err == nil {
			base.IsDark = IsColorDark(c)
			if base.IsDark {
				base.ChromaTheme = "dracula"
				if dir.Color == "" {
					base.Foreground = "#ECEFF4"
				}
			} else {
				base.ChromaTheme = "github"
				if dir.Color == "" {
					base.Foreground = "#24292F"
				}
			}
		}
	}

	if dir.Color != "" {
		base.Foreground = dir.Color
	}

	return base
}

// ParseHexColor parses a hex string like "#FFFFFF", "#fff", or "FFFFFF" into color.RGBA.
func ParseHexColor(s string) (color.RGBA, error) {
	c := color.RGBA{A: 255}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		r, err := strconv.ParseUint(string(s[0])+string(s[0]), 16, 8)
		if err != nil {
			return c, err
		}
		g, err := strconv.ParseUint(string(s[1])+string(s[1]), 16, 8)
		if err != nil {
			return c, err
		}
		b, err := strconv.ParseUint(string(s[2])+string(s[2]), 16, 8)
		if err != nil {
			return c, err
		}
		c.R, c.G, c.B = uint8(r), uint8(g), uint8(b)
		return c, nil
	} else if len(s) == 6 {
		r, err := strconv.ParseUint(s[0:2], 16, 8)
		if err != nil {
			return c, err
		}
		g, err := strconv.ParseUint(s[2:4], 16, 8)
		if err != nil {
			return c, err
		}
		b, err := strconv.ParseUint(s[4:6], 16, 8)
		if err != nil {
			return c, err
		}
		c.R, c.G, c.B = uint8(r), uint8(g), uint8(b)
		return c, nil
	}
	return c, fmt.Errorf("invalid hex color %s", s)
}

// IsColorDark calculates relative luminance to determine if a color is dark.
func IsColorDark(c color.RGBA) bool {
	luminance := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	return luminance < 128
}
