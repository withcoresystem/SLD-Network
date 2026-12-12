package label

import (
	"strings"
	"testing"
	"time"
)

func TestResolveCode(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	rule := CodeRule{Pattern: "GTX-{{product}}-{{seq:6}}-{{check}}", Padding: 4}
	got := ResolveCode(rule, map[string]any{"product": "Tile"}, 42, now)
	if !strings.HasPrefix(got, "GTX-Tile-000042-") {
		t.Fatalf("code = %q", got)
	}
	if len(got) != len("GTX-Tile-000042-")+1 {
		t.Fatalf("code = %q", got)
	}
}

func TestResolveCodeDateAndScope(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	rule := CodeRule{Pattern: "{{date:YYMMDD}}-{{lot}}-{{seq}}", Scope: "lot", Reset: "daily", Padding: 3}
	got := ResolveCode(rule, map[string]any{"lot": "L1"}, 7, now)
	if got != "261207-L1-007" {
		t.Fatalf("code = %q", got)
	}
	key := CodeSequenceKey(rule, "tpl", map[string]any{"lot": "L1"}, now)
	if !strings.Contains(key, "lot:L1") || !strings.Contains(key, "2026-12-07") {
		t.Fatalf("key = %q", key)
	}
}

func TestCheckDigit(t *testing.T) {
	if got := checkDigit("123456789"); got != "5" {
		t.Fatalf("check = %q", got)
	}
}
