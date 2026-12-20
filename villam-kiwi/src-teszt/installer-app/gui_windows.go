//go:build windows

package main

// Modern one-window VANTA installer GUI, raw Win32 + GDI painting.
// Black window, big white V logo, white progress bar, Hungarian status
// texts, no wizard. Chrome-installer style, but VANTA.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	winW, winH = 760, 520

	wmDestroy    = 0x0002
	wmPaint      = 0x000F
	wmClose      = 0x0010
	wmMouseMove  = 0x0200
	wmLButtonDn  = 0x0201
	wmLButtonUp  = 0x0202
	wmAppProg    = 0x8001
	wmAppDone    = 0x8002
	wmAppError   = 0x8003
	wmAppRunning = 0x8004

	wsPopup      = 0x80000000
	wsVisible    = 0x10000000
	wsClipChild  = 0x02000000
	csDblClks    = 0x0008
	idcArrow     = 32512
	idcHand      = 32649
	htCaption    = 2
	wmNCLButtonD = 0x00A1
)

type app struct {
	// mu guards model: the install goroutine updates it through the
	// state machine, the window thread paints a consistent snapshot.
	// State, percent, status and error text therefore always agree:
	// buttons can never show with a missing status, and retry hides
	// the buttons in the same snapshot that restores the status.
	mu        sync.Mutex
	hwnd      uintptr
	p         paths
	uninstall bool
	model     uiModel
	hover     int // button index or -1
	logoDC    uintptr
	logoBmp   uintptr
	logoSize  int
}

func (a *app) snapshot() uiModel {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.model
}

var theApp *app

type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// buttons returns visible buttons: label + rect + action id.
type button struct {
	label   string
	r       rect
	id      string
	primary bool
}

func (a *app) buttons() []button {
	defs := a.snapshot().buttons() // nil while working: no buttons
	if len(defs) == 0 {
		return nil
	}
	total := 0
	for _, d := range defs {
		total += d.Width + 14
	}
	total -= 14
	x := (winW - total) / 2
	out := make([]button, 0, len(defs))
	for _, d := range defs {
		out = append(out, button{label: d.Label, r: rect{x, 438, d.Width, 46}, id: d.ID, primary: d.Primary})
		x += d.Width + 14
	}
	return out
}

func closeRect() rect { return rect{winW - 52, 14, 38, 38} }

// ---------- GDI helpers ----------

func rgb(r, g, b byte) uintptr { return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16) }

func fillRect(dc uintptr, r rect, color uintptr) {
	brush, _, _ := proc(gdi32, "CreateSolidBrush").Call(color)
	type winRect struct{ l, t, r, b int32 }
	wr := winRect{int32(r.x), int32(r.y), int32(r.x + r.w), int32(r.y + r.h)}
	proc(user32, "FillRect").Call(dc, uintptr(unsafe.Pointer(&wr)), brush)
	proc(gdi32, "DeleteObject").Call(brush)
}

func roundRect(dc uintptr, r rect, radius int, fill, border uintptr) {
	brush, _, _ := proc(gdi32, "CreateSolidBrush").Call(fill)
	pen, _, _ := proc(gdi32, "CreatePen").Call(0, 1, border)
	oldBrush, _, _ := proc(gdi32, "SelectObject").Call(dc, brush)
	oldPen, _, _ := proc(gdi32, "SelectObject").Call(dc, pen)
	proc(gdi32, "RoundRect").Call(dc, uintptr(r.x), uintptr(r.y),
		uintptr(r.x+r.w), uintptr(r.y+r.h), uintptr(radius), uintptr(radius))
	proc(gdi32, "SelectObject").Call(dc, oldBrush)
	proc(gdi32, "SelectObject").Call(dc, oldPen)
	proc(gdi32, "DeleteObject").Call(brush)
	proc(gdi32, "DeleteObject").Call(pen)
}

