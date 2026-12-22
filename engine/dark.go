package engine

// SetForcedDark turns the forced dark reading mode on or off for the page
// and all of its frames (and for documents loaded later). The media
// environment reports prefers-color-scheme: dark while it is on, so pages
// with their own dark theme use it; other pages get their colours remapped
// by style.Resolver.ForcedDark. Goroutine-safe.
func (p *Page) SetForcedDark(on bool) {
	p.post("rendering", func() {
		if p.dark == on {
			return
		}
		p.dark = on
		for _, ds := range p.allDocs() {
			if ds.res == nil || ds.unloaded {
				continue
			}
			ds.res.ForcedDark = on
			ds.res.SetMedia(ds.mediaEnv()) // also drops every cached style
			ds.resGen++                    // relayout and full repaint (drops cached tiles)
		}
		p.invalidate()
	})
}

// ForcedDark reports whether forced dark mode is on (loop goroutine only;
// for tests use Page.Do).
func (d *Doc) ForcedDark() bool { return d.ds != nil && d.ds.p.dark }
