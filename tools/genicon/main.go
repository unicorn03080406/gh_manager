// genicon renders build/icon.svg into every icon format the builds need:
//
//	build/appicon.png       1024px, macOS grid (used by `wails build` too)
//	build/icon-full.png     1024px, margin cropped (Windows, Linux)
//	build/ghm.ico           Windows (16..256, PNG-compressed entries)
//	build/ghm.icns          macOS .app bundle
//	build/linux/ghm-<n>.png Linux hicolor sizes
//	internal/assets/icon.png  embedded for the Linux window icon
//
// Run from the repo root: go run ./tools/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/draw"
)

func main() {
	src, err := os.ReadFile("build/icon.svg")
	if err != nil {
		log.Fatal(err)
	}
	// Windows and Linux icons use the whole canvas: crop the macOS margin.
	full := regexp.MustCompile(`viewBox="[^"]*"`).ReplaceAll(src, []byte(`viewBox="92 92 840 840"`))

	mac := render(src, 1024)
	win := render(full, 1024)
	writePNG("build/appicon.png", mac)
	writePNG("build/icon-full.png", win)
	writePNG("internal/assets/icon.png", scale(win, 256))
	for _, n := range []int{16, 32, 48, 64, 128, 256, 512} {
		writePNG(filepath.Join("build/linux", "ghm-"+itoa(n)+".png"), scale(win, n))
	}
	writeICO("build/ghm.ico", win, []int{16, 20, 24, 32, 40, 48, 64, 128, 256})
	writeICNS("build/ghm.icns", mac)
	log.Println("icons written")
}

func render(svg []byte, size int) *image.RGBA {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(svg))
	if err != nil {
		log.Fatal(err)
	}
	// Render at 2x and downsample for clean edges.
	big := size * 2
	icon.SetTarget(0, 0, float64(big), float64(big))
	img := image.NewRGBA(image.Rect(0, 0, big, big))
	icon.Draw(rasterx.NewDasher(big, big, rasterx.NewScannerGV(big, big, img, img.Bounds())), 1)
	return scale(img, size)
}

func scale(src image.Image, n int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

func writePNG(path string, img image.Image) {
	write(path, pngBytes(img))
}

func write(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Fatal(err)
	}
}

// writeICO stores each size as an embedded PNG (supported since Vista).
func writeICO(path string, src image.Image, sizes []int) {
	var imgs [][]byte
	for _, n := range sizes {
		imgs = append(imgs, pngBytes(scale(src, n)))
	}
	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, [3]uint16{0, 1, uint16(len(sizes))})
	off := 6 + 16*len(sizes)
	for i, n := range sizes {
		dim := byte(n)
		if n >= 256 {
			dim = 0
		}
		b.Write([]byte{dim, dim, 0, 0})
		binary.Write(&b, le, [2]uint16{1, 32})
		binary.Write(&b, le, [2]uint32{uint32(len(imgs[i])), uint32(off)})
		off += len(imgs[i])
	}
	for _, d := range imgs {
		b.Write(d)
	}
	write(path, b.Bytes())
}

// writeICNS uses PNG entries: ic07 128, ic08 256, ic09 512, ic10 1024,
// ic11 32 (16@2x), ic12 64 (32@2x), ic13 256 (128@2x), ic14 512 (256@2x).
func writeICNS(path string, src image.Image) {
	types := []struct {
		t string
		n int
	}{{"ic11", 32}, {"ic12", 64}, {"ic07", 128}, {"ic08", 256}, {"ic13", 256}, {"ic09", 512}, {"ic14", 512}, {"ic10", 1024}}
	var body bytes.Buffer
	for _, e := range types {
		d := pngBytes(scale(src, e.n))
		body.WriteString(e.t)
		binary.Write(&body, binary.BigEndian, uint32(len(d)+8))
		body.Write(d)
	}
	var b bytes.Buffer
	b.WriteString("icns")
	binary.Write(&b, binary.BigEndian, uint32(body.Len()+8))
	b.Write(body.Bytes())
	write(path, b.Bytes())
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}
