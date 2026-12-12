package export

import (
	"encoding/base64"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

type svgOptions struct {
	OutlineText bool
}

// SVG renders one record as a vector SVG. Multi-up layouts repeat the label
// across the media page. Text is emitted as text (not outlines); images are
// embedded as data URIs.
func SVG(t *label.Template, data map[string]any, index int) ([]byte, error) {
	return SVGWithOptions(t, data, index, svgOptions{})
}

// SVGOutlined renders vector SVG with text converted to paths. This is the
// preferred payload for client-side rendering when fonts are not guaranteed.
func SVGOutlined(t *label.Template, data map[string]any, index int) ([]byte, error) {
	return SVGWithOptions(t, data, index, svgOptions{OutlineText: true})
}

// SVGWithOptions is SVG with optional text outlining for PDF export.
func SVGWithOptions(t *label.Template, data map[string]any, index int, opts svgOptions) ([]byte, error) {
	if t == nil {
		return nil, fmt.Errorf("template is nil")
	}
	layout := t.Layout.Normalized(t.Size)
	if layout.MediaWidthMM <= 0 || layout.MediaHeightMM <= 0 {
		return nil, fmt.Errorf("media size must be positive")
	}
	labelW, labelH := t.Size.WidthMM, t.Size.HeightMM
	if labelW <= 0 || labelH <= 0 {
		return nil, fmt.Errorf("label size must be positive")
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.3fmm" height="%.3fmm" viewBox="0 0 %.3f %.3f">`+"\n",
		layout.MediaWidthMM, layout.MediaHeightMM, layout.MediaWidthMM, layout.MediaHeightMM)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.3f" height="%.3f" fill="#ffffff"/>`+"\n",
		layout.MediaWidthMM, layout.MediaHeightMM)

	left := layout.Margin.Left
	top := layout.Margin.Top
	for row := 0; row < layout.Rows; row++ {
		for col := 0; col < layout.Columns; col++ {
			cellIndex := row*layout.Columns + col
			cell := label.ResolveDataAt(t, data, label.ResolveOptions{Index: index + cellIndex})
			x := left + float64(col)*(labelW+layout.GapXMM)
			y := top + float64(row)*(labelH+layout.GapYMm)
			fmt.Fprintf(&b, `<g transform="translate(%.3f %.3f)">`+"\n", x, y)
			svgElements(&b, cell, opts)
			b.WriteString("</g>\n")
		}
	}
	b.WriteString("</svg>\n")
	return []byte(b.String()), nil
}

func svgElements(b *strings.Builder, t *label.Template, opts svgOptions) {
	hidden := t.HiddenGroups()
	els := append([]label.Element(nil), t.Elements...)
	sort.SliceStable(els, func(i, j int) bool { return els[i].Z < els[j].Z })
	for _, el := range els {
		if el.Hidden || hidden[el.GroupID] {
			continue
		}
		svgElement(b, el, opts)
	}
}

func svgElement(b *strings.Builder, el label.Element, opts svgOptions) {
	open, close := "", ""
	if el.Rotation != 0 || el.FlipX || el.FlipY {
		cx, cy := el.X+el.W/2, el.Y+el.H/2
		var tr strings.Builder
		fmt.Fprintf(&tr, `translate(%.3f %.3f)`, cx, cy)
		if el.Rotation != 0 {
			fmt.Fprintf(&tr, ` rotate(%.3f)`, el.Rotation)
		}
		if el.FlipX || el.FlipY {
			sx, sy := 1.0, 1.0
			if el.FlipX {
				sx = -1
			}
			if el.FlipY {
				sy = -1
			}
			fmt.Fprintf(&tr, ` scale(%.0f %.0f)`, sx, sy)
		}
		fmt.Fprintf(&tr, ` translate(%.3f %.3f)`, -cx, -cy)
		open = fmt.Sprintf(`<g transform="%s">`+"\n", tr.String())
		close = "</g>\n"
	}
	b.WriteString(open)
	switch el.Type {
	case label.ElementText, label.ElementRichText:
		svgText(b, el, opts)
	case label.ElementBarcode:
		svgBarcode(b, el, opts)
	case label.ElementImage:
		svgImage(b, el)
	case label.ElementTable:
		svgTable(b, el, opts)
	case label.ElementLine:
		svgLine(b, el)
	default:
		svgShape(b, el)
	}
	b.WriteString(close)
}

