---
marp: true
theme: default
paginate: true
header: "marp-tui // Terminal Presentation Engine"
footer: "Built with Go 1.27 & Charm Bubble Tea v2"
---

<!-- _class: lead -->
# Marp TUI
### High-Fidelity Terminal Presentation Tool
Presented with Go 1.27 + Bubble Tea v2 + Lip Gloss v2

---

## 🚀 Key Features

- **VSCode Marp Parity**: 16:9 theatrical card staging & shadow
- **Official Themes**: `default`, `gaia`, `uncover` & `invert` modes
- **24-bit TrueColor Graphics**: Subpixel Half-Block (`▀`) & Kitty/iTerm2/Sixel
- **Split Backgrounds**: `![bg right:40%]` 2-column layout
- **Hot Reload**: Instant updates on file save (100ms debounce)
- **Quick Jump**: `o` or `Tab` to jump across slides

---

## ⚡ Go 1.27 Code Highlight

Code blocks with macOS header dots & Chroma 24-bit TrueColor:

```go
package main

import "fmt"

func main() {
    // Range over integer in modern Go
    for i := range 3 {
        fmt.Printf("Marp slide rendering step %d\n", i+1)
    }
}
```

---

## 🖼 Split Background Layout

![bg right:40%](assets/hero.png)

### 2-Column Presentation

Marp's popular `![bg right]` syntax is fully supported!

- Text flows on the left pane
- Scaled image renders on the right
- Preserves full cell-level alignment
- Alpha blended with theme background

---

## 📊 Feature Comparison Table

| Feature | Legacy CLI Viewers | marp-tui |
| :--- | :---: | :---: |
| 16:9 Aspect Ratio Staging | ❌ | **Yes (Card Staging)** |
| Marp Split Background (`![bg]`) | ❌ | **Yes** |
| Theme Inversion (`invert`) | ❌ | **Yes** |
| Chroma 24-bit Syntax Highlight | ⚠️ Partial | **Yes** |
| Zero-flicker Hot Reload | ❌ | **Yes (fsnotify)** |

---

## 📝 Quotes & Task Lists

> "Terminal user interfaces don't have to look like 1980s mainframe text. With 24-bit color and thoughtful typography, they can rival desktop GUIs."

### Checklist for Presentations
- [x] Configure Marp frontmatter
- [x] Write slides with standard Markdown
- [x] Launch `marp-tui slides.md`
- [ ] Deliver an unforgettable talk!

---

<!-- _class: invert -->
<!-- _backgroundColor: #161922 -->
<!-- _color: #00E5FF -->

# Invert Mode & Custom Colors

This slide demonstrates `<!-- _class: invert -->` and custom colors:

- `_backgroundColor: #161922`
- `_color: #00E5FF`
- Dynamic contrast detection automatically swaps Chroma themes
- Smooth transition between slide palettes

---

<!-- theme: gaia -->
<!-- _class: lead -->

# Gaia Theme
Warm typography and bold headings inspired by Nature

---

# 日本語スライド **表示テスト**

![bg right:38% opacity:.65 blur:3px](assets/hero.png)

### フラグメント箇条書き（段階表示）

* `→` / `Space` / **マウススクロール下** で 1 項目ずつ表示されます
* 漢字・ひらがな・カタカナの **ベクター見出し画像** にも対応
* 背景フィルタ（`opacity:.65` / `blur:3px`）でテキストを見やすく調整
* 画像ファイルの差し替えも `r` キーや保存で即座に反映

---

## 日本語テーブル & 表現テスト

> ターミナル上でも、日本語の見出し・表・引用・コードをくっきり美しくプレゼンできます。

| 機能 | 記法 / 操作 | 状態 |
| :--- | :--- | :---: |
| フラグメント段階表示 | `* 箇条書き` + スクロール / `→` | **対応済み** |
| 背景画像フィルタ | `![bg opacity:.65 blur:3px](...)` | **対応済み** |
| 日本語見出し画像化 | `# 日本語 **強調**` (Sixel / Kitty) | **対応済み** |
| ホットリロード | ファイル保存 / `r` キー | **対応済み** |

---

<!-- _class: lead -->
# Thank You!

Enjoy presenting with **marp-tui**!

Press `?` for keyboard shortcuts, `o` for slide jump, or `q` to exit.
