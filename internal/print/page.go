package print

import (
	"bytes"
	"fmt"
	"image/png"
	"strings"

	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

// renderPageJob renders a media page (one or more label cells) and encodes it
// as a full-page raster job. Multi-up layouts use this path because it keeps
// exact placement, margins and gaps.
func renderPageJob(t *label.Template, profile Profile, copies int, data []map[string]any, startIndex int) ([]byte, *render.PageResult, error) {
	page, err := render.RenderPagePNG(t, render.PageOptions{
		DPI:        profile.DPI,
		Data:       data,
		StartIndex: startIndex,
	})
	if err != nil {
		return nil, nil, err
	}
	img, err := png.Decode(bytes.NewReader(page.PNG))
	if err != nil {
		return nil, nil, err
	}
	w, h, bpr, bits := monoBitmap(img)

	var payload string
	if profile.Protocol == "tspl" {
		payload = hexString(invertBits(bits))
	} else {
		payload = hexString(bits)
	}

	switch profile.Protocol {
	case "tspl":
		return encodeTSPLPage(page.MediaWidthMM, page.MediaHeightMM, bpr, h, payload, profile, copies), page, nil
	case "sbpl":
		return encodeSBPLPage(page.MediaWidthMM, page.MediaHeightMM, w, h, bpr, bits, profile, copies), page, nil
	case "dpl":
		return encodeDPLPage(page.MediaWidthMM, page.MediaHeightMM, w, h, bpr, bits, profile, copies), page, nil
	case "ipl":
		out, err := encodeIPLPage(page.MediaWidthMM, page.MediaHeightMM, w, h, bpr, bits, profile, copies)
		if err != nil {
			return nil, nil, err
		}
		return out, page, nil
	default:
		return encodeZPL(w, h, bpr, payload, profile, copies), page, nil
	}
}

func encodeTSPLPage(widthMM, heightMM float64, bpr, h int, payload string, profile Profile, copies int) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "SIZE %.1f mm,%.1f mm\r\n", widthMM, heightMM)
	b.WriteString(mediaTSPL(profile))
	b.WriteString("DIRECTION 1\r\n")
	b.WriteString(offsetTSPL(profile))
	fmt.Fprintf(&b, "DENSITY %d\r\nSPEED %d\r\n", clamp(profile.Darkness, 0, 15), clamp(profile.Speed, 1, 14))
	b.WriteString("CLS\r\n")
	fmt.Fprintf(&b, "BITMAP 0,0,%d,%d,0,%s\r\n", bpr, h, payload)
	fmt.Fprintf(&b, "PRINT 1,%d\r\n", copies)
	return []byte(b.String())
}
