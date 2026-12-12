// Package export encodes a rendered media page as PNG, JPEG or PDF.
package export

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
	xdraw "golang.org/x/image/draw"
)

// PageBytes renders one record on the full media page and encodes it in the
// requested format. index is the zero-based record index used by dynamic
// tokens such as {{serial}}.
func PageBytes(t *label.Template, data map[string]any, format string, index, dpi int) ([]byte, string, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "png"
	}
	if format == "svg" {
		raw, err := SVG(t, data, index)
		if err != nil {
			return nil, "", err
		}
		return raw, "svg", nil
	}
	page, err := render.RenderPagePNG(t, render.PageOptions{
		DPI:        dpi,
		Data:       []map[string]any{data},
		Repeat:     true,
		StartIndex: index,
	})
	if err != nil {
		return nil, "", err
	}
	switch format {
	case "png":
		return page.PNG, "png", nil
	case "jpeg", "jpg":
		raw, err := PNGToJPEG(page.PNG, 92)
		if err != nil {
			return nil, "", err
		}
		return raw, "jpg", nil
	case "pdf":
		raw, err := PNGToJPEG(page.PNG, 92)
		if err != nil {
			return nil, "", err
		}
		pdf, err := PDFFromJPEG(raw, page.WidthPx, page.HeightPx, page.MediaWidthMM, page.MediaHeightMM)
		if err != nil {
			return nil, "", err
		}
		return pdf, "pdf", nil
	default:
		return nil, "", fmt.Errorf("unsupported export format %q", format)
	}
}

// PNGToJPEG flattens a PNG on a white background and encodes it as JPEG.
func PNGToJPEG(raw []byte, quality int) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, xdraw.Src)
	xdraw.Draw(dst, dst.Bounds(), src, b.Min, xdraw.Over)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PDFImage is one page image for a PDF document.
type PDFImage struct {
	JPEG     []byte
	PxW, PxH int
	WidthMM  float64
	HeightMM float64
}

// PDFFromJPEG builds a single-page PDF that fills the page with the image.
func PDFFromJPEG(jpg []byte, pxW, pxH int, widthMM, heightMM float64) ([]byte, error) {
	return PDFFromJPEGPages([]PDFImage{{
		JPEG: jpg, PxW: pxW, PxH: pxH, WidthMM: widthMM, HeightMM: heightMM,
	}})
}

// PDFFromJPEGPages builds a multi-page PDF from one JPEG per page.
func PDFFromJPEGPages(pages []PDFImage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}
	for i, page := range pages {
		if len(page.JPEG) == 0 || page.PxW <= 0 || page.PxH <= 0 {
			return nil, fmt.Errorf("invalid JPEG payload on page %d", i+1)
		}
		if page.WidthMM <= 0 || page.HeightMM <= 0 {
			return nil, fmt.Errorf("invalid page size on page %d", i+1)
		}
	}

	var buf bytes.Buffer
	offsets := make([]int, 0, 2+len(pages)*3)
	obj := func(body []byte) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n", len(offsets))
		buf.Write(body)
		buf.WriteString("\nendobj\n")
	}
	objText := func(body string) { obj([]byte(body)) }

	buf.WriteString("%PDF-1.4\n")
	objText("<< /Type /Catalog /Pages 2 0 R >>")

	kids := make([]string, 0, len(pages))
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 3+i*3))
	}
	objText(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))

	for i, page := range pages {
		pageObj := 3 + i*3
		imageObj := pageObj + 1
		contentObj := pageObj + 2
		pageW := page.WidthMM / 25.4 * 72
		pageH := page.HeightMM / 25.4 * 72
		objText(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.3f %.3f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, imageObj, contentObj,
		))

		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf,
			"%d 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n",
			imageObj, page.PxW, page.PxH, len(page.JPEG),
		)
		buf.Write(page.JPEG)
		buf.WriteString("\nendstream\nendobj\n")

		content := fmt.Sprintf("q %.3f 0 0 %.3f 0 0 cm /Im0 Do Q", pageW, pageH)
		objText(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}

	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return buf.Bytes(), nil
}
