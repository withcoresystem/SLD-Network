package render

import (
	"image/color"
	"math"
	"strings"

	"github.com/fogleman/gg"
	"github.com/withcoresystem/sld-network/internal/label"
)

// drawShape draws a basic vector shape inside the element bounds.
func drawShape(dc *gg.Context, el label.Element, x, y, w, h float64, pxPerMM float64) {
	shape := strings.ToLower(strings.TrimSpace(el.Shape))
	if shape == "" {
		shape = "rect"
	}
	st := el.Style

	dc.NewSubPath()
	switch shape {
	case "roundrect", "roundedrect", "rounded", "round":
		r := st.CornerRadiusMM * pxPerMM
		if r <= 0 {
			r = math.Min(w, h) * 0.12
		}
		r = math.Min(r, math.Min(w, h)/2)
		dc.DrawRoundedRectangle(x, y, w, h, r)
	case "ellipse", "circle", "oval":
		dc.DrawEllipse(x+w/2, y+h/2, w/2, h/2)
	case "triangle":
		polygon(dc, x, y, w, h, [][2]float64{{0.5, 0}, {1, 1}, {0, 1}})
	case "righttriangle", "right-triangle":
		polygon(dc, x, y, w, h, [][2]float64{{0, 0}, {0, 1}, {1, 1}})
	case "diamond", "rhombus":
		polygon(dc, x, y, w, h, [][2]float64{{0.5, 0}, {1, 0.5}, {0.5, 1}, {0, 0.5}})
	case "pentagon":
		polygon(dc, x, y, w, h, regularPolygon(5, -math.Pi/2))
	case "hexagon":
		polygon(dc, x, y, w, h, regularPolygon(6, 0))
	case "octagon":
		polygon(dc, x, y, w, h, regularPolygon(8, math.Pi/8))
	case "star", "star5":
		polygon(dc, x, y, w, h, starPoints(5, 0.22, -math.Pi/2))
	case "arrowright", "arrow":
		polygon(dc, x, y, w, h, [][2]float64{
			{0, 0.32}, {0.62, 0.32}, {0.62, 0.1}, {1, 0.5},
			{0.62, 0.9}, {0.62, 0.68}, {0, 0.68},
		})
	case "arrowleft":
		polygon(dc, x, y, w, h, [][2]float64{
			{1, 0.32}, {0.38, 0.32}, {0.38, 0.1}, {0, 0.5},
			{0.38, 0.9}, {0.38, 0.68}, {1, 0.68},
		})
	case "arrowup":
		polygon(dc, x, y, w, h, [][2]float64{
			{0.32, 1}, {0.32, 0.38}, {0.1, 0.38}, {0.5, 0},
			{0.9, 0.38}, {0.68, 0.38}, {0.68, 1},
		})
	case "arrowdown":
		polygon(dc, x, y, w, h, [][2]float64{
			{0.32, 0}, {0.32, 0.62}, {0.1, 0.62}, {0.5, 1},
			{0.9, 0.62}, {0.68, 0.62}, {0.68, 0},
		})
	case "parallelogram":
		polygon(dc, x, y, w, h, [][2]float64{{0.2, 0}, {1, 0}, {0.8, 1}, {0, 1}})
	case "trapezoid":
		polygon(dc, x, y, w, h, [][2]float64{{0.2, 0}, {0.8, 0}, {1, 1}, {0, 1}})
	case "cross":
		polygon(dc, x, y, w, h, [][2]float64{
			{0.33, 0}, {0.67, 0}, {0.67, 0.33}, {1, 0.33},
			{1, 0.67}, {0.67, 0.67}, {0.67, 1}, {0.33, 1},
			{0.33, 0.67}, {0, 0.67}, {0, 0.33}, {0.33, 0.33},
		})
	case "cylinder":
		drawCylinder(dc, x, y, w, h, st, pxPerMM)
		dc.NewSubPath()
		return
	default:
		dc.DrawRectangle(x, y, w, h)
	}

	if c := parseColor(st.Fill); c != nil {
		dc.SetColor(c)
		dc.FillPreserve()
	}
	if c := parseColor(st.Stroke); c != nil {
		dc.SetColor(c)
		dc.SetLineWidth(math.Max(1, st.StrokeWidthMM*pxPerMM))
		applyDash(dc, st.LineStyle, pxPerMM)
		dc.Stroke()
	}
}

func polygon(dc *gg.Context, x, y, w, h float64, points [][2]float64) {
	for i, p := range points {
		px := x + p[0]*w
		py := y + p[1]*h
		if i == 0 {
			dc.MoveTo(px, py)
		} else {
			dc.LineTo(px, py)
		}
	}
	dc.ClosePath()
}

