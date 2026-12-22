//go:build windows

package windows

import (
	"syscall"
	"unsafe"
)

// Hand-written Win32 declarations (golang.org/x/sys is not an allowed
// dependency).

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	imm32    = syscall.NewLazyDLL("imm32.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procFillRect                      = user32.NewProc("FillRect")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procGetWindowTextW                = user32.NewProc("GetWindowTextW")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSetCursor                     = user32.NewProc("SetCursor")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procScreenToClient                = user32.NewProc("ScreenToClient")
	procClientToScreen                = user32.NewProc("ClientToScreen")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procGetCapture                    = user32.NewProc("GetCapture")
	procTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	procGetKeyState                   = user32.NewProc("GetKeyState")
	procMapVirtualKeyW                = user32.NewProc("MapVirtualKeyW")
	procGetMessageTime                = user32.NewProc("GetMessageTime")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procOpenClipboard                 = user32.NewProc("OpenClipboard")
	procCloseClipboard                = user32.NewProc("CloseClipboard")
	procEmptyClipboard                = user32.NewProc("EmptyClipboard")
	procGetClipboardData              = user32.NewProc("GetClipboardData")
	procSetClipboardData              = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	procGetWindowLongW                = user32.NewProc("GetWindowLongW")
	procSetWindowLongW                = user32.NewProc("SetWindowLongW")
	procGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procGetWindowPlacement            = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement            = user32.NewProc("SetWindowPlacement")
	procMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	procDestroyIcon                   = user32.NewProc("DestroyIcon")
	procCreateCaret                   = user32.NewProc("CreateCaret")
	procDestroyCaret                  = user32.NewProc("DestroyCaret")
	procSetCaretPos                   = user32.NewProc("SetCaretPos")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procMessageBeep                   = user32.NewProc("MessageBeep")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap       = gdi32.NewProc("CreateBitmap")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procBitBlt             = gdi32.NewProc("BitBlt")
	procGdiFlush           = gdi32.NewProc("GdiFlush")
	procGetDeviceCaps      = gdi32.NewProc("GetDeviceCaps")
	procGetStockObject     = gdi32.NewProc("GetStockObject")

	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
	procGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	procGlobalFree         = kernel32.NewProc("GlobalFree")
	procGlobalLock         = kernel32.NewProc("GlobalLock")
	procGlobalUnlock       = kernel32.NewProc("GlobalUnlock")
	procGlobalSize         = kernel32.NewProc("GlobalSize")

	procImmGetContext            = imm32.NewProc("ImmGetContext")
	procImmReleaseContext        = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionStringW = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWindow  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow    = imm32.NewProc("ImmSetCandidateWindow")
	procImmNotifyIME             = imm32.NewProc("ImmNotifyIME")
)

// Window messages.
const (
	wmCreate              = 0x0001
	wmDestroy             = 0x0002
	wmSize                = 0x0005
	wmSetFocus            = 0x0007
	wmKillFocus           = 0x0008
	wmSetText             = 0x000C
	wmPaint               = 0x000F
	wmClose               = 0x0010
	wmQuit                = 0x0012
	wmEraseBkgnd          = 0x0014
	wmSetCursor           = 0x0020
	wmGetMinMaxInfo       = 0x0024
	wmGetIcon             = 0x007F
	wmSetIcon             = 0x0080
	wmNCCreate            = 0x0081
	wmNCDestroy           = 0x0082
	wmKeyDown             = 0x0100
	wmKeyUp               = 0x0101
	wmChar                = 0x0102
	wmDeadChar            = 0x0103
	wmSysKeyDown          = 0x0104
	wmSysKeyUp            = 0x0105
	wmSysChar             = 0x0106
	wmSysDeadChar         = 0x0107
	wmUniChar             = 0x0109
	wmKeyLast             = 0x0109
	wmIMEStartComposition = 0x010D
	wmIMEEndComposition   = 0x010E
	wmIMEComposition      = 0x010F
	wmSysCommand          = 0x0112
	wmMouseMove           = 0x0200
	wmLButtonDown         = 0x0201
	wmLButtonUp           = 0x0202
	wmLButtonDblClk       = 0x0203
	wmRButtonDown         = 0x0204
	wmRButtonUp           = 0x0205
	wmRButtonDblClk       = 0x0206
	wmMButtonDown         = 0x0207
	wmMButtonUp           = 0x0208
	wmMButtonDblClk       = 0x0209
	wmMouseWheel          = 0x020A
	wmXButtonDown         = 0x020B
	wmXButtonUp           = 0x020C
	wmXButtonDblClk       = 0x020D
	wmMouseHWheel         = 0x020E
	wmCaptureChanged      = 0x0215
	wmIMESetContext       = 0x0281
	wmIMENotify           = 0x0282
	wmIMEChar             = 0x0286
	wmMouseLeave          = 0x02A3
	wmDPIChanged          = 0x02E0
	wmApp                 = 0x8000

	wmAppRun   = wmApp + 1 // drain the window-thread function queue
	wmAppPanic = wmApp + 2 // test hook: panic inside the window procedure
)