func svgText(b *strings.Builder, el label.Element, opts svgOptions) {
	if opts.OutlineText {
		svgOutlinedText(b, el)
		return
	}
	style := el.Style
	fontSize := style.FontSizePt
	if fontSize <= 0 {
		fontSize = 10
	}
	sizeMM := fontSize * 25.4 / 72
	lineHeight := sizeMM * 1.2
	if style.LineSpacing > 0 {
		lineHeight *= style.LineSpacing
	}
	lines := svgTextLines(el)
	if len(lines) == 0 {
		return
	}
	block := float64(len(lines)) * lineHeight
	startY := el.Y + sizeMM
	switch strings.ToLower(style.VerticalAlign) {
	case "middle":
		startY = el.Y + (el.H-block)/2 + sizeMM
	case "bottom":
		startY = el.Y + el.H - block + sizeMM
	}
	for i, line := range lines {
		y := startY + float64(i)*lineHeight
		lineWidth := 0.0
		for _, run := range line {
			lineWidth += svgRunWidth(run, sizeMM)
		}
		x := el.X
		switch strings.ToLower(style.Align) {
		case "center":
			x = el.X + (el.W-lineWidth)/2
		case "right":
			x = el.X + el.W - lineWidth
		}
		for _, run := range line {
			if run.Text == "" {
				continue
			}
			runStyle := run.Style
			runSize := sizeMM
			if runStyle.FontSizePt > 0 {
				runSize = runStyle.FontSizePt * 25.4 / 72
			}
			attrs := fmt.Sprintf(`x="%.3f" y="%.3f" font-family="%s" font-size="%.3f" text-anchor="start" fill="%s"`,
				x, y, html.EscapeString(svgFontFamily(runStyle.FontFamily)), runSize, svgPaint(runStyle.Color, "#111827"))
			if runStyle.Bold {
				attrs += ` font-weight="bold"`
			}
			if runStyle.Italic {
				attrs += ` font-style="italic"`
			}
			var deco []string
			if runStyle.Underline {
				deco = append(deco, "underline")
			}
			if runStyle.Strikethrough {
				deco = append(deco, "line-through")
			}
			if len(deco) > 0 {
				attrs += fmt.Sprintf(` text-decoration="%s"`, strings.Join(deco, " "))
			}
			fmt.Fprintf(b, "<text %s>%s</text>\n", attrs, html.EscapeString(run.Text))
			x += svgRunWidth(run, sizeMM)
		}
	}
}

func svgRunWidth(run svgRun, baseSizeMM float64) float64 {
	size := baseSizeMM
	if run.Style.FontSizePt > 0 {
		size = run.Style.FontSizePt * 25.4 / 72
	}
	return render.MeasureTextMM(run.Text, run.Style.FontFamily, run.Style.Bold, run.Style.Italic, size)
}

func svgOutlinedText(b *strings.Builder, el label.Element) {
	style := el.Style
	fontSize := style.FontSizePt
	if fontSize <= 0 {
		fontSize = 10
	}
	sizeMM := fontSize * 25.4 / 72
	lineHeight := sizeMM * 1.2
	if style.LineSpacing > 0 {
		lineHeight *= style.LineSpacing
	}
	lines := svgTextLines(el)
	if len(lines) == 0 {
		return
	}
	block := float64(len(lines)) * lineHeight
	startY := el.Y + sizeMM
	switch strings.ToLower(style.VerticalAlign) {
	case "middle":
		startY = el.Y + (el.H-block)/2 + sizeMM
	case "bottom":
		startY = el.Y + el.H - block + sizeMM
	}
	for i, line := range lines {
		y := startY + float64(i)*lineHeight
		lineWidth := 0.0
		for _, run := range line {
			lineWidth += svgRunWidth(run, sizeMM)
		}
		x := el.X
		switch strings.ToLower(style.Align) {
		case "center":
			x = el.X + (el.W-lineWidth)/2
		case "right":
			x = el.X + el.W - lineWidth
		}
		for _, run := range line {
			if run.Text == "" {
				continue
			}
			runStyle := run.Style
			runSize := sizeMM
			if runStyle.FontSizePt > 0 {
				runSize = runStyle.FontSizePt * 25.4 / 72
			}
			svgOutlinedRun(b, run, x, y, runSize)
			x += svgRunWidth(run, sizeMM)
		}
	}
}

