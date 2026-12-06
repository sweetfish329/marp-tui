package parser

import (
	"strings"
)

// emojiShortcodes maps common GitHub / Marp emoji shortcodes to Unicode emoji.
var emojiShortcodes = map[string]string{
	// Smileys & people
	"smile":                        "😄",
	"grinning":                     "😀",
	"smiley":                       "😃",
	"grin":                         "😁",
	"laughing":                     "😆",
	"satisfied":                    "😆",
	"sweat_smile":                  "😅",
	"rofl":                         "🤣",
	"joy":                          "😂",
	"slightly_smiling_face":        "🙂",
	"wink":                         "😉",
	"blush":                        "😊",
	"innocent":                     "😇",
	"heart_eyes":                   "😍",
	"star_struck":                  "🤩",
	"yum":                          "😋",
	"stuck_out_tongue":             "😛",
	"stuck_out_tongue_winking_eye": "😜",
	"thinking":                     "🤔",
	"neutral_face":                 "😐",
	"expressionless":               "😑",
	"unamused":                     "😒",
	"roll_eyes":                    "🙄",
	"grimacing":                    "😬",
	"relieved":                     "😌",
	"pensive":                      "😔",
	"sleepy":                       "😪",
	"sleeping":                     "😴",
	"mask":                         "😷",
	"sunglasses":                   "😎",
	"nerd_face":                    "🤓",
	"confused":                     "😕",
	"worried":                      "😟",
	"open_mouth":                   "😮",
	"hushed":                       "😯",
	"astonished":                   "😲",
	"flushed":                      "😳",
	"cry":                          "😢",
	"sob":                          "😭",
	"scream":                       "😱",
	"sweat":                        "😓",
	"disappointed":                 "😞",
	"angry":                        "😠",
	"rage":                         "😡",
	"exploding_head":               "🤯",
	"partying_face":                "🥳",
	"shushing_face":                "🤫",
	"saluting_face":                "🫡",
	"skull":                        "💀",
	"ghost":                        "👻",
	"alien":                        "👽",
	"robot":                        "🤖",
	"poop":                         "💩",
	"hankey":                       "💩",

	// Gestures & hands
	"+1":              "👍",
	"thumbsup":        "👍",
	"-1":              "👎",
	"thumbsdown":      "👎",
	"ok_hand":         "👌",
	"clap":            "👏",
	"raised_hands":    "🙌",
	"pray":            "🙏",
	"handshake":       "🤝",
	"wave":            "👋",
	"muscle":          "💪",
	"point_right":     "👉",
	"point_left":      "👈",
	"point_up":        "☝",
	"point_down":      "👇",
	"v":               "✌",
	"crossed_fingers": "🤞",
	"eyes":            "👀",
	"brain":           "🧠",

	// Hearts & emotions
	"heart":           "❤",
	"red_heart":       "❤",
	"orange_heart":    "🧡",
	"yellow_heart":    "💛",
	"green_heart":     "💚",
	"blue_heart":      "💙",
	"purple_heart":    "💜",
	"black_heart":     "🖤",
	"white_heart":     "🤍",
	"broken_heart":    "💔",
	"sparkling_heart": "💖",
	"fire":            "🔥",
	"sparkles":        "✨",
	"star":            "⭐",
	"star2":           "🌟",
	"dizzy":           "💫",
	"boom":            "💥",
	"collision":       "💥",
	"zap":             "⚡",
	"100":             "💯",
	"tada":            "🎉",
	"confetti_ball":   "🎊",
	"balloon":         "🎈",
	"gift":            "🎁",
	"trophy":          "🏆",
	"medal_sports":    "🏅",
	"1st_place_medal": "🥇",
	"2nd_place_medal": "🥈",
	"3rd_place_medal": "🥉",
	"crown":           "👑",
	"gem":             "💎",

	// Tech, dev, work, objects
	"rocket":                     "🚀",
	"computer":                   "💻",
	"desktop_computer":           "🖥",
	"keyboard":                   "⌨",
	"iphone":                     "📱",
	"gear":                       "⚙",
	"wrench":                     "🔧",
	"hammer":                     "🔨",
	"hammer_and_wrench":          "🛠",
	"nut_and_bolt":               "🔩",
	"toolbox":                    "🧰",
	"mag":                        "🔍",
	"mag_right":                  "🔎",
	"bulb":                       "💡",
	"battery":                    "🔋",
	"electric_plug":              "🔌",
	"link":                       "🔗",
	"paperclip":                  "📎",
	"pushpin":                    "📌",
	"round_pushpin":              "📍",
	"bookmark":                   "🔖",
	"label":                      "🏷",
	"memo":                       "📝",
	"pencil":                     "📝",
	"pencil2":                    "✏",
	"book":                       "📖",
	"open_book":                  "📖",
	"books":                      "📚",
	"notebook":                   "📓",
	"page_facing_up":             "📄",
	"page_with_curl":             "📃",
	"clipboard":                  "📋",
	"file_folder":                "📁",
	"open_file_folder":           "📂",
	"card_index_dividers":        "🗂",
	"calendar":                   "📆",
	"date":                       "📅",
	"chart_with_upwards_trend":   "📈",
	"chart_with_downwards_trend": "📉",
	"bar_chart":                  "📊",
	"lock":                       "🔒",
	"unlock":                     "🔓",
	"key":                        "🔑",
	"shield":                     "🛡",
	"package":                    "📦",
	"inbox_tray":                 "📥",
	"outbox_tray":                "📤",
	"email":                      "📧",
	"envelope":                   "✉",
	"speech_balloon":             "💬",
	"thought_balloon":            "💭",
	"mega":                       "📣",
	"loudspeaker":                "📢",
	"bell":                       "🔔",
	"no_bell":                    "🔕",
	"hourglass":                  "⌛",
	"stopwatch":                  "⏱",
	"alarm_clock":                "⏰",
	"clock":                      "🕐",
	"watch":                      "⌚",
	"globe_with_meridians":       "🌐",
	"earth_asia":                 "🌏",
	"earth_americas":             "🌎",
	"earth_africa":               "🌍",
	"compass":                    "🧭",
	"world_map":                  "🗺",
	"bug":                        "🐛",
	"microscope":                 "🔬",
	"telescope":                  "🔭",
	"test_tube":                  "🧪",
	"dna":                        "🧬",
	"art":                        "🎨",
	"framed_picture":             "🖼",
	"camera":                     "📷",
	"video_camera":               "📹",
	"movie_camera":               "🎥",
	"musical_note":               "🎵",
	"notes":                      "🎶",
	"headphones":                 "🎧",
	"microphone":                 "🎤",
	"tv":                         "📺",
	"radio":                      "📻",
	"printer":                    "🖨",
	"floppy_disk":                "💾",
	"cd":                         "💿",
	"dvd":                        "📀",
	"moneybag":                   "💰",
	"dollar":                     "💵",
	"credit_card":                "💳",
	"shopping_cart":              "🛒",
	"recycle":                    "♻",
	"wastebasket":                "🗑",
	"broom":                      "🧹",
	"scissors":                   "✂",

	// Status, checks, warnings, arrows
	"white_check_mark":            "✅",
	"heavy_check_mark":            "✔",
	"ballot_box_with_check":       "☑",
	"x":                           "❌",
	"negative_squared_cross_mark": "❎",
	"heavy_multiplication_x":      "✖",
	"warning":                     "⚠",
	"no_entry":                    "⛔",
	"no_entry_sign":               "🚫",
	"prohibited":                  "🚫",
	"stop_sign":                   "🛑",
	"construction":                "🚧",
	"rotating_light":              "🚨",
	"exclamation":                 "❗",
	"heavy_exclamation_mark":      "❗",
	"question":                    "❓",
	"grey_question":               "❔",
	"grey_exclamation":            "❕",
	"bangbang":                    "‼",
	"interrobang":                 "⁉",
	"information_source":          "ℹ",
	"new":                         "🆕",
	"free":                        "🆓",
	"up":                          "🆙",
	"cool":                        "🆒",
	"ok":                          "🆗",
	"sos":                         "🆘",
	"arrow_right":                 "➡",
	"arrow_left":                  "⬅",
	"arrow_up":                    "⬆",
	"arrow_down":                  "⬇",
	"arrow_upper_right":           "↗",
	"arrow_lower_right":           "↘",
	"arrow_lower_left":            "↙",
	"arrow_upper_left":            "↖",
	"left_right_arrow":            "↔",
	"arrow_up_down":               "↕",
	"arrows_counterclockwise":     "🔄",
	"repeat":                      "🔁",
	"fast_forward":                "⏩",
	"rewind":                      "⏪",
	"arrow_forward":               "▶",
	"arrow_backward":              "◀",
	"heavy_plus_sign":             "➕",
	"heavy_minus_sign":            "➖",
	"heavy_division_sign":         "➗",
	"infinity":                    "♾",
	"red_circle":                  "🔴",
	"orange_circle":               "🟠",
	"yellow_circle":               "🟡",
	"green_circle":                "🟢",
	"blue_circle":                 "🔵",
	"purple_circle":               "🟣",
	"black_circle":                "⚫",
	"white_circle":                "⚪",
	"large_blue_diamond":          "🔷",
	"large_orange_diamond":        "🔶",
	"small_blue_diamond":          "🔹",
	"small_orange_diamond":        "🔸",

	// Numbers & flags
	"zero":                    "0️⃣",
	"one":                     "1️⃣",
	"two":                     "2️⃣",
	"three":                   "3️⃣",
	"four":                    "4️⃣",
	"five":                    "5️⃣",
	"six":                     "6️⃣",
	"seven":                   "7️⃣",
	"eight":                   "8️⃣",
	"nine":                    "9️⃣",
	"keycap_ten":              "🔟",
	"jp":                      "🇯🇵",
	"us":                      "🇺🇸",
	"gb":                      "🇬🇧",
	"uk":                      "🇬🇧",
	"checkered_flag":          "🏁",
	"triangular_flag_on_post": "🚩",

	// Nature, food, misc
	"sunny":                  "☀",
	"cloud":                  "☁",
	"umbrella":               "☔",
	"snowflake":              "❄",
	"rainbow":                "🌈",
	"seedling":               "🌱",
	"evergreen_tree":         "🌲",
	"deciduous_tree":         "🌳",
	"cherry_blossom":         "🌸",
	"four_leaf_clover":       "🍀",
	"coffee":                 "☕",
	"tea":                    "🍵",
	"beer":                   "🍺",
	"beers":                  "🍻",
	"pizza":                  "🍕",
	"hamburger":              "🍔",
	"sushi":                  "🍣",
	"ramen":                  "🍜",
	"cake":                   "🍰",
	"apple":                  "🍎",
	"cat":                    "🐱",
	"dog":                    "🐶",
	"fox_face":               "🦊",
	"penguin":                "🐧",
	"whale":                  "🐳",
	"octopus":                "🐙",
	"unicorn":                "🦄",
	"gopher":                 "🐹",
	"dart":                   "🎯",
	"game_die":               "🎲",
	"jigsaw":                 "🧩",
	"hourglass_flowing_sand": "⏳",
	"mag_glass":              "🔍",
	"check":                  "✅",
	"cross_mark":             "❌",
	"tip":                    "💡",
	"info":                   "ℹ",
	"note":                   "📝",
}

