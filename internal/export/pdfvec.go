package export

import (
	"bytes"
	"fmt"

	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers"
	canvaspdf "github.com/tdewolff/canvas/renderers/pdf"
	"github.com/withcoresystem/sld-network/internal/label"
)

// PDF renders one record as a vector PDF by parsing the outlined SVG output.
func PDF(t *label.Template, data map[string]any, index int) ([]byte, error) {
	c, err := parsePDFCanvas(t, data, index)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := c.Write(&buf, renderers.PDF()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PDFAll renders one vector page per record.
func PDFAll(t *label.Template, rows []map[string]any) ([]byte, error) {
	return PDFAllFrom(t, rows, 0)
}

// PDFAllFrom is PDFAll with the zero-based index of the first record.
func PDFAllFrom(t *label.Template, rows []map[string]any, startIndex int) ([]byte, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("no records to export")
	}
	if startIndex < 0 {
		startIndex = 0
	}
	firstCanvas, err := parsePDFCanvas(t, rows[0], startIndex)
	if err != nil {
		return nil, err
	}
	w, h := firstCanvas.Size()
	var buf bytes.Buffer
	pdf := canvaspdf.New(&buf, w, h, nil)
	firstCanvas.RenderTo(pdf)
	for i := 1; i < len(rows); i++ {
		c, err := parsePDFCanvas(t, rows[i], startIndex+i)
		if err != nil {
			return nil, err
		}
		pdf.NewPage(w, h)
		c.RenderTo(pdf)
	}
	if err := pdf.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parsePDFCanvas(t *label.Template, data map[string]any, index int) (*canvas.Canvas, error) {
	svg, err := svgForPDF(t, data, index)
	if err != nil {
		return nil, err
	}
	c, err := safeParseSVG(svg)
	if err != nil {
		return nil, fmt.Errorf("parse SVG for PDF: %w", err)
	}
	return c, nil
}

func safeParseSVG(svg []byte) (c *canvas.Canvas, err error) {
	defer func() {
		if r := recover(); r != nil {
			c = nil
			err = fmt.Errorf("parse SVG: %v", r)
		}
	}()
	return canvas.ParseSVG(bytes.NewReader(svg))
}

// svgForPDF rewrites the SVG page size to unitless canvas units and converts
// text to paths. The SVG viewBox stays in millimetres, and the PDF renderer
// treats canvas units as millimetres, so the physical size is preserved.
func svgForPDF(t *label.Template, data map[string]any, index int) ([]byte, error) {
	svg, err := SVGWithOptions(t, data, index, svgOptions{OutlineText: true})
	if err != nil {
		return nil, err
	}
	layout := t.Layout.Normalized(t.Size)
	old := fmt.Sprintf(`width="%.3fmm" height="%.3fmm"`, layout.MediaWidthMM, layout.MediaHeightMM)
	repl := fmt.Sprintf(`width="%.3f" height="%.3f"`, layout.MediaWidthMM, layout.MediaHeightMM)
	return bytes.Replace(svg, []byte(old), []byte(repl), 1), nil
}

// PDFTemplatePage is one rendered page (template + record data) for a
// multi-page vector PDF. Pages may have different physical sizes.
type PDFTemplatePage struct {
	Template *label.Template
	Data     map[string]any
	Index    int
}

// PDFPages renders an ordered list of template pages as one multi-page PDF.
func PDFPages(pages []PDFTemplatePage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages to export")
	}
	first, err := parsePDFCanvas(pages[0].Template, pages[0].Data, pages[0].Index)
	if err != nil {
		return nil, err
	}
	w, h := first.Size()
	var buf bytes.Buffer
	pdf := canvaspdf.New(&buf, w, h, nil)
	first.RenderTo(pdf)
	for i := 1; i < len(pages); i++ {
		c, err := parsePDFCanvas(pages[i].Template, pages[i].Data, pages[i].Index)
		if err != nil {
			return nil, err
		}
		cw, ch := c.Size()
		pdf.NewPage(cw, ch)
		c.RenderTo(pdf)
	}
	if err := pdf.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
