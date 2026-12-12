// Reference print-protocol sidecar pack: converts the SLD neutral PNG payload
// to ESC/POS raster bytes and writes/sends them to the target.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

type request struct {
	ContractVersion int            `json:"contractVersion"`
	JobID           string         `json:"jobId"`
	Pack            string         `json:"pack"`
	Target          string         `json:"target"`
	Printer         map[string]any `json:"printer"`
	Config          map[string]any `json:"config"`
	ContentType     string         `json:"contentType"`
	ContentEncoding string         `json:"contentEncoding"`
	PayloadBase64   string         `json:"payloadBase64"`
	Copies          int            `json:"copies"`
}

type response struct {
	OK      bool   `json:"ok"`
	Bytes   int    `json:"bytes,omitempty"`
	Error   string `json:"error,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
}

var seen = struct {
	sync.Mutex
	jobs map[string]int
}{jobs: map[string]int{}}

func main() {
	port := env("SIDECAR_PORT", "18801")
	token := env("SIDECAR_TOKEN", "print-demo-token")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"status": "ok", "contractVersion": 2, "pack": "escpos-raster",
			"contentTypes": []string{"image/png", "image/svg+xml"},
		})
	})
	mux.HandleFunc("/print", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, 405, response{Error: "method not allowed"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			writeJSON(w, 401, response{Error: "unauthorized"})
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			writeJSON(w, 400, response{Error: err.Error()})
			return
		}
		var req request
		if err := json.Unmarshal(raw, &req); err != nil {
			writeJSON(w, 400, response{Error: "invalid JSON"})
			return
		}
		if req.ContractVersion != 2 || (req.ContentType != "image/png" && req.ContentType != "image/svg+xml") {
			writeJSON(w, 400, response{Error: "unsupported contract or content type"})
			return
		}
		seen.Lock()
		if n, ok := seen.jobs[req.JobID]; ok && req.JobID != "" {
			seen.Unlock()
			writeJSON(w, 200, response{OK: true, Bytes: n, Skipped: true})
			return
		}
		seen.Unlock()
		rawPayload, err := base64.StdEncoding.DecodeString(req.PayloadBase64)
		if err != nil {
			writeJSON(w, 400, response{Error: "invalid payload"})
			return
		}
		if req.ContentEncoding == "gzip" {
			zr, err := gzip.NewReader(bytes.NewReader(rawPayload))
			if err != nil {
				writeJSON(w, 400, response{Error: "invalid gzip payload"})
				return
			}
			rawPayload, err = io.ReadAll(io.LimitReader(zr, 32<<20))
			_ = zr.Close()
			if err != nil {
				writeJSON(w, 400, response{Error: "invalid gzip payload"})
				return
			}
		}
		var img image.Image
		if req.ContentType == "image/svg+xml" {
			dpi := 203
			if value, ok := req.Printer["dpi"].(float64); ok && value > 0 {
				dpi = int(value)
			}
			img, err = rasterizeSVG(rawPayload, dpi)
		} else {
			img, err = png.Decode(bytes.NewReader(rawPayload))
		}
		if err != nil {
			writeJSON(w, 422, response{Error: err.Error()})
			return
		}
		payload := escposRasterImage(img)
		if req.Copies < 1 {
			req.Copies = 1
		}
		if req.Copies > 1 {
			payload = bytes.Repeat(payload, req.Copies)
		}
		if err := send(req.Target, payload); err != nil {
			writeJSON(w, 502, response{Error: err.Error()})
			return
		}
		seen.Lock()
		seen.jobs[req.JobID] = len(payload)
		seen.Unlock()
		log.Printf("printed job=%s pack=%s target=%s contentType=%s encoding=%s payloadBytes=%d outputBytes=%d", req.JobID, req.Pack, req.Target, req.ContentType, req.ContentEncoding, len(rawPayload), len(payload))
		writeJSON(w, 200, response{OK: true, Bytes: len(payload)})
	})
	log.Printf("escpos sidecar listening on :%s", port)
	if err := http.ListenAndServe("0.0.0.0:"+port, mux); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func escposRaster(raw []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	return escposRasterImage(img), nil
}

func rasterizeSVG(raw []byte, dpi int) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(raw), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("parse SVG: %w", err)
	}
	if icon.ViewBox.W <= 0 || icon.ViewBox.H <= 0 {
		return nil, fmt.Errorf("SVG has no positive viewBox")
	}
	if dpi <= 0 {
		dpi = 203
	}
	pxPerMM := float64(dpi) / 25.4
	width := int(math.Max(1, math.Round(icon.ViewBox.W*pxPerMM)))
	height := int(math.Max(1, math.Round(icon.ViewBox.H*pxPerMM)))
	icon.SetTarget(0, 0, float64(width), float64(height))
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	scanner := rasterx.NewScannerGV(width, height, img, img.Bounds())
	drawer := rasterx.NewDasher(width, height, scanner)
	icon.Draw(drawer, 1.0)
	return img, nil
}

func escposRasterImage(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	bytesPerRow := (w + 7) / 8
	bits := make([]byte, bytesPerRow*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a < 0x2000 {
				continue
			}
			lum := (299*r + 587*g + 114*bl) / 1000
			if lum < 0x8000 {
				bits[y*bytesPerRow+x/8] |= 1 << uint(7-(x%8))
			}
		}
	}
	var out bytes.Buffer
	out.Write([]byte{0x1b, 0x40}) // ESC @ initialize
	out.Write([]byte{0x1d, 0x76, 0x30, 0x00, byte(bytesPerRow & 0xff), byte((bytesPerRow >> 8) & 0xff), byte(h & 0xff), byte((h >> 8) & 0xff)})
	out.Write(bits)
	out.Write([]byte{0x0a, 0x0a, 0x0a}) // feed
	out.Write([]byte{0x1d, 0x56, 0x00}) // GS V 0 full cut
	return out.Bytes()
}

func send(target string, payload []byte) error {
	target = strings.TrimSpace(target)
	switch {
	case strings.HasPrefix(target, "file:"):
		path := strings.TrimSpace(strings.TrimPrefix(target, "file:"))
		return os.WriteFile(path, payload, 0o644)
	case strings.HasPrefix(target, "usb:"):
		path := strings.TrimSpace(strings.TrimPrefix(target, "usb:"))
		return os.WriteFile(path, payload, 0o644)
	default:
		address := strings.TrimPrefix(target, "tcp://")
		if !strings.Contains(address, ":") {
			address += ":9100"
		}
		conn, err := net.DialTimeout("tcp", address, 5*time.Second)
		if err != nil {
			return err
		}
		defer conn.Close()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err = conn.Write(payload)
		return err
	}
}

func writeJSON(w http.ResponseWriter, code int, value any) {
	raw, _ := json.Marshal(value)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(raw)
}
