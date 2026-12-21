package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// The cursor shape and palette of the existing desktop/assets/app.ico.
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

func render(size int) *image.NRGBA {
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

func write(path string, img image.Image) error {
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

func main() {
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if err := write(filepath.Join(root, "internal", "desktop", "tray.png"), render(32)); err != nil {
		panic(err)
	}
	if err := write(filepath.Join(root, "resources", "icon.png"), render(1024)); err != nil {
		panic(err)
	}
	fmt.Println("generated internal/desktop/tray.png and resources/icon.png")
}
