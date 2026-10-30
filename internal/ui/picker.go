package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/sweetfish329/marp-tui/internal/parser"
)

// PickerEntry represents a Markdown file or subdirectory in the file selector TUI.
type PickerEntry struct {
	Name           string
	FullPath       string
	IsDir          bool
	HasMarp        bool
	HasFrontmatter bool
	SlideCount     int
	Title          string
}

// ScanMarkdownDirectory scans a directory for direct Markdown files (.md, .markdown)
// and subdirectories.
func ScanMarkdownDirectory(dir string, p *parser.MarpParser) ([]PickerEntry, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	dirEntries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, err
	}

	var mdFiles []PickerEntry
	var subDirs []PickerEntry

	for _, entry := range dirEntries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(absDir, name)

		if entry.IsDir() {
			if name == "node_modules" || name == "vendor" {
				continue
			}
			subDirs = append(subDirs, PickerEntry{
				Name:     name,
				FullPath: fullPath,
				IsDir:    true,
			})
			continue
		}

		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".md" && ext != ".markdown" {
			continue
		}

		pe := PickerEntry{
			Name:     name,
			FullPath: fullPath,
			IsDir:    false,
		}

		if data, readErr := os.ReadFile(fullPath); readErr == nil {
			content := string(data)
			fDir, _, fErr := parser.ParseFrontmatter(content)
			if fErr == nil {
				pe.HasFrontmatter = fDir.HasFrontmatter
				pe.HasMarp = fDir.Marp
			}
			if slides, sErr := p.Parse(content); sErr == nil && len(slides) > 0 {
				pe.SlideCount = len(slides)
				pe.Title = ExtractSlideTitle(slides[0])
			}
		}

		mdFiles = append(mdFiles, pe)
	}

	// Sort Markdown files: marp:true files first, then alphabetically
	sort.Slice(mdFiles, func(i, j int) bool {
		if mdFiles[i].HasMarp != mdFiles[j].HasMarp {
			return mdFiles[i].HasMarp
		}
		return strings.ToLower(mdFiles[i].Name) < strings.ToLower(mdFiles[j].Name)
	})

	sort.Slice(subDirs, func(i, j int) bool {
		return strings.ToLower(subDirs[i].Name) < strings.ToLower(subDirs[j].Name)
	})

	var result []PickerEntry
	result = append(result, mdFiles...)
	result = append(result, subDirs...)
	return result, nil
}

// CountDirectMarkdownFiles returns how many direct .md/.markdown files are in entries.
func CountDirectMarkdownFiles(entries []PickerEntry) int {
	count := 0
	for _, e := range entries {
		if !e.IsDir {
			count++
		}
	}
	return count
}

// RenderFilePicker renders the full-screen Markdown file selector TUI.
func RenderFilePicker(dir string, entries []PickerEntry, selectedIdx int, width, height int, errMsg string) string {
	if width < 40 {
		width = 40
	}
	if height < 12 {
		height = 12
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	modalW := min(width-6, 86)
	if modalW < 36 {
		modalW = 36
	}
	modalH := min(height-4, 24)
	if modalH < 10 {
		modalH = 10
	}

	innerW := modalW - 4
	modalBg := "#161922"
	modalFg := "#ECEFF4"
	accentColor := "#0288D1"

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color(accentColor)).
		Width(innerW).
		Align(lipgloss.Center)

	header := headerStyle.Render("📂  Marp TUI - Markdown File Selector")

	dirDisplay := absDir
	if len(dirDisplay) > innerW-6 {
		dirDisplay = "..." + dirDisplay[len(dirDisplay)-(innerW-9):]
	}
	mdCount := CountDirectMarkdownFiles(entries)

	subHeader := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#90A4AE")).
		Background(lipgloss.Color(modalBg)).
		Width(innerW).
		Render(fmt.Sprintf(" 📁 %s  (直下のMarkdown: %d件)", dirDisplay, mdCount))

	divider := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#2E3440")).
		Background(lipgloss.Color(modalBg)).
		Width(innerW).
		Render(strings.Repeat("─", innerW))

	var bodyLines []string
	if errMsg != "" {
		errLine := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5252")).
			Background(lipgloss.Color(modalBg)).
			Bold(true).
			Width(innerW).
			Render(" ⚠ " + errMsg)
		bodyLines = append(bodyLines, errLine)
	}

	if mdCount == 0 {
		emptyNotice := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFD54F")).
			Background(lipgloss.Color(modalBg)).
			Bold(true).
			Width(innerW).
			Render(" ⚠ このディレクトリ直下に Markdown (.md) ファイルはありません")
		bodyLines = append(bodyLines, emptyNotice)
	}

	maxItems := modalH - 8 - len(bodyLines)
	if maxItems < 2 {
		maxItems = 2
	}

	if len(entries) == 0 {
		noEntries := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#78909C")).
			Background(lipgloss.Color(modalBg)).
			Width(innerW).
			Render("   (表示できるファイルやサブディレクトリがありません — Backspace で親フォルダへ移動できます)")
		bodyLines = append(bodyLines, noEntries)
	} else {
		start := 0
		if selectedIdx >= maxItems {
			start = selectedIdx - maxItems + 1
		}
		end := min(start+maxItems, len(entries))

		for i := start; i < end; i++ {
			e := entries[i]
			isSelected := i == selectedIdx

			cursor := "   "
			if isSelected {
				cursor = " ❯ "
			}

			var lineText string
			if e.IsDir {
				lineText = fmt.Sprintf("%s📁 %-26s [ディレクトリ]", cursor, truncateStr(e.Name+"/", 26))
			} else if e.HasMarp {
				titlePart := ""
				if e.Title != "" {
					titlePart = " · " + e.Title
				}
				lineText = fmt.Sprintf("%s📄 %-24s [✓ Marp · %d slides]%s", cursor, truncateStr(e.Name, 24), e.SlideCount, titlePart)
			} else {
				lineText = fmt.Sprintf("%s📄 %-24s [⚠ Marpフロントマターなし]", cursor, truncateStr(e.Name, 24))
			}

			if lipgloss.Width(lineText) > innerW {
				lineText = truncateStr(lineText, innerW-1)
			}

			rowStyle := lipgloss.NewStyle().
				Width(innerW).
				Background(lipgloss.Color(modalBg)).
				Foreground(lipgloss.Color(modalFg))

			if isSelected {
				rowStyle = rowStyle.
					Background(lipgloss.Color(accentColor)).
					Foreground(lipgloss.Color("#FFFFFF")).
					Bold(true)
			} else if e.IsDir {
				rowStyle = rowStyle.Foreground(lipgloss.Color("#81A1C1"))
			} else if e.HasMarp {
				rowStyle = rowStyle.Foreground(lipgloss.Color("#A3BE8C"))
			} else {
				rowStyle = rowStyle.Foreground(lipgloss.Color("#EBCB8B"))
			}

			bodyLines = append(bodyLines, rowStyle.Render(lineText))
		}
	}

	for len(bodyLines) < modalH-6 {
		emptyRow := lipgloss.NewStyle().
			Background(lipgloss.Color(modalBg)).
			Width(innerW).
			Render("")
		bodyLines = append(bodyLines, emptyRow)
	}

	footerHelp := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#90A4AE")).
		Background(lipgloss.Color("#1F2430")).
		Width(innerW).
		Align(lipgloss.Center).
		Render("↑/↓: 選択  Enter: 開く  Backspace: 親ディレクトリ  r: 更新  q: 終了")

	content := strings.Join([]string{
		header,
		subHeader,
		divider,
		strings.Join(bodyLines, "\n"),
		footerHelp,
	}, "\n")

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(accentColor)).
		BorderBackground(lipgloss.Color(modalBg)).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color(modalFg)).
		Padding(0, 1).
		Width(modalW).
		Render(content)

	box = strings.ReplaceAll(box, "\x1b[m", "\x1b[0m\x1b[48;2;22;25;34m")
	return renderOnStage(width, height, box)
}

