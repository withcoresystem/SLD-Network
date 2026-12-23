package print

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// This file adds full-page raster encoders for SATO SBPL, Datamax/Honeywell
// DPL and Intermec/Honeywell IPL. They render the same 1bpp page bitmap as the
// ZPL/TSPL raster paths, so every font, image, table and barcode matches the
// PWA preview exactly. Native element encoders can be layered on later behind
// the same Profile API; these raster paths are always available as fallback.

// encodeSBPLPage sends the page as one or more SATO graphic tiles using the
// ESC G command (H=hex, width in bytes, height in 8-dot blocks).
func encodeSBPLPage(widthMM, heightMM float64, w, h, bpr int, bits []byte, profile Profile, copies int) []byte {
	_ = widthMM
	_ = heightMM
	// CL4NX/CL6NX limits: 203 dpi 104 x 400, 305 dpi 156 x 600, 609 dpi 312 x 999.
	maxWidthBytes := 104
	maxHeightBlocks := 400
	switch {
	case profile.DPI >= 600:
		maxWidthBytes = 312
		maxHeightBlocks = 999
	case profile.DPI >= 300:
		maxWidthBytes = 156
		maxHeightBlocks = 600
	}
	heightBlocks := (h + 7) / 8
	var b strings.Builder
	b.WriteString("\x1bA")
	for xByte := 0; xByte < bpr; xByte += maxWidthBytes {
		tileBpr := min(maxWidthBytes, bpr-xByte)
		for yBlock := 0; yBlock < heightBlocks; yBlock += maxHeightBlocks {
			tileBlocks := min(maxHeightBlocks, heightBlocks-yBlock)
			tileDots := tileBlocks * 8
			fmt.Fprintf(&b, "\x1bH%04d\x1bV%04d", xByte*8, yBlock*8)
			fmt.Fprintf(&b, "\x1bGH%03d%03d", tileBpr, tileBlocks)
			for row := 0; row < tileDots; row++ {
				absY := yBlock*8 + row
				for col := 0; col < tileBpr; col++ {
					var v byte
					if absY < h {
						v = bits[absY*bpr+xByte+col]
					}
					const hexDigits = "0123456789ABCDEF"
					b.WriteByte(hexDigits[v>>4])
					b.WriteByte(hexDigits[v&0x0f])
				}
			}
		}
	}
	if copies > 1 {
		fmt.Fprintf(&b, "\x1bQ%d", copies)
	}
	b.WriteString("\x1bZ")
	return []byte(b.String())
}

// encodeDPLPage downloads a 1bpp-equivalent 8-bit grayscale BMP (black/white
// palette) in ASCII hex to module D and prints it with a single DPL image
// record. ASCII hex BMP is accepted by DPL printers and online DPL viewers,
// and avoids binary control bytes in spooled job files.
func encodeDPLPage(widthMM, heightMM float64, w, h, bpr int, bits []byte, profile Profile, copies int) []byte {
	_ = widthMM
	_ = heightMM
	const imageName = "SLDIMG"
	bmp := encodeBMP8(w, h, bpr, bits, profile.DPI)
	var b bytes.Buffer
	b.WriteByte(0x01) // SOH: disable immediate command parsing for image data
	b.WriteByte('D')
	b.WriteByte(0x02)
	b.WriteString("IDAB")
	b.WriteString(imageName)
	b.WriteByte('\r')
	hexDigits := []byte("0123456789ABCDEF")
	encoded := make([]byte, len(bmp)*2)
	for i, v := range bmp {
		encoded[i*2] = hexDigits[v>>4]
		encoded[i*2+1] = hexDigits[v&0x0f]
	}
	b.Write(encoded)
	b.WriteByte('\r')
	b.WriteByte(0x02)
	b.WriteString("L\r")
	b.WriteString("m\r")
	fmt.Fprintf(&b, "D%02d\r", clamp(profile.Darkness, 0, 30))
	fmt.Fprintf(&b, "Q%04d\r", copies)
	fmt.Fprintf(&b, "1Y1100000000000%s\r", imageName)
	b.WriteString("E\r")
	// Remove the temporary image from module D.
	b.WriteByte(0x02)
	b.WriteString("xDG")
	b.WriteString(imageName)
	b.WriteByte('\r')
	b.WriteByte(0x02)
	b.WriteString("zD")
	return b.Bytes()
}

