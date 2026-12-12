package render

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"math"

	"github.com/fogleman/gg"
	"github.com/withcoresystem/sld-network/internal/label"
)

// PageOptions controls multi-label sheet/page rendering.
type PageOptions struct {
	DPI        int
	Data       []map[string]any
	Repeat     bool
	Guides     bool
	StartIndex int // zero-based record index of the first cell (serial tokens)
}

// PageResult is a rendered media page.
type PageResult struct {
	PNG           []byte  `json:"png"`
	WidthPx       int     `json:"widthPx"`
	HeightPx      int     `json:"heightPx"`
	DPI           int     `json:"dpi"`
	MediaWidthMM  float64 `json:"mediaWidthMm"`
	MediaHeightMM float64 `json:"mediaHeightMm"`
	Columns       int     `json:"columns"`
	Rows          int     `json:"rows"`
}

// RenderPagePNG renders a media page with one or more label cells.
func RenderPagePNG(t *label.Template, opts PageOptions) (*PageResult, error) {
	if t == nil {
		return nil, fmt.Errorf("template is nil")
	}
	dpi := t.DPI
	if opts.DPI > 0 {
		dpi = opts.DPI
	}
	if dpi <= 0 {
		dpi = 203
	}
	layout := t.Layout.Normalized(t.Size)
	if layout.MediaWidthMM <= 0 || layout.MediaHeightMM <= 0 {
		return nil, fmt.Errorf("media size must be positive")
	}
	pxPerMM := float64(dpi) / 25.4
	pageW := int(math.Round(layout.MediaWidthMM * pxPerMM))
	pageH := int(math.Round(layout.MediaHeightMM * pxPerMM))
	if pageW < 1 || pageH < 1 {
		return nil, fmt.Errorf("media page is too small")
	}

	dc := gg.NewContext(pageW, pageH)
	dc.SetColor(color.White)
	dc.Clear()

	labelWpx := int(math.Round(t.Size.WidthMM * pxPerMM))
	labelHpx := int(math.Round(t.Size.HeightMM * pxPerMM))
	gapX := int(math.Round(layout.GapXMM * pxPerMM))
	gapY := int(math.Round(layout.GapYMm * pxPerMM))
	left := int(math.Round(layout.Margin.Left * pxPerMM))
	top := int(math.Round(layout.Margin.Top * pxPerMM))

	for row := 0; row < layout.Rows; row++ {
		for col := 0; col < layout.Columns; col++ {
			index := row*layout.Columns + col
			var data map[string]any
			if len(opts.Data) == 0 {
				data = nil
			} else if index < len(opts.Data) {
				data = opts.Data[index]
			} else if opts.Repeat && len(opts.Data) == 1 {
				data = opts.Data[0]
			} else {
				continue
			}

			resolved := label.ResolveDataAt(t, data, label.ResolveOptions{
				Index: opts.StartIndex + row*layout.Columns + col,
			})
			res, err := RenderPNG(resolved, Options{DPI: dpi, Transparent: true})
			if err != nil {
				return nil, err
			}
			img, err := png.Decode(bytes.NewReader(res.PNG))
			if err != nil {
				return nil, err
			}
			x := left + col*(labelWpx+gapX)
			y := top + row*(labelHpx+gapY)
			dc.DrawImage(img, x, y)
			if opts.Guides {
				dc.SetColor(color.RGBA{R: 180, G: 186, B: 196, A: 255})
				dc.SetLineWidth(1)
				dc.DrawRectangle(float64(x), float64(y), float64(img.Bounds().Dx()), float64(img.Bounds().Dy()))
				dc.Stroke()
			}
		}
	}

	var buf bytes.Buffer
	if err := dc.EncodePNG(&buf); err != nil {
		return nil, err
	}
	return &PageResult{
		PNG:           buf.Bytes(),
		WidthPx:       pageW,
		HeightPx:      pageH,
		DPI:           dpi,
		MediaWidthMM:  layout.MediaWidthMM,
		MediaHeightMM: layout.MediaHeightMM,
		Columns:       layout.Columns,
		Rows:          layout.Rows,
	}, nil
}
