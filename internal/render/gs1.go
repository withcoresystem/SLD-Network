package render

import (
	"fmt"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
)

// gs1AIFixed returns the fixed data length for an Application Identifier and
// whether the length is known. Unknown AIs are treated as variable-length, so
// an FNC1 separator is inserted after them.
func gs1AIFixed(ai string) (int, bool) {
	switch len(ai) {
	case 2:
		switch ai {
		case "00":
			return 18, true
		case "01", "02", "03":
			return 14, true
		case "04":
			return 16, true
		case "11", "12", "13", "14", "15", "16", "17", "18", "19":
			return 6, true
		case "20":
			return 2, true
		}
	case 3:
		switch ai {
		case "410", "411", "412", "413", "414", "415", "416", "417":
			return 13, true
		case "710", "711", "712", "713", "714", "715":
			return 20, true
		}
	case 4:
		switch ai[:2] {
		case "31", "32", "33", "34", "35", "36":
			return 6, true
		}
		switch ai {
		case "422", "424", "425", "426":
			return 3, true
		case "4307":
			return 2, true
		case "7001":
			return 13, true
		case "7003":
			return 10, true
		case "8001":
			return 14, true
		case "8005":
			return 6, true
		case "8006", "8017", "8018", "8026":
			return 18, true
		case "8011":
			return 12, true
		case "8111":
			return 4, true
		}
	}
	return 0, false
}

func gs1Digits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// parseGS1ElementString turns "(01)123...(10)LOT" into the raw element string
// with FNC1 separators. A raw string may also use "|" or GS (0x1d) as an
// explicit FNC1 marker.
func parseGS1ElementString(data string) (string, error) {
	data = strings.TrimSpace(data)
	if data == "" {
		return "", fmt.Errorf("GS1-128 data is empty")
	}
	if !strings.HasPrefix(data, "(") {
		raw := strings.ReplaceAll(data, "\x1d", "|")
		raw = strings.ReplaceAll(raw, "|", string(code128.FNC1))
		raw = strings.TrimLeft(raw, string(code128.FNC1))
		for _, r := range raw {
			if r == code128.FNC1 {
				continue
			}
			if r < 0x20 || r > 0x7e {
				return "", fmt.Errorf("GS1-128 supports printable ASCII and '|' separators only")
			}
		}
		return raw, nil
	}

	var payload strings.Builder
	first := true
	previousVariable := false
	for i := 0; i < len(data); {
		if data[i] != '(' {
			return "", fmt.Errorf("GS1-128 field %d must start with '('", i)
		}
		end := strings.IndexByte(data[i:], ')')
		if end < 0 {
			return "", fmt.Errorf("GS1-128 has an unterminated application identifier")
		}
		ai := data[i+1 : i+end]
		if len(ai) < 2 || len(ai) > 4 || !gs1Digits(ai) {
			return "", fmt.Errorf("GS1-128 application identifier %q is invalid", ai)
		}
		i += end + 1
		next := strings.IndexByte(data[i:], '(')
		value := data[i:]
		if next >= 0 {
			value = data[i : i+next]
			i += next
		} else {
			i = len(data)
		}
		if value == "" {
			return "", fmt.Errorf("GS1-128 application identifier (%s) has no value", ai)
		}
		fixed, known := gs1AIFixed(ai)
		if known && fixed > 0 && len(value) != fixed {
			return "", fmt.Errorf("GS1-128 (%s) needs %d characters, got %d", ai, fixed, len(value))
		}
		if !first && previousVariable {
			payload.WriteRune(code128.FNC1)
		}
		payload.WriteString(ai)
		payload.WriteString(value)
		previousVariable = !(known && fixed > 0)
		first = false
	}
	return payload.String(), nil
}

// encodeGS1_128 encodes a GS1-128 symbol: Code 128 with a leading FNC1 and
// FNC1 separators between variable-length fields.
func encodeGS1_128(data string) (barcode.Barcode, error) {
	payload, err := parseGS1ElementString(data)
	if err != nil {
		return nil, err
	}
	encoded := string(code128.FNC1) + payload
	// code128.Encode counts runes; the library limits content to 80.
	if len([]rune(encoded)) > 80 {
		return nil, fmt.Errorf("GS1-128 payload is too long (maximum 80 characters)")
	}
	bc, err := code128.Encode(encoded)
	if err != nil {
		return nil, fmt.Errorf("GS1-128: %w", err)
	}
	return bc, nil
}
