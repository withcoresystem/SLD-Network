package label

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// placeholderRE matches {{ field }} tokens used inside text and table cells.
var placeholderRE = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// ResolveOptions supplies the record index and clock used by dynamic tokens.
type ResolveOptions struct {
	Index  int
	Now    time.Time
	Serial SerialSettings
}

// ResolveText replaces {{field}} tokens with values from data. Unknown fields
// are left untouched so the designer still shows which token is missing.
func ResolveText(text string, data map[string]any) string {
	return ResolveTextAt(text, data, ResolveOptions{})
}

// ResolveTextAt is ResolveText with serial/date/time context. Dynamic tokens
// ({{serial}}, {{date}}, {{time}}, {{datetime}}) are only used when the data
// record has no column with the same name.
func ResolveTextAt(text string, data map[string]any, opts ResolveOptions) string {
	if text == "" || !strings.Contains(text, "{{") {
		return text
	}
	return placeholderRE.ReplaceAllStringFunc(text, func(match string) string {
		parts := placeholderRE.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		if value, ok := resolveToken(parts[1], data, opts); ok {
			return value
		}
		return match
	})
}

func resolveToken(name string, data map[string]any, opts ResolveOptions) (string, bool) {
	name = strings.TrimSpace(name)
	if value, ok := lookupFieldValue(data, name); ok {
		return value, true
	}
	key, arg := name, ""
	if i := strings.IndexAny(name, ":,"); i >= 0 {
		key = strings.TrimSpace(name[:i])
		arg = strings.TrimSpace(name[i+1:])
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	switch strings.ToLower(key) {
	case "serial", "serialno", "seq":
		return formatSerial(opts.Serial, opts.Index, arg), true
	case "date", "today":
		return formatWhen(now, arg, "2006-01-02"), true
	case "time":
		return formatWhen(now, arg, "15:04:05"), true
	case "datetime", "now":
		return formatWhen(now, arg, "2006-01-02 15:04:05"), true
	}
	return "", false
}

func formatSerial(settings SerialSettings, index int, padArg string) string {
	start, step, pad := settings.Start, settings.Step, settings.Padding
	if start == 0 && step == 0 && pad == 0 {
		start = 1
	}
	if step == 0 {
		step = 1
	}
	if padArg != "" {
		if parsed, err := strconv.Atoi(padArg); err == nil {
			pad = parsed
		}
	}
	if pad < 0 {
		pad = 0
	}
	if pad > 12 {
		pad = 12
	}
	value := strconv.Itoa(start + index*step)
	if len(value) < pad {
		value = strings.Repeat("0", pad-len(value)) + value
	}
	return value
}

func formatWhen(now time.Time, layout, fallback string) string {
	if strings.TrimSpace(layout) == "" {
		layout = fallback
	}
	// Friendly tokens, then fall back to Go's layout syntax for values such
	// as 02/01/2006.
	replacer := strings.NewReplacer(
		"YYYY", "2006", "YY", "06",
		"DD", "02", "MM", "01",
		"HH", "15", "mm", "04", "ss", "05",
	)
	return now.Format(replacer.Replace(layout))
}

// LookupField returns a dataset value by column name (case-insensitive).
func LookupField(data map[string]any, name string) (string, bool) {
	return lookupFieldValue(data, name)
}

// PlaceholderNames returns the distinct {{token}} names in text.
func PlaceholderNames(text string) []string {
	if !strings.Contains(text, "{{") {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, match := range placeholderRE.FindAllStringSubmatch(text, -1) {
		if len(match) < 2 {
			continue
		}
		name := strings.TrimSpace(match[1])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func fieldString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func lookupFieldValue(data map[string]any, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if value, ok := data[name]; ok {
		return fieldString(value), true
	}
	for key, value := range data {
		if strings.EqualFold(key, name) {
			return fieldString(value), true
		}
	}
	return "", false
}

// resolveRunText replaces tokens while keeping every run's formatting intact.
func resolveRunText(runs []TextRun, data map[string]any, opts ResolveOptions) []TextRun {
	if len(runs) == 0 {
		return runs
	}
	out := make([]TextRun, len(runs))
	copy(out, runs)
	for i := range out {
		out[i].Text = ResolveTextAt(out[i].Text, data, opts)
	}
	return out
}

// replaceRunText applies a whole-field value while keeping the first run's
// style. It is used for legacy element-level bindings on rich text.
func replaceRunText(runs []TextRun, text string) []TextRun {
	if len(runs) == 0 {
		return nil
	}
	first := runs[0]
	first.Text = text
	return []TextRun{first}
}

func joinRunText(runs []TextRun) string {
	if len(runs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, run := range runs {
		b.WriteString(run.Text)
	}
	return b.String()
}
