//go:build rs2

package rs2

import (
	"bytes"
	"sync"
	"syscall"
	"unsafe"
)

var (
	pmwin    = syscall.NewLazyDLL("PMWIN")
	doscalls = syscall.NewLazyDLL("DOSCALLS")

	winInitialize       = pmwin.NewProc("WinInitialize")
	winTerminate        = pmwin.NewProc("WinTerminate")
	winCreateMsgQueue   = pmwin.NewProc("WinCreateMsgQueue")
	winDestroyMsgQueue  = pmwin.NewProc("WinDestroyMsgQueue")
	winRegisterClass    = pmwin.NewProc("WinRegisterClass")
	winCreateStdWindow  = pmwin.NewProc("WinCreateStdWindow")
	winDestroyWindow    = pmwin.NewProc("WinDestroyWindow")
	winDefWindowProc    = pmwin.NewProc("WinDefWindowProc")
	winGetMsg           = pmwin.NewProc("WinGetMsg")
	winDispatchMsg      = pmwin.NewProc("WinDispatchMsg")
	winPostMsg          = pmwin.NewProc("WinPostMsg")
	winSendMsg          = pmwin.NewProc("WinSendMsg")
	winSetWindowText    = pmwin.NewProc("WinSetWindowText")
	winSetWindowPos     = pmwin.NewProc("WinSetWindowPos")
	winQueryWindowPos   = pmwin.NewProc("WinQueryWindowPos")
	winQueryWindowRect  = pmwin.NewProc("WinQueryWindowRect")
	winQueryWindowULong = pmwin.NewProc("WinQueryWindowULong")
	winMapWindowPoints  = pmwin.NewProc("WinMapWindowPoints")
	winCalcFrameRect    = pmwin.NewProc("WinCalcFrameRect")
	winQueryWorkArea    = pmwin.NewProc("WinQueryDesktopWorkArea")
	winSetFocus         = pmwin.NewProc("WinSetFocus")
	winSetCapture       = pmwin.NewProc("WinSetCapture")
	winSetPointer       = pmwin.NewProc("WinSetPointer")
	winShowPointer      = pmwin.NewProc("WinShowPointer")
	winQuerySysPointer  = pmwin.NewProc("WinQuerySysPointer")
	winCreatePointer    = pmwin.NewProc("WinCreatePointerIndirect")
	winDestroyPointer   = pmwin.NewProc("WinDestroyPointer")
	winBeginPaint       = pmwin.NewProc("WinBeginPaint")
	winEndPaint         = pmwin.NewProc("WinEndPaint")
	winGetPS            = pmwin.NewProc("WinGetPS")
	winReleasePS        = pmwin.NewProc("WinReleasePS")
	winFillRect         = pmwin.NewProc("WinFillRect")
	winOpenClipbrd      = pmwin.NewProc("WinOpenClipbrd")
	winCloseClipbrd     = pmwin.NewProc("WinCloseClipbrd")
	winEmptyClipbrd     = pmwin.NewProc("WinEmptyClipbrd")
	winSetClipbrdData   = pmwin.NewProc("WinSetClipbrdData")
	winQueryClipbrdData = pmwin.NewProc("WinQueryClipbrdData")
	winQueryAtomTable   = pmwin.NewProc("WinQuerySystemAtomTable")
	winAddAtom          = pmwin.NewProc("WinAddAtom")
	winFileDlg          = pmwin.NewProc("WinFileDlg")
	gpiDrawBits         = pmwin.NewProc("GpiDrawBits")
	gpiCreateBitmap     = pmwin.NewProc("GpiCreateBitmap")
	gpiDeleteBitmap     = pmwin.NewProc("GpiDeleteBitmap")
	gpiQueryDevice      = pmwin.NewProc("GpiQueryDevice")
	devQueryCaps        = pmwin.NewProc("DevQueryCaps")

	dosAllocMem       = doscalls.NewProc("#299")
	dosAllocSharedMem = doscalls.NewProc("#300")
	dosFreeMem        = doscalls.NewProc("#304")
	dosQueryCp        = doscalls.NewProc("#291")
)