// ReplaceEmojiShortcodes converts :shortcode: tokens to Unicode emoji while skipping
// fenced code blocks, inline code spans, HTML comments, and Markdown link/image URLs.
func ReplaceEmojiShortcodes(text string) string {
	if !strings.Contains(text, ":") {
		return text
	}

	var sb strings.Builder
	sb.Grow(len(text))

	n := len(text)
	i := 0
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for i < n {
		// Detect fenced code blocks at start of line
		if i == 0 || text[i-1] == '\n' {
			j := i
			for j < n && (text[j] == ' ' || text[j] == '\t') {
				j++
			}
			if j < n && (text[j] == '`' || text[j] == '~') {
				ch := text[j]
				k := j
				for k < n && text[k] == ch {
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
					for k < n && text[k] != '\n' {
						k++
					}
					sb.WriteString(text[i:k])
					i = k
					continue
				}
			}
		}

		if inFence {
			sb.WriteByte(text[i])
			i++
			continue
		}

		// Skip inline code spans (`...`)
		if text[i] == '`' {
			start := i
			for i < n && text[i] == '`' {
				i++
			}
			tickLen := i - start
			foundClose := false
			for i < n {
				if text[i] == '`' {
					closeStart := i
					for i < n && text[i] == '`' {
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
				i = start + tickLen
			}
			sb.WriteString(text[start:i])
			continue
		}

		// Skip HTML comments <!-- ... -->
		if i+4 <= n && text[i:i+4] == "<!--" {
			if endIdx := strings.Index(text[i+4:], "-->"); endIdx != -1 {
				end := i + 4 + endIdx + 3
				sb.WriteString(text[i:end])
				i = end
				continue
			}
		}

		// Skip Markdown link/image destinations ](...)
		if i+1 < n && text[i] == ']' && text[i+1] == '(' {
			depth := 1
			j := i + 2
			for j < n && depth > 0 {
				if text[j] == '(' {
					depth++
				} else if text[j] == ')' {
					depth--
				} else if text[j] == '\n' {
					break
				}
				j++
			}
			if depth == 0 {
				sb.WriteString(text[i:j])
				i = j
				continue
			}
		}

		// Skip http:// or https:// URLs
		if (i+7 <= n && strings.EqualFold(text[i:i+7], "http://")) ||
			(i+8 <= n && strings.EqualFold(text[i:i+8], "https://")) {
			j := i
			for j < n && text[j] != ' ' && text[j] != '\t' && text[j] != '\n' && text[j] != '\r' && text[j] != ')' && text[j] != '>' {
				j++
			}
			sb.WriteString(text[i:j])
			i = j
			continue
		}

		// Check :shortcode:
		if text[i] == ':' {
			// Ensure previous char isn't alphanumeric (avoid replacing inside words like foo:bar:baz)
			if i > 0 && isShortcodeAdjacentWord(text[i-1]) {
				sb.WriteByte(text[i])
				i++
				continue
			}
			j := i + 1
			for j < n && j-i <= 40 && isShortcodeChar(text[j]) {
				j++
			}
			if j > i+1 && j < n && text[j] == ':' {
				code := strings.ToLower(text[i+1 : j])
				if emo, ok := emojiShortcodes[code]; ok {
					sb.WriteString(emo)
					i = j + 1
					continue
				}
			}
		}

		sb.WriteByte(text[i])
		i++
	}

	return sb.String()
}

func isShortcodeChar(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '+' || b == '-'
}

func isShortcodeAdjacentWord(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9')
}
