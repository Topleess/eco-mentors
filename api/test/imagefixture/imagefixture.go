// Package imagefixture builds profile-picture payloads for tests: an ordinary
// photo, and the decompression bomb the photo endpoints must refuse. It is
// shared because the bomb has to be asserted on at three layers (imageclass,
// s3storage and the services) and generating it in-process — rather than
// checking a multi-megabyte fixture into the repo — is the whole point.
package imagefixture

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// BombPNG returns a valid 1-bit grayscale PNG of the declared size whose
// scanlines are all zero. It deflates to a few kilobytes while a full decode
// has to allocate width*height pixels — 10000x10000 is ~12 KiB on the wire and
// ~95 MiB decoded, an ~8,200x amplification.
func BombPNG(tb testing.TB, width, height int) []byte {
	tb.Helper()
	// bit depth 1, grayscale: one bit per pixel on the wire.
	return bombPNG(tb, width, height, 1, 0)
}

// RGBABombPNG is BombPNG declared as 8-bit RGBA: every pixel costs 4 bytes once
// decoded, 4x the grayscale bomb at the same geometry. This is the ordinary
// worst case the pixel bound is sized against.
func RGBABombPNG(tb testing.TB, width, height int) []byte {
	tb.Helper()
	return bombPNG(tb, width, height, 8, 6)
}

// RGBA64BombPNG is BombPNG declared as 16-bit RGBA — the most expensive shape an
// upload can ask for. image/png decodes it into an image.NRGBA64, so a pixel
// costs 8 bytes, double RGBABombPNG at the same geometry, and nothing about the
// file looks unusual to a magic-byte or geometry check.
func RGBA64BombPNG(tb testing.TB, width, height int) []byte {
	tb.Helper()
	return bombPNG(tb, width, height, 16, 6)
}

func bombPNG(tb testing.TB, width, height, bitDepth, colourType int) []byte {
	tb.Helper()
	// PNG dimensions are positive 31-bit integers. Check before any row-size
	// arithmetic as well as before conversion, including on 32-bit hosts.
	if width <= 0 || height <= 0 || uint64(width) > 0x7fffffff || uint64(height) > 0x7fffffff || width > (int(^uint(0)>>1)-1)/8 {
		tb.Fatalf("invalid PNG dimensions: %d x %d", width, height)
	}
	rowBytes := 1 + (width+7)/8
	if colourType == 6 {
		rowBytes = 1 + width*4*(bitDepth/8)
	}

	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")

	header := make([]byte, 0, 13)
	header = binary.BigEndian.AppendUint32(header, uint32(width))
	header = binary.BigEndian.AppendUint32(header, uint32(height))
	// deflate, adaptive filtering, no interlace.
	header = append(header, byte(bitDepth), byte(colourType), 0, 0, 0)
	writeChunk(tb, &out, "IHDR", header)

	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	row := make([]byte, rowBytes) // filter byte + the scanline itself
	for y := 0; y < height; y++ {
		if _, err := zw.Write(row); err != nil {
			tb.Fatalf("deflate row %d: %v", y, err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatalf("close deflate stream: %v", err)
	}
	writeChunk(tb, &out, "IDAT", idat.Bytes())
	writeChunk(tb, &out, "IEND", nil)

	return out.Bytes()
}

// PhotoPNG returns an ordinary near-white PNG of the given size — a legitimate
// upload, which must keep working.
func PhotoPNG(tb testing.TB, width, height int) []byte {
	tb.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	light := color.RGBA{R: 250, G: 250, B: 250, A: 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, light)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		tb.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func writeChunk(tb testing.TB, out *bytes.Buffer, chunkType string, data []byte) {
	tb.Helper()
	if uint64(len(data)) > 0x7fffffff {
		tb.Fatalf("PNG chunk too large: %d", len(data))
	}
	if err := binary.Write(out, binary.BigEndian, uint32(len(data))); err != nil {
		tb.Fatalf("write chunk length: %v", err)
	}
	crc := crc32.NewIEEE()
	for _, part := range [][]byte{[]byte(chunkType), data} {
		out.Write(part)
		if _, err := crc.Write(part); err != nil {
			tb.Fatalf("write chunk crc: %v", err)
		}
	}
	if err := binary.Write(out, binary.BigEndian, crc.Sum32()); err != nil {
		tb.Fatalf("write chunk crc: %v", err)
	}
}
