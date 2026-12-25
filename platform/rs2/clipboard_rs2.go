//go:build rs2

package rs2

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"browser/platform/internal/ptypes"
)

const maxClipboard = 64 << 20

// unicodeFormat is the format Mozilla's programs for OS/2 use for text:
// UTF-16, ended by a 0.
func unicodeFormat() uintptr {
	n := lowText("text/unicode")
	defer n.free()
	return uintptr(u32(winAddAtom, uintptr(u32(winQueryAtomTable)), n.p))
}

const cfText = 1

// ReadClipboard implements platform.Clipboard.
func (w *Window) ReadClipboard() (string, error) {
	var text string
	var err error
	if e := w.call(func() {
		if u32(winOpenClipbrd, w.hab) == 0 {
			err = errors.New("rs2: the clipboard cannot be opened")
			return
		}
		defer winCloseClipbrd.Call(w.hab)
		if p := uintptr(u32(winQueryClipbrdData, w.hab, unicodeFormat())); p != 0 {
			var u []uint16
			for i := uintptr(0); i < maxClipboard && *at[uint16](p, i) != 0; i += 2 {
				u = append(u, *at[uint16](p, i))
			}
			text = string(utf16.Decode(u))
		} else if p := uintptr(u32(winQueryClipbrdData, w.hab, cfText)); p != 0 {
			var b []byte
			for i := uintptr(0); i < maxClipboard && *at[byte](p, i) != 0; i++ {
				b = append(b, *at[byte](p, i))
			}
			text = cp().decode(b)
		}
	}); e != nil {
		return "", e
	}
	return strings.ReplaceAll(text, "\r\n", "\n"), err
}

// WriteClipboard implements platform.Clipboard.
func (w *Window) WriteClipboard(text string) error {
	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	if len(text) > maxClipboard {
		return errors.New("rs2: too much text for the clipboard")
	}
	wide := utf16.Encode([]rune(text + "\x00"))
	var err error
	if e := w.call(func() {
		if u32(winOpenClipbrd, w.hab) == 0 {
			err = errors.New("rs2: the clipboard cannot be opened")
			return
		}
		defer winCloseClipbrd.Call(w.hab)
		winEmptyClipbrd.Call(w.hab)
		give := func(format uintptr, b []byte) {
			// The clipboard's owner, PM, gets the memory.
			const giveableReadWriteCommit, cfiPointer = 0x213, 0x400
			p := w.scratch.p + sWord
			if u32(dosAllocSharedMem, p, 0, uintptr(len(b)), giveableReadWriteCommit) != 0 {
				err = errors.New("rs2: no shared memory for the clipboard")
				return
			}
			m := uintptr(*at[uint64](p, 0))
			copy(unsafe.Slice((*byte)(ptr(m)), len(b)), b)
			winSetClipbrdData.Call(w.hab, m, format, cfiPointer)
		}
		give(cfText, append(cp().encode(text), 0))
		give(unicodeFormat(), unsafe.Slice((*byte)(unsafe.Pointer(&wide[0])), len(wide)*2))
	}); e != nil {
		return e
	}
	return err
}

// --- File dialogs ---

// fileDlg is a FILEDLG with 64-bit pointers.
type fileDlg struct {
	CbSize, Fl, User uint32
	Return, SRC      int32
	_                uint32
	Title, OK, Proc  uint64
	Type, Types      uint64
	Drive, Drives    uint64
	Mod              uint32
	File             [260]byte
	Files            uint64
	Count            uint32
	DlgID            uint16
	X, Y, EAType     int16
}

// OpenFileDialog implements platform.FileDialoger with PM's dialog, which
// chooses one file; the browser has its own for folders and several files.
func (w *Window) OpenFileDialog(o ptypes.OpenFileOptions, reply func([]string, error)) {
	if o.Directory || o.Multiple {
		go reply(nil, ptypes.ErrNoFileDialog)
		return
	}
	pattern := "*"
	if len(o.Filters) > 0 && len(o.Filters[0].Patterns) == 1 {
		pattern = o.Filters[0].Patterns[0]
	}
	w.fileDialog(o.Title, "~Open", filepath.Join(startDir(o.Dir), pattern), false, func(p string, err error) {
		if p == "" {
			reply(nil, err)
		} else {
			reply([]string{p}, nil)
		}
	})
}

// SaveFileDialog implements platform.FileDialoger.
func (w *Window) SaveFileDialog(o ptypes.SaveFileOptions, reply func(string, error)) {
	w.fileDialog(o.Title, "~Save", filepath.Join(startDir(o.Dir), o.Name), true, reply)
}

func startDir(dir string) string {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	return dir
}

func (w *Window) fileDialog(title, ok, file string, save bool, reply func(string, error)) {
	if !w.do(func() {
		path, err := w.runFileDialog(title, ok, file, save)
		go reply(path, err)
	}) {
		go reply("", ErrClosed)
	}
}

func (w *Window) runFileDialog(title, ok, file string, save bool) (string, error) {
	const (
		fdsCenter, fdsOpen, fdsSaveAs, fdsEnableFileLB = 0x1, 0x100, 0x200, 0x8
		didOK                                          = 1
	)
	name := []byte(file) // (file names are bytes to Go too)
	l := newLow(4096)
	if l.p == 0 || len(name) > 259 {
		l.free()
		return "", ptypes.ErrNoFileDialog
	}
	defer l.free()
	t, k := lowText(title), lowText(ok)
	defer t.free()
	defer k.free()
	d := at[fileDlg](l.p, 0)
	*d = fileDlg{CbSize: uint32(unsafe.Sizeof(*d)), Fl: fdsCenter | fdsOpen, Title: uint64(t.p), OK: uint64(k.p), EAType: -1}
	if save {
		d.Fl = fdsCenter | fdsSaveAs | fdsEnableFileLB
	}
	copy(d.File[:], name)
	if u32(winFileDlg, hwndDesktop, w.frame, l.p) == 0 {
		return "", ptypes.ErrNoFileDialog
	}
	winSetFocus.Call(hwndDesktop, w.client)
	if d.Return != didOK {
		return "", nil
	}
	b := d.File[:]
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	p := string(b)
	if save {
		if _, err := os.Stat(p); err == nil && !w.confirm(title, p+" exists. Replace it?") {
			return "", nil
		}
	}
	return p, nil
}

var winMessageBox = pmwin.NewProc("WinMessageBox")

func (w *Window) confirm(title, text string) bool {
	const mbYesNo, mbQuestion, mbMoveable, mbidYes = 0x4, 0x10, 0x4000, 6
	t, c := lowText(title), lowText(text)
	defer t.free()
	defer c.free()
	return u32(winMessageBox, hwndDesktop, w.frame, c.p, t.p, 0, mbYesNo|mbQuestion|mbMoveable) == mbidYes
}
