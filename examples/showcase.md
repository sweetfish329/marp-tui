---
marp: true
theme: default
paginate: true
header: "**marp-tui** // :rocket: Terminal Presentation Engine"
footer: "*Built with Go 1.27 & Charm Bubble Tea v2* :sparkles:"
---

<!-- _class: lead -->
<!-- _paginate: skip -->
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

<!-- _transition: fade 400ms -->
<style scoped>
/* <style> blocks are safely stripped in TUI mode */
section { font-size: 28px; }
</style>

## :sparkles: 数式・HTML タグ・絵文字ショートコード

- **インライン数式**: $E = mc^2$ / $\alpha + \beta \leq \infty$ / $\forall x \in \mathbb{R}$
- **ブロック数式**:

$$
\sum_{i=1}^{n} i = \frac{n(n+1)}{2}, \quad c = \sqrt{a^2 + b^2}
$$

- **HTML タグ**: <mark>ハイライト</mark>・H<sub>2</sub>O・2<sup>10</sup>=1024・<kbd>Ctrl</kbd>+<kbd>C</kbd>・<span style="color: #FF7043">カラー指定</span><br>改行タグ `<br>` もそのまま反映されます
- **絵文字ショートコード**: :rocket: :fire: :tada: :white_check_mark: :warning: :bulb:（`:rocket:` のコード表記は保護）

---

<!-- _class: lead -->
<!-- _transition: slide 400ms -->

# <!-- fit --> Auto-scaling Heading!

`# <!-- fit --> ...` で見出しをスライド幅いっぱいに自動拡大します

---

<!-- _paginate: hold -->
<!-- _transition: slide-vertical 450ms -->

![bg right:42% vertical grayscale contrast:1.3](assets/hero.png)
![bg right sepia:90% hue-rotate:30deg](assets/hero.png)

## :art: 複数背景画像 & 拡張フィルタ

右ペインに 2 枚の背景画像を `vertical` で縦積み配置しています。

- 上段: `grayscale` + `contrast:1.3`
- 下段: `sepia:90%` + `hue-rotate:30deg`
- その他 `invert` / `saturate` / `opacity` / `brightness` / `blur` に対応
- このスライドは `<!-- _paginate: hold -->` でページ番号を据え置き中！

---

## :framed_picture: インライン画像フィルタ & 配置

インライン画像にも `w:` / `h:`・配置（`left` / `center` / `right`）・全フィルタが効きます：

![w:42% center hue-rotate:180deg saturate:1.6](assets/hero.png)

`![w:42% center hue-rotate:180deg saturate:1.6](assets/hero.png)`

---

<!-- headingDivider: 2 -->
## :scissors: headingDivider 自動分割 (1/2)

`<!-- headingDivider: 2 -->` を指定すると、`---` を書かなくても `##` 見出しで自動的にスライド分割されます。

### `###` (H3) は分割されず同じスライドに残ります

- 既存資料の多くで使われる Marp 定番記法に対応
- 次の `##` 見出しから自動で新スライドになります

## :scissors: headingDivider 自動分割 (2/2)

`---` なしで自動的に分割された 2 枚目のスライドです :tada:

- 数値指定（`headingDivider: 2` → H1〜H2）と配列指定（`[2, 3]`）の両対応
- `<!-- headingDivider: false -->` でいつでも解除可能

<!-- headingDivider: false -->

---

![bg right:40% fit](assets/hero.png)

## :framed_picture: `![bg right:40% fit]` アスペクト比維持

`fit` / `contain` 指定時は Kitty / iTerm2 / Sixel / HalfBlock すべてで縦横比を厳守し、ペイン中央に綺麗に配置します。

- 引き伸ばしゼロ（`cover` は従来どおりトリミング全面表示）
- スプリット 2 カラムの図表スライドに最適

---

## :sparkles: テキスト 2 カラム & 2x2 グリッド

<!-- columns: 50% 50% -->
### 簡易記法 (`<!-- columns -->`)
- `<!-- columns -->` 〜 `<!-- column -->` 〜 `<!-- /columns -->`
- 比率指定: `<!-- columns: 40% 60% -->`
- 本家 Marp でもコメントとして無視される安全設計
<!-- column -->
### HTML コンテナ互換
- `<div class="cols-equal">` / `<div class="columns">`
- `<div class="grid-2x2">` で 2x2 グリッド描画
- 縦に溢れたスライドは `⚠ OVERFLOW` 表示 + `J` / `Shift+↓` でスクロール可能
<!-- /columns -->

---

![bg](assets/hero.png)

____

<!-- _class: lead -->
# Thank You!

Enjoy presenting with **marp-tui**! :rocket:

Press `?` for keyboard shortcuts, `o` for slide jump, or `q` to exit.
