package svg

import (
	"runtime"
	"strings"
	"sync"
	"weak"

	"browser/css"
	"browser/dom"
	"browser/internal/geom"
	"browser/resource"
	"browser/style"
)

// Timeline registry: the engine attaches a document's Timeline to the
// document's style.Resolver, which every rendering entry point (Render,
// HitTest, LinkAt, layout's hooks) already receives. The registry holds
// the resolver weakly, so dropping the resolver drops the entry.

var timelines struct {
	sync.Mutex
	m map[weak.Pointer[style.Resolver]]*Timeline
}

// AttachTimeline makes Render/HitTest calls that receive resolver r use the
// animated values of tl (nil detaches).
func AttachTimeline(r *style.Resolver, tl *Timeline) {
	if r == nil {
		return
	}
	wp := weak.Make(r)
	timelines.Lock()
	defer timelines.Unlock()
	if timelines.m == nil {
		timelines.m = map[weak.Pointer[style.Resolver]]*Timeline{}
	}
	if tl == nil {
		delete(timelines.m, wp)
		return
	}
	if _, ok := timelines.m[wp]; !ok {
		runtime.AddCleanup(r, func(wp weak.Pointer[style.Resolver]) {
			timelines.Lock()
			delete(timelines.m, wp)
			timelines.Unlock()
		}, wp)
	}
	timelines.m[wp] = tl
}

// TimelineFor returns the timeline attached to r, or nil.
func TimelineFor(r *style.Resolver) *Timeline {
	if r == nil {
		return nil
	}
	timelines.Lock()
	defer timelines.Unlock()
	return timelines.m[weak.Make(r)]
}

// DocumentClock is optionally implemented by a resource.Provider passed
// to RenderDocument: it supplies the animation time (seconds since the
// image's timeline started) of a standalone SVG document used as an image,
// so <img src=anim.svg> animates without changes to layout.
type DocumentClock interface {
	SVGDocumentTime(doc *dom.Document) (t float64, ok bool)
}

// image timelines: a small cache of timelines for SVG documents rendered
// as images at explicit times (RenderDocumentAt). Bounded, strong refs.
var imageTimelines struct {
	sync.Mutex
	list []*imageTL
}

type imageTL struct {
	doc     *dom.Document
	tl      *Timeline // nil: the document had no animations at version
	version uint64
}

const maxImageTimelines = 16

// imageSnapshot returns the animation snapshot of doc at document time t.
func imageSnapshot(doc *dom.Document, t float64) *animSnap {
	if doc == nil || !finite(t) {
		return nil
	}
	if t < 0 {
		t = 0
	}
	imageTimelines.Lock()
	var e *imageTL
	for i, x := range imageTimelines.list {
		if x.doc == doc {
			e = x
			// Move to front.
			copy(imageTimelines.list[1:i+1], imageTimelines.list[:i])
			imageTimelines.list[0] = e
			break
		}
	}
	if e != nil && e.tl == nil && e.version != doc.Version {
		e.version = doc.Version
		if HasAnimations(doc) {
			e.tl = NewTimeline()
		}
	}
	if e == nil {
		e = &imageTL{doc: doc, version: doc.Version}
		if HasAnimations(doc) {
			e.tl = NewTimeline()
		}
		imageTimelines.list = append([]*imageTL{e}, imageTimelines.list...)
		if len(imageTimelines.list) > maxImageTimelines {
			imageTimelines.list = imageTimelines.list[:maxImageTimelines]
		}
	}
	imageTimelines.Unlock()
	if e.tl == nil {
		return nil
	}
	tl := e.tl
	// Document time t: the image timeline's clock starts at 0.
	tl.mu.Lock()
	if !tl.started {
		tl.started = true
		tl.origin = 0
	}
	tl.mu.Unlock()
	tl.Update(doc, t)
	return tl.snapshot()
}

// ---------------------------------------------------------------------------
// Animated attribute access for the renderer

type animKey struct {
	n    *dom.Node
	name string
}

// animated returns the animated value of XML attribute name on n.
func (r *renderer) animated(n *dom.Node, name string) (string, bool) {
	if r.anim == nil || n == nil {
		return "", false
	}
	ls := r.anim.attrs[n][name]
	if len(ls) == 0 {
		return "", false
	}
	k := animKey{n, name}
	if v, ok := r.animCache[k]; ok {
		return v, true
	}
	base := n.GetAttr(name)
	if name == "href" {
		base, _ = href(n)
	}
	v := evalLayers(ls, base)
	if r.animCache == nil {
		r.animCache = map[animKey]string{}
	}
	r.animCache[k] = v
	return v, true
}

// getAttr is n.GetAttribute with animated values.
func (r *renderer) getAttr(n *dom.Node, name string) (string, bool) {
	if v, ok := r.animated(n, name); ok {
		return v, true
	}
	return n.GetAttribute(name)
}

