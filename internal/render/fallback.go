package render

import (
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
)

func isHangul(r rune) bool {
	return (r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0x1100 && r <= 0x11FF) ||
		(r >= 0x3130 && r <= 0x318F)
}

func isKana(r rune) bool {
	return (r >= 0x3040 && r <= 0x30FF) || (r >= 0x31F0 && r <= 0x31FF)
}

func isBopomofo(r rune) bool {
	return (r >= 0x3100 && r <= 0x312F) || (r >= 0x31A0 && r <= 0x31BF)
}

func isHan(r rune) bool {
	return (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0x20000 && r <= 0x2FA1F)
}

func isCJKPunctuation(r rune) bool {
	return (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

func containsHangul(text string) bool {
	for _, r := range text {
		if isHangul(r) {
			return true
		}
	}
	return false
}

func containsKana(text string) bool {
	for _, r := range text {
		if isKana(r) {
			return true
		}
	}
	return false
}

func containsBopomofo(text string) bool {
	for _, r := range text {
		if isBopomofo(r) {
			return true
		}
	}
	return false
}

func containsHan(text string) bool {
	for _, r := range text {
		if isHan(r) {
			return true
		}
	}
	return false
}

// containsCJK reports whether text needs a CJK-capable fallback face.
func containsCJK(text string) bool {
	for _, r := range text {
		if isHangul(r) || isKana(r) || isBopomofo(r) || isHan(r) || isCJKPunctuation(r) {
			return true
		}
	}
	return false
}

func isCJKFamily(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	for _, marker := range []string{
		"cjk", "source han", "noto sans sc", "noto sans tc", "noto sans jp",
		"noto sans kr", "noto sans hk", "droid sans fallback", "wenquanyi",
		"wqy", "yahei", "jhenghei", "malgun", "meiryo", "yu gothic",
		"ms gothic", "simsun", "mingliu", "pmingliu", "dengxian",
	} {
		if strings.Contains(n, marker) {
			return true
		}
	}
	return false
}

func cjkFallbackCandidates(text string) []string {
	var candidates []string
	switch {
	case containsHangul(text):
		candidates = []string{
			"Malgun Gothic", "Noto Sans CJK KR", "Noto Sans KR",
			"Noto Sans CJK SC", "Droid Sans Fallback", "WenQuanYi Zen Hei",
		}
	case containsKana(text):
		candidates = []string{
			"Meiryo", "Yu Gothic", "MS Gothic", "Noto Sans CJK JP",
			"Noto Sans JP", "Droid Sans Fallback", "Noto Sans CJK SC",
		}
	case containsBopomofo(text):
		candidates = []string{
			"Microsoft JhengHei", "PMingLiU", "MingLiU", "Noto Sans CJK TC",
			"Noto Sans CJK HK", "Droid Sans Fallback", "Noto Sans CJK SC",
		}
	case containsHan(text):
		candidates = []string{
			"Microsoft YaHei", "Microsoft JhengHei", "SimSun",
			"Noto Sans CJK SC", "Noto Sans CJK TC", "Noto Sans CJK JP",
			"Noto Sans CJK KR", "Noto Sans SC", "Noto Sans TC",
			"Droid Sans Fallback", "WenQuanYi Zen Hei", "Source Han Sans SC",
		}
	default:
		return []string{
			"Noto Sans CJK SC", "Noto Sans CJK TC", "Noto Sans CJK JP",
			"Noto Sans CJK KR", "Droid Sans Fallback", "WenQuanYi Zen Hei",
		}
	}
	return candidates
}

// fontFileCovers reports whether a font (or the first face of a collection)
// contains glyphs for every non-space rune in text.
func fontFileCovers(path, text string) bool {
	f, err := loadSystemFont(path)
	if err != nil {
		return false
	}
	var buf sfnt.Buffer
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		glyph, err := f.GlyphIndex(&buf, r)
		if err != nil || glyph == 0 {
			return false
		}
	}
	return true
}

// fontFaceForText uses a CJK fallback when the requested family is a Latin
// family and the text contains CJK characters.
func fontFaceForText(family string, bold, italic bool, sizePx float64, text string) (font.Face, error) {
	if !containsCJK(text) {
		return fontFace(family, bold, italic, sizePx)
	}
	// Respect an explicitly selected CJK family only when it actually covers
	// the text. Otherwise find a system fallback with full coverage, and
	// finally use the embedded pan-CJK Korean subset.
	if isCJKFamily(family) {
		if path := systemFontFile(family, bold, italic); path != "" && fontFileCovers(path, text) {
			return fontFace(family, bold, italic, sizePx)
		}
	}
	for _, candidate := range cjkFallbackCandidates(text) {
		path := systemFontFile(candidate, bold, italic)
		if path != "" && fontFileCovers(path, text) {
			return fontFace(candidate, bold, italic, sizePx)
		}
	}
	return fontFace("Noto Sans KR", bold, italic, sizePx)
}
