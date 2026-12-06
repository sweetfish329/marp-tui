package renderer

import (
	"strings"
	"unicode"
)

var superscriptMap = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴',
	'5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾',
	'a': 'ᵃ', 'b': 'ᵇ', 'c': 'ᶜ', 'd': 'ᵈ', 'e': 'ᵉ',
	'f': 'ᶠ', 'g': 'ᵍ', 'h': 'ʰ', 'i': 'ⁱ', 'j': 'ʲ',
	'k': 'ᵏ', 'l': 'ˡ', 'm': 'ᵐ', 'n': 'ⁿ', 'o': 'ᵒ',
	'p': 'ᵖ', 'r': 'ʳ', 's': 'ˢ', 't': 'ᵗ', 'u': 'ᵘ',
	'v': 'ᵛ', 'w': 'ʷ', 'x': 'ˣ', 'y': 'ʸ', 'z': 'ᶻ',
	'A': 'ᴬ', 'B': 'ᴮ', 'D': 'ᴰ', 'E': 'ᴱ', 'G': 'ᴳ',
	'H': 'ᴴ', 'I': 'ᴵ', 'J': 'ᴶ', 'K': 'ᴷ', 'L': 'ᴸ',
	'M': 'ᴹ', 'N': 'ᴺ', 'O': 'ᴼ', 'P': 'ᴾ', 'R': 'ᴿ',
	'T': 'ᵀ', 'U': 'ᵁ', 'V': 'ⱽ', 'W': 'ᵂ',
}

var subscriptMap = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄',
	'5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎',
	'a': 'ₐ', 'e': 'ₑ', 'h': 'ₕ', 'i': 'ᵢ', 'j': 'ⱼ',
	'k': 'ₖ', 'l': 'ₗ', 'm': 'ₘ', 'n': 'ₙ', 'o': 'ₒ',
	'p': 'ₚ', 'r': 'ᵣ', 's': 'ₛ', 't': 'ₜ', 'u': 'ᵤ',
	'v': 'ᵥ', 'x': 'ₓ',
}

var latexSymbols = map[string]string{
	// Greek lowercase
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ",
	"epsilon": "ε", "varepsilon": "ε", "zeta": "ζ", "eta": "η",
	"theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ",
	"pi": "π", "varpi": "ϖ", "rho": "ρ", "sigma": "σ",
	"varsigma": "ς", "tau": "τ", "upsilon": "υ", "phi": "φ",
	"varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	// Greek uppercase
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ",
	"Xi": "Ξ", "Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ",
	"Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	// Operators & relations
	"times": "×", "div": "÷", "pm": "±", "mp": "∓", "cdot": "·", "cdots": "⋯",
	"ldots": "…", "dots": "…", "circ": "∘", "bullet": "•", "star": "⋆",
	"leq": "≤", "le": "≤", "geq": "≥", "ge": "≥", "neq": "≠", "ne": "≠",
	"approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫", "perp": "⊥", "parallel": "∥",
	// Sets & logic
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "supset": "⊃",
	"subseteq": "⊆", "supseteq": "⊇", "cup": "∪", "cap": "∩",
	"emptyset": "∅", "varnothing": "∅",
	"forall": "∀", "exists": "∃", "nexists": "∄", "neg": "¬", "lnot": "¬",
	"land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
	"implies": "⇒", "iff": "⇔", "therefore": "∴", "because": "∵",
	// Calculus & misc
	"sum": "∑", "prod": "∏", "coprod": "∐",
	"int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"partial": "∂", "nabla": "∇", "infty": "∞", "aleph": "ℵ",
	"degree": "°", "angle": "∠", "triangle": "△", "prime": "′",
	// Arrows
	"to": "→", "rightarrow": "→", "leftarrow": "←", "leftrightarrow": "↔",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔",
	"uparrow": "↑", "downarrow": "↓", "mapsto": "↦", "longrightarrow": "⟶",
	// Delimiters / spacing
	"langle": "⟨", "rangle": "⟩", "lceil": "⌈", "rceil": "⌉", "lfloor": "⌊", "rfloor": "⌋",
	"quad": "  ", "qquad": "    ",
}

var blackboardMap = map[string]string{
	"R": "ℝ", "N": "ℕ", "Z": "ℤ", "Q": "ℚ", "C": "ℂ", "P": "ℙ", "E": "𝔼", "H": "ℍ",
}

