package print

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

func simpleRasterTemplate() *label.Template {
	return &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30},
		DPI:  203,
		Elements: []label.Element{
			{ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8, Text: "HELLO",
				Style: label.Style{FontSizePt: 12, Color: "#111827", FontFamily: "Noto Sans"}},
		},
	}
}

func TestRenderSBPLRaster(t *testing.T) {
	profile := Profile{ID: "t", Protocol: "sbpl", Mode: "raster", DPI: 203, Darkness: 8, Speed: 4}
	out, err := Render(simpleRasterTemplate(), profile, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "\x1bA") {
		t.Fatalf("missing ESC A start: %q", s[:min(len(s), 20)])
	}
	if !strings.HasSuffix(s, "\x1bZ") {
		t.Fatal("missing ESC Z stop")
	}
	if !strings.Contains(s, "\x1bGH050030") {
		t.Fatal("missing GH header for 400x240 dots (50 bytes x 30 blocks)")
	}
	// 50 bytes/row * (30 blocks * 8 rows) * 2 hex chars
	wantHexLen := 50 * 30 * 8 * 2
	start := strings.Index(s, "\x1bGH050030")
	if len(s)-start < wantHexLen {
		t.Fatalf("GH data too short: %d", len(s)-start)
	}
	// Copies.
	out2, err := Render(simpleRasterTemplate(), profile, 3)
	if err != nil {
		t.Fatalf("Render copies: %v", err)
	}
	if !strings.Contains(string(out2), "\x1bQ3") {
		t.Fatal("missing ESC Q3")
	}
}

func TestRenderDPLRaster(t *testing.T) {
	profile := Profile{ID: "t", Protocol: "dpl", Mode: "raster", DPI: 203, Darkness: 11, Speed: 4}
	out, err := Render(simpleRasterTemplate(), profile, 2)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.HasPrefix(out, []byte{0x01, 'D', 0x02, 'I', 'D', 'A', 'B'}) {
		t.Fatalf("unexpected DPL prefix: % x", out[:min(len(out), 16)])
	}
	if !bytes.Contains(out, []byte("\x02IDABSLDIMG\r")) {
		t.Fatal("missing image download header")
	}
	for _, want := range []string{"Q0002\r", "1Y1100000000000SLDIMG\r", "E\r"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Fatalf("missing %q in DPL", want)
		}
	}
	if !bytes.Contains(out, []byte("\x02IDABSLDIMG\r424D")) {
		t.Fatal("image download is not ASCII hex BMP")
	}
}

func TestRenderIPLRaster(t *testing.T) {
	profile := Profile{ID: "t", Protocol: "ipl", Mode: "raster", DPI: 203, Darkness: 15, Speed: 4}
	out, err := Render(simpleRasterTemplate(), profile, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.HasPrefix(out, []byte{0x02, 0x1b, 'C', 0x03, 0x02, 0x1b, 'P', 0x03, 0x02, 'G', '1', ';', 'x'}) {
		t.Fatalf("unexpected IPL prefix: % x", out[:min(len(out), 24)])
	}
	if !bytes.Contains(out, []byte("U1;o0,0;c1;h1;w1;")) {
		t.Fatal("missing IPL UDC graphic field")
	}
	if !bytes.HasSuffix(out, []byte{0x02, 0x17, 0x03}) {
		t.Fatal("missing print command")
	}
}

func TestOpenMonoNerdForcesNativeFallback(t *testing.T) {
	tpl := &label.Template{
		Size: label.Size{WidthMM: 50, HeightMM: 30},
		DPI:  203,
		Elements: []label.Element{
			{ID: "t", Type: label.ElementText, X: 3, Y: 3, W: 40, H: 8, Text: "ABC",
				Style: label.Style{FontSizePt: 12, Color: "#111827", FontFamily: "OpenMono Nerd"}},
		},
	}
	for _, protocol := range []string{"zpl", "tspl"} {
		profile := Profile{ID: "t", Protocol: protocol, Mode: "native", DPI: 203, Darkness: 8, Speed: 4}
		out, err := Render(tpl, profile, 1)
		if err != nil {
			t.Fatalf("%s Render: %v", protocol, err)
		}
		if protocol == "zpl" && !bytes.Contains(out, []byte("^GFA,")) {
			t.Fatalf("ZPL did not raster fallback for OpenMono Nerd: %s", out)
		}
		if protocol == "tspl" && !bytes.Contains(out, []byte("BITMAP ")) {
			t.Fatalf("TSPL did not raster fallback for OpenMono Nerd: %s", out)
		}
	}
}

func decodeIPLTiles(t *testing.T, payload []byte, w, h int) []byte {
	t.Helper()
	type tile struct {
		width, height int
		cols          [][]byte
	}
	tiles := map[int]*tile{}
	current := 0
	pos := 0
	frames := make([][]byte, 0)
	for {
		idx := bytes.Index(payload[pos:], []byte{0x02})
		if idx < 0 {
			break
		}
		start := pos + idx + 1
		end := bytes.IndexByte(payload[start:], 0x03)
		if end < 0 {
			break
		}
		frame := payload[start : start+end]
		frames = append(frames, frame)
		pos = start + end + 1
		if len(frame) > 2 && frame[0] == 'G' {
			var n, tw, th int
			if _, err := fmt.Sscanf(string(frame), "G%d;x%d;y%d", &n, &tw, &th); err == nil {
				tiles[n] = &tile{width: tw, height: th, cols: make([][]byte, tw)}
				current = n
			}
		} else if len(frame) > 3 && frame[0] == 'u' && current != 0 {
			comma := bytes.IndexByte(frame, ',')
			if comma < 2 {
				continue
			}
			var col int
			if _, err := fmt.Sscanf(string(frame[1:comma]), "%d", &col); err != nil {
				continue
			}
			tm := tiles[current]
			if col >= 0 && col < len(tm.cols) {
				tm.cols[col] = append([]byte(nil), frame[comma+1:]...)
			}
		}
	}
	bpr := (w + 7) / 8
	out := make([]byte, bpr*h)
	for _, frame := range frames {
		if len(frame) < 2 || frame[0] != 'U' {
			continue
		}
		var field, ox, oy, c int
		if _, err := fmt.Sscanf(string(frame), "U%d;o%d,%d;c%d;h1;w1;", &field, &ox, &oy, &c); err != nil {
			continue
		}
		tm := tiles[c]
		if tm == nil {
			continue
		}
		for col, data := range tm.cols {
			for group, v := range data {
				for bit := 0; bit < 6; bit++ {
					y := oy + group*6 + bit
					if y >= h || y-oy >= tm.height {
						continue
					}
					if v&(1<<uint(bit)) != 0 {
						x := ox + col
						if x < w {
							out[y*bpr+x/8] |= 1 << uint(7-x%8)
						}
					}
				}
			}
		}
	}
	return out
}

func labelRenderPNG(tpl *label.Template, dpi int) (image.Image, error) {
	res, err := render.RenderPNG(tpl, render.Options{DPI: dpi, Transparent: false})
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(res.PNG))
}
