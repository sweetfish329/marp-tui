package parser

import (
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

// Directives represents the styling and layout settings for a slide.
type Directives struct {
	Marp                 bool     `yaml:"marp"`
	HasFrontmatter       bool     `yaml:"-"`
	Theme                string   `yaml:"theme"`
	Classes              []string `yaml:"class"`
	Paginate             bool     `yaml:"paginate"`
	PaginateMode         string   `yaml:"-"` // "", "true", "false", "skip", "hold"
	Header               string   `yaml:"header"`
	Footer               string   `yaml:"footer"`
	BackgroundColor      string   `yaml:"backgroundColor"`
	Color                string   `yaml:"color"`
	BackgroundImage      string   `yaml:"backgroundImage"`
	BackgroundPosition   string   `yaml:"backgroundPosition"`
	BackgroundRepeat     string   `yaml:"backgroundRepeat"`
	BackgroundSize       string   `yaml:"backgroundSize"`
	HeadingDivider       []int    `yaml:"headingDivider"`
	Transition           string   `yaml:"transition"`
	TransitionDurationMs int      `yaml:"-"`
	Size                 string   `yaml:"size"`
	Math                 string   `yaml:"math"`
	Title                string   `yaml:"title"`
}

// Clone returns a deep copy of the directives.
func (d Directives) Clone() Directives {
	cloned := d
	if d.Classes != nil {
		cloned.Classes = make([]string, len(d.Classes))
		copy(cloned.Classes, d.Classes)
	}
	if d.HeadingDivider != nil {
		cloned.HeadingDivider = make([]int, len(d.HeadingDivider))
		copy(cloned.HeadingDivider, d.HeadingDivider)
	}
	return cloned
}

// HasHeadingDivider reports whether heading level (1..6) triggers automatic slide splitting.
func (d Directives) HasHeadingDivider(level int) bool {
	return hasHeadingDividerLevel(d.HeadingDivider, level)
}

func hasHeadingDividerLevel(levels []int, level int) bool {
	for _, lv := range levels {
		if lv == level {
			return true
		}
	}
	return false
}

// HasClass checks if a class (e.g. "lead", "invert") is present.
func (d Directives) HasClass(name string) bool {
	for _, c := range d.Classes {
		if strings.EqualFold(c, name) {
			return true
		}
	}
	return false
}

// RawDirectiveEntry represents a parsed directive key-value pair and whether it is scoped (starts with _).
type RawDirectiveEntry struct {
	Key      string
	Value    string
	IsScoped bool // true if key was prefixed with "_"
}

// findHTMLCommentsOutsideCode returns byte [start, end] ranges of HTML comments
// that are NOT inside fenced code blocks or inline code spans.
func findHTMLCommentsOutsideCode(markdown string) [][2]int {
	var ranges [][2]int
	n := len(markdown)
	i := 0
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for i < n {
		// Check start of line for fenced code blocks
		if i == 0 || markdown[i-1] == '\n' {
			// Skip leading spaces up to 3
			j := i
			for j < n && (markdown[j] == ' ' || markdown[j] == '\t') {
				j++
			}
			if j < n && (markdown[j] == '`' || markdown[j] == '~') {
				ch := markdown[j]
				k := j
				for k < n && markdown[k] == ch {
					k++
				}
				cnt := k - j
				if cnt >= 3 {
					if !inFence {
						inFence = true
						fenceChar = ch
						fenceLen = cnt
					} else if ch == fenceChar && cnt >= fenceLen {
						inFence = false
						fenceChar = 0
						fenceLen = 0
					}
					// Advance to end of line
					for k < n && markdown[k] != '\n' {
						k++
					}
					i = k
					continue
				}
			}
		}

		if inFence {
			i++
			continue
		}

		// Check inline code span (`...`)
		if markdown[i] == '`' {
			tickStart := i
			for i < n && markdown[i] == '`' {
				i++
			}
			tickLen := i - tickStart
			// Find matching closing backticks on the same or subsequent lines (not crossing blank lines)
			foundClose := false
			for i < n {
				if markdown[i] == '`' {
					closeStart := i
					for i < n && markdown[i] == '`' {
						i++
					}
					if i-closeStart == tickLen {
						foundClose = true
						break
					}
				} else {
					i++
				}
			}
			if !foundClose {
				i = tickStart + tickLen
			}
			continue
		}

		// Check HTML comment <!-- ... -->
		if i+4 <= n && markdown[i:i+4] == "<!--" {
			endIdx := strings.Index(markdown[i+4:], "-->")
			if endIdx != -1 {
				commentEnd := i + 4 + endIdx + 3
				ranges = append(ranges, [2]int{i, commentEnd})
				i = commentEnd
				continue
			}
		}

		i++
	}

	return ranges
}

// StripHTMLComments removes HTML comments that are outside code blocks and inline code spans.
func StripHTMLComments(markdown string) string {
	ranges := findHTMLCommentsOutsideCode(markdown)
	if len(ranges) == 0 {
		return markdown
	}
	var sb strings.Builder
	last := 0
	for _, r := range ranges {
		sb.WriteString(markdown[last:r[0]])
		last = r[1]
	}
	sb.WriteString(markdown[last:])
	return sb.String()
}

// isKnownDirectiveKey reports whether a lowercased directive key is part of Marp / Marpit.
func isKnownDirectiveKey(lowerKey string) bool {
	switch lowerKey {
	case "marp", "theme", "class", "paginate", "header", "footer",
		"backgroundcolor", "color", "backgroundimage", "backgroundposition",
		"backgroundrepeat", "backgroundsize", "headingdivider", "transition",
		"size", "math", "style", "title", "description", "author", "keywords",
		"url", "image", "lang":
		return true
	default:
		return false
	}
}

// ParseHTMLComments extracts both global and scoped directives as well as speaker notes.
func ParseHTMLComments(markdown string) (global []RawDirectiveEntry, scoped []RawDirectiveEntry, notes []string) {
	ranges := findHTMLCommentsOutsideCode(markdown)
	for _, r := range ranges {
		inner := markdown[r[0]+4 : r[1]-3]
		comment := strings.TrimSpace(inner)
		if comment == "" {
			continue
		}
		// <!-- fit --> and layout markers (<!-- columns -->, <!-- column -->, <!-- /columns -->, etc.)
		// are structural directives, never speaker notes.
		if strings.EqualFold(comment, "fit") || IsLayoutComment(comment) {
			continue
		}

		// Try parsing comment lines as YAML or key: value pairs
		lines := strings.Split(comment, "\n")
		hasDirective := false
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			// Match key: value
			idx := strings.Index(line, ":")
			if idx > 0 {
				rawKey := strings.TrimSpace(line[:idx])
				rawValue := strings.TrimSpace(line[idx+1:])
				// Remove surrounding quotes if present
				rawValue = strings.Trim(rawValue, `"'`)

				isScoped := strings.HasPrefix(rawKey, "_")
				cleanKey := strings.TrimPrefix(rawKey, "_")

				// Check if this is a known Marp directive key
				if isKnownDirectiveKey(strings.ToLower(cleanKey)) {
					hasDirective = true
					entry := RawDirectiveEntry{
						Key:      cleanKey,
						Value:    rawValue,
						IsScoped: isScoped,
					}
					if isScoped {
						scoped = append(scoped, entry)
					} else {
						global = append(global, entry)
					}
				}
			}
		}

		// If no directives found, treat the whole comment as speaker notes
		if !hasDirective {
			notes = append(notes, comment)
		}
	}
	return
}