// toSuperscript converts ASCII characters to Unicode superscript glyphs where available.
func toSuperscript(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if rep, ok := superscriptMap[r]; ok {
			sb.WriteRune(rep)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// toSubscript converts ASCII characters to Unicode subscript glyphs where available.
func toSubscript(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if rep, ok := subscriptMap[r]; ok {
			sb.WriteRune(rep)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func canConvertAll(s string, m map[rune]rune) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if _, ok := m[r]; !ok && r != ' ' {
			return false
		}
	}
	return true
}

// formatLatexMath converts common LaTeX math expressions into readable Unicode math text
// suitable for terminal presentation slides.
func formatLatexMath(expr string) string {
	s := strings.TrimSpace(expr)
	if s == "" {
		return ""
	}
	// Replace display line breaks \\ with newline
	s = strings.ReplaceAll(s, `\\`, "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = formatLatexLine(strings.TrimSpace(line))
	}
	return strings.Join(lines, "\n")
}

func formatLatexLine(s string) string {
	var sb strings.Builder
	n := len(s)
	i := 0

	readGroup := func() (string, bool) {
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			return "", false
		}
		if s[i] == '{' {
			i++
			start := i
			depth := 1
			for i < n && depth > 0 {
				if s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if s[i] == '{' {
					depth++
				} else if s[i] == '}' {
					depth--
				}
				i++
			}
			end := i
			if depth == 0 && end > start {
				end--
			}
			return s[start:end], true
		}
		// Single token (either \cmd or 1 rune)
		if s[i] == '\\' {
			start := i
			i++
			for i < n && unicode.IsLetter(rune(s[i])) {
				i++
			}
			return s[start:i], true
		}
		ch := s[i : i+1]
		i++
		return ch, true
	}

	for i < n {
		ch := s[i]
		if ch == '\\' {
			i++
			if i >= n {
				break
			}
			// Escaped punctuation / spacing commands
			if !unicode.IsLetter(rune(s[i])) {
				switch s[i] {
				case ',', ';', ':', ' ':
					sb.WriteByte(' ')
				case '!':
					// negative thin space -> omit
				case '{', '}', '%', '$', '&', '_', '#', '|':
					sb.WriteByte(s[i])
				default:
					sb.WriteByte(s[i])
				}
				i++
				continue
			}

			cmdStart := i
			for i < n && unicode.IsLetter(rune(s[i])) {
				i++
			}
			cmd := s[cmdStart:i]

			switch cmd {
			case "left", "right", "big", "Big", "bigg", "Bigg", "displaystyle", "textstyle":
				continue
			case "frac", "dfrac", "tfrac":
				num, ok1 := readGroup()
				den, ok2 := readGroup()
				if ok1 && ok2 {
					fNum := formatLatexLine(num)
					fDen := formatLatexLine(den)
					if strings.ContainsAny(fNum, " +-") {
						fNum = "(" + fNum + ")"
					}
					if strings.ContainsAny(fDen, " +-") {
						fDen = "(" + fDen + ")"
					}
					sb.WriteString(fNum + "/" + fDen)
				}
			case "sqrt":
				// Optional [n] root index
				for i < n && s[i] == ' ' {
					i++
				}
				rootPrefix := "√"
				if i < n && s[i] == '[' {
					if endIdx := strings.IndexByte(s[i+1:], ']'); endIdx != -1 {
						idxStr := strings.TrimSpace(s[i+1 : i+1+endIdx])
						i = i + 1 + endIdx + 1
						if idxStr == "3" {
							rootPrefix = "∛"
						} else if idxStr == "4" {
							rootPrefix = "∜"
						} else {
							rootPrefix = toSuperscript(idxStr) + "√"
						}
					}
				}
				arg, ok := readGroup()
				if ok {
					fArg := formatLatexLine(arg)
					if len([]rune(fArg)) == 1 {
						sb.WriteString(rootPrefix + fArg)
					} else {
						sb.WriteString(rootPrefix + "(" + fArg + ")")
					}
				} else {
					sb.WriteString(rootPrefix)
				}
			case "mathbb":
				arg, ok := readGroup()
				if ok {
					for _, r := range arg {
						if bb, found := blackboardMap[string(r)]; found {
							sb.WriteString(bb)
						} else {
							sb.WriteRune(r)
						}
					}
				}
			case "text", "textrm", "mathrm", "mathbf", "mathit", "mathsf", "mathcal", "operatorname", "boldsymbol":
				arg, ok := readGroup()
				if ok {
					sb.WriteString(formatLatexLine(arg))
				}
			case "hat":
				arg, ok := readGroup()
				if ok {
					sb.WriteString(formatLatexLine(arg) + "\u0302")
				}
			case "bar", "overline":
				arg, ok := readGroup()
				if ok {
					sb.WriteString(formatLatexLine(arg) + "\u0304")
				}
			case "vec":
				arg, ok := readGroup()
				if ok {
					sb.WriteString(formatLatexLine(arg) + "\u20D7")
				}
			case "sin", "cos", "tan", "log", "ln", "exp", "lim", "max", "min", "arg", "det", "dim", "mod", "gcd", "sup", "inf":
				sb.WriteString(cmd)
			default:
				if sym, ok := latexSymbols[cmd]; ok {
					sb.WriteString(sym)
				} else {
					sb.WriteString(cmd)
				}
			}
			continue
		}

		if ch == '^' {
			i++
			arg, ok := readGroup()
			if ok {
				fArg := formatLatexLine(arg)
				if canConvertAll(fArg, superscriptMap) {
					sb.WriteString(toSuperscript(fArg))
				} else {
					sb.WriteString("^(" + fArg + ")")
				}
			}
			continue
		}

		if ch == '_' {
			i++
			arg, ok := readGroup()
			if ok {
				fArg := formatLatexLine(arg)
				if canConvertAll(fArg, subscriptMap) {
					sb.WriteString(toSubscript(fArg))
				} else {
					sb.WriteString("_(" + fArg + ")")
				}
			}
			continue
		}

		if ch == '{' || ch == '}' {
			i++
			continue
		}

		if ch == '&' {
			// Alignment tab in aligned/matrix environments
			sb.WriteByte(' ')
			i++
			continue
		}

		sb.WriteByte(ch)
		i++
	}

	return strings.TrimSpace(sb.String())
}

// extractBlockMath checks if a trimmed paragraph string is a display math block ($$...$$).
func extractBlockMath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "$$") || !strings.HasSuffix(trimmed, "$$") || len(trimmed) < 5 {
		return "", false
	}
	inner := strings.TrimSpace(trimmed[2 : len(trimmed)-2])
	if inner == "" {
		return "", false
	}
	// Avoid matching two separate inline math expressions like "$a$ + $b$" (already requires $$ prefix/suffix)
	// Also ensure there is no unescaped $$ inside
	if strings.Contains(inner, "$$") {
		return "", false
	}
	return inner, true
}