const (
	hwndDesktop = 1
	hwndTop     = 3

	wmDestroy        = 0x0002
	wmMove           = 0x0006
	wmSize           = 0x0007
	wmActivate       = 0x000d
	wmSetFocus       = 0x000f
	wmPaint          = 0x0023
	wmClose          = 0x0029
	wmQuit           = 0x002a
	wmSetIcon        = 0x0047
	wmTranslateAccel = 0x004b
	wmEraseBkgnd     = 0x004f
	wmMouseMove      = 0x0070
	wmButton1Down    = 0x0071 // Down, Up, DblClk; then button 2's and 3's
	wmButton3DblClk  = 0x0079
	wmChar           = 0x007a
	wmMouseLeave     = 0x041f
	wmContextMenu    = 0x0424
	wmRs2Wheel       = 0x0ff9 // mp1 the position on the desktop, mp2 120ths of a notch and the KC_ flags
	wmRs2HWheel      = 0x0ffa
	wmUser           = 0x1000
	wmRun            = wmUser + 1

	csMoveNotify  = 0x1
	csSizeRedraw  = 0x4
	wsMinimized   = 0x01000000
	wsMaximized   = 0x00800000
	qwlStyle      = -2
	fcfTitleBar   = 0x1
	fcfSysMenu    = 0x2
	fcfSizeBorder = 0x8
	fcfMinMax     = 0x30
	fcfTaskList   = 0x800
	fcfNoByteAl   = 0x10

	swpSize     = 0x0001
	swpMove     = 0x0002
	swpZOrder   = 0x0004
	swpShow     = 0x0008
	swpActivate = 0x0080
	swpMaximize = 0x0800
	swpRestore  = 0x1000

	kcChar       = 0x0001
	kcVirtualKey = 0x0002
	kcScanCode   = 0x0004
	kcShift      = 0x0008
	kcCtrl       = 0x0010
	kcAlt        = 0x0020
	kcKeyUp      = 0x0040
	kcPrevDown   = 0x0080
	kcDeadKey    = 0x0200
)

func u32(p *syscall.LazyProc, a ...uintptr) uint32 {
	r, _ := p.Call(a...)
	return uint32(r)
}

func ptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// at is the T at offset off of memory outside Go's heap.
func at[T any](p uintptr, off uintptr) *T { return (*T)(ptr(p + off)) }

func signed(v int) uintptr { return uintptr(uint32(int32(v))) }

func short2(a, b int) uintptr { return uintptr(uint32(uint16(a)) | uint32(uint16(b))<<16) }

func low16(v uintptr) uint32  { return uint32(v) & 0xffff }
func high16(v uintptr) uint32 { return uint32(v) >> 16 }

// low is memory below 4 GB, whole pages of it.
type low struct {
	p uintptr
	n int
}

func newLow(n int) low {
	const readWriteCommit = 0x13
	n = max(n, 1)
	p := new(uintptr)
	if rc := u32(dosAllocMem, uintptr(unsafe.Pointer(p)), uintptr(n), readWriteCommit); rc != 0 {
		return low{}
	}
	return low{*p, n}
}

func (l *low) bytes() []byte { return unsafe.Slice((*byte)(ptr(l.p)), l.n) }

func (l *low) free() {
	if l.p != 0 {
		dosFreeMem.Call(l.p)
		*l = low{}
	}
}

// lowText is s in the code page, ended by a 0.
func lowText(s string) low {
	b := cp().encode(s)
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	l := newLow(len(b) + 1)
	if l.p != 0 {
		copy(l.bytes(), b)
	}
	return l
}

var cp = sync.OnceValue(func() *codepage {
	l := newLow(64)
	defer l.free()
	if l.p == 0 || u32(dosQueryCp, 16, l.p, l.p+32) != 0 {
		return newCodepage(850)
	}
	return newCodepage(*at[uint32](l.p, 0))
})

type rectl struct{ XLeft, YBottom, XRight, YTop int32 }

type pointl struct{ X, Y int32 }

type swp struct {
	Fl         uint32
	Cy, Cx     int32
	Y, X       int32
	Behind, Me uint32
	R1, R2     uint32
}

type bitmapInfo struct {
	CbFix, Cx, Cy     uint32
	Planes, BitCount  uint16
	Compression       uint32
	Image, XRes, YRes uint32
	Used, Important   uint32
	Units, Reserved   uint16
	Recording, Render uint16
	Size1, Size2      uint32
	Encoding, ID      uint32
	Colors            [2]uint32 // of a picture with one bit
}

const infoHeaderSize = 64

func newBitmapInfo(w, h, bits int) bitmapInfo {
	return bitmapInfo{CbFix: infoHeaderSize, Cx: uint32(w), Cy: uint32(h), Planes: 1, BitCount: uint16(bits)}
}
