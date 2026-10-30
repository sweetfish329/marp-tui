package theme

import (
	"testing"

	"github.com/sweetfish329/marp-tui/internal/parser"
)

func TestResolvePaletteDefault(t *testing.T) {
	dir := parser.Directives{
		Theme: "default",
	}
	p := ResolvePalette(dir, "")
	if p.Name != "default" {
		t.Errorf("expected default theme, got %s", p.Name)
	}
	if p.IsDark {
		t.Errorf("expected light theme")
	}

	// Test invert
	dir.Classes = []string{"invert"}
	pInv := ResolvePalette(dir, "")
	if !pInv.IsDark {
		t.Errorf("expected dark theme for invert")
	}
}

func TestResolvePaletteGaiaLead(t *testing.T) {
	dir := parser.Directives{
		Theme:   "gaia",
		Classes: []string{"lead"},
	}
	p := ResolvePalette(dir, "")
	if p.Name != "gaia" {
		t.Errorf("expected gaia for lead class, got %s", p.Name)
	}
	if p.Background != "#FFF8E1" {
		t.Errorf("expected bg #FFF8E1, got %s", p.Background)
	}

	dirGaia := parser.Directives{
		Theme:   "gaia",
		Classes: []string{"gaia"},
	}
	pGaia := ResolvePalette(dirGaia, "")
	if pGaia.Name != "gaia-lead" {
		t.Errorf("expected gaia-lead for gaia class, got %s", pGaia.Name)
	}
	if pGaia.Background != "#0288D1" {
		t.Errorf("expected bg #0288D1, got %s", pGaia.Background)
	}
}

func TestResolvePaletteCustomColor(t *testing.T) {
	dir := parser.Directives{
		Theme:           "default",
		BackgroundColor: "#000000",
		Color:           "#00FF00",
	}
	p := ResolvePalette(dir, "")
	if p.Background != "#000000" {
		t.Errorf("expected custom bg #000000, got %s", p.Background)
	}
	if p.Foreground != "#00FF00" {
		t.Errorf("expected custom fg #00FF00, got %s", p.Foreground)
	}
	if !p.IsDark {
		t.Errorf("expected isDark true for black bg")
	}
}

func TestParseHexColor(t *testing.T) {
	c, err := ParseHexColor("#FFFFFF")
	if err != nil || c.R != 255 || c.G != 255 || c.B != 255 {
		t.Errorf("failed parsing #FFFFFF: %v, %v", c, err)
	}

	cShort, err := ParseHexColor("#abc")
	if err != nil || cShort.R != 170 || cShort.G != 187 || cShort.B != 204 {
		t.Errorf("failed parsing #abc: %v, %v", cShort, err)
	}
}
