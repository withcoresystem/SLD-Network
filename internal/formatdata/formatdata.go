// Package formatdata applies whitelisted, side-effect-free formatting rules to
// connector rows before they are bound to label templates.
package formatdata

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type FieldFormat struct {
	Type             string   `json:"type,omitempty"`
	Trim             bool     `json:"trim,omitempty"`
	Case             string   `json:"case,omitempty"`
	MaxLength        int      `json:"maxLength,omitempty"`
	Prefix           string   `json:"prefix,omitempty"`
	Suffix           string   `json:"suffix,omitempty"`
	Default          string   `json:"default,omitempty"`
	Decimals         *int     `json:"decimals,omitempty"`
	Thousands        bool     `json:"thousands,omitempty"`
	DecimalSeparator string   `json:"decimalSeparator,omitempty"`
	DateInput        string   `json:"dateInput,omitempty"`
	DateFormat       string   `json:"dateFormat,omitempty"`
	Timezone         string   `json:"timezone,omitempty"`
	TrueLabel        string   `json:"trueLabel,omitempty"`
	FalseLabel       string   `json:"falseLabel,omitempty"`
	Pattern          string   `json:"pattern,omitempty"`
	Replacement      string   `json:"replacement,omitempty"`
	Fields           []string `json:"fields,omitempty"`
	Separator        string   `json:"separator,omitempty"`
}

var validTypes = map[string]bool{
	"": true, "string": true, "number": true, "date": true,
	"boolean": true, "concat": true,
}

func Validate(formats map[string]FieldFormat) error {
	for column, spec := range formats {
		if strings.TrimSpace(column) == "" {
			return fmt.Errorf("format column is required")
		}
		if !validTypes[strings.ToLower(strings.TrimSpace(spec.Type))] {
			return fmt.Errorf("format %s: unsupported type %q", column, spec.Type)
		}
		switch strings.ToLower(strings.TrimSpace(spec.Case)) {
		case "", "upper", "lower", "title":
		default:
			return fmt.Errorf("format %s: case must be upper, lower or title", column)
		}
		if spec.MaxLength < 0 || spec.MaxLength > 4096 {
			return fmt.Errorf("format %s: maxLength must be between 0 and 4096", column)
		}
		if spec.Decimals != nil && (*spec.Decimals < 0 || *spec.Decimals > 10) {
			return fmt.Errorf("format %s: decimals must be between 0 and 10", column)
		}
		if spec.Pattern != "" {
			if _, err := regexp.Compile(spec.Pattern); err != nil {
				return fmt.Errorf("format %s: invalid pattern: %w", column, err)
			}
		}
		if spec.Timezone != "" {
			if _, err := time.LoadLocation(spec.Timezone); err != nil {
				return fmt.Errorf("format %s: invalid timezone: %w", column, err)
			}
		}
		if strings.EqualFold(spec.Type, "concat") && len(spec.Fields) == 0 {
			return fmt.Errorf("format %s: concat requires fields", column)
		}
	}
	return nil
}

// Apply formats the rows in place-safe copies. Individual field formats run
// before concat fields so concatenation can use already-formatted values.
func Apply(rows []map[string]any, formats map[string]FieldFormat) ([]map[string]any, error) {
	if len(formats) == 0 {
		return rows, nil
	}
	if err := Validate(formats); err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		copied := make(map[string]any, len(row))
		for key, value := range row {
			copied[key] = value
		}
		out[i] = copied
	}
	for column, spec := range formats {
		if strings.EqualFold(spec.Type, "concat") {
			continue
		}
		for _, row := range out {
			value, err := applyOne(row[column], spec)
			if err != nil {
				return nil, fmt.Errorf("format %s: %w", column, err)
			}
			row[column] = value
		}
	}
	for column, spec := range formats {
		if !strings.EqualFold(spec.Type, "concat") {
			continue
		}
		for _, row := range out {
			parts := make([]string, 0, len(spec.Fields))
			for _, field := range spec.Fields {
				parts = append(parts, toString(row[field]))
			}
			value, err := applyOne(strings.Join(parts, spec.Separator), spec)
			if err != nil {
				return nil, fmt.Errorf("format %s: %w", column, err)
			}
			row[column] = value
		}
	}
	return out, nil
}

func applyOne(raw any, spec FieldFormat) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(spec.Type))
	if kind == "" {
		kind = "string"
	}
	value := raw
	if value == nil || strings.TrimSpace(toString(value)) == "" {
		if spec.Default != "" {
			value = spec.Default
		} else if kind != "number" && kind != "date" && kind != "boolean" {
			return "", nil
		}
	}
	switch kind {
	case "number":
		return formatNumber(value, spec)
	case "date":
		return formatDate(value, spec)
	case "boolean":
		return formatBoolean(value, spec)
	case "concat", "string":
		return formatString(toString(value), spec)
	default:
		return "", fmt.Errorf("unsupported type %q", kind)
	}
}

