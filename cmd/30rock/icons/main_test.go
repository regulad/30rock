package main

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/srwiley/rasterx"
)

// bounds is the part of img that's drawn on.
func bounds(img *image.RGBA) image.Rectangle {
	var drawn image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.RGBAAt(x, y).A != 0 {
				drawn = drawn.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return drawn
}

func TestInked(t *testing.T) {
	ink, err := inked()
	if err != nil {
		t.Fatal(err)
	}
	// Read from the path itself: the skater runs from the trailing skate's curve, whose leftmost
	// point is at x 8.05, to the head's right at x 480 (a circle of radius 56 about (424, 56)), and
	// from the head's top at y 0 to the leading skate's blade at y 512.
	if want := (box{8, 0, 472, 512}); ink != want {
		t.Errorf("inked = %+v, want %+v", ink, want)
	}
}

func TestRender(t *testing.T) {
	ink, err := inked()
	if err != nil {
		t.Fatal(err)
	}
	c := icons["following.ico"]
	for _, size := range sizes {
		img, err := render(size, c, ink)
		if err != nil {
			t.Fatal(err)
		}
		// The inked part is 472 wide by 512 high, so it spans the square's height, and leaves 20
		// 512ths of its width empty on the left and the right, the edge's pixels taking part of it.
		margin := float64(size) * 20 / 512
		want := image.Rect(int(math.Floor(margin)), 0, int(math.Ceil(float64(size)-margin)), size)
		if drawn := bounds(img); drawn != want {
			t.Errorf("%d px: drawn on %v, want %v", size, drawn, want)
		}
		var solid int
		for y := range size {
			for x := range size {
				if img.RGBAAt(x, y) == c {
					solid++
				}
			}
		}
		// The skater's strokes are thin: solid in its color, they cover 11% of the square at 16 px,
		// where the edges' pixels are the most of it, and more at larger sizes.
		if share := float64(solid) / float64(size*size); share < 0.08 || share > 0.8 {
			t.Errorf("%d px: %.0f%% of the square is the icon's color", size, share*100)
		}
		if corner := img.RGBAAt(0, 0); corner != (color.RGBA{}) {
			t.Errorf("%d px: the corner is %v, not transparent", size, corner)
		}
	}
}

func TestFramed(t *testing.T) {
	ink, err := inked()
	if err != nil {
		t.Fatal(err)
	}
	b, err := framed(appColor, ink)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`viewBox="8 0 472 512"`)) || !bytes.Contains(b, []byte(`fill="#1f6feb"`)) ||
		bytes.Contains(b, []byte("currentColor")) {
		t.Errorf("framed = %s", b)
	}
	// Drawn to fill its viewBox, as an image shows it, it fills the viewBox and falls nowhere
	// outside it, on a canvas larger than the viewBox.
	icon, err := parse(b)
	if err != nil {
		t.Fatal(err)
	}
	icon.SetTarget(0, 0, 472, 512)
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	icon.Draw(rasterx.NewDasher(600, 600, rasterx.NewScannerGV(600, 600, img, img.Bounds())), 1)
	if drawn := bounds(img); drawn != image.Rect(0, 0, 472, 512) {
		t.Errorf("drawn on %v", drawn)
	}
}
