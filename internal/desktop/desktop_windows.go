//go:build windows

package desktop

import (
	"fmt"
	"sync"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procShowWindow               = user32.NewProc("ShowWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procSetCursorPos             = user32.NewProc("SetCursorPos")
	procSendInput                = user32.NewProc("SendInput")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procSetProcessDPIAware       = user32.NewProc("SetProcessDPIAware")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")

	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseLeftDown = 0x0002
	mouseLeftUp   = 0x0004

	keyUp      = 0x0002
	keyUnicode = 0x0004
	vkReturn   = 0x0D
	vkTab      = 0x09
	vkMenu     = 0x12 // Alt

	swRestore = 9

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srcCopy    = 0x00CC0020
	captureBlt = 0x40000000

	processQueryLimitedInformation = 0x1000
)

// mouseInput and keyInput are MOUSEINPUT and KEYBDINPUT; mouseEvent and
// keyEvent are INPUT holding one of them, padded to INPUT's size (40 bytes
// on 64-bit Windows, 28 on 32-bit): the union is as large as MOUSEINPUT.
type mouseInput struct {
	dx, dy                 int32
	mouseData, flags, time uint32
	extra                  uintptr
}

type keyInput struct {
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
}

type mouseEvent struct {
	typ uint32
	mi  mouseInput
}

type keyEvent struct {
	typ uint32
	ki  keyInput
	_   [unsafe.Sizeof(mouseInput{}) - unsafe.Sizeof(keyInput{})]byte
}

type windowsBackend struct{}

// New is this operating system's desktop backend.
func New() (Backend, error) {
	// Physical pixels: click and screenshot coordinates then agree on a
	// scaled display.
	procSetProcessDPIAware.Call()
	return windowsBackend{}, nil
}

func windowText(h uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func processExe(pid uint32) string {
	h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := procQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:n]))
}

func describe(h, fg uintptr) Window {
	var pid uint32
	procGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
	return Window{ID: uint64(h), Title: windowText(h), PID: int(pid), Exe: processExe(pid), Focused: h == fg}
}

// enumCallback is created once: Windows allows only so many callbacks per
// process. EnumWindows runs it on the calling goroutine, so the handles
// it collects go to the list the current call set.
var (
	enumMu       sync.Mutex
	enumHandles  []uintptr
	enumCallback = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(h); v != 0 {
			if n, _, _ := procGetWindowTextLengthW.Call(h); n != 0 {
				enumHandles = append(enumHandles, h)
			}
		}
		return 1
	})
)

func (windowsBackend) Windows() ([]Window, error) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumHandles = nil
	if r, _, err := procEnumWindows.Call(enumCallback, 0); r == 0 {
		return nil, fmt.Errorf("EnumWindows: %w", err)
	}
	fg, _, _ := procGetForegroundWindow.Call()
	out := make([]Window, 0, len(enumHandles))
	for _, h := range enumHandles {
		out = append(out, describe(h, fg))
	}
	enumHandles = nil
	return out, nil
}

func (windowsBackend) Foreground() (Window, bool, error) {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return Window{}, false, nil
	}
	return describe(fg, fg), true, nil
}

func (windowsBackend) Focus(w Window) error {
	h := uintptr(w.ID)
	if r, _, _ := procIsIconic.Call(h); r != 0 {
		procShowWindow.Call(h, swRestore)
	}
	// Windows lets a process take the foreground only right after input;
	// an Alt tap counts as input and opens no menu on its own.
	sendKeys([]keyEvent{
		{typ: inputKeyboard, ki: keyInput{vk: vkMenu}},
		{typ: inputKeyboard, ki: keyInput{vk: vkMenu, flags: keyUp}},
	})
	if r, _, err := procSetForegroundWindow.Call(h); r == 0 {
		return fmt.Errorf("SetForegroundWindow %d: %w", w.ID, err)
	}
	return nil
}

