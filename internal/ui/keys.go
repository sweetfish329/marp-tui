package ui

// Key constants and descriptions for help display.
type KeyHelpItem struct {
	Key  string
	Desc string
}

var DefaultKeyHelp = []KeyHelpItem{
	{Key: "→ / l / Space", Desc: "Next slide"},
	{Key: "← / h / Backspace", Desc: "Previous slide"},
	{Key: "g / G", Desc: "First / Last slide"},
	{Key: "o / Tab", Desc: "Slide overview & jump"},
	{Key: "b", Desc: "Open Markdown file selector"},
	{Key: "t", Desc: "Cycle theme (default/gaia/uncover)"},
	{Key: "f", Desc: "Toggle 16:9 card / Fullscreen"},
	{Key: "i", Desc: "Toggle image rendering mode"},
	{Key: "r", Desc: "Manual reload"},
	{Key: "?", Desc: "Toggle help overlay"},
	{Key: "q / Ctrl+C", Desc: "Quit"},
}
