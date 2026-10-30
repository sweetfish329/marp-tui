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
	CenterContent    bool   // Whether non-lead slides vertically center content (default, uncover)
	Background       string // Main slide background
	SurfaceBg        string // Optional 135deg diagonal tint background (used by Gaia)
	Foreground       string // Main body text color
	HeadingFg        string // Heading (H1-H6) color
	Primary          string // Highlight / accent (links, heading strong, active UI)
	Secondary        string // Secondary accent
	Muted            string // Subdued text (header, footer, page number, quote marks)
	InlineCodeBg     string // Inline `code` background
	InlineCodeFg     string // Inline `code` foreground
	CodeBg           string // Code block background
	CodeFg           string // Code block default text color
	CodeBorder       string
	TableBorder      string
	TableHeaderBg    string
	TableHeaderFg    string
	TableEvenBg      string // 2nd, 4th tbody row
	TableOddBg       string // 1st, 3rd tbody row (striped)
	BlockquoteBg     string
	BlockquoteBorder string
	ChromaTheme      string
	BorderGradient   []string
}

// Built-in theme definitions matching official Marp Core themes (default, gaia, uncover)
var (
	DefaultLight = Palette{
		Name:             "default",
		IsDark:           false,
		CenterContent:    true,
		Background:       "#FFFFFF",
		SurfaceBg:        "",
		Foreground:       "#24292F",
		HeadingFg:        "#244466",
		Primary:          "#0969DA",
		Secondary:        "#4488CC",
		Muted:            "#6E7781",
		InlineCodeBg:     "#EFF1F3",
		InlineCodeFg:     "#24292F",
		CodeBg:           "#F6F8FA",
		CodeFg:           "#24292F",
		CodeBorder:       "#D0D7DE",
		TableBorder:      "#D0D7DE",
		TableHeaderBg:    "#FFFFFF",
		TableHeaderFg:    "#24292F",
		TableEvenBg:      "#F6F8FA",
		TableOddBg:       "#FFFFFF",
		BlockquoteBg:     "#FFFFFF",
		BlockquoteBorder: "#D0D7DE",
		ChromaTheme:      "github",
		BorderGradient:   []string{"#244466", "#4488CC", "#244466"},
	}

	DefaultDark = Palette{
		Name:             "default-invert",
		IsDark:           true,
		CenterContent:    true,
		Background:       "#0D1117",
		SurfaceBg:        "",
		Foreground:       "#E6EDF3",
		HeadingFg:        "#79C0FF",
		Primary:          "#58A6FF",
		Secondary:        "#79C0FF",
		Muted:            "#8B949E",
		InlineCodeBg:     "#2D333B",
		InlineCodeFg:     "#E6EDF3",
		CodeBg:           "#161B22",
		CodeFg:           "#E6EDF3",
		CodeBorder:       "#30363D",
		TableBorder:      "#30363D",
		TableHeaderBg:    "#0D1117",
		TableHeaderFg:    "#E6EDF3",
		TableEvenBg:      "#161B22",
		TableOddBg:       "#0D1117",
		BlockquoteBg:     "#0D1117",
		BlockquoteBorder: "#3B434B",
		ChromaTheme:      "dracula",
		BorderGradient:   []string{"#58A6FF", "#79C0FF", "#58A6FF"},
	}

	GaiaLight = Palette{
		Name:             "gaia",
		IsDark:           false,
		CenterContent:    false,
		Background:       "#FFF8E1",
		SurfaceBg:        "#FAF2D7", // Subtle 135deg upper-left diagonal tone from Marp Gaia
		Foreground:       "#455A64",
		HeadingFg:        "#455A64",
		Primary:          "#0288D1",
		Secondary:        "#0288D1",
		Muted:            "#6A7A7D",
		InlineCodeBg:     "#6A7A7D",
		InlineCodeFg:     "#FFF8E1",
		CodeBg:           "#455A64",
		CodeFg:           "#F8F8F8",
		CodeBorder:       "#455A64",
		TableBorder:      "#455A64",
		TableHeaderBg:    "#455A64",
		TableHeaderFg:    "#FFF8E1",
		TableOddBg:       "#ECE6D1", // rgba(69,90,100,0.1) blended on #FFF8E1
		TableEvenBg:      "#FFF8E1",
		BlockquoteBg:     "#FFF8E1",
		BlockquoteBorder: "#6A7A7D",
		ChromaTheme:      "marp-hljs",
		BorderGradient:   []string{"#0288D1", "#455A64", "#0288D1"},
	}

	GaiaDark = Palette{
		Name:             "gaia-invert",
		IsDark:           true,
		CenterContent:    false,
		Background:       "#455A64",
		SurfaceBg:        "#3F535C",
		Foreground:       "#FFF8E1",
		HeadingFg:        "#FFF8E1",
		Primary:          "#81D4FA",
		Secondary:        "#81D4FA",
		Muted:            "#DAD8C8",
		InlineCodeBg:     "#DAD8C8",
		InlineCodeFg:     "#455A64",
		CodeBg:           "#263238",
		CodeFg:           "#F8F8F8",
		CodeBorder:       "#263238",
		TableBorder:      "#FFF8E1",
		TableHeaderBg:    "#FFF8E1",
		TableHeaderFg:    "#455A64",
		TableOddBg:       "#586B74",
		TableEvenBg:      "#455A64",
		BlockquoteBg:     "#455A64",
		BlockquoteBorder: "#DAD8C8",
		ChromaTheme:      "marp-hljs",
		BorderGradient:   []string{"#81D4FA", "#FFF8E1", "#81D4FA"},
	}

	GaiaLead = Palette{
		Name:             "gaia-lead",
		IsDark:           true,
		CenterContent:    false,
		Background:       "#0288D1",
		SurfaceBg:        "#027FC4",
		Foreground:       "#FFF8E1",
		HeadingFg:        "#FFF8E1",
		Primary:          "#81D4FA",
		Secondary:        "#81D4FA",
		Muted:            "#CCE2DE",
		InlineCodeBg:     "#CCE2DE",
		InlineCodeFg:     "#0288D1",
		CodeBg:           "#01579B",
		CodeFg:           "#F8F8F8",
		CodeBorder:       "#01579B",
		TableBorder:      "#FFF8E1",
		TableHeaderBg:    "#FFF8E1",
		TableHeaderFg:    "#0288D1",
		TableOddBg:       "#1B94D6",
		TableEvenBg:      "#0288D1",
		BlockquoteBg:     "#0288D1",
		BlockquoteBorder: "#CCE2DE",
		ChromaTheme:      "marp-hljs",
		BorderGradient:   []string{"#81D4FA", "#FFF8E1", "#81D4FA"},
	}

	UncoverLight = Palette{
		Name:             "uncover",
		IsDark:           false,
		CenterContent:    true,
		Background:       "#FDFCFF",
		SurfaceBg:        "",
		Foreground:       "#202228",
		HeadingFg:        "#202228",
		Primary:          "#009DD5",
		Secondary:        "#009DD5",
		Muted:            "#757575",
		InlineCodeBg:     "#E8E8EC",
		InlineCodeFg:     "#202228",
		CodeBg:           "#F0F2F5",
		CodeFg:           "#202228",
		CodeBorder:       "#E0E0E0",
		TableBorder:      "#202228",
		TableHeaderBg:    "#202228",
		TableHeaderFg:    "#FDFCFF",
		TableOddBg:       "#F2F1F5",
		TableEvenBg:      "#FDFCFF",
		BlockquoteBg:     "#FDFCFF",
		BlockquoteBorder: "#009DD5",
		ChromaTheme:      "github",
		BorderGradient:   []string{"#009DD5", "#202228", "#009DD5"},
	}

	UncoverDark = Palette{
		Name:             "uncover-invert",
		IsDark:           true,
		CenterContent:    true,
		Background:       "#202228",
		SurfaceBg:        "",
		Foreground:       "#FDFCFF",
		HeadingFg:        "#FDFCFF",
		Primary:          "#60D0F0",
		Secondary:        "#60D0F0",
		Muted:            "#9E9E9E",
		InlineCodeBg:     "#353842",
		InlineCodeFg:     "#FDFCFF",
		CodeBg:           "#16181D",
		CodeFg:           "#FDFCFF",
		CodeBorder:       "#333842",
		TableBorder:      "#FDFCFF",
		TableHeaderBg:    "#FDFCFF",
		TableHeaderFg:    "#202228",
		TableOddBg:       "#2A2D35",
		TableEvenBg:      "#202228",
		BlockquoteBg:     "#202228",
		BlockquoteBorder: "#60D0F0",
		ChromaTheme:      "dracula",
		BorderGradient:   []string{"#60D0F0", "#FDFCFF", "#60D0F0"},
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
	isGaiaClass := dir.HasClass("gaia")

	var base Palette
	switch themeName {
	case "gaia":
		if isGaiaClass && !isInvert {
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
		base.SurfaceBg = "" // Custom background disables theme gradient
		base.BlockquoteBg = dir.BackgroundColor
		c, err := ParseHexColor(dir.BackgroundColor)
		if err == nil {
			base.IsDark = IsColorDark(c)
			if base.IsDark {
				base.ChromaTheme = "dracula"
				if dir.Color == "" {
					base.Foreground = "#ECEFF4"
					base.HeadingFg = "#ECEFF4"
				}
			} else {
				base.ChromaTheme = "github"
				if dir.Color == "" {
					base.Foreground = "#24292F"
					base.HeadingFg = "#24292F"
				}
			}
		}
	}

	if dir.Color != "" {
		base.Foreground = dir.Color
		base.HeadingFg = dir.Color
		base.Primary = dir.Color
		base.Secondary = dir.Color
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