func sendKeys(evs []keyEvent) error {
	if len(evs) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(uintptr(len(evs)), uintptr(unsafe.Pointer(&evs[0])), unsafe.Sizeof(evs[0]))
	if int(n) != len(evs) {
		return fmt.Errorf("SendInput sent %d of %d key events: %w", n, len(evs), err)
	}
	return nil
}

func (windowsBackend) Click(x, y int) error {
	if r, _, err := procSetCursorPos.Call(uintptr(x), uintptr(y)); r == 0 {
		return fmt.Errorf("SetCursorPos %d,%d: %w", x, y, err)
	}
	evs := []mouseEvent{{typ: inputMouse, mi: mouseInput{flags: mouseLeftDown}}, {typ: inputMouse, mi: mouseInput{flags: mouseLeftUp}}}
	n, _, err := procSendInput.Call(uintptr(len(evs)), uintptr(unsafe.Pointer(&evs[0])), unsafe.Sizeof(evs[0]))
	if int(n) != len(evs) {
		return fmt.Errorf("SendInput sent %d of %d mouse events: %w", n, len(evs), err)
	}
	return nil
}

func (windowsBackend) Keys(text string) error {
	var evs []keyEvent
	for _, u := range syscall.StringToUTF16(text) {
		if u == 0 {
			break
		}
		switch u {
		case '\n':
			evs = append(evs, keyEvent{typ: inputKeyboard, ki: keyInput{vk: vkReturn}}, keyEvent{typ: inputKeyboard, ki: keyInput{vk: vkReturn, flags: keyUp}})
		case '\r':
		case '\t':
			evs = append(evs, keyEvent{typ: inputKeyboard, ki: keyInput{vk: vkTab}}, keyEvent{typ: inputKeyboard, ki: keyInput{vk: vkTab, flags: keyUp}})
		default:
			evs = append(evs, keyEvent{typ: inputKeyboard, ki: keyInput{scan: u, flags: keyUnicode}}, keyEvent{typ: inputKeyboard, ki: keyInput{scan: u, flags: keyUnicode | keyUp}})
		}
	}
	return sendKeys(evs)
}

// bitmapInfoHeader is BITMAPINFOHEADER.
type bitmapInfoHeader struct {
	size                      uint32
	width, height             int32
	planes, bitCount          uint16
	compression, sizeImage    uint32
	xPelsPerMeter, yPelsPerM  int32
	clrUsed, clrImportant     uint32
}

func (windowsBackend) Screenshot(path string) error {
	x, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	width, height := int(int32(w)), int(int32(h))
	if width <= 0 || height <= 0 {
		return fmt.Errorf("screenshot: the screen is %dx%d", width, height)
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return fmt.Errorf("screenshot: GetDC failed")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return fmt.Errorf("screenshot: CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(mem)
	bmp, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(width), uintptr(height))
	if bmp == 0 {
		return fmt.Errorf("screenshot: CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	if r, _, err := procBitBlt.Call(mem, 0, 0, uintptr(width), uintptr(height), screen, x, y, srcCopy|captureBlt); r == 0 {
		return fmt.Errorf("screenshot: BitBlt: %w", err)
	}
	procSelectObject.Call(mem, old)
	hdr := bitmapInfoHeader{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	hdr.size = uint32(unsafe.Sizeof(hdr))
	// BITMAPINFO is the header then a colour table, empty for 32 bits.
	info := struct {
		h      bitmapInfoHeader
		colors [4]uint32
	}{h: hdr}
	pix := make([]byte, width*height*4)
	if r, _, err := procGetDIBits.Call(mem, bmp, 0, uintptr(height), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&info)), 0); r == 0 {
		return fmt.Errorf("screenshot: GetDIBits: %w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(pix); i += 4 { // BGRA to RGBA, opaque
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pix[i+2], pix[i+1], pix[i], 0xff
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return fmt.Errorf("screenshot: encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("screenshot: write %s: %w", path, err)
	}
	return nil
}
