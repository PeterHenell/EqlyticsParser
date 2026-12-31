package overlay

import (
	"image"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// checkPlacement asks Windows whether the overlay is visible where it was
// put, on top, see-through for the mouse and without focus.
func checkPlacement(t *testing.T, w Window, r image.Rectangle) {
	t.Helper()
	time.Sleep(200 * time.Millisecond)
	h := handle(w)
	user32.NewProc("SendMessageW").Call(h, wmClose, 0, 0)
	if v, _, _ := user32.NewProc("IsWindowVisible").Call(h); v == 0 {
		t.Error("window is not visible, or closed when asked to")
	}
	var got struct{ L, T, R, B int32 }
	user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&got)))
	if image.Rect(int(got.L), int(got.T), int(got.R), int(got.B)) != r {
		t.Errorf("window is at %v, want %v", got, r)
	}
	const exStyle = ^uintptr(19) // GWL_EXSTYLE (-20)
	style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(h, exStyle)
	if want := uintptr(wsExTopmost | wsExTransp | wsExNoActivate | wsExLayered); style&want != want {
		t.Errorf("extended style %#x lacks some of %#x", style, want)
	}
	if f, _, _ := user32.NewProc("GetForegroundWindow").Call(); f == h {
		t.Error("the overlay took the focus")
	}
	// A POINT is passed by value: two int32 in one register.
	center := uintptr(uint32((r.Min.X+r.Max.X)/2)) | uintptr(uint32((r.Min.Y+r.Max.Y)/2))<<32
	if at, _, _ := user32.NewProc("WindowFromPoint").Call(center); at == h {
		t.Error("the mouse would hit the overlay")
	}
	dc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, dc)
	px, _, _ := gdi32.NewProc("GetPixel").Call(dc, uintptr((r.Min.X+r.Max.X)/2), uintptr((r.Min.Y+r.Max.Y)/2))
	t.Logf("pixel at the overlay's center: %#06x (red is 0x0000ff)", px)
}

func handle(w Window) (h uintptr) {
	byHandle.Range(func(k, v any) bool {
		if v == w {
			h = uintptr(k.(windows.HWND))
		}
		return true
	})
	return h
}

func checkHidden(t *testing.T, w Window) {
	t.Helper()
	if v, _, _ := user32.NewProc("IsWindowVisible").Call(handle(w)); v != 0 {
		t.Error("the hidden window is visible")
	}
}