func font(size int, bold bool) uintptr {
	weight := 400
	if bold {
		weight = 700
	}
	f, _, _ := proc(gdi32, "CreateFontW").Call(
		uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	return f
}

func drawText(dc uintptr, text string, r rect, size int, bold bool, color uintptr, center bool) {
	f := font(size, bold)
	old, _, _ := proc(gdi32, "SelectObject").Call(dc, f)
	proc(gdi32, "SetBkMode").Call(dc, 1) // TRANSPARENT
	proc(gdi32, "SetTextColor").Call(dc, color)
	type winRect struct{ l, t, r, b int32 }
	wr := winRect{int32(r.x), int32(r.y), int32(r.x + r.w), int32(r.y + r.h)}
	flags := uintptr(0x0010 | 0x0004) // DT_WORDBREAK | DT_VCENTER? keep simple below
	if center {
		flags = 0x0001 | 0x0010 // DT_CENTER | DT_WORDBREAK
	} else {
		flags = 0x0010
	}
	proc(user32, "DrawTextW").Call(dc, uintptr(unsafe.Pointer(utf16(text))),
		uintptr(len([]rune(text))), uintptr(unsafe.Pointer(&wr)), flags)
	proc(gdi32, "SelectObject").Call(dc, old)
	proc(gdi32, "DeleteObject").Call(f)
}

// drawTextLine paints one pre-wrapped line, centered, single-line
// with DT_NOPREFIX. Used for the status/error message: a long
// word-wrapped block can overflow its rect and paint nothing at all
// (Ismét+Bezárás with no message at 78%), single lines cannot.
func drawTextLine(dc uintptr, text string, y int, size int, bold bool, color uintptr) {
	f := font(size, bold)
	old, _, _ := proc(gdi32, "SelectObject").Call(dc, f)
	proc(gdi32, "SetBkMode").Call(dc, 1)
	proc(gdi32, "SetTextColor").Call(dc, color)
	type winRect struct{ l, t, r, b int32 }
	wr := winRect{70, int32(y), winW - 70, int32(y + 26)}
	const dtCenterSingleNoPrefix = 0x0001 | 0x0020 | 0x0800
	proc(user32, "DrawTextW").Call(dc, uintptr(unsafe.Pointer(utf16(text))),
		uintptr(len([]rune(text))), uintptr(unsafe.Pointer(&wr)),
		uintptr(dtCenterSingleNoPrefix))
	proc(gdi32, "SelectObject").Call(dc, old)
	proc(gdi32, "DeleteObject").Call(f)
}

// makeLogoDC decodes the embedded PNG into a 32bpp DIB for AlphaBlend.
func (a *app) makeLogoDC() {
	img, err := decodeLogo(logoPNG)
	if err != nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	a.logoSize = w
	type bitmapInfoHeader struct {
		size          uint32
		width, height int32
		planes, bpp   uint16
		compression   uint32
		sizeImage     uint32
		xPels, yPels  int32
		clrUsed       uint32
		clrImportant  uint32
	}
	bi := bitmapInfoHeader{size: 40, width: int32(w), height: -int32(h), planes: 1, bpp: 32}
	var bits unsafe.Pointer
	dc, _, _ := proc(user32, "GetDC").Call(0)
	bmp, _, _ := proc(gdi32, "CreateDIBSection").Call(dc,
		uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	proc(user32, "ReleaseDC").Call(0, dc)
	if bmp == 0 || bits == nil {
		return
	}
	px := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, al := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*w + x) * 4
			// premultiplied BGRA for AlphaBlend
			px[i+0] = byte(bl >> 8)
			px[i+1] = byte(g >> 8)
			px[i+2] = byte(r >> 8)
			px[i+3] = byte(al >> 8)
		}
	}
	memDC, _, _ := proc(gdi32, "CreateCompatibleDC").Call(0)
	proc(gdi32, "SelectObject").Call(memDC, bmp)
	a.logoDC, a.logoBmp = memDC, bmp
}