// encodeBMP8 creates an uncompressed 8-bit grayscale Windows BMP with a
// 256-entry grayscale palette. Bitmap rows are written bottom-up as required
// by BMP and padded to a 4-byte boundary.
func encodeBMP8(w, h, bpr int, bits []byte, dpi int) []byte {
	if dpi <= 0 {
		dpi = 203
	}
	stride := (w + 3) &^ 3
	pixelOffset := 14 + 40 + 256*4
	size := pixelOffset + stride*h
	bmp := make([]byte, size)
	copy(bmp[0:2], "BM")
	binary.LittleEndian.PutUint32(bmp[2:], uint32(size))
	binary.LittleEndian.PutUint32(bmp[10:], uint32(pixelOffset))
	// BITMAPINFOHEADER
	binary.LittleEndian.PutUint32(bmp[14:], 40)
	binary.LittleEndian.PutUint32(bmp[18:], uint32(w))
	binary.LittleEndian.PutUint32(bmp[22:], uint32(h))
	binary.LittleEndian.PutUint16(bmp[26:], 1)
	binary.LittleEndian.PutUint16(bmp[28:], 8)
	binary.LittleEndian.PutUint32(bmp[30:], 0) // BI_RGB
	binary.LittleEndian.PutUint32(bmp[34:], uint32(stride*h))
	ppm := int(float64(dpi) / 0.0254)
	binary.LittleEndian.PutUint32(bmp[38:], uint32(ppm))
	binary.LittleEndian.PutUint32(bmp[42:], uint32(ppm))
	binary.LittleEndian.PutUint32(bmp[46:], 256)
	binary.LittleEndian.PutUint32(bmp[50:], 0)
	for i := 0; i < 256; i++ {
		pos := 54 + i*4
		bmp[pos] = byte(i)
		bmp[pos+1] = byte(i)
		bmp[pos+2] = byte(i)
		bmp[pos+3] = 0
	}
	for y := 0; y < h; y++ {
		dstRow := pixelOffset + (h-1-y)*stride
		for x := 0; x < w; x++ {
			if bitAt(bits, bpr, x, y) {
				bmp[dstRow+x] = 0
			} else {
				bmp[dstRow+x] = 255
			}
		}
	}
	return bmp
}

// encodeIPLPage prints a full-page bitmap with Intermec IPL Program-mode
// graphics. The page is split into 799x799-dot UDC tiles (G1..Gn + u columns),
// placed with graphic fields (U1..Un;c<udc>;h1;w1), and printed with ETB.
// Advanced-mode UDC bytes carry 6 vertical dots per printable byte (0x40|bits,
// top dot = bit0), matching the IPL Graphic or UDC, Define command.
func encodeIPLPage(widthMM, heightMM float64, w, h, bpr int, bits []byte, profile Profile, copies int) ([]byte, error) {
	_ = widthMM
	_ = heightMM
	_ = profile
	const maxSide = 799
	type tile struct {
		num    int
		x0, y0 int
		tw, th int
	}
	var tiles []tile
	// Balance tile sizes instead of leaving tiny edge strips (e.g. 799+1).
	cols := (w + maxSide - 1) / maxSide
	rows := (h + maxSide - 1) / maxSide
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	tileW := (w + cols - 1) / cols
	tileH := (h + rows - 1) / rows
	for y0 := 0; y0 < h; y0 += tileH {
		th := min(tileH, h-y0)
		for x0 := 0; x0 < w; x0 += tileW {
			tw := min(tileW, w-x0)
			num := len(tiles) + 1
			if num > 99 {
				return nil, fmt.Errorf("IPL page requires more than 99 graphics tiles (%dx%d dots)", w, h)
			}
			tiles = append(tiles, tile{num: num, x0: x0, y0: y0, tw: tw, th: th})
		}
	}
	var b bytes.Buffer
	frame := func(text string) {
		b.WriteByte(0x02)
		b.WriteString(text)
		b.WriteByte(0x03)
	}
	frame("\x1bC")
	frame("\x1bP")
	for _, t := range tiles {
		fmt.Fprintf(&b, "\x02G%d;x%d;y%d\x03", t.num, t.tw, t.th)
		col := make([]byte, (t.th+5)/6)
		for x := 0; x < t.tw; x++ {
			for group := range col {
				v := byte(0x40)
				for bit := 0; bit < 6; bit++ {
					y := group*6 + bit
					if y < t.th && bitAt(bits, bpr, t.x0+x, t.y0+y) {
						v |= 1 << uint(bit)
					}
				}
				col[group] = v
			}
			fmt.Fprintf(&b, "\x02u%d,", x)
			b.Write(col)
			b.WriteByte(0x03)
		}
	}
	frame("R")
	frame("\x1bC")
	frame("\x1bP")
	frame("E1;F1;")
	for i, t := range tiles {
		fmt.Fprintf(&b, "\x02U%d;o%d,%d;c%d;h1;w1;\x03", i+1, t.x0, t.y0, t.num)
	}
	frame("R")
	frame("\x1bE1")
	for i := 0; i < copies; i++ {
		b.Write([]byte{0x02, 0x17, 0x03})
	}
	return b.Bytes(), nil
}

func bitAt(bits []byte, bpr, x, y int) bool {
	if y < 0 || x < 0 {
		return false
	}
	return bits[y*bpr+x/8]&(1<<uint(7-x%8)) != 0
}