func svgOutlinedRun(b *strings.Builder, run svgRun, x, y, sizeMM float64) {
	font, err := render.EmbeddedFontForText(run.Style.FontFamily, run.Style.Bold, run.Style.Italic, run.Text)
	if err != nil || font == nil {
		return
	}
	var buf sfnt.Buffer
	ppem := fixed.Int26_6(sizeMM * 64)
	fill := svgPaint(run.Style.Color, "#111827")
	var prev sfnt.GlyphIndex
	for _, r := range run.Text {
		gid, err := font.GlyphIndex(&buf, r)
		if err != nil || gid == 0 {
			x += sizeMM * 0.5
			prev = 0
			continue
		}
		if prev != 0 {
			if kern, err := font.Kern(&buf, prev, gid, ppem, xfont.HintingNone); err == nil {
				x += float64(kern) / 64
			}
		}
		segments, err := font.LoadGlyph(&buf, gid, ppem, nil)
		if err == nil && len(segments) > 0 {
			if d := svgGlyphPath(segments, x, y); d != "" {
				fmt.Fprintf(b, `<path d="%s" fill="%s"/>`+"\n", d, fill)
			}
		}
		advance, err := font.GlyphAdvance(&buf, gid, ppem, xfont.HintingNone)
		if err == nil {
			x += float64(advance) / 64
		}
		prev = gid
	}
}

func svgGlyphPath(segments sfnt.Segments, x, y float64) string {
	var b strings.Builder
	open := false
	point := func(p fixed.Point26_6) string {
		return fmt.Sprintf("%.3f %.3f", x+float64(p.X)/64, y+float64(p.Y)/64)
	}
	for _, seg := range segments {
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			if open {
				b.WriteString("Z ")
			}
			b.WriteString("M" + point(seg.Args[0]) + " ")
			open = true
		case sfnt.SegmentOpLineTo:
			b.WriteString("L" + point(seg.Args[0]) + " ")
		case sfnt.SegmentOpQuadTo:
			b.WriteString("Q" + point(seg.Args[0]) + " " + point(seg.Args[1]) + " ")
		case sfnt.SegmentOpCubeTo:
			b.WriteString("C" + point(seg.Args[0]) + " " + point(seg.Args[1]) + " " + point(seg.Args[2]) + " ")
		}
	}
	if open {
		b.WriteString("Z")
	}
	return strings.TrimSpace(b.String())
}

type svgRun struct {
	Text  string
	Style label.Style
}

func svgTextLines(el label.Element) [][]svgRun {
	if len(el.Runs) == 0 {
		parts := strings.Split(el.Text, "\n")
		lines := make([][]svgRun, 0, len(parts))
		for _, part := range parts {
			lines = append(lines, []svgRun{{Text: part, Style: el.Style}})
		}
		return lines
	}
	lines := [][]svgRun{{}}
	for _, r := range el.Runs {
		parts := strings.Split(r.Text, "\n")
		for i, part := range parts {
			if i > 0 {
				lines = append(lines, []svgRun{})
			}
			st := el.Style
			st.Bold = st.Bold || r.Bold
			st.Italic = st.Italic || r.Italic
			st.Underline = st.Underline || r.Underline
			st.Strikethrough = st.Strikethrough || r.Strikethrough
			if r.FontFamily != "" {
				st.FontFamily = r.FontFamily
			}
			if r.FontSizePt > 0 {
				st.FontSizePt = r.FontSizePt
			}
			if r.Color != "" {
				st.Color = r.Color
			}
			if part != "" || len(parts) == 1 {
				lines[len(lines)-1] = append(lines[len(lines)-1], svgRun{Text: part, Style: st})
			}
		}
	}
	return lines
}