func (a *app) paint(dc uintptr) {
	m := a.snapshot()
	percent := m.Percent
	black := rgb(5, 5, 6)
	white := rgb(255, 255, 255)
	gray := rgb(168, 168, 175)
	darkGray := rgb(38, 38, 42)
	fillRect(dc, rect{0, 0, winW, winH}, black)
	// subtle border
	roundRect(dc, rect{1, 1, winW - 2, winH - 2}, 18, black, darkGray)

	// close X (dimmed/disabled while installing)
	cr := closeRect()
	xColor := gray
	if m.State == uiWorking {
		xColor = rgb(64, 64, 70)
	}
	drawText(dc, "✕", cr, 17, false, xColor, true)

	// logo (fallback: big white V, never an empty space)
	if a.logoDC == 0 {
		drawText(dc, "V", rect{0, 44, winW, 132}, 110, true, white, true)
	}
	if a.logoDC != 0 {
		size := 132
		type blendFunc struct{ op, flags, alpha, format byte }
		bf := blendFunc{0, 0, 255, 1} // AC_SRC_OVER, AC_SRC_ALPHA
		proc(msimg32, "AlphaBlend").Call(dc,
			uintptr((winW-size)/2), 44, uintptr(size), uintptr(size),
			a.logoDC, 0, 0, uintptr(a.logoSize), uintptr(a.logoSize),
			uintptr(*(*uint32)(unsafe.Pointer(&bf))))
	}

	title := "VANTA Teszt"
	subtitle := "GX Control teszt – erőforrás-vezérlés."
	if a.uninstall {
		subtitle = "Eltávolítás"
	}
	drawText(dc, title, rect{0, 188, winW, 58}, 44, true, white, true)
	drawText(dc, subtitle, rect{0, 248, winW, 30}, 17, false, gray, true)
	if !a.uninstall {
		drawText(dc, "Chromium 159  •  teljes uBlock Origin  •  sötét weboldalak  •  saját DNS",
			rect{0, 282, winW, 26}, 14, false, rgb(120, 120, 128), true)
	}

	// status / message: state machine guarantees non-empty text
	msg := m.message()
	if m.State == uiDone && !a.uninstall {
		if _, err := os.Stat(a.p.OldDir); err == nil {
			msg += "\nHa a tálcán régi Villám Kiwi ikon van, azt töröld — az a régit indítaná."
		}
		if searchPolicyErr != nil {
			msg += "\nA Google kereső beállítása nem sikerült teljesen — részletek a telepito-naplo.txt fájlban."
		}
		if runningBrowser(a.p) != "" {
			msg += "\nFigyelem: egy böngésző még fut — zárd be, és a VANTA indítása gombbal indítsd az újat."
		}
	}
	// Message panel + line-by-line painting: the status/error text
	// is always visible above the progress bar, in every state.
	panel := rect{60, 300, winW - 120, 90}
	border := darkGray
	if m.State == uiError || m.State == uiRunning {
		border = rgb(150, 150, 158)
	}
	roundRect(dc, panel, 14, rgb(16, 16, 19), border)
	lines := wrapMessageLines(msg, 64)
	lineH, fontSize := 23, 16
	if len(lines) > 3 {
		lineH, fontSize = 19, 14
	}
	startY := panel.y + (panel.h-len(lines)*lineH)/2
	for i, line := range lines {
		drawTextLine(dc, line, startY+i*lineH, fontSize, m.State == uiError || m.State == uiRunning, white)
	}

	// progress bar (hidden on confirm)
	if m.State != uiConfirmUninstall {
		track := rect{90, 398, winW - 180, 8}
		roundRect(dc, track, 8, rgb(30, 30, 34), rgb(30, 30, 34))
		fw := track.w * percent / 100
		if fw > 0 {
			roundRect(dc, rect{track.x, track.y, fw, track.h}, 8, white, white)
		}
		drawText(dc, fmt.Sprintf("%d%%", percent), rect{winW - 170, 410, 80, 24}, 14, true, gray, false)
	}

	// buttons
	for i, b := range a.buttons() {
		fill, border, text := rgb(18, 18, 20), rgb(70, 70, 78), white
		if b.primary {
			fill, border, text = white, white, black
		}
		if i == a.hover {
			if b.primary {
				fill = rgb(220, 220, 225)
			} else {
				fill = rgb(34, 34, 38)
			}
		}
		roundRect(dc, b.r, 12, fill, border)
		drawText(dc, b.label, rect{b.r.x, b.r.y + 11, b.r.w, 26}, 16, true, text, true)
	}
}

func (a *app) invalidate() {
	proc(user32, "InvalidateRect").Call(a.hwnd, 0, 0) // double-buffered: no erase
}

