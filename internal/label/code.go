package label

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var checkTokenRE = regexp.MustCompile(`\{\{\s*check(?::[^{}]+)?\s*\}\}`)

// CodeSequenceKey returns the persistent sequence bucket for a code rule.
// The bucket includes the scope and optional reset period.
func CodeSequenceKey(rule CodeRule, templateID string, data map[string]any, now time.Time) string {
	scope := strings.ToLower(strings.TrimSpace(rule.Scope))
	base := "template:" + strings.TrimSpace(templateID)
	switch scope {
	case "global":
		base = "global"
	case "product":
		base = "product:" + firstField(data, "product", "product_code", "item_code", "item", "sku")
	case "lot":
		base = "lot:" + firstField(data, "lot", "lot_no", "lot_code")
	}
	if base == "template:" {
		base = "template:default"
	}
	switch strings.ToLower(strings.TrimSpace(rule.Reset)) {
	case "daily":
		base += ":" + now.Format("2006-01-02")
	case "monthly":
		base += ":" + now.Format("2006-01")
	case "yearly":
		base += ":" + now.Format("2006")
	}
	return "code:" + base
}

// ResolveCode expands a code rule for one record and sequence value.
func ResolveCode(rule CodeRule, data map[string]any, seq int, now time.Time) string {
	pattern := strings.TrimSpace(rule.Pattern)
	if pattern == "" {
		return ""
	}
	if seq == 0 {
		seq = 1
	}
	if now.IsZero() {
		now = time.Now()
	}
	const marker = "\x00SLD_CHECK\x00"
	withMarker := checkTokenRE.ReplaceAllString(pattern, marker)
	resolved := placeholderRE.ReplaceAllStringFunc(withMarker, func(match string) string {
		parts := placeholderRE.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		return resolveCodeToken(parts[1], rule, data, seq, now)
	})
	if strings.Contains(resolved, marker) {
		resolved = strings.ReplaceAll(resolved, marker, checkDigit(resolved))
	}
	return resolved
}

func resolveCodeToken(token string, rule CodeRule, data map[string]any, seq int, now time.Time) string {
	token = strings.TrimSpace(token)
	if value, ok := lookupFieldValue(data, token); ok {
		return value
	}
	key, arg := token, ""
	if i := strings.IndexAny(token, ":,"); i >= 0 {
		key = strings.TrimSpace(token[:i])
		arg = strings.TrimSpace(token[i+1:])
	}
	switch strings.ToLower(key) {
	case "seq", "serial", "serialno":
		pad := rule.Padding
		if arg != "" {
			if parsed, err := strconv.Atoi(arg); err == nil {
				pad = parsed
			}
		}
		return formatCodeSeq(seq, pad)
	case "date", "today":
		return formatWhen(now, arg, "2006-01-02")
	case "time":
		return formatWhen(now, arg, "15:04:05")
	case "datetime", "now":
		return formatWhen(now, arg, "2006-01-02 15:04:05")
	}
	return ""
}

func formatCodeSeq(value, pad int) string {
	if pad < 0 {
		pad = 0
	}
	if pad > 12 {
		pad = 12
	}
	out := strconv.Itoa(value)
	for len(out) < pad {
		out = "0" + out
	}
	return out
}

func checkDigit(value string) string {
	sum := 0
	weight := 3
	digits := 0
	for i := len(value) - 1; i >= 0; i-- {
		c := value[i]
		if c < '0' || c > '9' {
			continue
		}
		sum += int(c-'0') * weight
		if weight == 3 {
			weight = 1
		} else {
			weight = 3
		}
		digits++
	}
	if digits == 0 {
		for _, r := range value {
			sum += int(r)
		}
	}
	return fmt.Sprintf("%d", (10-sum%10)%10)
}

func firstField(data map[string]any, names ...string) string {
	for _, name := range names {
		if value, ok := lookupFieldValue(data, name); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return "unknown"
}