func svgBarcode(b *strings.Builder, el label.Element, opts svgOptions) {
	if el.Barcode == nil {
		return
	}
	bc, err := render.EncodeBarcode(el.Barcode)
	if err != nil {
		return
	}
	bounds := bc.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	captionH := 0.0
	if el.Barcode.ShowText {
		size := 3.6
		if el.Barcode.TextSizeMM > 0 {
			size = el.Barcode.TextSizeMM
		}
		captionH = size * 1.35
	}
	availH := el.H - captionH
	if availH <= 0 {
		return
	}
	moduleW := el.W / float64(bounds.Dx())
	moduleH := availH / float64(bounds.Dy())
	if moduleW <= 0 || moduleH <= 0 {
		return
	}
	b.WriteString(`<g fill="#000000">` + "\n")
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			r, _, _, a := bc.At(x, y).RGBA()
			if a == 0 || r >= 0x8000 {
				continue
			}
			fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f"/>`+"\n",
				el.X+float64(x)*moduleW, el.Y+float64(y)*moduleH, moduleW+0.001, moduleH+0.001)
		}
	}
	b.WriteString("</g>\n")
	if el.Barcode.ShowText {
		size := 3.6
		if el.Barcode.TextSizeMM > 0 {
			size = el.Barcode.TextSizeMM
		}
		y := el.Y + availH + el.Barcode.TextOffsetMM
		synthetic := label.Element{
			Type: label.ElementText, X: el.X, Y: y, W: el.W, H: size * 1.35,
			Text: el.Barcode.Data,
			Style: label.Style{
				FontFamily: el.Style.FontFamily, FontSizePt: size * 72 / 25.4,
				Color: el.Style.Color, Align: "center", VerticalAlign: "top",
			},
		}
		if opts.OutlineText {
			svgOutlinedText(b, synthetic)
		} else {
			fmt.Fprintf(b, `<text x="%.3f" y="%.3f" font-family="%s" font-size="%.3f" text-anchor="middle" fill="%s">%s</text>`+"\n",
				el.X+el.W/2, y+size, html.EscapeString(svgFontFamily(el.Style.FontFamily)), size, svgPaint(el.Style.Color, "#111827"), html.EscapeString(el.Barcode.Data))
		}
	}
}

func svgImage(b *strings.Builder, el label.Element) {
	if strings.TrimSpace(el.Src) == "" {
		return
	}
	href := strings.TrimSpace(el.Src)
	if !strings.HasPrefix(href, "data:") {
		raw, err := os.ReadFile(href)
		if err != nil {
			return
		}
		href = "data:" + svgMIME(href) + ";base64," + base64.StdEncoding.EncodeToString(raw)
	}
	fit := "xMidYMid meet"
	switch strings.ToLower(el.Style.ImageFit) {
	case "cover":
		fit = "xMidYMid slice"
	case "stretch":
		fit = "none"
	}
	fmt.Fprintf(b, `<image x="%.3f" y="%.3f" width="%.3f" height="%.3f" preserveAspectRatio="%s" href="%s"/>`+"\n",
		el.X, el.Y, el.W, el.H, fit, html.EscapeString(href))
}

func svgLine(b *strings.Builder, el label.Element) {
	stroke := svgPaint(el.Style.Stroke, "#000000")
	width := el.Style.StrokeWidthMM
	if width <= 0 {
		width = 0.3
	}
	dash := svgDash(el.Style.LineStyle)
	fmt.Fprintf(b, `<line x1="%.3f" y1="%.3f" x2="%.3f" y2="%.3f" stroke="%s" stroke-width="%.3f"%s/>`+"\n",
		el.X, el.Y, el.X+el.W, el.Y+el.H, stroke, width, dash)
}

