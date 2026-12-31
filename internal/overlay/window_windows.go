package overlay

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassEx     = user32.NewProc("RegisterClassExW")
	pCreateWindowEx      = user32.NewProc("CreateWindowExW")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pPeekMessage         = user32.NewProc("PeekMessageW")
	pDispatchMessage     = user32.NewProc("DispatchMessageW")
	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	pGetMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	pSetDpiAwareness     = user32.NewProc("SetProcessDpiAwarenessContext")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
	pCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsPopup        = 0x80000000
	wsExTopmost    = 0x00000008
	wsExTransp     = 0x00000020 // mouse goes to the window below
	wsExToolWindow = 0x00000080 // no taskbar button
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000

	swpNoSize, swpNoMove, swpNoActivate = 0x1, 0x2, 0x10

	swHide           = 0
	swShowNoActivate = 4
	ulwAlpha         = 2
	wmClose          = 0x0010
	wmLButtonDown    = 0x0201
	wmRButtonDown    = 0x0204
)

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background windows.Handle
	MenuName, ClassName                *uint16
	IconSm                             windows.Handle
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	_       uint32
}

type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	Used, Imp     uint32
	Colors        [4]byte
}

type blend struct{ Op, Flags, Alpha, Format byte }

type drawReq struct {
	pix []byte // nil hides the window
	err chan error
}

type layeredWindow struct {
	bounds image.Rectangle
	draws  chan drawReq
	stop   chan struct{}
	gone   chan struct{}
	once   sync.Once
	clicks atomic.Int64
}

var (
	setup    sync.Once
	setupErr error
	byHandle sync.Map // windows.HWND -> *layeredWindow
)

var className, _ = windows.UTF16PtrFromString("EqlyticsOverlay")

func initProcess() error {
	setup.Do(func() {
		// Work in real pixels on scaled displays (missing before Windows 10 1703).
		if pSetDpiAwareness.Find() == nil {
			pSetDpiAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
		}
		inst, _, _ := pGetModuleHandle.Call(0)
		wc := wndClassEx{WndProc: windows.NewCallback(wndProc), Instance: windows.Handle(inst), ClassName: className}
		wc.Size = uint32(unsafe.Sizeof(wc))
		if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			setupErr = fmt.Errorf("RegisterClassEx: %w", err)
		}
	})
	return setupErr
}

func wndProc(h windows.HWND, m uint32, wp, lp uintptr) uintptr {
	if m == wmLButtonDown || m == wmRButtonDown {
		if w, ok := byHandle.Load(h); ok {
			w.(*layeredWindow).clicks.Add(1)
		}
	}
	if m == wmClose {
		// Whoever closes the program may find the overlay instead of the main
		// window. By default Windows would remove it, for good.
		return 0
	}
	r, _, _ := pDefWindowProc.Call(uintptr(h), uintptr(m), wp, lp)
	return r
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work struct{ Left, Top, Right, Bottom int32 }
	Flags         uint32
	Device        [32]uint16
}

