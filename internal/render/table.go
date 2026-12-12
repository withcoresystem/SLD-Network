package render

import (
	"image/color"
	"math"

	"github.com/fogleman/gg"
	"github.com/withcoresystem/sld-network/internal/label"
)

func drawTable(dc *gg.Context, el label.Element, x, y, w, h, pxPerMM float64) error {
	table := el.Table
	if table == nil {
		return nil
	}
	cols := append([]float64(nil), table.Columns...)
	if len(cols) == 0 {
		cols = []float64{w / pxPerMM}
	}
	sumW := 0.0
	for _, c := range cols {
		sumW += c
	}
	if sumW <= 0 {
		cols = []float64{w / pxPerMM}
		sumW = w / pxPerMM
	}
	scaleX := (w / pxPerMM) / sumW

	rows := table.Rows
	if len(rows) == 0 {
		return nil
	}
	sumH := 0.0
	for _, r := range rows {
		sumH += r.HeightMM
	}
	if sumH <= 0 {
		return nil
	}
	scaleY := (h / pxPerMM) / sumH

	border := table.BorderColor
	if border == "" {
		border = "#111827"
	}
	borderW := table.BorderWidthMM
	if borderW <= 0 {
		borderW = 0.2
	}
	padding := table.CellPaddingMM
	if padding < 0 {
		padding = 0
	}
	if padding == 0 {
		padding = 1
	}

	// Backgrounds first, so borders and text stay on top.
	cy := y
	for ri, row := range rows {
		rh := row.HeightMM * scaleY * pxPerMM
		cx := x
		for ci, col := range cols {
			cw := col * scaleX * pxPerMM
			if ci < len(row.Cells) {
				fill := row.Cells[ci].Fill
				if fill == "" && ri < table.HeaderRows {
					fill = "#eef2f7"
				}
				if fill != "" {
					if c := parseColor(fill); c != nil {
						dc.SetColor(c)
						dc.DrawRectangle(cx, cy, cw, rh)
						dc.Fill()
					}
				}
			}
			cx += cw
		}
		cy += rh
	}

	// Cell borders.
	dc.SetColor(colorOrBlack(border))
	dc.SetLineWidth(math.Max(1, borderW*pxPerMM))
	dc.SetDash()
	cx := x
	for _, col := range cols {
		cw := col * scaleX * pxPerMM
		dc.MoveTo(cx, y)
		dc.LineTo(cx, y+h)
		dc.Stroke()
		cx += cw
	}
	dc.MoveTo(cx, y)
	dc.LineTo(cx, y+h)
	dc.Stroke()
	cy = y
	for _, row := range rows {
		rh := row.HeightMM * scaleY * pxPerMM
		dc.MoveTo(x, cy)
		dc.LineTo(x+w, cy)
		dc.Stroke()
		cy += rh
	}
	dc.MoveTo(x, cy)
	dc.LineTo(x+w, cy)
	dc.Stroke()

	// Cell contents.
	cy = y
	for ri, row := range rows {
		rh := row.HeightMM * scaleY * pxPerMM
		cx = x
		for ci, col := range cols {
			cw := col * scaleX * pxPerMM
			if ci < len(row.Cells) {
				cell := row.Cells[ci]
				drawTableCell(dc, el, cell, ri < table.HeaderRows, cx+padding*pxPerMM, cy+padding*pxPerMM, cw-2*padding*pxPerMM, rh-2*padding*pxPerMM, pxPerMM)
			}
			cx += cw
		}
		cy += rh
	}
	return nil
}

func tableCellStyle(tableEl label.Element, cell label.TableCell, header bool) label.Style {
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

	// Precedence: cell override > header/data default > element style.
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

func drawTableCell(dc *gg.Context, tableEl label.Element, cell label.TableCell, header bool, x, y, w, h, pxPerMM float64) {
	if w <= 0 || h <= 0 {
		return
	}
	if cell.Text == "" && len(cell.Runs) == 0 {
		return
	}
	style := tableCellStyle(tableEl, cell, header)

	dc.Push()
	dc.DrawRectangle(x, y, w, h)
	dc.Clip()
	cellEl := label.Element{
		Type:  label.ElementText,
		Text:  cell.Text,
		Runs:  cell.Runs,
		Style: style,
	}
	if len(cell.Runs) > 0 {
		_ = drawRichText(dc, cellEl, x, y, w, h, pxPerMM)
	} else {
		_ = drawText(dc, cellEl, x, y, w, h, pxPerMM)
	}
	dc.Pop()
	dc.ResetClip()
}

func colorOrBlack(value string) color.Color {
	if parsed := parseColor(value); parsed != nil {
		return parsed
	}
	return parseColor("#111827")
}