// renderInlineMathInText replaces $...$ inline math expressions in plain text with formatted Unicode math.
func renderInlineMathInText(s, stylePrefix, restoreSeq string) string {
	if !strings.Contains(s, "$") {
		return s
	}
	var sb strings.Builder
	n := len(s)
	i := 0

	for i < n {
		if s[i] == '\\' && i+1 < n && s[i+1] == '$' {
			sb.WriteByte('$')
			i += 2
			continue
		}
		if s[i] == '$' {
			// Skip $$ (handled at block level or leave untouched if malformed inline)
			if i+1 < n && s[i+1] == '$' {
				// Inline $$...$$ fallback
				endIdx := strings.Index(s[i+2:], "$$")
				if endIdx > 0 {
					expr := strings.TrimSpace(s[i+2 : i+2+endIdx])
					if expr != "" {
						sb.WriteString(stylePrefix)
						sb.WriteString(formatLatexMath(expr))
						sb.WriteString(restoreSeq)
						i = i + 2 + endIdx + 2
						continue
					}
				}
				sb.WriteString("$$")
				i += 2
				continue
			}

			// Look for closing unescaped '$'
			// According to Pandoc/KaTeX/Marp rules: opening '$' must not be followed by space,
			// and closing '$' must not be preceded by space (nor immediately followed by a digit, e.g. $5 and $10).
			if i+1 < n && s[i+1] != ' ' && s[i+1] != '\t' && s[i+1] != '\n' {
				j := i + 1
				foundClose := -1
				for j < n {
					if s[j] == '\\' && j+1 < n {
						j += 2
						continue
					}
					if s[j] == '\n' {
						break
					}
					if s[j] == '$' {
						if j > i+1 && s[j-1] != ' ' && s[j-1] != '\t' {
							if j+1 >= n || !unicode.IsDigit(rune(s[j+1])) {
								foundClose = j
							}
						}
						break
					}
					j++
				}
				if foundClose != -1 {
					expr := s[i+1 : foundClose]
					sb.WriteString(stylePrefix)
					sb.WriteString(formatLatexMath(expr))
					sb.WriteString(restoreSeq)
					i = foundClose + 1
					continue
				}
			}
		}

		sb.WriteByte(s[i])
		i++
	}

	return sb.String()
}