func regularPolygon(n int, start float64) [][2]float64 {
	out := make([][2]float64, n)
	for i := range out {
		a := start + 2*math.Pi*float64(i)/float64(n)
		out[i] = [2]float64{0.5 + 0.5*math.Cos(a), 0.5 + 0.5*math.Sin(a)}
	}
	return out
}

func starPoints(points int, inner float64, start float64) [][2]float64 {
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

func drawCylinder(dc *gg.Context, x, y, w, h float64, st label.Style, pxPerMM float64) {
	capH := math.Min(h*0.18, w*0.18)
	fill := parseColor(st.Fill)
	stroke := parseColor(st.Stroke)
	if fill != nil {
		dc.SetColor(fill)
		dc.DrawRectangle(x, y+capH/2, w, h-capH)
		dc.Fill()
		dc.DrawEllipse(x+w/2, y+capH/2, w/2, capH/2)
		dc.Fill()
		dc.DrawEllipse(x+w/2, y+h-capH/2, w/2, capH/2)
		dc.Fill()
	}
	if stroke != nil {
		dc.SetColor(stroke)
		dc.SetLineWidth(math.Max(1, st.StrokeWidthMM*pxPerMM))
		applyDash(dc, st.LineStyle, pxPerMM)
		dc.DrawEllipse(x+w/2, y+capH/2, w/2, capH/2)
		dc.Stroke()
		dc.DrawLine(x, y+capH/2, x, y+h-capH/2)
		dc.Stroke()
		dc.DrawLine(x+w, y+capH/2, x+w, y+h-capH/2)
		dc.Stroke()
		dc.DrawEllipse(x+w/2, y+h-capH/2, w/2, capH/2)
		dc.Stroke()
	}
}

func applyDash(dc *gg.Context, style string, pxPerMM float64) {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "dash":
		dc.SetDash(4*pxPerMM, 2*pxPerMM)
	case "dot":
		dc.SetDash(1*pxPerMM, 2*pxPerMM)
	case "dashdot":
		dc.SetDash(6*pxPerMM, 2*pxPerMM, 1*pxPerMM, 2*pxPerMM)
	default:
		dc.SetDash()
	}
}

func drawLineElement(dc *gg.Context, el label.Element, x, y, w, h float64, pxPerMM float64) {
	st := el.Style
	c := parseColor(st.Stroke)
	if c == nil {
		c = color.Black
	}
	dc.SetColor(c)
	dc.SetLineWidth(math.Max(1, st.StrokeWidthMM*pxPerMM))
	applyDash(dc, st.LineStyle, pxPerMM)
	x2, y2 := x+w, y+h
	dc.DrawLine(x, y, x2, y2)
	dc.Stroke()
	size := math.Max(2.4*pxPerMM, st.StrokeWidthMM*pxPerMM*3)
	angle := math.Atan2(y2-y, x2-x)
	drawArrowHead(dc, x2, y2, angle, st.EndArrow, size, c, st, pxPerMM)
	drawArrowHead(dc, x, y, angle+math.Pi, st.StartArrow, size, c, st, pxPerMM)
}

func drawArrowHead(dc *gg.Context, x, y, angle float64, kind string, size float64, c color.Color, st label.Style, pxPerMM float64) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" || kind == "none" {
		return
	}
	dc.SetColor(c)
	switch kind {
	case "circle", "dot":
		dc.DrawCircle(x, y, size*0.35)
		dc.Fill()
	case "triangle", "arrowfilled":
		tipX := x
		tipY := y
		baseX := x - size*math.Cos(angle)
		baseY := y - size*math.Sin(angle)
		leftX := baseX - size*0.45*math.Sin(angle)
		leftY := baseY + size*0.45*math.Cos(angle)
		rightX := baseX + size*0.45*math.Sin(angle)
		rightY := baseY - size*0.45*math.Cos(angle)
		dc.MoveTo(tipX, tipY)
		dc.LineTo(leftX, leftY)
		dc.LineTo(rightX, rightY)
		dc.ClosePath()
		dc.Fill()
	default: // open arrow
		dc.SetLineWidth(math.Max(1, st.StrokeWidthMM*pxPerMM))
		applyDash(dc, "solid", pxPerMM)
		leftX := x - size*math.Cos(angle-0.45)
		leftY := y - size*math.Sin(angle-0.45)
		rightX := x - size*math.Cos(angle+0.45)
		rightY := y - size*math.Sin(angle+0.45)
		dc.MoveTo(leftX, leftY)
		dc.LineTo(x, y)
		dc.LineTo(rightX, rightY)
		dc.Stroke()
	}
}
