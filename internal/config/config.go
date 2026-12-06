package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
)

// Transition modes and duration bounds supported when switching slides.
const (
	TransitionNone          = "none"
	TransitionFade          = "fade"
	TransitionSlide         = "slide"
	TransitionSlideVertical = "slide-vertical"

	DefaultTransitionDurationMs = 350
	MinTransitionDurationMs     = 50
	MaxTransitionDurationMs     = 2000
)

// AppConfig holds user-configurable settings persisted in config.yaml.
type AppConfig struct {
	Theme                string `yaml:"theme,omitempty"`
	FullScreen           bool   `yaml:"full_screen,omitempty"`
	Protocol             string `yaml:"protocol,omitempty"`
	HeadingImage         *bool  `yaml:"heading_image,omitempty"`
	FontPath             string `yaml:"font_path,omitempty"`
	Transition           string `yaml:"transition,omitempty"`
	TransitionDurationMs int    `yaml:"transition_duration_ms,omitempty"`
}

// DefaultConfig returns the default application configuration.
func DefaultConfig() AppConfig {
	enabled := true
	return AppConfig{
		Theme:                "",
		FullScreen:           false,
		Protocol:             "auto",
		HeadingImage:         &enabled,
		FontPath:             "",
		Transition:           TransitionNone,
		TransitionDurationMs: DefaultTransitionDurationMs,
	}
}

// HeadingImageEnabled reports whether vector font heading rasterization is enabled (defaults to true).
func (c AppConfig) HeadingImageEnabled() bool {
	if c.HeadingImage == nil {
		return true
	}
	return *c.HeadingImage
}

// SetHeadingImageEnabled sets the HeadingImage pointer cleanly.
func (c *AppConfig) SetHeadingImageEnabled(enabled bool) {
	v := enabled
	c.HeadingImage = &v
}

// Normalized fills missing defaults and canonicalizes enum values.
func (c AppConfig) Normalized() AppConfig {
	out := c
	switch strings.ToLower(strings.TrimSpace(out.Theme)) {
	case "default", "gaia", "uncover":
		out.Theme = strings.ToLower(strings.TrimSpace(out.Theme))
	default:
		out.Theme = ""
	}
	switch strings.ToLower(strings.TrimSpace(out.Protocol)) {
	case "sixel", "kitty", "iterm2", "halfblock":
		out.Protocol = strings.ToLower(strings.TrimSpace(out.Protocol))
	default:
		out.Protocol = "auto"
	}
	if out.HeadingImage == nil {
		enabled := true
		out.HeadingImage = &enabled
	}
	out.FontPath = strings.TrimSpace(out.FontPath)
	switch strings.ToLower(strings.TrimSpace(out.Transition)) {
	case TransitionFade:
		out.Transition = TransitionFade
	case TransitionSlide, "horizontal":
		out.Transition = TransitionSlide
	case TransitionSlideVertical, "vertical":
		out.Transition = TransitionSlideVertical
	default:
		out.Transition = TransitionNone
	}
	if out.TransitionDurationMs <= 0 {
		out.TransitionDurationMs = DefaultTransitionDurationMs
	} else if out.TransitionDurationMs < MinTransitionDurationMs {
		out.TransitionDurationMs = MinTransitionDurationMs
	} else if out.TransitionDurationMs > MaxTransitionDurationMs {
		out.TransitionDurationMs = MaxTransitionDurationMs
	}
	return out
}

// ConfigPath returns the OS-standard path for marp-tui's config.yaml.
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "marp-tui", "config.yaml"), nil
}

// Load reads AppConfig from the default user config path.
// If the file does not exist, DefaultConfig() is returned without error.
func Load() (AppConfig, error) {
	p, err := ConfigPath()
	if err != nil {
		return DefaultConfig(), err
	}
	return LoadFrom(p)
}

// LoadFrom reads AppConfig from a specific file path.
func LoadFrom(path string) (AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultConfig(), nil
		}
		return DefaultConfig(), err
	}
	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig(), err
	}
	return cfg.Normalized(), nil
}

// Save writes AppConfig to the default user config path.
func Save(cfg AppConfig) error {
	p, err := ConfigPath()
	if err != nil {
		return err
	}
	return SaveTo(p, cfg)
}

// SaveTo writes AppConfig to a specific file path, creating parent directories if needed.
func SaveTo(path string, cfg AppConfig) error {
	norm := cfg.Normalized()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := yaml.Marshal(&norm)
	if err != nil {
		return err
	}
	header := "# marp-tui configuration\n"
	return os.WriteFile(path, append([]byte(header), data...), 0644)
}