// parseHeadingDividerString parses Marp headingDivider string values:
// "2" -> [1, 2], "[2, 3]" -> [2, 3], "false"/"0"/"none" -> nil.
func parseHeadingDividerString(raw string) []int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	lower := strings.ToLower(s)
	if lower == "false" || lower == "0" || lower == "none" || lower == "null" {
		return nil
	}
	// Bracketed or comma-separated list: [2, 3] or 2,3
	if strings.HasPrefix(s, "[") || strings.Contains(s, ",") {
		s = strings.Trim(s, "[]")
		parts := strings.FieldsFunc(s, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t'
		})
		var levels []int
		seen := make(map[int]bool)
		for _, p := range parts {
			if lv, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && lv >= 1 && lv <= 6 && !seen[lv] {
				levels = append(levels, lv)
				seen[lv] = true
			}
		}
		return levels
	}
	// Single integer n -> levels 1..n (Marpit spec)
	if lv, err := strconv.Atoi(s); err == nil {
		if lv <= 0 {
			return nil
		}
		if lv > 6 {
			lv = 6
		}
		levels := make([]int, 0, lv)
		for i := 1; i <= lv; i++ {
			levels = append(levels, i)
		}
		return levels
	}
	return nil
}

func parseHeadingDividerAny(v interface{}) []int {
	switch val := v.(type) {
	case bool:
		return nil
	case int:
		return parseHeadingDividerString(strconv.Itoa(val))
	case int64:
		return parseHeadingDividerString(strconv.FormatInt(val, 10))
	case uint64:
		return parseHeadingDividerString(strconv.FormatUint(val, 10))
	case float64:
		return parseHeadingDividerString(strconv.Itoa(int(val)))
	case string:
		return parseHeadingDividerString(val)
	case []interface{}:
		var levels []int
		seen := make(map[int]bool)
		for _, item := range val {
			var lv int
			var ok bool
			switch iv := item.(type) {
			case int:
				lv, ok = iv, true
			case int64:
				lv, ok = int(iv), true
			case uint64:
				lv, ok = int(iv), true
			case float64:
				lv, ok = int(iv), true
			case string:
				if parsed, err := strconv.Atoi(strings.TrimSpace(iv)); err == nil {
					lv, ok = parsed, true
				}
			}
			if ok && lv >= 1 && lv <= 6 && !seen[lv] {
				levels = append(levels, lv)
				seen[lv] = true
			}
		}
		return levels
	}
	return nil
}