func svgShape(b *strings.Builder, el label.Element) {
	shape := strings.ToLower(strings.TrimSpace(el.Shape))
	if shape == "" {
		shape = "rect"
	}
	fill := svgPaint(el.Style.Fill, "none")
	stroke := svgPaint(el.Style.Stroke, "none")
	sw := el.Style.StrokeWidthMM
	if sw <= 0 {
		sw = 0.2
	}
	dash := svgDash(el.Style.LineStyle)
	common := fmt.Sprintf(`fill="%s" stroke="%s" stroke-width="%.3f"%s`, fill, stroke, sw, dash)
	switch shape {
	case "roundrect", "roundedrect", "rounded", "round":
		r := el.Style.CornerRadiusMM
		if r <= 0 {
			r = math.Min(el.W, el.H) * 0.12
		}
		fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" rx="%.3f" %s/>`+"\n",
			el.X, el.Y, el.W, el.H, r, common)
	case "ellipse", "circle", "oval":
		fmt.Fprintf(b, `<ellipse cx="%.3f" cy="%.3f" rx="%.3f" ry="%.3f" %s/>`+"\n",
			el.X+el.W/2, el.Y+el.H/2, el.W/2, el.H/2, common)
	case "rect", "":
		fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" %s/>`+"\n",
			el.X, el.Y, el.W, el.H, common)
	default:
		points := svgShapePoints(shape)
		if len(points) == 0 {
			fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" %s/>`+"\n",
				el.X, el.Y, el.W, el.H, common)
			return
		}
		var pts []string
		for _, p := range points {
			pts = append(pts, fmt.Sprintf("%.3f,%.3f", el.X+p[0]*el.W, el.Y+p[1]*el.H))
		}
		fmt.Fprintf(b, `<polygon points="%s" %s/>`+"\n", strings.Join(pts, " "), common)
	}
}

func svgTable(b *strings.Builder, el label.Element, opts svgOptions) {
	if el.Table == nil || len(el.Table.Rows) == 0 {
		return
	}
	table := el.Table
	cols := append([]float64(nil), table.Columns...)
	if len(cols) == 0 {
		cols = []float64{el.W}
	}
	sumW := 0.0
	for _, c := range cols {
		sumW += c
	}
	if sumW <= 0 {
		return
	}
	sumH := 0.0
	for _, r := range table.Rows {
		sumH += r.HeightMM
	}
	if sumH <= 0 {
		return
	}
	scaleX := el.W / sumW
	scaleY := el.H / sumH
	border := svgPaint(table.BorderColor, "#111827")
	borderW := table.BorderWidthMM
	if borderW <= 0 {
		borderW = 0.2
	}
	padding := table.CellPaddingMM
	if padding <= 0 {
		padding = 1
	}

	cy := el.Y
	for ri, row := range table.Rows {
		rh := row.HeightMM * scaleY
		cx := el.X
		for ci, col := range cols {
			cw := col * scaleX
			cell := label.TableCell{}
			if ci < len(row.Cells) {
				cell = row.Cells[ci]
			}
			fill := cell.Fill
			if fill == "" && ri < table.HeaderRows {
				fill = "#eef2f7"
			}
			if fill != "" {
				fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="%s"/>`+"\n",
					cx, cy, cw, rh, svgPaint(fill, "none"))
			}
			fmt.Fprintf(b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="none" stroke="%s" stroke-width="%.3f"/>`+"\n",
				cx, cy, cw, rh, border, borderW)
			if cell.Text != "" || len(cell.Runs) > 0 {
				style := svgTableCellStyle(el, cell, ri < table.HeaderRows)
				synthetic := label.Element{
					Type: label.ElementText, X: cx + padding, Y: cy + padding,
					W: math.Max(0, cw-2*padding), H: math.Max(0, rh-2*padding),
					Text: cell.Text, Runs: cell.Runs, Style: style,
				}
				svgText(b, synthetic, opts)
			}
			cx += cw
		}
		cy += rh
	}
}

func svgTableCellStyle(tableEl label.Element, cell label.TableCell, header bool) label.Style {
	style := tableEl.Style
	if cell.Bold || header {
		style.Bold = true
	}
	if cell.FontFamily != "" {
		style.FontFamily = cell.FontFamily
	}
	if cell.FontSizePt > 0 {
		style.FontSizePt = cell.FontSizePt
	}
	if style.FontSizePt <= 0 {
		style.FontSizePt = 8
	}
	if cell.Color != "" {
		style.Color = cell.Color
	}
	if style.Color == "" {
		style.Color = "#111827"
	}
	if cell.Align != "" {
		style.Align = cell.Align
	} else if tableEl.Table != nil {
		if header && tableEl.Table.HeaderAlign != "" {
			style.Align = tableEl.Table.HeaderAlign
		} else if !header && tableEl.Table.DataAlign != "" {
			style.Align = tableEl.Table.DataAlign
		}
	}
	if cell.VerticalAlign != "" {
		style.VerticalAlign = cell.VerticalAlign
	} else if tableEl.Table != nil {
		if header && tableEl.Table.HeaderVerticalAlign != "" {
			style.VerticalAlign = tableEl.Table.HeaderVerticalAlign
		} else if !header && tableEl.Table.DataVerticalAlign != "" {
			style.VerticalAlign = tableEl.Table.DataVerticalAlign
		}
	}
	if style.VerticalAlign == "" {
		style.VerticalAlign = "middle"
	}
	return style
}

