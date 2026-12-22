package engine

import (
	"image"
	"strings"

	"browser/dom"
	htmlp "browser/html"
	"browser/webapi"
)

// The webapi glue: the engine's script window is a *webapi.Window whose
// Host is the engine's per-document host.

func init() {
	windowFactory = newWebWindow
	AdaptEvent = adaptEvent
}

type webWindow struct {
	*webapi.Window
	h *host
}

func newWebWindow(h *host) scriptWindow {
	p := h.ds.p
	w := webapi.NewWindow(webHost{h}, webapi.Options{
		TimeLimit:        p.cfg.ScriptTimeLimit,
		UserAgent:        p.loader.UserAgent,
		DevicePixelRatio: p.dpr,
	})
	ds := h.ds
	w.OnScriptInserted = func(el *dom.Node) { ds.prepareScript(el, false) }
	w.OnImageRequest = func(el *dom.Node) { ds.updateImage(el) }
	w.OnStylesheetChange = func(el *dom.Node) { ds.linkChanged(el) }
	return &webWindow{Window: w, h: h}
}

func (w *webWindow) CanvasBitmap(n *dom.Node) *image.RGBA {
	if cb, ok := any(w.Window).(interface {
		CanvasBitmap(n *dom.Node) *image.RGBA
	}); ok {
		return cb.CanvasBitmap(n)
	}
	return nil
}

func (w *webWindow) SetParser(p *htmlp.Parser) { w.Window.SetParser(p) }

// FirePopState is used by same-document history traversal.
func (w *webWindow) FirePopStateURL(state any, newURL string) { w.Window.PopState(state, newURL) }

func (w *webWindow) FireScroll(n *dom.Node) { w.Window.FireScroll(n) }

// webHost adapts *host to webapi.Host and its optional extensions.
type webHost struct{ *host }

func (h webHost) PushState(state any, title, url string, replace bool) {
	_ = h.host.PushState(state, title, url, replace)
}

func (h webHost) Storage(session bool) webapi.Storage { return h.host.Storage(session) }

func (h webHost) SubmitForm(s webapi.FormSubmission) {
	ds := h.ds
	if strings.EqualFold(s.Target, "_blank") && ds.p.cfg.OnOpenTab != nil && !strings.EqualFold(s.Method, "post") {
		ds.p.cfg.OnOpenTab(s.Action)
		return
	}
	h.host.NavigatePost(s.Action, s.Body, s.ContentType)
}

func (h webHost) FocusChanged(el *dom.Node) { h.ds.focusChangedByScript(el) }

// adaptEvent converts the engine's event details to webapi.EventData.
func adaptEvent(ev *dom.Event) {
	switch d := ev.Detail.(type) {
	case *MouseDetail:
		ev.Detail = &webapi.EventData{
			Detail: d.Detail, ScreenX: d.ScreenX, ScreenY: d.ScreenY, ClientX: d.ClientX, ClientY: d.ClientY,
			MovementX: d.MovementX, MovementY: d.MovementY, Button: d.Button, Buttons: d.Buttons,
			CtrlKey: d.Ctrl, ShiftKey: d.Shift, AltKey: d.Alt, MetaKey: d.Meta,
			PointerID: d.PointerID, Width: 1, Height: 1, PointerType: d.PointerType, IsPrimary: d.IsPrimary,
			DeltaX: d.DeltaX, DeltaY: d.DeltaY, DeltaZ: d.DeltaZ, DeltaMode: d.DeltaMode,
		}
		if strings.HasPrefix(ev.Type, "pointer") && d.Buttons != 0 {
			ev.Detail.(*webapi.EventData).Pressure = 0.5
		}
	case *KeyDetail:
		ev.Detail = &webapi.EventData{Key: d.Key, Code: d.Code, Location: d.Location, Repeat: d.Repeat,
			CtrlKey: d.Ctrl, ShiftKey: d.Shift, AltKey: d.Alt, MetaKey: d.Meta, KeyCode: d.KeyCode, CharCode: d.CharCode}
	case *InputDetail:
		ev.Detail = &webapi.EventData{InputType: d.InputType, Data: d.Data, HasData: d.HasData, IsComposing: d.IsComposing}
	case *HashDetail:
		ev.Detail = &webapi.EventData{OldURL: d.OldURL, NewURL: d.NewURL}
	case *dom.Node:
		if ev.Interface == "SubmitEvent" {
			ev.Detail = &webapi.EventData{Submitter: d}
		}
	case nil:
		if ev.Interface == "FocusEvent" {
			ev.Detail = &webapi.EventData{}
		}
	}
}