// RenderFrontmatterWarning renders a TUI warning screen when a Markdown file lacks `marp: true` frontmatter.
func RenderFrontmatterWarning(filePath string, hasFrontmatter bool, width, height int) string {
	if width < 40 {
		width = 40
	}
	if height < 12 {
		height = 12
	}

	modalW := min(width-6, 78)
	if modalW < 36 {
		modalW = 36
	}
	innerW := modalW - 4
	modalBg := "#161922"
	modalFg := "#ECEFF4"
	warnColor := "#FFA000"

	header := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#161922")).
		Background(lipgloss.Color(warnColor)).
		Width(innerW).
		Align(lipgloss.Center).
		Render("⚠️  Marp用のフロントマター (marp: true) が見つかりません")

	reason := "この Markdown ファイルには YAML フロントマターが設定されていません。"
	if hasFrontmatter {
		reason = "YAML フロントマター内に `marp: true` が設定されていません。"
	}

	lineStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(modalFg)).
		Background(lipgloss.Color(modalBg)).
		Width(innerW)

	mutedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#90A4AE")).
		Background(lipgloss.Color(modalBg)).
		Width(innerW)

	codeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#A3BE8C")).
		Background(lipgloss.Color("#1F2430")).
		Width(innerW)

	actionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#80D8FF")).
		Background(lipgloss.Color(modalBg)).
		Bold(true).
		Width(innerW)

	lines := []string{
		header,
		lineStyle.Render(""),
		lineStyle.Bold(true).Render(fmt.Sprintf(" 対象ファイル: %s", filePath)),
		mutedStyle.Render(" " + reason),
		lineStyle.Render(""),
		mutedStyle.Render(" Marp スライドとして認識させるには、ファイル先頭に以下を追加してください:"),
		codeStyle.Render("   ---"),
		codeStyle.Render("   marp: true"),
		codeStyle.Render("   theme: default"),
		codeStyle.Render("   ---"),
		lineStyle.Render(""),
		actionStyle.Render(" [Enter / Space]  このままスライドとして表示する"),
		actionStyle.Render(" [b]              Markdown ファイル選択画面を開く"),
		actionStyle.Render(" [q / Esc]        終了する"),
	}

	content := strings.Join(lines, "\n")

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(warnColor)).
		BorderBackground(lipgloss.Color(modalBg)).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color(modalFg)).
		Padding(0, 1).
		Width(modalW).
		Render(content)

	box = strings.ReplaceAll(box, "\x1b[m", "\x1b[0m\x1b[48;2;22;25;34m")
	return renderOnStage(width, height, box)
}

func renderOnStage(width, height int, modal string) string {
	stageBgAnsi := "\x1b[48;2;11;13;18m"
	bgLines := make([]string, height)
	for i := 0; i < height; i++ {
		bgLines[i] = stageBgAnsi + strings.Repeat(" ", width) + "\x1b[0m"
	}
	bg := strings.Join(bgLines, "\n")
	return overlayCenter(width, height, bg, modal)
}

func truncateStr(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	if lipgloss.Width(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	var sb strings.Builder
	w := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if w+rw > maxLen-3 {
			break
		}
		sb.WriteRune(r)
		w += rw
	}
	sb.WriteString("...")
	return sb.String()
}
