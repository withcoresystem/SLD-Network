package label

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// NewTemplateID returns a unique, URL-safe id for a new document.
func NewTemplateID() string {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err == nil {
		return "tpl_" + hex.EncodeToString(raw)
	}
	return fmt.Sprintf("tpl_%d", time.Now().UnixNano())
}

// SampleTemplate returns the built-in demo label used by the first-run workspace.
func SampleTemplate() *Template {
	return &Template{
		SchemaVersion: 1,
		ID:            "tpl_demo_shipping",
		Name:          "Shipping demo 100x150",
		Version:       1,
		Size:          Size{WidthMM: 100, HeightMM: 150},
		DPI:           203,
		Layout: &Layout{
			Media:       "label",
			Orientation: "portrait",
			Columns:     1,
			Rows:        1,
		},
		Elements: []Element{
			{
				ID: "frame", Type: ElementRect, Name: "Frame", X: 1, Y: 1, W: 98, H: 148, Z: 0,
				Style: Style{Stroke: "#111827", StrokeWidthMM: 0.3},
			},
			{
				ID: "topbar", Type: ElementRect, Name: "Header bar", X: 0, Y: 0, W: 100, H: 16, Z: 1,
				Style: Style{Fill: "#111827"},
			},
			{
				ID: "brand", Type: ElementText, Name: "Brand", X: 8, Y: 3, W: 60, H: 8, Z: 2,
				Text:  "SLD",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 18, Bold: true, Color: "#ffffff", Align: "left"},
			},
			{
				ID: "brand-sub", Type: ElementText, Name: "Brand subtitle", X: 8, Y: 10.5, W: 70, H: 4, Z: 2,
				Text:  "SIMPLE LABEL DESIGNER",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 7, Color: "#d1d5db", Align: "left"},
			},
			{
				ID: "ship-label", Type: ElementText, Name: "Ship to label", X: 8, Y: 22, W: 40, H: 4, Z: 2,
				Text:  "SHIP TO",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 8, Bold: true, Color: "#6b7280", Align: "left"},
			},
			{
				ID: "ship-name", Type: ElementText, Name: "Recipient", X: 8, Y: 26, W: 84, H: 6, Z: 2,
				Text:  "Nguyễn Văn A",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 11, Bold: true, Color: "#111827", Align: "left"},
			},
			{
				ID: "ship-address", Type: ElementText, Name: "Address", X: 8, Y: 32, W: 84, H: 12, Z: 2,
				Text:  "123 Đường Lê Lợi, Phường Bến Nghé\nQuận 1, TP. Hồ Chí Minh",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 9, Color: "#111827", Align: "left"},
			},
			{
				ID: "order-label", Type: ElementText, Name: "Order label", X: 8, Y: 48, W: 20, H: 4, Z: 2,
				Text:  "ORDER",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 8, Color: "#6b7280", Align: "left"},
			},
			{
				ID: "order-value", Type: ElementText, Name: "Order number", X: 8, Y: 51, W: 40, H: 7, Z: 2,
				Text:  "000123",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 13, Bold: true, Color: "#111827", Align: "left"},
			},
			{
				ID: "qty-label", Type: ElementText, Name: "Qty label", X: 60, Y: 48, W: 12, H: 4, Z: 2,
				Text:  "QTY",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 8, Color: "#6b7280", Align: "left"},
			},
			{
				ID: "qty-value", Type: ElementText, Name: "Qty value", X: 60, Y: 51, W: 20, H: 7, Z: 2,
				Text:  "12",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 13, Bold: true, Color: "#111827", Align: "left"},
			},
			{
				ID: "barcode-main", Type: ElementBarcode, Name: "Order barcode", X: 8, Y: 64, W: 84, H: 18, Z: 3,
				Barcode: &Barcode{Symbology: "code128", Data: "SLD-2026-000123", ShowText: true},
				Style:   Style{Color: "#000000"},
			},
			{
				ID: "qr", Type: ElementBarcode, Name: "Tracking QR", X: 58, Y: 88, W: 34, H: 34, Z: 3,
				Barcode: &Barcode{Symbology: "qr", Data: "https://sld.local/o/000123"},
				Style:   Style{Color: "#000000"},
			},
			{
				ID: "lot", Type: ElementText, Name: "Lot", X: 8, Y: 88, W: 44, H: 6, Z: 2,
				Text:  "LOT A26-001",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 9, Color: "#111827", Align: "left"},
			},
			{
				ID: "mfg", Type: ElementText, Name: "MFG date", X: 8, Y: 95, W: 44, H: 6, Z: 2,
				Text:  "MFG 2026-12-02",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 9, Color: "#111827", Align: "left"},
			},
			{
				ID: "origin", Type: ElementText, Name: "Origin", X: 8, Y: 102, W: 44, H: 6, Z: 2,
				Text:  "Made in Vietnam",
				Style: Style{FontFamily: "Noto Sans", FontSizePt: 8, Color: "#6b7280", Align: "left"},
			},
		},
	}
}