// parseTransitionDirective parses a Marp transition directive such as "fade", "slide 500ms",
// "slide-vertical 0.4s", "dissolve", "push", or "none".
func parseTransitionDirective(raw string) (mode string, durationMs int) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	if len(fields) == 0 {
		return "", 0
	}
	switch fields[0] {
	case "none", "false", "off":
		mode = "none"
	case "fade", "fade-out", "dissolve", "glow", "melt":
		mode = "fade"
	case "slide", "horizontal", "push", "pull", "cover", "reveal", "wipe", "coverflow", "cube", "flip", "zoom":
		mode = "slide"
	case "slide-vertical", "vertical", "fall", "drop", "clockwise", "counterclockwise":
		mode = "slide-vertical"
	default:
		// Fallback to fade for other recognized/custom CSS transition names
		mode = "fade"
	}
	if len(fields) >= 2 {
		durStr := fields[1]
		if strings.HasSuffix(durStr, "ms") {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(durStr, "ms"), 64); err == nil && v > 0 {
				durationMs = int(v + 0.5)
			}
		} else if strings.HasSuffix(durStr, "s") {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(durStr, "s"), 64); err == nil && v > 0 {
				durationMs = int(v*1000.0 + 0.5)
			}
		} else if v, err := strconv.Atoi(durStr); err == nil && v > 0 {
			durationMs = v
		}
	}
	return mode, durationMs
}

func (d *Directives) applyPaginateValue(raw string) {
	val := strings.ToLower(strings.TrimSpace(raw))
	switch val {
	case "skip":
		d.Paginate = false
		d.PaginateMode = "skip"
	case "hold":
		d.Paginate = true
		d.PaginateMode = "hold"
	case "true", "yes", "1":
		d.Paginate = true
		d.PaginateMode = "true"
	case "false", "no", "0":
		d.Paginate = false
		d.PaginateMode = "false"
	default:
		if b, err := strconv.ParseBool(val); err == nil {
			d.Paginate = b
			if b {
				d.PaginateMode = "true"
			} else {
				d.PaginateMode = "false"
			}
		}
	}
}