// startWork runs the install on its own goroutine; the window thread
// only pumps messages and paints, so the window never ghosts/fades.
// Entering working state hides the buttons and restores the status in
// one locked snapshot, repainted immediately.
func (a *app) startWork() {
	a.mu.Lock()
	gen, ok := a.model.beginWork()
	a.mu.Unlock()
	if !ok {
		return // already installing: double Ismét click starts nothing
	}
	a.hover = -1
	a.invalidate()
	proc(user32, "UpdateWindow").Call(a.hwnd) // buttons gone NOW, not next tick
	go func() {
		lastPercent, lastStatus := -1, ""
		var lastPost time.Time
		prog := func(percent int, status string) {
			a.mu.Lock()
			applied := a.model.progress(gen, percent, status)
			a.mu.Unlock()
			if !applied {
				return
			}
			if percent == lastPercent && status == lastStatus &&
				time.Since(lastPost) < 80*time.Millisecond {
				return
			}
			lastPercent, lastStatus, lastPost = percent, status, time.Now()
			proc(user32, "PostMessageW").Call(a.hwnd, wmAppProg, uintptr(gen), 0)
		}
		// No running-browser stop here: doInstall closes the own
		// background VANTA processes itself ("Futó VANTA
		// bezárása…") and continues automatically. Only if the
		// locks still cannot be freed does the error state with
		// Ismét+Bezárás and a visible message appear.
		var err error
		if a.uninstall {
			err = doUninstall(a.p, prog)
		} else {
			err = doInstall(a.p, prog)
		}
		if err != nil {
			a.mu.Lock()
			a.model.fail(gen, err)
			a.mu.Unlock()
			proc(user32, "PostMessageW").Call(a.hwnd, wmAppError, uintptr(gen), 0)
			return
		}
		a.mu.Lock()
		a.model.finish(gen)
		a.mu.Unlock()
		proc(user32, "PostMessageW").Call(a.hwnd, wmAppDone, uintptr(gen), 0)
	}()
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	switch msg {
	case wmPaint:
		var ps [64]byte
		dc, _, _ := proc(user32, "BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		// double buffer
		memDC, _, _ := proc(gdi32, "CreateCompatibleDC").Call(dc)
		bmp, _, _ := proc(gdi32, "CreateCompatibleBitmap").Call(dc, winW, winH)
		old, _, _ := proc(gdi32, "SelectObject").Call(memDC, bmp)
		a.paint(memDC)
		proc(gdi32, "BitBlt").Call(dc, 0, 0, winW, winH, memDC, 0, 0, 0x00CC0020)
		proc(gdi32, "SelectObject").Call(memDC, old)
		proc(gdi32, "DeleteObject").Call(bmp)
		proc(gdi32, "DeleteDC").Call(memDC)
		proc(user32, "EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps[0])))
		return 0
	case wmAppProg, wmAppDone, wmAppRunning, wmAppError:
		// Model already transitioned under mu by the goroutine (or is
		// being updated by progress); stale generations are dropped
		// inside the state machine. Just repaint the snapshot.
		if msg == wmAppRunning {
			a.mu.Lock()
			a.model.markRunning(int(wParam))
			a.mu.Unlock()
		}
		a.hover = -1
		a.invalidate()
		return 0
	case wmMouseMove:
		x, y := int(int16(lParam)), int(int16(lParam>>16))
		hover := -1
		for i, b := range a.buttons() {
			if b.r.contains(x, y) {
				hover = i
			}
		}
		if closeRect().contains(x, y) && a.snapshot().canClose() {
			hover = 99
		}
		if hover != a.hover {
			a.hover = hover
			a.invalidate()
		}
		cursor := uintptr(idcArrow)
		if hover >= 0 {
			cursor = idcHand
		}
		cur, _, _ := proc(user32, "LoadCursorW").Call(0, cursor)
		proc(user32, "SetCursor").Call(cur)
		return 0
	case wmLButtonDn:
		x, y := int(int16(lParam)), int(int16(lParam>>16))
		if closeRect().contains(x, y) {
			if a.snapshot().canClose() {
				proc(user32, "DestroyWindow").Call(hwnd)
			}
			return 0 // X disabled while installing: never kill mid-install
		}
		for _, b := range a.buttons() {
			if b.r.contains(x, y) {
				return 0 // handled on button-up
			}
		}
		proc(user32, "ReleaseCapture").Call()
		proc(user32, "SendMessageW").Call(hwnd, wmNCLButtonD, htCaption, 0)
		return 0
	case wmLButtonUp:
		x, y := int(int16(lParam)), int(int16(lParam>>16))
		for _, b := range a.buttons() {
			if !b.r.contains(x, y) {
				continue
			}
			switch b.id {
			case "close":
				proc(user32, "DestroyWindow").Call(hwnd)
			case "launch":
				launchVanta(a.p)
				proc(user32, "DestroyWindow").Call(hwnd)
			case "retry", "uninstall":
				a.startWork()
			}
			return 0
		}
		return 0
	case wmClose:
		if !a.snapshot().canClose() {
			return 0 // Alt+F4 disabled while installing
		}
		proc(user32, "DestroyWindow").Call(hwnd)
		return 0
	case wmDestroy:
		proc(user32, "PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := proc(user32, "DefWindowProcW").Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func runGUI(uninstall bool) int {
	// The window and its message queue belong to the creating OS
	// thread. Without locking, Go may migrate this goroutine and
	// GetMessage waits on the wrong queue: the window stops
	// repainting and Windows fades it out as "not responding".
	runtime.LockOSThread()
	a := &app{p: windowsPaths(), uninstall: uninstall, hover: -1, model: newUIModel(uninstall)}
	theApp = a
	a.makeLogoDC()

	hInst, _, _ := proc(kernel32, "GetModuleHandleW").Call(0)
	className := utf16("VantaTesztInstaller")
	icon, _, _ := proc(user32, "LoadIconW").Call(hInst, 1) // rsrc.syso icon id 1
	type wndClass struct {
		style     uint32
		_         uint32
		wndProc   uintptr
		clsExtra  int32
		wndExtra  int32
		hInstance uintptr
		hIcon     uintptr
		hCursor   uintptr
		hBrush    uintptr
		menuName  *uint16
		className *uint16
	}
	cursor, _, _ := proc(user32, "LoadCursorW").Call(0, idcArrow)
	wc := wndClass{style: csDblClks, wndProc: syscall.NewCallback(wndProc),
		hInstance: hInst, hIcon: icon, hCursor: cursor, className: className}
	proc(user32, "RegisterClassW").Call(uintptr(unsafe.Pointer(&wc)))

	sw, _, _ := proc(user32, "GetSystemMetrics").Call(0)
	sh, _, _ := proc(user32, "GetSystemMetrics").Call(1)
	x := (int(sw) - winW) / 2
	y := (int(sh) - winH) / 2
	title := "VANTA Teszt Telepítő"
	if uninstall {
		title = "VANTA Teszt Eltávolító"
	}
	hwnd, _, _ := proc(user32, "CreateWindowExW").Call(
		0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(utf16(title))),
		uintptr(wsPopup|wsVisible|wsClipChild),
		uintptr(x), uintptr(y), winW, winH, 0, 0, hInst, 0)
	if hwnd == 0 {
		return 1
	}
	a.hwnd = hwnd
	// rounded window corners
	rgn, _, _ := proc(gdi32, "CreateRoundRectRgn").Call(0, 0, winW+1, winH+1, 24, 24)
	proc(user32, "SetWindowRgn").Call(hwnd, rgn, 1)
	proc(user32, "ShowWindow").Call(hwnd, 5)
	proc(user32, "UpdateWindow").Call(hwnd)
	proc(user32, "SetForegroundWindow").Call(hwnd)

	if uninstall {
		a.invalidate() // model already in confirm state
	} else {
		a.startWork()
	}

	var msg [48]byte
	for {
		r, _, _ := proc(user32, "GetMessageW").Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		proc(user32, "TranslateMessage").Call(uintptr(unsafe.Pointer(&msg[0])))
		proc(user32, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg[0])))
	}
	return 0
}

func main() {
	args := strings.Join(os.Args[1:], " ")
	uninstall := strings.Contains(args, "/uninstall") || strings.Contains(args, "-uninstall")
	silent := strings.Contains(args, "/S") || strings.Contains(args, "/silent")
	p := windowsPaths()

	// Uninstaller must not delete itself while running from InstallDir:
	// relaunch from temp, like NSIS does.
	if uninstall && !strings.Contains(args, "/fromtemp") {
		self, _ := os.Executable()
		if strings.EqualFold(self, filepath.Join(p.InstallDir, "Uninstall.exe")) {
			tmp := filepath.Join(os.TempDir(), "VantaUninstall.exe")
			if copySelfTo(tmp) == nil {
				cmdArgs := []string{"/uninstall", "/fromtemp"}
				if silent {
					cmdArgs = append(cmdArgs, "/S")
				}
				execCommand(tmp, cmdArgs...)
				return
			}
		}
	}

	if silent {
		if uninstall {
			doUninstall(p, nil)
		} else {
			doInstall(p, nil) // closes own background processes itself
		}
		return
	}
	os.Exit(runGUI(uninstall))
}

func execCommand(name string, args ...string) {
	c := exec.Command(name, args...)
	c.Start()
}
