package render

import (
	"strings"

	"golang.org/x/image/font/opentype"
)

// EmbeddedFontForText returns the font that would be used to render text with
// the given family/style. It prefers an embedded Noto font so vector exporters
// do not depend on fonts installed on the host.
func EmbeddedFontForText(family string, bold, italic bool, text string) (*opentype.Font, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	family = strings.TrimSpace(family)
	if containsCJK(text) && !isCJKFamily(family) {
		if bold && cjkBoldTTF != nil {
			return cjkBoldTTF, nil
		}
		return cjkRegularTTF, nil
	}
	if strings.EqualFold(family, "Noto Sans KR") {
		if bold && cjkBoldTTF != nil {
			return cjkBoldTTF, nil
		}
		return cjkRegularTTF, nil
	}
	if f, ok := bundledFont(family, bold, italic); ok && f != nil {
		return f, nil
	}
	if family != "" {
		if path := systemFontFile(family, bold, italic); path != "" {
			if f, err := loadSystemFont(path); err == nil {
				return f, nil
			}
		}
	}
	switch {
	case bold && italic:
		return boldItalicTTF, nil
	case bold:
		return boldTTF, nil
	case italic:
		return italicTTF, nil
	default:
		return regularTTF, nil
	}
}