// ApplyEntry applies a key-value directive to Directives.
func (d *Directives) ApplyEntry(key, value string) {
	switch strings.ToLower(key) {
	case "theme":
		d.Theme = strings.TrimSpace(value)
	case "class":
		// Handle comma or space separated classes
		val := strings.ReplaceAll(value, ",", " ")
		fields := strings.Fields(val)
		d.Classes = fields
	case "paginate":
		d.applyPaginateValue(value)
	case "header":
		d.Header = strings.TrimSpace(value)
	case "footer":
		d.Footer = strings.TrimSpace(value)
	case "backgroundcolor":
		d.BackgroundColor = strings.TrimSpace(value)
	case "color":
		d.Color = strings.TrimSpace(value)
	case "backgroundimage":
		d.BackgroundImage = strings.TrimSpace(value)
	case "backgroundposition":
		d.BackgroundPosition = strings.TrimSpace(value)
	case "backgroundrepeat":
		d.BackgroundRepeat = strings.TrimSpace(value)
	case "backgroundsize":
		d.BackgroundSize = strings.TrimSpace(value)
	case "headingdivider":
		d.HeadingDivider = parseHeadingDividerString(value)
	case "transition":
		mode, dur := parseTransitionDirective(value)
		d.Transition = mode
		if dur > 0 {
			d.TransitionDurationMs = dur
		}
	case "size":
		d.Size = strings.TrimSpace(value)
	case "math":
		d.Math = strings.TrimSpace(value)
	case "title":
		d.Title = strings.TrimSpace(value)
	}
}

// ParseFrontmatter parses the YAML frontmatter at the beginning of a document.
func ParseFrontmatter(content string) (Directives, string, error) {
	var dir Directives
	dir.Theme = "default" // default fallback

	normalized := strings.TrimPrefix(content, "\uFEFF")
	normalized = strings.ReplaceAll(normalized, "\r\n", "\n")
	trimmed := strings.TrimLeft(normalized, " \t\n")
	if !strings.HasPrefix(trimmed, "---\n") {
		return dir, content, nil
	}

	// Find the closing ---
	afterFirst := strings.TrimPrefix(trimmed, "---\n")
	idx := strings.Index(afterFirst, "\n---")
	if idx == -1 {
		return dir, content, nil
	}

	yamlStr := afterFirst[:idx]
	rest := afterFirst[idx+4:] // skip \n---

	var raw map[string]interface{}
	if err := yaml.Unmarshal([]byte(yamlStr), &raw); err != nil {
		return dir, content, err
	}
	if raw == nil {
		return dir, content, nil
	}
	dir.HasFrontmatter = true

	for k, v := range raw {
		key := strings.ToLower(k)
		switch key {
		case "marp":
			switch val := v.(type) {
			case bool:
				dir.Marp = val
			case string:
				dir.Marp, _ = strconv.ParseBool(val)
			}
		case "theme":
			if s, ok := v.(string); ok {
				dir.Theme = s
			}
		case "class":
			switch val := v.(type) {
			case string:
				dir.Classes = strings.Fields(strings.ReplaceAll(val, ",", " "))
			case []interface{}:
				for _, item := range val {
					if s, ok := item.(string); ok {
						dir.Classes = append(dir.Classes, s)
					}
				}
			}
		case "paginate":
			switch val := v.(type) {
			case bool:
				if val {
					dir.applyPaginateValue("true")
				} else {
					dir.applyPaginateValue("false")
				}
			case string:
				dir.applyPaginateValue(val)
			}
		case "header":
			if s, ok := v.(string); ok {
				dir.Header = s
			}
		case "footer":
			if s, ok := v.(string); ok {
				dir.Footer = s
			}
		case "backgroundcolor":
			if s, ok := v.(string); ok {
				dir.BackgroundColor = s
			}
		case "color":
			if s, ok := v.(string); ok {
				dir.Color = s
			}
		case "backgroundimage":
			if s, ok := v.(string); ok {
				dir.BackgroundImage = s
			}
		case "backgroundposition":
			if s, ok := v.(string); ok {
				dir.BackgroundPosition = s
			}
		case "backgroundrepeat":
			if s, ok := v.(string); ok {
				dir.BackgroundRepeat = s
			}
		case "backgroundsize":
			if s, ok := v.(string); ok {
				dir.BackgroundSize = s
			}
		case "headingdivider":
			dir.HeadingDivider = parseHeadingDividerAny(v)
		case "transition":
			switch val := v.(type) {
			case bool:
				if !val {
					dir.Transition = "none"
				}
			case string:
				mode, dur := parseTransitionDirective(val)
				dir.Transition = mode
				if dur > 0 {
					dir.TransitionDurationMs = dur
				}
			}
		case "size":
			if s, ok := v.(string); ok {
				dir.Size = s
			}
		case "math":
			if s, ok := v.(string); ok {
				dir.Math = s
			}
		case "title":
			if s, ok := v.(string); ok {
				dir.Title = s
			}
		}
	}

	return dir, strings.Trim(rest, "\r\n"), nil
}
