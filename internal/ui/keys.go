package ui

import "charm.land/bubbles/v2/key"

// PresentationKeyMap defines key bindings for presentation mode and implements help.KeyMap.
type PresentationKeyMap struct {
	Next       key.Binding
	Prev       key.Binding
	ScrollDown key.Binding
	ScrollUp   key.Binding
	First      key.Binding
	Last       key.Binding
	Overview   key.Binding
	Browse     key.Binding
	Theme      key.Binding
	FullScreen key.Binding
	Settings   key.Binding
	Reload     key.Binding
	Help       key.Binding
	Quit       key.Binding
}

// DefaultPresentationKeyMap returns the default key bindings for presentation mode.
func DefaultPresentationKeyMap() PresentationKeyMap {
	return PresentationKeyMap{
		Next: key.NewBinding(
			key.WithKeys("right", "down", "l", "j", "space", "enter", "pgdown"),
			key.WithHelp("→ / l / Space / Scroll↓", "Next slide / fragment"),
		),
		Prev: key.NewBinding(
			key.WithKeys("left", "up", "h", "k", "backspace", "pgup"),
			key.WithHelp("← / h / Backspace / Scroll↑", "Previous slide / fragment"),
		),
		ScrollDown: key.NewBinding(
			key.WithKeys("J", "shift+down", "ctrl+down", "ctrl+d"),
			key.WithHelp("J / Shift+↓ / Ctrl+d", "Scroll overflowing slide down"),
		),
		ScrollUp: key.NewBinding(
			key.WithKeys("K", "shift+up", "ctrl+up", "ctrl+u"),
			key.WithHelp("K / Shift+↑ / Ctrl+u", "Scroll overflowing slide up"),
		),
		First: key.NewBinding(
			key.WithKeys("g", "home"),
			key.WithHelp("g / Home", "First slide"),
		),
		Last: key.NewBinding(
			key.WithKeys("G", "end"),
			key.WithHelp("G / End", "Last slide"),
		),
		Overview: key.NewBinding(
			key.WithKeys("o", "tab"),
			key.WithHelp("o / Tab", "Slide overview & jump"),
		),
		Browse: key.NewBinding(
			key.WithKeys("b"),
			key.WithHelp("b", "Open Markdown file selector"),
		),
		Theme: key.NewBinding(
			key.WithKeys("t"),
			key.WithHelp("t", "Cycle theme (default/gaia/uncover)"),
		),
		FullScreen: key.NewBinding(
			key.WithKeys("f"),
			key.WithHelp("f", "Toggle 16:9 card / Fullscreen"),
		),
		Settings: key.NewBinding(
			key.WithKeys("c"),
			key.WithHelp("c", "Settings & OS font picker"),
		),
		Reload: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "Manual reload (incl. images)"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "Toggle help overlay"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "Q", "esc", "ctrl+c"),
			key.WithHelp("q / Esc / Ctrl+C", "Quit"),
		),
	}
}

// ShortHelp returns key bindings for compact help views.
func (k PresentationKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Next, k.Prev, k.Overview, k.Settings, k.Help, k.Quit}
}

// FullHelp returns all key bindings grouped for full help views.
func (k PresentationKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Next, k.Prev, k.ScrollDown, k.ScrollUp, k.First, k.Last, k.Overview, k.Browse},
		{k.Theme, k.FullScreen, k.Settings, k.Reload, k.Help, k.Quit},
	}
}
