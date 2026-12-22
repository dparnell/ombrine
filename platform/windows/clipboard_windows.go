//go:build windows

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"
)

// maxClipboardUnits bounds clipboard text (UTF-16 code units) in both
// directions.
const maxClipboardUnits = 32 << 20

// clipMu serializes clipboard access in the process: OpenClipboard
// succeeds for a second thread when the same window already has the
// clipboard open, so concurrent callers would otherwise interleave
// EmptyClipboard/SetClipboardData/GetClipboardData and touch freed
// memory.
var clipMu sync.Mutex

// openClipboard opens the clipboard, retrying while another process
// holds it. The caller must be locked to its OS thread.
func (w *Window) openClipboard() error {
	var err error
	for i := 0; i < 20; i++ {
		var r uintptr
		r, _, err = procOpenClipboard.Call(w.hwnd)
		if r != 0 {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("windows: OpenClipboard: %v", err)
}

// ReadClipboard returns the CF_UNICODETEXT clipboard contents ("" if the
// clipboard holds no text), with CRLF converted to LF.
func (w *Window) ReadClipboard() (string, error) {
	clipMu.Lock()
	defer clipMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := w.openClipboard(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()
	if r, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); r == 0 {
		return "", nil
	}
	h, _, err := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", fmt.Errorf("windows: GetClipboardData: %v", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		return "", fmt.Errorf("windows: GlobalLock: %v", err)
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	n := min(int(size/2), maxClipboardUnits)
	if n == 0 {
		return "", nil
	}
	u := unsafe.Slice((*uint16)(ptrFromUintptr(p)), n)
	return crlfToLF(decodeUTF16(u)), nil
}

// WriteClipboard replaces the clipboard contents with text (as
// CF_UNICODETEXT, LF converted to CRLF, NULs dropped).
func (w *Window) WriteClipboard(text string) error {
	text = lfToCRLF(strings.ReplaceAll(text, "\x00", ""))
	u := utf16.Encode([]rune(text))
	if len(u) >= maxClipboardUnits {
		return errors.New("windows: clipboard text too large")
	}
	u = append(u, 0)
	clipMu.Lock()
	defer clipMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := w.openClipboard(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("windows: EmptyClipboard: %v", err)
	}
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return fmt.Errorf("windows: GlobalAlloc: %v", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return fmt.Errorf("windows: GlobalLock: %v", err)
	}
	copy(unsafe.Slice((*uint16)(ptrFromUintptr(p)), len(u)), u)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h) // ownership was not transferred
		return fmt.Errorf("windows: SetClipboardData: %v", err)
	}
	return nil
}
