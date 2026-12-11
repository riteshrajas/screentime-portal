//go:build windows

package tray

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"screentime-portal/internal/model"
)

const (
	trayWindowClass = "ScreenTimePortalTrayWnd"
	trayIconID      = 1

	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmEndSession    = 0x0016
	wmCommand       = 0x0111
	wmUser          = 0x0400
	wmTrayCallback  = wmUser + 1
	wmNotifyBalloon = wmUser + 2

	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo = 0x00000001

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001

	tpmLeftAlign   = 0x0000
	tpmBottomAlign = 0x0020
	tpmRightButton = 0x0002

	idiApplication = 32512

	idOpenPortal    = 1001
	idCopyTailscale = 1002
	idCheckUpdate   = 1003
	idUninstall     = 1004
	idQuit          = 1005
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutOrVer    uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         guid
	hBalloonIcon     uintptr
}

var _ [976]byte = [unsafe.Sizeof(notifyIconDataW{})]byte{}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	X int32
	Y int32
}

type msgStruct struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	shell32                 = syscall.NewLazyDLL("shell32.dll")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procLoadIconW           = user32.NewProc("LoadIconW")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procCreateIconFromResEx = user32.NewProc("CreateIconFromResourceEx")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
)

// Callbacks connects system tray interactions to application actions.
type Callbacks struct {
	OnOpenPortal    func()
	OnCopyTailscale func()
	OnCheckUpdate   func()
	OnUninstall     func()
	OnQuit          func()
	ModeLabel       func() string
}

type balloonItem struct {
	title string
	msg   string
}

// Tray manages the Windows System Tray icon, menu, and balloon notifications.
type Tray struct {
	cb Callbacks

	mu      sync.Mutex
	hwnd    uintptr
	hIcon   uintptr
	nid     notifyIconDataW
	added   bool
	stopped bool
	queue   []balloonItem
}

var (
	activeTrayMu sync.Mutex
	activeTray   *Tray
	wndProcOnce  sync.Once
	wndProcPtr   uintptr
)

// New constructs a Tray controller.
func New(cb Callbacks) *Tray {
	return &Tray{cb: cb}
}

// ShowNotification displays a Windows tray balloon notification safely from any goroutine.
func (t *Tray) ShowNotification(title, msg string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	hwnd := t.hwnd
	stopped := t.stopped
	if hwnd != 0 && !stopped {
		t.queue = append(t.queue, balloonItem{title: title, msg: msg})
	}
	t.mu.Unlock()

	if hwnd != 0 && !stopped {
		procPostMessageW.Call(hwnd, wmNotifyBalloon, 0, 0)
	}
}

// Run creates the hidden tray message window, adds the tray icon, and pumps Windows messages until ctx ends or Quit is chosen.
func (t *Tray) Run(ctx context.Context) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()
	defer func() {
		activeTrayMu.Lock()
		if activeTray == t {
			activeTray = nil
		}
		activeTrayMu.Unlock()
	}()

	wndProcOnce.Do(func() {
		wndProcPtr = syscall.NewCallback(trayWndProc)
	})

	hInst, _, _ := procGetModuleHandleW.Call(0)
	classNamePtr, _ := syscall.UTF16PtrFromString(trayWindowClass)
	winTitlePtr, _ := syscall.UTF16PtrFromString("ScreenTime Portal")

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProcPtr,
		hInstance:     hInst,
		lpszClassName: classNamePtr,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classNamePtr)),
		uintptr(unsafe.Pointer(winTitlePtr)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return callErr
	}

	hIcon, customIcon := createTealClockIcon()
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid.hWnd = hwnd
	nid.uID = trayIconID
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = hIcon
	copyUTF16(nid.szTip[:], "ScreenTime Portal v"+model.Version)

	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = hIcon
	t.nid = nid
	t.added = true
	t.mu.Unlock()

	// Cancel watcher closes the hidden window cleanly when ctx finishes.
	go func() {
		<-ctx.Done()
		t.mu.Lock()
		h := t.hwnd
		stopped := t.stopped
		t.mu.Unlock()
		if h != 0 && !stopped {
			procPostMessageW.Call(h, wmClose, 0, 0)
		}
	}()

	var m msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	t.cleanupIcon(customIcon)
	return nil
}

func (t *Tray) cleanupIcon(customIcon bool) {
	t.mu.Lock()
	added := t.added
	nid := t.nid
	hIcon := t.hIcon
	t.added = false
	t.stopped = true
	t.hwnd = 0
	t.mu.Unlock()

	if added {
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}
	if customIcon && hIcon != 0 {
		procDestroyIcon.Call(hIcon)
	}
}

func trayWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	activeTrayMu.Lock()
	t := activeTray
	activeTrayMu.Unlock()

	if t == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}

	switch msg {
	case wmTrayCallback:
		switch lParam {
		case wmLButtonDblClk:
			if t.cb.OnOpenPortal != nil {
				go t.cb.OnOpenPortal()
			}
		case wmRButtonUp, wmContextMenu:
			t.showContextMenu(hwnd)
		}
		return 0

	case wmNotifyBalloon:
		t.flushBalloons()
		return 0

	case wmCommand:
		cmdID := int(wParam & 0xFFFF)
		switch cmdID {
		case idOpenPortal:
			if t.cb.OnOpenPortal != nil {
				go t.cb.OnOpenPortal()
			}
		case idCopyTailscale:
			if t.cb.OnCopyTailscale != nil {
				go t.cb.OnCopyTailscale()
			}
		case idCheckUpdate:
			if t.cb.OnCheckUpdate != nil {
				go t.cb.OnCheckUpdate()
			}
		case idUninstall:
			if t.cb.OnUninstall != nil {
				go t.cb.OnUninstall()
			}
		case idQuit:
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		return 0

	case wmClose:
		t.removeTrayIconLocked()
		procDestroyWindow.Call(hwnd)
		return 0

	case wmEndSession:
		t.removeTrayIconLocked()
		if t.cb.OnQuit != nil {
			t.cb.OnQuit()
		}
		procPostQuitMessage.Call(0)
		return 0

	case wmDestroy:
		t.removeTrayIconLocked()
		if t.cb.OnQuit != nil {
			t.cb.OnQuit()
		}
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (t *Tray) removeTrayIconLocked() {
	t.mu.Lock()
	added := t.added
	nid := t.nid
	t.added = false
	t.stopped = true
	t.mu.Unlock()
	if added {
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}
}

func (t *Tray) flushBalloons() {
	t.mu.Lock()
	items := t.queue
	t.queue = nil
	nid := t.nid
	added := t.added
	t.mu.Unlock()

	if !added || len(items) == 0 {
		return
	}
	for _, it := range items {
		nid.uFlags = nifInfo
		nid.dwInfoFlags = niifInfo
		nid.uTimeoutOrVer = 5000
		copyUTF16(nid.szInfoTitle[:], it.title)
		copyUTF16(nid.szInfo[:], it.msg)
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (t *Tray) showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	modeText := "ScreenTime Portal v" + model.Version
	if t.cb.ModeLabel != nil {
		if label := t.cb.ModeLabel(); label != "" {
			modeText = label
		}
	}

	appendMenuItem(hMenu, mfString, idOpenPortal, "Open ScreenTime Portal")
	appendMenuItem(hMenu, mfString, idCopyTailscale, "Copy Tailscale Portal Link")
	appendMenuItem(hMenu, mfString, idCheckUpdate, "Check for Updates...")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuItem(hMenu, mfString|mfGrayed, 0, modeText)
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuItem(hMenu, mfString, idUninstall, "Uninstall ScreenTime Portal...")
	appendMenuItem(hMenu, mfString, idQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	procTrackPopupMenu.Call(hMenu, tpmBottomAlign|tpmLeftAlign|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

func appendMenuItem(hMenu uintptr, flags uintptr, id uintptr, text string) {
	ptr, _ := syscall.UTF16PtrFromString(text)
	procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(ptr)))
}

func copyUTF16(dst []uint16, s string) {
	for i := range dst {
		dst[i] = 0
	}
	encoded, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(encoded) > len(dst) {
		encoded = encoded[:len(dst)]
		encoded[len(encoded)-1] = 0
	}
	copy(dst, encoded)
}

func createTealClockIcon() (uintptr, bool) {
	if pngBytes := buildTealClockPNG(); len(pngBytes) > 0 {
		h, _, _ := procCreateIconFromResEx.Call(
			uintptr(unsafe.Pointer(&pngBytes[0])),
			uintptr(len(pngBytes)),
			1,
			0x00030000,
			32,
			32,
			0,
		)
		if h != 0 {
			return h, true
		}
	}
	fallback, _, _ := procLoadIconW.Call(0, idiApplication)
	return fallback, false
}

func buildTealClockPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	teal := color.NRGBA{R: 15, G: 118, B: 110, A: 255}
	tealDark := color.NRGBA{R: 17, G: 94, B: 89, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	cx, cy := 15.5, 15.5
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist <= 13.5 {
				img.SetNRGBA(x, y, teal)
			} else if dist <= 15.0 {
				img.SetNRGBA(x, y, tealDark)
			}
			// Crisp white inner clock ring
			if dist >= 9.6 && dist <= 11.4 {
				img.SetNRGBA(x, y, white)
			}
		}
	}

	// Clock center dot
	for y := 14; y <= 17; y++ {
		for x := 14; x <= 17; x++ {
			img.SetNRGBA(x, y, white)
		}
	}
	// Vertical minute hand (12 o'clock)
	for y := 8; y <= 15; y++ {
		img.SetNRGBA(15, y, white)
		img.SetNRGBA(16, y, white)
	}
	// Angled hour hand (towards 4 o'clock)
	for i := 0; i <= 5; i++ {
		img.SetNRGBA(16+i, 15+i/2, white)
		img.SetNRGBA(16+i, 16+i/2, white)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
