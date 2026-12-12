// Command pdfspike measures server-side multi-page PDF generation from the
// existing label renderer. It is a benchmark/spike, not part of the core app.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"compress/gzip"

	"github.com/go-pdf/fpdf"
	"github.com/withcoresystem/sld-network/internal/export"
	"github.com/withcoresystem/sld-network/internal/label"
	"github.com/withcoresystem/sld-network/internal/render"
)

type result struct {
	Pages        int    `json:"pages"`
	DPI          int    `json:"dpi"`
	RenderMS     int64  `json:"renderMs"`
	PDFMS        int64  `json:"pdfMs"`
	TotalMS      int64  `json:"totalMs"`
	PNGBytes     int    `json:"pngBytes"`
	PDFBytes     int64  `json:"pdfBytes"`
	MaxRSSMiB    int    `json:"maxRssMiB"`
	CPUUserMS    int64  `json:"cpuUserMs"`
	CPUSystemMS  int64  `json:"cpuSystemMs"`
	GoHeapMiB    uint64 `json:"goHeapMiB"`
	SVGBytes     int    `json:"svgBytes"`
	SVGGzipBytes int    `json:"svgGzipBytes"`
	SVGMS        int64  `json:"svgMs"`
}

func main() {
	pages := flag.Int("pages", 50, "number of A4 pages")
	dpi := flag.Int("dpi", 203, "render DPI (203, 300, 600)")
	out := flag.String("out", "pdfspike.pdf", "output PDF path")
	flag.Parse()

	tpl := spikeTemplate(*dpi)
	start := time.Now()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(true)
	pdf.SetTitle("SLD PDF spike", false)
	totalPNG := 0
	totalSVG, totalSVGGzip := 0, 0
	var svgMS int64
	renderStart := time.Now()
	for i := 0; i < *pages; i++ {
		data := map[string]any{
			"page":  fmt.Sprintf("%d", i+1),
			"title": "SLD-Network A4 PDF spike",
		}
		resolved := label.ResolveDataAt(tpl, data, label.ResolveOptions{Index: i})
		res, err := render.RenderPNG(resolved, render.Options{DPI: *dpi, Transparent: false})
		if err != nil {
			panic(err)
		}
		totalPNG += len(res.PNG)
		name := fmt.Sprintf("page-%d", i+1)
		svgPageStart := time.Now()
		svgPage, err := export.SVGOutlined(resolved, nil, i)
		if err != nil {
			panic(err)
		}
		totalSVG += len(svgPage)
		totalSVGGzip += len(gzipBytes(svgPage))
		svgMS += time.Since(svgPageStart).Milliseconds()
		pdf.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(res.PNG))
		pdf.AddPage()
		pdf.ImageOptions(name, 0, 0, 210, 297, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	}
	renderMS := time.Since(renderStart).Milliseconds()
	pdfStart := time.Now()
	if err := pdf.OutputFileAndClose(*out); err != nil {
		panic(err)
	}
	pdfMS := time.Since(pdfStart).Milliseconds()
	totalMS := time.Since(start).Milliseconds()

	info, err := os.Stat(*out)
	if err != nil {
		panic(err)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	ru := getRusage()
	res := result{
		Pages: *pages, DPI: *dpi, RenderMS: renderMS, PDFMS: pdfMS, TotalMS: totalMS,
		PNGBytes: totalPNG, PDFBytes: info.Size(), MaxRSSMiB: ru.maxRSSMiB,
		CPUUserMS: ru.userMS, CPUSystemMS: ru.systemMS, GoHeapMiB: mem.HeapAlloc >> 20,
		SVGBytes: totalSVG, SVGGzipBytes: totalSVGGzip, SVGMS: svgMS,
	}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
}

func spikeTemplate(dpi int) *label.Template {
	style := label.Style{FontFamily: "Noto Sans", FontSizePt: 10, Color: "#111827"}
	headStyle := style
	headStyle.FontSizePt = 18
	headStyle.Bold = true
	headStyle.Color = "#ffffff"
	return &label.Template{
		SchemaVersion: 2, Name: "A4 PDF Spike", Version: 1,
		Size: label.Size{WidthMM: 210, HeightMM: 297}, DPI: dpi,
		Layout: &label.Layout{Media: "A4", MediaWidthMM: 210, MediaHeightMM: 297, Columns: 1, Rows: 1},
		Elements: []label.Element{
			{ID: "bg", Type: label.ElementRect, X: 0, Y: 0, W: 210, H: 297, Z: 1, Style: label.Style{Fill: "#ffffff"}},
			{ID: "header", Type: label.ElementRect, X: 12, Y: 12, W: 186, H: 24, Z: 2, Style: label.Style{Fill: "#0f172a"}},
			{ID: "title", Type: label.ElementText, X: 18, Y: 18, W: 174, H: 12, Z: 3, Text: "{{title}}", Style: headStyle},
			{ID: "page", Type: label.ElementText, X: 12, Y: 44, W: 100, H: 8, Z: 3, Text: "Page {{page}}", Style: style},
			{ID: "line1", Type: label.ElementText, X: 12, Y: 56, W: 180, H: 6, Z: 3, Text: "Đây là trang A4 nhiều dòng, dùng để đo chi phí render và đóng gói PDF.", Style: style},
			{ID: "line2", Type: label.ElementText, X: 12, Y: 64, W: 180, H: 6, Z: 3, Text: "Template hiện tại là label; spike này đo khả năng mở rộng sang document/PDF.", Style: style},
			{ID: "box1", Type: label.ElementRect, X: 12, Y: 80, W: 90, H: 40, Z: 2, Style: label.Style{Fill: "#e2e8f0"}},
			{ID: "box2", Type: label.ElementRect, X: 108, Y: 80, W: 90, H: 40, Z: 2, Style: label.Style{Fill: "#cbd5e1"}},
			{ID: "note", Type: label.ElementText, X: 12, Y: 132, W: 186, H: 8, Z: 3, Text: "Server-side PDF spike: render PNG page → embed PNG → PDF.", Style: style},
		},
	}
}

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	return buf.Bytes()
}

type rusage struct {
	maxRSSMiB int
	userMS    int64
	systemMS  int64
}

func getRusage() rusage {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return rusage{}
	}
	var out rusage
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				var kb int
				fmt.Sscanf(fields[1], "%d", &kb)
				out.maxRSSMiB = kb / 1024
			}
		}
	}
	rawRusage, err := readRusage()
	if err == nil {
		out.userMS = rawRusage.userMS
		out.systemMS = rawRusage.systemMS
	}
	return out
}