// Window styles and misc constants.
const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000
	wsExAppWindow      = 0x00040000

	csHRedraw = 0x0002
	csVRedraw = 0x0001
	csOwnDC   = 0x0020

	cwUseDefault = 0x80000000

	swShow       = 5
	swShowNormal = 1

	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoZOrder      = 0x0004
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	swpNoOwnerZOrder = 0x0200

	gwlStyle   = -16
	gwlExStyle = -20

	sizeMinimized = 1

	htClient = 1

	pmNoRemove = 0
	pmRemove   = 1

	srcCopy = 0x00CC0020

	biRGB        = 0
	dibRGBColors = 0
	whiteBrush   = 0
	logPixelsX   = 88

	monitorDefaultToNearest = 2

	tmeLeave = 0x00000002

	mapvkVKToVSC   = 0
	mapvkVKToChar  = 2
	mapvkVKToVSCEx = 4

	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	iconSmall = 0
	iconBig   = 1

	spiGetWheelScrollLines = 0x0068
	spiGetWheelScrollChars = 0x006C
	wheelDelta             = 120
	wheelPageScroll        = 0xFFFFFFFF

	scClose   = 0xF060
	scKeyMenu = 0xF100

	// MK_* key-state flags in mouse message wParam.
	mkLButton  = 0x0001
	mkRButton  = 0x0002
	mkShift    = 0x0004
	mkControl  = 0x0008
	mkMButton  = 0x0010
	mkXButton1 = 0x0020
	mkXButton2 = 0x0040

	xbutton1 = 1
	xbutton2 = 2

	// IMM32
	gcsCompReadStr             = 0x0001
	gcsCompStr                 = 0x0008
	gcsCursorPos               = 0x0080
	gcsResultReadStr           = 0x0200
	gcsResultStr               = 0x0800
	gcsResultReadClause        = 0x0400
	gcsResultClause            = 0x1000
	cfsPoint                   = 0x0002
	cfsForcePosition           = 0x0020
	cfsCandidatePos            = 0x0040
	cfsExclude                 = 0x0080
	iscShowUICompositionWindow = 0x80000000
	niCompositionStr           = 0x0015
	cpsComplete                = 0x0001
	cpsCancel                  = 0x0004

	// DPI
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	dpiAwarenessContextPerMonitorAware   = ^uintptr(2) // -3
	processPerMonitorDPIAware            = 2

	coinitApartmentThreaded = 0x2
)

// Virtual-key codes used by the backend.
const (
	vkLButton    = 0x01
	vkBack       = 0x08
	vkTab        = 0x09
	vkReturn     = 0x0D
	vkShift      = 0x10
	vkControl    = 0x11
	vkMenu       = 0x12
	vkPause      = 0x13
	vkCapital    = 0x14
	vkEscape     = 0x1B
	vkSpace      = 0x20
	vkF4         = 0x73
	vkNumLock    = 0x90
	vkLShift     = 0xA0
	vkRShift     = 0xA1
	vkLControl   = 0xA2
	vkRControl   = 0xA3
	vkLMenu      = 0xA4
	vkRMenu      = 0xA5
	vkLWin       = 0x5B
	vkRWin       = 0x5C
	vkProcessKey = 0xE5
	vkPacket     = 0xE7
)

// Stock cursors (IDC_*).
const (
	idcArrow       = 32512
	idcIBeam       = 32513
	idcWait        = 32514
	idcCross       = 32515
	idcSizeNWSE    = 32642
	idcSizeNESW    = 32643
	idcSizeWE      = 32644
	idcSizeNS      = 32645
	idcSizeAll     = 32646
	idcNo          = 32648
	idcHand        = 32649
	idcAppStarting = 32650
	idcHelp        = 32651
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type msgT struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

type trackMouseEventT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type windowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    point
	PtMaxPosition    point
	RcNormalPosition rect
	RcDevice         rect
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type compositionForm struct {
	DwStyle      uint32
	PtCurrentPos point
	RcArea       rect
}

type candidateForm struct {
	DwIndex      uint32
	DwStyle      uint32
	PtCurrentPos point
	RcArea       rect
}

// ptrFromUintptr converts an address returned by a Win32 call into an
// unsafe.Pointer. (Written this way so that vet's unsafeptr check, which
// cannot know the memory is not Go-managed, does not complain.)
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func loword(v uintptr) uint16 { return uint16(v) }
func hiword(v uintptr) uint16 { return uint16(v >> 16) }

// getXLParam/getYLParam are GET_X_LPARAM/GET_Y_LPARAM (signed).
func getXLParam(lp uintptr) int { return int(int16(uint16(lp))) }
func getYLParam(lp uintptr) int { return int(int16(uint16(lp >> 16))) }

func currentThreadID() uint32 {
	r, _, _ := procGetCurrentThreadId.Call()
	return uint32(r)
}

func defWindowProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func postMessage(hwnd uintptr, msg uint32, wp, lp uintptr) bool {
	r, _, _ := procPostMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r != 0
}

func sendMessage(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func getKeyState(vk int) int16 {
	r, _, _ := procGetKeyState.Call(uintptr(vk))
	return int16(r)
}

func keyDown(vk int) bool { return getKeyState(vk) < 0 }

func getWindowLong(hwnd uintptr, idx int32) uintptr {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		r, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(idx))
		return r
	}
	r, _, _ := procGetWindowLongW.Call(hwnd, uintptr(idx))
	return r
}

func setWindowLong(hwnd uintptr, idx int32, v uintptr) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		procSetWindowLongPtrW.Call(hwnd, uintptr(idx), v)
		return
	}
	procSetWindowLongW.Call(hwnd, uintptr(idx), v)
}

// intptr converts a negative int32 to a sign-extended uintptr argument.
func intptr(v int32) uintptr { return uintptr(int(v)) }

// utf16Ptr converts s to a NUL-terminated UTF-16 string, dropping NULs
// (which UTF16PtrFromString rejects) and bounding the length.
func utf16Ptr(s string, maxRunes int) *uint16 {
	b := make([]rune, 0, min(len(s), maxRunes))
	for _, r := range s {
		if len(b) >= maxRunes {
			break
		}
		if r != 0 {
			b = append(b, r)
		}
	}
	p, err := syscall.UTF16PtrFromString(string(b))
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}
