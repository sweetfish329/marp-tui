package config

import (
	"path/filepath"
	"testing"
)

func TestLoadSaveConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nested", "config.yaml")

	// Missing file returns defaults without error
	def, err := LoadFrom(cfgPath)
	if err != nil {
		t.Fatalf("expected missing config to return defaults, got err: %v", err)
	}
	if def.Protocol != "auto" || !def.HeadingImageEnabled() || def.Theme != "" || def.Transition != TransitionNone || def.TransitionDurationMs != DefaultTransitionDurationMs || def.ImageFadeMs() != DefaultImageFadeDurationMs {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	// Save custom config and reload
	want := DefaultConfig()
	want.Theme = "gaia"
	want.FullScreen = true
	want.Protocol = "sixel"
	want.SetHeadingImageEnabled(false)
	want.FontPath = `C:\Windows\Fonts\YuGothB.ttc`
	want.Transition = TransitionSlideVertical
	want.TransitionDurationMs = 500
	want.SetImageFadeMs(0)

	if err := SaveTo(cfgPath, want); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}

	got, err := LoadFrom(cfgPath)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if got.Theme != "gaia" || !got.FullScreen || got.Protocol != "sixel" || got.HeadingImageEnabled() || got.FontPath != want.FontPath || got.Transition != TransitionSlideVertical || got.TransitionDurationMs != 500 || got.ImageFadeMs() != 0 {
		t.Fatalf("round-trip mismatch:\nwant: %+v\ngot:  %+v", want, got)
	}
}
