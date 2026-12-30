package overlay

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"testing"
)

func TestBGRA(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(1, 0, color.RGBA{R: 1, G: 2, B: 3, A: 4})
	if got, want := string(bgra(img)), "\x00\x00\x00\x00\x03\x02\x01\x04"; got != want {
		t.Errorf("got % x, want % x", got, want)
	}
}

// Opens a real window, so it needs a desktop (CI has one on Windows).
func TestWindow(t *testing.T) {
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" {
		t.Skip("no DISPLAY")
	}
	scr, err := Screen()
	if err != nil {
		t.Fatal(err)
	}
	if scr.Empty() {
		t.Fatalf("empty screen %v", scr)
	}
	r := image.Rect(100, 100, 400, 200)
	w, err := New(Options{Bounds: r})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	img := image.NewRGBA(image.Rect(0, 0, 300, 100))
	Fill(img, img.Bounds(), color.RGBA{R: 255, A: 255})
	all, err := Monitors()
	if err != nil || !all[0].Primary && len(all) > 1 || all[0].Name == "" {
		t.Errorf("monitors %+v, %v", all, err)
	}
	t.Logf("monitors: %+v", all)
	for i := range 3 {
		if i == 1 {
			w.Hide()
			checkHidden(t, w)
		}
		if err := w.Draw(img); err != nil {
			t.Fatal(err)
		}
	}
	checkPlacement(t, w, r)
	if err := w.Draw(image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Error("a picture of the wrong size was accepted")
	}
}
