package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
)

// pixel defines the shared 32x32 cursor icon shape and default palette.
func pixel(x, y int) color.NRGBA {
	background := color.NRGBA{0x11, 0x11, 0x13, 0xFF}
	cursor := (x >= 13 && x <= 18 && y >= 7 && y <= 24) ||
		(y >= 6 && y <= 8 && x >= 8 && x <= 23) ||
		(y >= 23 && y <= 25 && x >= 8 && x <= 23)
	if !cursor {
		return background
	}
	if y < 16 {
		return color.NRGBA{0xF7, 0x6B, 0x15, 0xFF}
	}
	return color.NRGBA{0x00, 0x90, 0xFF, 0xFF}
}

func renderPNG(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := size / 32
	if scale < 1 {
		scale = 1
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, pixel(x/scale, y/scale))
		}
	}
	return img
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}

func encodeICO32() []byte {
	const size = 32
	pixels := make([]byte, 0, size*size*4)
	// BMP pixel rows inside ICO are stored bottom-up in BGRA order.
	for y := size - 1; y >= 0; y-- {
		for x := 0; x < size; x++ {
			c := pixel(x, y)
			pixels = append(pixels, c.B, c.G, c.R, c.A)
		}
	}
	andMask := make([]byte, size*size/8)
	dibSize := 40 + len(pixels) + len(andMask)
	buf := make([]byte, 0, 6+16+dibSize)

	// ICONDIR header (6 bytes)
	buf = binary.LittleEndian.AppendUint16(buf, 0)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint16(buf, 1)

	// ICONDIRENTRY (16 bytes)
	buf = append(buf, size, size, 0, 0)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint16(buf, 32)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(dibSize))
	buf = binary.LittleEndian.AppendUint32(buf, 22)

	// BITMAPINFOHEADER (40 bytes)
	buf = binary.LittleEndian.AppendUint32(buf, 40)
	buf = binary.LittleEndian.AppendUint32(buf, size)
	buf = binary.LittleEndian.AppendUint32(buf, size*2)
	buf = binary.LittleEndian.AppendUint16(buf, 1)
	buf = binary.LittleEndian.AppendUint16(buf, 32)
	buf = binary.LittleEndian.AppendUint32(buf, 0)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(pixels)))
	buf = binary.LittleEndian.AppendUint32(buf, 0)
	buf = binary.LittleEndian.AppendUint32(buf, 0)
	buf = binary.LittleEndian.AppendUint32(buf, 0)
	buf = binary.LittleEndian.AppendUint32(buf, 0)

	buf = append(buf, pixels...)
	buf = append(buf, andMask...)
	return buf
}

func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot determine tools/genicon/main.go location")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func main() {
	root := repoRoot()
	if err := writePNG(filepath.Join(root, "internal", "desktop", "tray.png"), renderPNG(32)); err != nil {
		panic(err)
	}
	if err := writePNG(filepath.Join(root, "resources", "icon.png"), renderPNG(1024)); err != nil {
		panic(err)
	}
	icoPath := filepath.Join(root, "resources", "app.ico")
	if err := os.MkdirAll(filepath.Dir(icoPath), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(icoPath, encodeICO32(), 0o644); err != nil {
		panic(err)
	}
	fmt.Println("generated internal/desktop/tray.png, resources/icon.png, and resources/app.ico")
}