// found collects the monitors while Windows lists them; the callback can be
// made only once, because Go never frees callbacks.
var (
	foundMu   sync.Mutex
	found     []Monitor
	onMonitor = windows.NewCallback(func(h, _, _, _ uintptr) uintptr {
		mi := monitorInfo{}
		mi.Size = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := pGetMonitorInfo.Call(h, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			r := mi.Monitor
			found = append(found, Monitor{
				Name:    strings.TrimPrefix(windows.UTF16ToString(mi.Device[:]), `\\.\`),
				Bounds:  image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)),
				Primary: mi.Flags&1 != 0,
			})
		}
		return 1
	})
)

// Monitors lists the screens, the main one first.
func Monitors() ([]Monitor, error) {
	if err := initProcess(); err != nil {
		return nil, err
	}
	foundMu.Lock()
	defer foundMu.Unlock()
	found = nil
	pEnumDisplayMonitors.Call(0, 0, onMonitor, 0)
	if len(found) == 0 {
		return nil, errors.New("no monitor found")
	}
	return mainFirst(found), nil
}

// New opens an overlay window.
func New(opt Options) (Window, error) {
	if err := initProcess(); err != nil {
		return nil, err
	}
	w := &layeredWindow{bounds: opt.Bounds, draws: make(chan drawReq), stop: make(chan struct{}), gone: make(chan struct{})}
	ready := make(chan error, 1)
	go w.loop(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return w, nil
}

// loop owns the window: Windows ties a window to the thread that made it.
func (w *layeredWindow) loop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.gone)
	inst, _, _ := pGetModuleHandle.Call(0)
	b := w.bounds
	h, _, err := pCreateWindowEx.Call(wsExTopmost|wsExTransp|wsExToolWindow|wsExLayered|wsExNoActivate,
		uintptr(unsafe.Pointer(className)), 0, wsPopup,
		uintptr(b.Min.X), uintptr(b.Min.Y), uintptr(b.Dx()), uintptr(b.Dy()), 0, 0, inst, 0)
	if h == 0 {
		ready <- fmt.Errorf("CreateWindowEx: %w", err)
		return
	}
	byHandle.Store(windows.HWND(h), w)
	defer func() {
		byHandle.Delete(windows.HWND(h))
		pDestroyWindow.Call(h)
	}()
	ready <- nil
	shown := false

	pump := time.NewTicker(10 * time.Millisecond)
	defer pump.Stop()
	raise := time.NewTicker(time.Second)
	defer raise.Stop()
	for {
		select {
		case <-w.stop:
			return
		case r := <-w.draws:
			if r.pix == nil {
				pShowWindow.Call(h, swHide)
				shown = false
				r.err <- nil
				continue
			}
			err := w.update(h, r.pix)
			if err == nil && !shown {
				pShowWindow.Call(h, swShowNoActivate)
				toTop(h)
				shown = true
			}
			r.err <- err
		case <-raise.C:
			if shown {
				toTop(h)
			}
		case <-pump.C:
			var m msg
			for {
				got, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
				if got == 0 {
					break
				}
				pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
			}
		}
	}
}

func toTop(h uintptr) {
	pSetWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate) // HWND_TOPMOST
}

func (w *layeredWindow) update(h uintptr, pix []byte) error {
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	size := point{int32(w.bounds.Dx()), int32(w.bounds.Dy())}
	bi := bitmapInfo{Size: 40, Width: size.X, Height: -size.Y, Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, err := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return fmt.Errorf("CreateDIBSection: %w", err)
	}
	defer pDeleteObject.Call(bmp)
	copy(unsafe.Slice((*byte)(bits), len(pix)), pix)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)
	pos, src := point{int32(w.bounds.Min.X), int32(w.bounds.Min.Y)}, point{}
	bl := blend{Alpha: 255, Format: 1} // per-pixel alpha
	ok, _, err := pUpdateLayeredWindow.Call(h, screen, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)),
		mem, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bl)), ulwAlpha)
	if ok == 0 {
		return fmt.Errorf("UpdateLayeredWindow: %w", err)
	}
	return nil
}

func (w *layeredWindow) Draw(img *image.RGBA) error {
	if img.Bounds().Size() != w.bounds.Size() {
		return errors.New("overlay: picture and window differ in size")
	}
	return w.request(bgra(img))
}

func (w *layeredWindow) Hide() { _ = w.request(nil) }

func (w *layeredWindow) request(pix []byte) error {
	r := drawReq{pix, make(chan error, 1)}
	select {
	case w.draws <- r:
		return <-r.err
	case <-w.gone:
		return errors.New("overlay: window is closed")
	}
}

func (w *layeredWindow) Clicks() int { return int(w.clicks.Load()) }

func (w *layeredWindow) Close() {
	w.once.Do(func() { close(w.stop) })
	<-w.gone
}