// getAttrS is n.GetAttr with animated values.
func (r *renderer) getAttrS(n *dom.Node, name string) string {
	v, _ := r.getAttr(n, name)
	return v
}

// av returns an attribute source for n honoring animation.
func (r *renderer) av(n *dom.Node) attrSource { return attrSource{r, n} }

type attrSource struct {
	r *renderer
	n *dom.Node
}

func (a attrSource) GetAttribute(name string) (string, bool) {
	if a.r == nil {
		return a.n.GetAttribute(name)
	}
	return a.r.getAttr(a.n, name)
}

func (a attrSource) GetAttr(name string) string {
	v, _ := a.GetAttribute(name)
	return v
}

// href is href(n) with animated values.
func (r *renderer) href(n *dom.Node) (string, bool) {
	if v, ok := r.animated(n, "href"); ok {
		return v, true
	}
	return href(n)
}

// motion returns the animateMotion transform of n.
func (r *renderer) motion(n *dom.Node) (geom.Matrix, bool) {
	if r.anim == nil {
		return geom.Identity, false
	}
	ls := r.anim.attrs[n][motionKey]
	if len(ls) == 0 {
		return geom.Identity, false
	}
	return motionMatrix(ls)
}

// baseCSSValue returns a CSS text for the base value of property prop
// (used as the underlying value of to/by/additive animations).
func baseCSSValue(n *dom.Node, prop string, cs *css.ComputedStyle) string {
	if v, ok := n.GetAttribute(prop); ok && strings.TrimSpace(v) != "" {
		return v
	}
	if cs == nil {
		return ""
	}
	color := func(c css.Color) string {
		return aval{kind: avColor, col: [4]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}}.String()
	}
	paint := func(p css.Paint) string {
		switch p.Kind {
		case css.PaintNone:
			return "none"
		case css.PaintColor:
			return color(p.Color)
		}
		return ""
	}
	length := func(l css.Length) string {
		if l.IsAuto() {
			return "auto"
		}
		v := resolveCSS(l, &lenCtx{fontSize: cs.FontSize, rootFontSize: cs.RootFontSize(), vpW: 100, vpH: 100, screenW: 100, screenH: 100}, axisOther)
		return fmtNum(v)
	}
	switch prop {
	case "fill":
		return paint(cs.Fill)
	case "stroke":
		return paint(cs.Stroke)
	case "color":
		return color(cs.Color)
	case "stop-color":
		return color(cs.StopColor)
	case "flood-color":
		return color(cs.FloodColor)
	case "lighting-color":
		return color(cs.LightingColor)
	case "opacity":
		return fmtNum(cs.Opacity)
	case "fill-opacity":
		return fmtNum(cs.FillOpacity)
	case "stroke-opacity":
		return fmtNum(cs.StrokeOpacity)
	case "stop-opacity":
		return fmtNum(cs.StopOpacity)
	case "flood-opacity":
		return fmtNum(cs.FloodOpacity)
	case "stroke-width":
		return length(cs.StrokeWidth)
	case "stroke-dashoffset":
		return length(cs.StrokeDashoffset)
	case "stroke-miterlimit":
		return fmtNum(cs.StrokeMiterlimit)
	case "font-size":
		return fmtNum(cs.FontSize)
	case "letter-spacing", "word-spacing":
		return "0"
	}
	return ""
}

// animatedDecls returns the CSS declarations of animated properties and
// presentation attributes of n, given its unanimated style.
func (st *styler) animatedDecls(n *dom.Node, base *css.ComputedStyle) []css.Declaration {
	r := st.rd
	if r == nil || r.anim == nil {
		return nil
	}
	var out []css.Declaration
	add := func(prop, val string) {
		v := strings.TrimSpace(val)
		if v == "" || strings.ContainsAny(v, "!;{}") {
			return
		}
		if lengthProps[prop] {
			v = addPxUnits(v)
		}
		ds := css.ParseDeclarations(prop + ":" + v)
		out = append(out, ds...)
	}
	for prop, ls := range r.anim.props[n] {
		add(prop, evalLayers(ls, baseCSSValue(n, prop, base)))
	}
	// Animated XML attributes that are presentation/geometry attributes.
	geo := geometryProps[n.LocalName]
	for name := range r.anim.attrs[n] {
		isGeo := false
		for _, g := range geo {
			if g == name {
				isGeo = true
				break
			}
		}
		if !isGeo && !presentationSet[name] && name != "mask" {
			continue
		}
		if _, ok := r.anim.props[n][name]; ok {
			continue
		}
		if v, ok := r.animated(n, name); ok {
			add(name, v)
		}
	}
	return out
}

// snapshotFor returns the animation snapshot for a render call: the
// timeline attached to the caller's resolver, if any.
func snapshotFor(rs *style.Resolver, _ resource.Provider) *animSnap {
	if tl := TimelineFor(rs); tl != nil {
		return tl.snapshot()
	}
	return nil
}
