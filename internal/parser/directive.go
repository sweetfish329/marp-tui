package parser

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

// Directives represents the styling and layout settings for a slide.
type Directives struct {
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

var htmlCommentRegex = regexp.MustCompile(`(?s)<!--(.*?)-->`)

// ParseHTMLComments extracts both global and scoped directives as well as speaker notes.
func ParseHTMLComments(markdown string) (global []RawDirectiveEntry, scoped []RawDirectiveEntry, notes []string) {
	matches := htmlCommentRegex.FindAllStringSubmatch(markdown, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		comment := strings.TrimSpace(match[1])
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

// ParseFrontmatter parses the YAML frontmatter at the beginning of a document.
func ParseFrontmatter(content string) (Directives, string, error) {
	var dir Directives
	dir.Theme = "default" // default fallback

	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "---") {
		return dir, content, nil
	}

	// Find the closing ---
	afterFirst := strings.TrimPrefix(trimmed, "---")
	idx := strings.Index(afterFirst, "\n---")
	if idx == -1 {
		return dir, content, nil
	}

	yamlStr := afterFirst[:idx]
	rest := afterFirst[idx+4:] // skip \n---

	var raw map[string]interface{}
	if err := yaml.Unmarshal([]byte(yamlStr), &raw); err != nil {
		return dir, rest, err
	}

	for k, v := range raw {
		key := strings.ToLower(k)
		switch key {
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
