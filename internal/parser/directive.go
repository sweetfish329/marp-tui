package parser

import (
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

// Directives represents the styling and layout settings for a slide.
type Directives struct {
	Marp            bool     `yaml:"marp"`
	HasFrontmatter  bool     `yaml:"-"`
	Theme           string   `yaml:"theme"`
	Classes         []string `yaml:"class"`
	Paginate        bool     `yaml:"paginate"`
	Header          string   `yaml:"header"`
	Footer          string   `yaml:"footer"`
	BackgroundColor string   `yaml:"backgroundColor"`
	Color           string   `yaml:"color"`
}

// Clone returns a deep copy of the directives.
func (d Directives) Clone() Directives {
	cloned := d
	if d.Classes != nil {
		cloned.Classes = make([]string, len(d.Classes))
		copy(cloned.Classes, d.Classes)
	}
	return cloned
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

// ParseHTMLComments extracts both global and scoped directives as well as speaker notes.
func ParseHTMLComments(markdown string) (global []RawDirectiveEntry, scoped []RawDirectiveEntry, notes []string) {
	ranges := findHTMLCommentsOutsideCode(markdown)
	for _, r := range ranges {
		inner := markdown[r[0]+4 : r[1]-3]
		comment := strings.TrimSpace(inner)
		if comment == "" {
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
				// Remove quotes if present
				rawValue = strings.Trim(rawValue, `"'`)

				isScoped := strings.HasPrefix(rawKey, "_")
				cleanKey := strings.TrimPrefix(rawKey, "_")

				// Check if this is a known Marp directive key
				switch strings.ToLower(cleanKey) {
				case "theme", "class", "paginate", "header", "footer", "backgroundcolor", "color":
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
		val := strings.ToLower(strings.TrimSpace(value))
		b, err := strconv.ParseBool(val)
		if err == nil {
			d.Paginate = b
		} else {
			d.Paginate = (val == "true" || val == "yes" || val == "1" || val == "hold")
		}
	case "header":
		d.Header = strings.TrimSpace(value)
	case "footer":
		d.Footer = strings.TrimSpace(value)
	case "backgroundcolor":
		d.BackgroundColor = strings.TrimSpace(value)
	case "color":
		d.Color = strings.TrimSpace(value)
	}
}

// HasMarpFrontmatter checks whether the markdown content starts with a YAML frontmatter containing marp: true.
func HasMarpFrontmatter(content string) bool {
	dir, _, err := ParseFrontmatter(content)
	if err != nil {
		return false
	}
	return dir.Marp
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
				dir.Paginate = val
			case string:
				dir.Paginate, _ = strconv.ParseBool(val)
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
		}
	}

	return dir, strings.Trim(rest, "\r\n"), nil
}
