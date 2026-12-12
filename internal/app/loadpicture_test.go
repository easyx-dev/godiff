package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

// TestLoadPictureAnimatedGIF checks that a GIF loads as a video of its
// frames, not as a still bitmap.
func TestLoadPictureAnimatedGIF(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	frames := []*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, 2, 3), pal),
		image.NewPaletted(image.Rect(0, 0, 2, 3), pal),
	}
	for _, f := range frames {
		for i := range f.Pix {
			f.Pix[i] = uint8(i % len(pal))
		}
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{
		Image: frames,
		Delay: []int{1, 1},
		Config: image.Config{
			Width: 2, Height: 3, ColorModel: pal,
		},
	}); err != nil {
		t.Fatal(err)
	}

	bmp, video, w, h := loadPicture(buf.Bytes(), "animation.gif")
	if video == nil {
		t.Fatal("a GIF did not load as a video")
	}
	defer video.Close()
	if bmp != nil {
		t.Error("a GIF also loaded as a bitmap")
	}
	if w != 2 || h != 3 {
		t.Errorf("size %d × %d, want 2 × 3", w, h)
	}
	if !video.Loop() {
		t.Error("the video does not loop")
	}
}

// TestLoadPictureScaled checks that a picture wider than the viewer
// decodes is scaled to maxImageSide.
func TestLoadPictureScaled(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, maxImageSide+16, 2))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	bmp, video, w, _ := loadPicture(buf.Bytes(), "wide.png")
	if bmp == nil {
		t.Fatal("a wide PNG did not load as a bitmap")
	}
	if video != nil {
		video.Close()
		t.Error("a still PNG loaded as a video")
	}
	if w != maxImageSide {
		t.Errorf("width %d, want %d", w, maxImageSide)
	}
}

// TestLoadPictureStill checks that a still picture loads as a bitmap.
func TestLoadPictureStill(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 6))); err != nil {
		t.Fatal(err)
	}

	bmp, video, w, h := loadPicture(buf.Bytes(), "picture.png")
	if bmp == nil {
		t.Fatal("a PNG did not load as a bitmap")
	}
	if video != nil {
		video.Close()
		t.Error("a still PNG loaded as a video")
	}
	if w != 4 || h != 6 {
		t.Errorf("size %d × %d, want 4 × 6", w, h)
	}
}