func formatString(value string, spec FieldFormat) (string, error) {
	if spec.Trim {
		value = strings.TrimSpace(value)
	}
	switch strings.ToLower(strings.TrimSpace(spec.Case)) {
	case "upper":
		value = strings.ToUpper(value)
	case "lower":
		value = strings.ToLower(value)
	case "title":
		value = strings.Title(strings.ToLower(value)) //nolint:staticcheck // ASCII field labels
	}
	if spec.Pattern != "" {
		re, err := regexp.Compile(spec.Pattern)
		if err != nil {
			return "", err
		}
		value = re.ReplaceAllString(value, spec.Replacement)
	}
	value = spec.Prefix + value + spec.Suffix
	if spec.MaxLength > 0 && len([]rune(value)) > spec.MaxLength {
		value = string([]rune(value)[:spec.MaxLength])
	}
	return value, nil
}

func formatNumber(raw any, spec FieldFormat) (string, error) {
	number, err := toNumber(raw)
	if err != nil {
		return "", err
	}
	decimals := -1
	if spec.Decimals != nil {
		decimals = *spec.Decimals
	}
	var text string
	if decimals >= 0 {
		text = strconv.FormatFloat(number, 'f', decimals, 64)
	} else {
		text = strconv.FormatFloat(number, 'f', -1, 64)
	}
	if spec.Thousands {
		text = addThousands(text)
	}
	if spec.DecimalSeparator != "" {
		text = strings.Replace(text, ".", spec.DecimalSeparator, 1)
	}
	return spec.Prefix + text + spec.Suffix, nil
}

func addThousands(value string) string {
	negative := strings.HasPrefix(value, "-")
	if negative {
		value = value[1:]
	}
	parts := strings.SplitN(value, ".", 2)
	whole := parts[0]
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if len(parts) == 2 {
		whole += "." + parts[1]
	}
	if negative {
		return "-" + whole
	}
	return whole
}

func formatDate(raw any, spec FieldFormat) (string, error) {
	text := strings.TrimSpace(toString(raw))
	if text == "" {
		return "", nil
	}
	input := strings.ToLower(strings.TrimSpace(spec.DateInput))
	var parsed time.Time
	var err error
	switch input {
	case "", "iso", "rfc3339":
		parsed, err = time.Parse(time.RFC3339, text)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339Nano, text)
		}
	case "date":
		parsed, err = time.Parse("2006-01-02", text)
	case "datetime":
		parsed, err = time.Parse("2006-01-02 15:04:05", text)
	case "unix":
		var seconds int64
		seconds, err = strconv.ParseInt(text, 10, 64)
		if err == nil {
			parsed = time.Unix(seconds, 0)
		}
	default:
		parsed, err = time.Parse(spec.DateInput, text)
	}
	if err != nil {
		return "", fmt.Errorf("parse date %q: %w", text, err)
	}
	if spec.Timezone != "" {
		location, locErr := time.LoadLocation(spec.Timezone)
		if locErr != nil {
			return "", locErr
		}
		parsed = parsed.In(location)
	}
	layout := spec.DateFormat
	if layout == "" {
		layout = "2006-01-02"
	}
	return spec.Prefix + parsed.Format(layout) + spec.Suffix, nil
}

func formatBoolean(raw any, spec FieldFormat) (string, error) {
	value, err := toBool(raw)
	if err != nil {
		return "", err
	}
	trueLabel := spec.TrueLabel
	if trueLabel == "" {
		trueLabel = "true"
	}
	falseLabel := spec.FalseLabel
	if falseLabel == "" {
		falseLabel = "false"
	}
	if value {
		return trueLabel, nil
	}
	return falseLabel, nil
}

func toNumber(value any) (float64, error) {
	switch typed := value.(type) {
	case float64:
		return typed, nil
	case float32:
		return float64(typed), nil
	case int:
		return float64(typed), nil
	case int64:
		return float64(typed), nil
	case jsonNumber:
		return typed.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(typed), 64)
	default:
		return 0, fmt.Errorf("not a number: %v", value)
	}
}

// jsonNumber is satisfied by encoding/json.Number without importing it here.
type jsonNumber interface {
	Float64() (float64, error)
}

func toBool(value any) (bool, error) {
	switch typed := value.(type) {
	case bool:
		return typed, nil
	case string:
		text := strings.ToLower(strings.TrimSpace(typed))
		if text == "1" || text == "true" || text == "yes" || text == "y" || text == "on" {
			return true, nil
		}
		if text == "0" || text == "false" || text == "no" || text == "n" || text == "off" {
			return false, nil
		}
		return false, fmt.Errorf("not a boolean: %q", typed)
	default:
		return false, fmt.Errorf("not a boolean: %v", value)
	}
}

func toString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// DerivedColumns returns format keys that do not exist in the source columns,
// in stable order, so a preview can show derived fields such as concat.
func DerivedColumns(source []string, formats map[string]FieldFormat) []string {
	seen := make(map[string]bool, len(source))
	for _, name := range source {
		seen[name] = true
	}
	extra := make([]string, 0, len(formats))
	for name := range formats {
		if !seen[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	return extra
}