func svgShapePoints(shape string) [][2]float64 {
	switch shape {
	case "triangle":
		return [][2]float64{{0.5, 0}, {1, 1}, {0, 1}}
	case "righttriangle", "right-triangle":
		return [][2]float64{{0, 0}, {0, 1}, {1, 1}}
	case "diamond", "rhombus":
		return [][2]float64{{0.5, 0}, {1, 0.5}, {0.5, 1}, {0, 0.5}}
	case "pentagon":
		return svgRegularPolygon(5, -math.Pi/2)
	case "hexagon":
		return svgRegularPolygon(6, 0)
	case "octagon":
		return svgRegularPolygon(8, math.Pi/8)
	case "star", "star5":
		return svgStarPoints(5, 0.22, -math.Pi/2)
	case "arrowright", "arrow":
		return [][2]float64{{0, 0.32}, {0.62, 0.32}, {0.62, 0.1}, {1, 0.5}, {0.62, 0.9}, {0.62, 0.68}, {0, 0.68}}
	case "arrowleft":
		return [][2]float64{{1, 0.32}, {0.38, 0.32}, {0.38, 0.1}, {0, 0.5}, {0.38, 0.9}, {0.38, 0.68}, {1, 0.68}}
	case "arrowup":
		return [][2]float64{{0.32, 1}, {0.32, 0.38}, {0.1, 0.38}, {0.5, 0}, {0.9, 0.38}, {0.68, 0.38}, {0.68, 1}}
	case "arrowdown":
		return [][2]float64{{0.32, 0}, {0.32, 0.62}, {0.1, 0.62}, {0.5, 1}, {0.9, 0.62}, {0.68, 0.62}, {0.68, 0}}
	case "parallelogram":
		return [][2]float64{{0.2, 0}, {1, 0}, {0.8, 1}, {0, 1}}
	case "trapezoid":
		return [][2]float64{{0.2, 0}, {0.8, 0}, {1, 1}, {0, 1}}
	case "cross":
		return [][2]float64{{0.33, 0}, {0.67, 0}, {0.67, 0.33}, {1, 0.33}, {1, 0.67}, {0.67, 0.67}, {0.67, 1}, {0.33, 1}, {0.33, 0.67}, {0, 0.67}, {0, 0.33}, {0.33, 0.33}}
	default:
		return nil
	}
}

func svgRegularPolygon(n int, start float64) [][2]float64 {
	out := make([][2]float64, n)
	for i := range out {
		a := start + 2*math.Pi*float64(i)/float64(n)
		out[i] = [2]float64{0.5 + 0.5*math.Cos(a), 0.5 + 0.5*math.Sin(a)}
	}
	return out
}

func svgStarPoints(points int, inner float64, start float64) [][2]float64 {
	out := make([][2]float64, points*2)
	for i := range out {
		a := start + math.Pi*float64(i)/float64(points)
		r := 0.5
		if i%2 == 1 {
			r = inner
		}
		out[i] = [2]float64{0.5 + r*math.Cos(a), 0.5 + r*math.Sin(a)}
	}
	return out
}

func svgPaint(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	if strings.EqualFold(value, "transparent") || strings.EqualFold(value, "none") {
		return "none"
	}
	return value
}

func svgDash(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "dash":
		return ` stroke-dasharray="4 2"`
	case "dot":
		return ` stroke-dasharray="1 2"`
	case "dashdot":
		return ` stroke-dasharray="6 2 1 2"`
	default:
		return ""
	}
}

func svgFontFamily(family string) string {
	family = strings.TrimSpace(family)
	if family == "" {
		return "Noto Sans, Arial, sans-serif"
	}
	return family
}

func svgMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}
