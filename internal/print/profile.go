package print

import (
	"fmt"
	"math"
	"strings"
)

// Profile describes a printer target.
type Profile struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Protocol string  `json:"protocol"` // zpl | tspl | sbpl | dpl | ipl
	Mode     string  `json:"mode"`     // native | raster
	Address  string  `json:"address"`  // host:port
	DPI      int     `json:"dpi"`
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
	Darkness int     `json:"darkness"`
	Speed    int     `json:"speed"`
	// Calibration: shift the whole label and describe the media sensor.
	OffsetXMM float64 `json:"offsetXMm"`
	OffsetYMM float64 `json:"offsetYMm"`
	GapMM     float64 `json:"gapMm"`
	MediaType string  `json:"mediaType"` // gap | blackmark | continuous
	BuiltIn   bool    `json:"builtIn"`
}

// Result is returned after a print request.
type Result struct {
	PrinterID string `json:"printerId"`
	Protocol  string `json:"protocol"`
	Address   string `json:"address"`
	Bytes     int    `json:"bytes"`
	Copies    int    `json:"copies"`
	JobID     string `json:"jobId,omitempty"`
	Duplicate bool   `json:"duplicate,omitempty"`
}

// DefaultProfiles returns the built-in profiles used by the demo workspace.
// Both point at the local virtual printer by default.
func DefaultProfiles() []Profile {
	return []Profile{
		{
			ID:        "zebra-zpl-203",
			Name:      "Zebra / ZPL native (203 dpi)",
			Protocol:  "zpl",
			Mode:      "native",
			Address:   "127.0.0.1:9100",
			DPI:       203,
			WidthMM:   100,
			HeightMM:  150,
			Darkness:  15,
			Speed:     4,
			GapMM:     2,
			MediaType: "gap",
			BuiltIn:   true,
		},
		{
			ID:        "xprinter-tspl-203",
			Name:      "TSPL / native + fallback (203 dpi)",
			Protocol:  "tspl",
			Mode:      "native",
			Address:   "127.0.0.1:9100",
			DPI:       203,
			WidthMM:   100,
			HeightMM:  150,
			Darkness:  8,
			Speed:     4,
			GapMM:     2,
			MediaType: "gap",
			BuiltIn:   true,
		},
		{
			ID:        "zebra-zpl-203-raster",
			Name:      "Zebra / ZPL raster (exact preview)",
			Protocol:  "zpl",
			Mode:      "raster",
			Address:   "127.0.0.1:9100",
			DPI:       203,
			WidthMM:   100,
			HeightMM:  150,
			Darkness:  15,
			Speed:     4,
			GapMM:     2,
			MediaType: "gap",
			BuiltIn:   true,
		},
	}
}

func (p Profile) mediaType() string {
	switch strings.ToLower(strings.TrimSpace(p.MediaType)) {
	case "blackmark", "black-mark", "mark":
		return "blackmark"
	case "continuous":
		return "continuous"
	default:
		return "gap"
	}
}

func (p Profile) gapMM() float64 {
	if p.GapMM > 0 {
		return p.GapMM
	}
	if p.mediaType() == "continuous" {
		return 0
	}
	return 2
}

func (p Profile) offsetDots() (int, int) {
	pxPerMM := float64(p.DPI) / 25.4
	return int(math.Round(p.OffsetXMM * pxPerMM)), int(math.Round(p.OffsetYMM * pxPerMM))
}

func mediaZPL(p Profile) string {
	switch p.mediaType() {
	case "blackmark":
		return "^MNM\n"
	case "continuous":
		return "^MNN\n"
	default:
		return "^MNY\n"
	}
}

func mediaTSPL(p Profile) string {
	switch p.mediaType() {
	case "blackmark":
		return fmt.Sprintf("BLINE %.1f mm,0\r\n", p.gapMM())
	case "continuous":
		return "GAP 0,0\r\n"
	default:
		return fmt.Sprintf("GAP %.1f mm,0\r\n", p.gapMM())
	}
}

func qrECLevel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "L", "M", "Q", "H":
		return strings.ToUpper(strings.TrimSpace(raw))
	default:
		return "M"
	}
}

func offsetTSPL(p Profile) string {
	ox, oy := p.offsetDots()
	return fmt.Sprintf("OFFSET %d,%d\r\n", ox, oy)
}

func normalizeAddress(address string) string {
	address = strings.TrimSpace(address)
	address = strings.TrimPrefix(address, "tcp://")
	if address == "" {
		return "127.0.0.1:9100"
	}
	return address
}

func validate(profile Profile, copies int) error {
	switch profile.Protocol {
	case "zpl", "tspl", "sbpl", "dpl", "ipl":
	default:
		return fmt.Errorf("unsupported protocol %q", profile.Protocol)
	}
	if profile.Mode != "" && profile.Mode != "native" && profile.Mode != "raster" {
		return fmt.Errorf("unsupported mode %q", profile.Mode)
	}
	if copies < 1 || copies > 99 {
		return fmt.Errorf("copies must be between 1 and 99")
	}
	if profile.DPI <= 0 {
		return fmt.Errorf("profile dpi must be positive")
	}
	return nil
}
