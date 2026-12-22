package x11

import (
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// clipState holds CLIPBOARD selection ownership.
type clipState struct {
	mu     sync.Mutex
	owned  bool
	text   string
	notify chan [32]byte // SelectionNotify events routed by the reader
	rmu    sync.Mutex    // serializes ReadClipboard
}

// maxClipboardBytes caps clipboard transfers in both directions (INCR
// transfers are not implemented).
const maxClipboardBytes = 4 << 20

// ErrClipboardEmpty means no client owns the clipboard or the owner could
// not convert it to text.
var ErrClipboardEmpty = errors.New("x11: clipboard empty or not convertible to text")

// WriteClipboard takes ownership of the CLIPBOARD selection with text.
func (w *Window) WriteClipboard(text string) error {
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	w.clip.mu.Lock()
	w.clip.text = text
	w.clip.owned = true
	w.clip.mu.Unlock()
	c := w.c
	if err := c.sendVoid(newReq(opSetSelectionOwner, 0, 12).u32(w.id).u32(w.atoms.clipboard).u32(w.lastEventTime())); err != nil {
		return err
	}
	data, err := c.roundTrip(newReq(opGetSelectionOwner, 0, 4).u32(w.atoms.clipboard))
	if err != nil {
		return err
	}
	if len(data) < 12 || le.Uint32(data[8:]) != w.id {
		w.clip.mu.Lock()
		w.clip.owned = false
		w.clip.mu.Unlock()
		return errors.New("x11: could not acquire clipboard ownership")
	}
	return nil
}

func (w *Window) lastEventTime() uint32 {
	// A stale value is fine (0 means CurrentTime).
	return w.lastTime.Load()
}

// ReadClipboard returns the text content of the CLIPBOARD selection.
func (w *Window) ReadClipboard() (string, error) {
	w.clip.mu.Lock()
	if w.clip.owned {
		t := w.clip.text
		w.clip.mu.Unlock()
		return t, nil
	}
	w.clip.mu.Unlock()
	w.clip.rmu.Lock()
	defer w.clip.rmu.Unlock()
	for _, target := range []uint32{w.atoms.utf8String, atomString} {
		s, err := w.convertSelection(target)
		if err == nil {
			return s, nil
		}
		if err != ErrClipboardEmpty {
			return "", err
		}
	}
	return "", ErrClipboardEmpty
}

func (w *Window) convertSelection(target uint32) (string, error) {
	c := w.c
	// Drain stale notifications.
drain:
	for {
		select {
		case <-w.clip.notify:
		default:
			break drain
		}
	}
	r := newReq(opConvertSelection, 0, 20).u32(w.id).u32(w.atoms.clipboard).u32(target).
		u32(w.atoms.clipProp).u32(0)
	if err := c.sendVoid(r); err != nil {
		return "", err
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	var ev [32]byte
	for {
		select {
		case ev = <-w.clip.notify:
		case <-timer.C:
			return "", errors.New("x11: clipboard owner did not respond")
		case <-c.done:
			return "", ErrClosed
		}
		if le.Uint32(ev[12:]) == w.atoms.clipboard && le.Uint32(ev[16:]) == target {
			break
		}
	}
	prop := le.Uint32(ev[20:])
	if prop != w.atoms.clipProp {
		// None (refused), or a property we did not ask for: the event is
		// written by the selection owner (another client), which must not
		// be able to make us read and delete arbitrary properties of our
		// window.
		return "", ErrClipboardEmpty
	}
	typ, format, value, _, err := c.getProperty(w.id, prop, true, 0, 0, maxClipboardBytes/4)
	if err != nil {
		return "", err
	}
	if len(value) > maxClipboardBytes {
		value = value[:maxClipboardBytes] // more than we asked for
	}
	if typ == w.atoms.incr {
		return "", errors.New("x11: INCR clipboard transfers are not supported")
	}
	if format != 8 {
		return "", ErrClipboardEmpty
	}
	if typ == atomString {
		var sb strings.Builder
		for _, b := range value {
			sb.WriteRune(rune(b))
		}
		return sb.String(), nil
	}
	return strings.ToValidUTF8(string(value), "\uFFFD"), nil
}

func (w *Window) handleSelectionClear(ev [32]byte) {
	if le.Uint32(ev[8:]) != w.id || le.Uint32(ev[12:]) != w.atoms.clipboard {
		return
	}
	w.clip.mu.Lock()
	w.clip.owned = false
	w.clip.text = ""
	w.clip.mu.Unlock()
}

func (w *Window) handleSelectionRequest(ev [32]byte) {
	t := le.Uint32(ev[4:])
	owner := le.Uint32(ev[8:])
	requestor := le.Uint32(ev[12:])
	selection := le.Uint32(ev[16:])
	target := le.Uint32(ev[20:])
	prop := le.Uint32(ev[24:])
	if prop == atomNone {
		prop = target // obsolete clients
	}
	w.clip.mu.Lock()
	owned, text := w.clip.owned, w.clip.text
	w.clip.mu.Unlock()
	c, a := w.c, &w.atoms
	ok := false
	if owner == w.id && selection == a.clipboard && owned && requestor != 0 {
		switch target {
		case a.targets:
			ok = c.changeProperty(propModeReplace, requestor, prop, atomAtom, 32,
				u32list(a.targets, a.utf8String, atomString, a.text)) == nil
		case a.utf8String, a.text:
			if len(text) <= maxClipboardBytes && len(text)+64 < c.maxRequestBytes() {
				ok = c.changeProperty(propModeReplace, requestor, prop, a.utf8String, 8, []byte(text)) == nil
			}
		case atomString:
			if len(text) <= maxClipboardBytes && len(text)+64 < c.maxRequestBytes() {
				ok = c.changeProperty(propModeReplace, requestor, prop, atomString, 8, latin1(text)) == nil
			}
		}
	}
	var n [32]byte
	n[0] = evSelectionNotify
	le.PutUint32(n[4:], t)
	le.PutUint32(n[8:], requestor)
	le.PutUint32(n[12:], selection)
	le.PutUint32(n[16:], target)
	if ok {
		le.PutUint32(n[20:], prop)
	}
	if requestor != 0 {
		c.sendEvent(false, requestor, 0, n)
	}
}
