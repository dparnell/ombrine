//go:build windows

package windows

import (
	"image"
	"unsafe"

	"browser/platform/internal/ptypes"
)

// maxCompBytes bounds composition strings read from the IME.
const maxCompBytes = 1 << 20

// imeFake replaces ImmGetCompositionStringW in tests.
type imeFake struct {
	comp, result []uint16
	cursor       int
}

// SetTextInputRect places the IME composition and candidate windows at
// the caret rectangle r (window coordinates, device pixels),
// implementing platform.TextInput.
func (w *Window) SetTextInputRect(r image.Rectangle) {
	w.mu.Lock()
	same := w.imeR == r
	w.imeR = r
	w.mu.Unlock()
	if !same {
		w.do(w.placeIME)
	}
}

// SetPreeditInline selects whether the application draws the preedit
// (true) or the IME shows its own composition window (false, default).
func (w *Window) SetPreeditInline(on bool) { w.preeditInline.Store(on) }

// placeIME positions the composition/candidate windows and the hidden
// system caret (which some IMEs and assistive tools follow) at the text
// input rect (window thread).
func (w *Window) placeIME() {
	w.mu.Lock()
	r := w.imeR
	w.mu.Unlock()
	if r == (image.Rectangle{}) {
		return
	}
	if w.focused {
		h := max(1, min(r.Dy(), 1000))
		if h != w.caretH {
			procDestroyCaret.Call()
			procCreateCaret.Call(w.hwnd, 0, 1, uintptr(h))
			w.caretH = h
		}
		procSetCaretPos.Call(intptr(int32(r.Min.X)), intptr(int32(r.Min.Y)))
	}
	himc, _, _ := procImmGetContext.Call(w.hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(w.hwnd, himc)
	cf := compositionForm{DwStyle: cfsPoint, PtCurrentPos: point{int32(r.Min.X), int32(r.Min.Y)},
		RcArea: rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&cf)))
	cand := candidateForm{DwIndex: 0, DwStyle: cfsExclude, PtCurrentPos: point{int32(r.Min.X), int32(r.Max.Y)},
		RcArea: rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}}
	procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
}

// compString reads a composition string (GCS_COMPSTR / GCS_RESULTSTR).
func (w *Window) compString(himc uintptr, kind uint32) ([]uint16, bool) {
	if f := w.imeFake; f != nil {
		if kind == gcsResultStr {
			return f.result, true
		}
		return f.comp, true
	}
	n, _, _ := procImmGetCompositionStringW.Call(himc, uintptr(kind), 0, 0)
	size := int32(n)
	if size < 0 {
		return nil, false
	}
	if size == 0 {
		return nil, true
	}
	size = min(size, maxCompBytes)
	buf := make([]uint16, size/2+1)
	n, _, _ = procImmGetCompositionStringW.Call(himc, uintptr(kind), uintptr(unsafe.Pointer(&buf[0])), uintptr(size))
	got := int32(n)
	if got < 0 {
		return nil, false
	}
	return buf[:min(int(got)/2, len(buf))], true
}

func (w *Window) compCursor(himc uintptr) int {
	if f := w.imeFake; f != nil {
		return f.cursor
	}
	n, _, _ := procImmGetCompositionStringW.Call(himc, gcsCursorPos, 0, 0)
	return int(int32(n))
}

func (w *Window) onIME(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	inline := w.preeditInline.Load()
	switch msg {
	case wmIMESetContext:
		if inline {
			lp &^= iscShowUICompositionWindow
		}
		return defWindowProc(hwnd, msg, wp, lp)
	case wmIMEStartComposition:
		w.resultDone = false
		if !w.composing {
			w.composing = true
			w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionStart})
		}
		w.placeIME()
		if inline {
			return 0
		}
		return defWindowProc(hwnd, msg, wp, lp)
	case wmIMEEndComposition:
		if w.composing {
			w.composing = false
			w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionEnd})
		}
		if inline {
			return 0
		}
		return defWindowProc(hwnd, msg, wp, lp)
	case wmIMEChar:
		// The result string was already delivered from
		// WM_IME_COMPOSITION; otherwise DefWindowProc turns this into
		// WM_CHAR, which onChar delivers.
		if w.resultDone {
			return 0
		}
		return defWindowProc(hwnd, msg, wp, lp)
	}

	// WM_IME_COMPOSITION
	var himc uintptr
	if w.imeFake == nil {
		himc, _, _ = procImmGetContext.Call(hwnd)
		if himc == 0 {
			return defWindowProc(hwnd, msg, wp, lp)
		}
		defer procImmReleaseContext.Call(hwnd, himc)
	}
	handledResult := false
	if lp&gcsResultStr != 0 {
		if u, ok := w.compString(himc, gcsResultStr); ok {
			handledResult = true
			w.resultDone = true
			if w.composing {
				w.composing = false
				w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionEnd})
			}
			if s := decodeUTF16(u); isPrintable(s) {
				w.emit(ptypes.KeyEvent{Key: s, Text: s, Down: true})
				w.emit(ptypes.KeyEvent{Key: s, Down: false})
			}
		}
	}
	if lp&gcsCompStr != 0 {
		if u, ok := w.compString(himc, gcsCompStr); ok {
			s := decodeUTF16(u)
			cur := len(s)
			if lp&gcsCursorPos != 0 {
				if c := w.compCursor(himc); c >= 0 {
					cur = min(utf16CursorToByte(u, c), len(s))
				}
			}
			if !w.composing {
				w.composing = true
				w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionStart})
			}
			w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionUpdate, Text: s, Cursor: cur})
		}
	} else if lp&gcsResultStr == 0 && w.composing {
		// Composition string emptied (e.g. all characters deleted).
		w.emit(ptypes.CompositionEvent{Kind: ptypes.CompositionUpdate})
	}
	if inline {
		return 0
	}
	if handledResult {
		// Keep the IME's own composition window up to date, but stop
		// DefWindowProc from re-sending the result as WM_IME_CHAR.
		lp &^= gcsResultStr | gcsResultReadStr | gcsResultClause | gcsResultReadClause
	}
	return defWindowProc(hwnd, msg, wp, lp)
}
