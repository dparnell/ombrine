# browser-go — Architecture & Cross-Package Contracts

A web browser written in **pure Go**. No cgo, no C libraries, no shelling out
to external programs at runtime. Every byte of untrusted input (HTML, CSS, JS,
images, fonts, network data) is parsed by memory-safe Go code.

## Ground rules (all contributors)

* Module path: `browser`. Go toolchain: `go` (1.27, on PATH via ~/.local/bin).
* `CGO_ENABLED=0` always. `go build ./... && go vet ./...` must pass.
* Allowed dependencies: Go standard library and `golang.org/x/{image,text,net}`
  (all pure Go). Nothing else without approval. Never `import "C"`, never
  `unsafe` for parsing, never `os/exec`.
* Untrusted input must never panic the process: parsers return errors or
  recover; recursion depth is bounded; allocations sized from input are capped.
* Each package ships unit tests (`go test ./<pkg>/...`). Keep tests fast (<30s).
* Only edit the packages you own. If you need something from another package
  that does not exist yet, write a minimal local adapter/interface and note it
  in your package's `TODO.md`; don't edit others' code.
* Public APIs listed below are contracts. You may add to them; don't rename or
  remove without updating every caller.

## Package map

| Package | Owner phase | Purpose |
|---|---|---|
| `internal/geom` | done | Point, Rect, affine `Matrix` (canvas a..f layout) |
| `js` | 1 | JavaScript engine: lexer, parser, bytecode compiler, stack VM, object model, builtins, embedding API |
| `js/regexp` | 1 | ECMAScript regular expressions (backtracking, unicode, named groups, lookbehind) |
| `dom` | 1 | DOM tree: Node, Document, Element, Text, Comment, attributes, events (Go-side) |
| `html` | 1 | HTML5 tokenizer + tree builder (WHATWG), fragment parsing, serialization |
| `css` | 1 | CSS syntax, parser, selectors L4, cascade, computed values, media queries |
| `gfx` | 1 | 2D vector rasterizer (paths, AA fill, stroke, gradients, patterns, clip, compositing); DecodeImage wraps imagecodec |
| `imagecodec` | 1 | Our own PNG/APNG, JPEG, GIF, WebP, BMP, ICO decoders + own inflate (no stdlib/x decoders); strict limits, fuzzed |
| `gfx/text` | 1 | Font loading (sfnt via x/image), glyph outlines → gfx paths, shaping basics, line metrics |
| `netload` | 1 | Resource loading: http(s), file, data:, about:; cookies; charset sniffing |
| `platform` | 1 | Window abstraction; `platform/x11` (pure-Go X11 wire protocol), `platform/headless` |
| `layout` | 2 | Box tree, block/inline/float/positioned/flex/grid/table layout, display list painting |
| `svg` | 2 | SVG rendering from DOM subtree onto `gfx` |
| `canvas` | 2 | CanvasRenderingContext2D on `gfx` |
| `webapi` | 2 | JS bindings for DOM/CSSOM/Canvas/events/timers/fetch/XHR/storage, event loop |
| `engine` | 3 | Page pipeline: load → parse → script → style → layout → paint; navigation |
| `cmd/browser` | 3 | GUI browser (X11) and `-headless -o out.png URL` screenshot mode |

## Contracts

### internal/geom
See source. `Matrix{A,B,C,D,E,F}` maps (x,y) → (A·x + C·y + E, B·x + D·y + F).
`m.Mul(n)` applies n first. Units are CSS px; device scale handled by a matrix.

### js — embedding API (package `browser/js`)
Internals (AST, bytecode, VM) are free-form, but the VM must be a real
bytecode interpreter in the SpiderMonkey tradition (compile AST → bytecode,
run on a stack/register VM), not an AST walker. Target: ES2020+ (let/const,
classes, arrow functions, destructuring, spread, template literals, generators,
async/await, Promises, Symbols, Map/Set/WeakMap, Proxy/Reflect, typed arrays,
JSON, RegExp via `js/regexp`, Date, Math, getters/setters, labeled
break/continue, try/catch/finally, strict mode). Must not stack-overflow the Go
process: bounded call depth → RangeError. Supports interrupting a runaway
script (`rt.Interrupt()`).

Minimum public surface (names are binding):

```go
type Runtime struct{ ... }
func New() *Runtime
func (rt *Runtime) RunScript(name, src string) (Value, error)  // classic script; error is *Exception or *SyntaxError
func (rt *Runtime) Global() *Object
func (rt *Runtime) RunJobs()                                    // drain the microtask (promise) queue
func (rt *Runtime) EnqueueJob(func())                           // schedule a microtask
func (rt *Runtime) Interrupt(reason any)                        // makes running code throw ASAP (goroutine-safe)
func (rt *Runtime) Call(fn Value, this Value, args ...Value) (Value, error)
func (rt *Runtime) Construct(fn Value, args ...Value) (Value, error)

// Value is a small tagged value (undefined, null, bool, number, string, symbol, bigint?, object).
type Value struct{ ... }
var Undefined, Null Value
func Bool(bool) Value; func Number(float64) Value; func String(string) Value  // String accepts Go UTF-8, stored as UTF-16-semantic JS string
func (v Value) IsUndefined()/IsNull()/IsObject()/IsString()/IsNumber()/IsBool()/IsCallable() bool
func (v Value) Object() *Object                // nil if not object
func (rt *Runtime) ToString(v Value) (string, error); ToNumber; ToBoolean(v) bool; ToObject
func (v Value) Export() any                    // best-effort Go value (string, float64, bool, nil, map, []any)

type NativeFunc func(rt *Runtime, this Value, args []Value) (Value, error)
func (rt *Runtime) NewObject() *Object
func (rt *Runtime) NewArray(vals ...Value) *Object
func (rt *Runtime) NewFunction(name string, length int, fn NativeFunc) *Object
func (rt *Runtime) NewError(kind ErrorKind, format string, args ...any) error   // returns a throwable *Exception (TypeError, RangeError, ...)
func (rt *Runtime) Throw(v Value) error
func (rt *Runtime) NewPromise() (p *Object, resolve, reject func(Value))

// Host classes for DOM bindings: a constructor function + prototype object
// whose instances carry a Go pointer in an internal slot.
type ClassDef struct {
    Name        string
    Parent      *Class             // inheritance (Node -> Element -> HTMLElement)
    Constructor NativeFunc         // nil => "Illegal constructor" TypeError when called via new
    Length      int
}
func (rt *Runtime) DefineClass(def ClassDef) *Class
func (c *Class) Prototype() *Object; func (c *Class) Ctor() *Object
func (c *Class) Method(name string, length int, fn NativeFunc)
func (c *Class) Accessor(name string, get NativeFunc, set NativeFunc)   // set may be nil (readonly)
func (c *Class) StaticMethod(name string, length int, fn NativeFunc)
func (rt *Runtime) NewHostObject(c *Class, host any) *Object           // wrapper with internal Go pointer
func (o *Object) Host() any                                             // retrieve it (nil for normal objects)

// Exotic host behaviour (NodeList[0], element.dataset.foo, style.cssText, window named props):
type HostHooks interface {
    GetOwn(rt *Runtime, key PropertyKey) (v Value, ok bool, err error)
    SetOwn(rt *Runtime, key PropertyKey, v Value) (handled bool, err error)
    Delete(rt *Runtime, key PropertyKey) (handled bool, err error)
    OwnKeys(rt *Runtime) []PropertyKey
}
func (rt *Runtime) NewExoticObject(c *Class, host any, hooks HostHooks) *Object

func (o *Object) Get(rt *Runtime, key string) (Value, error)
func (o *Object) Set(rt *Runtime, key string, v Value) error
func (o *Object) DefineDataProperty(key string, v Value, writable, enumerable, configurable bool)
func (o *Object) DefineAccessor(key string, get, set *Object, enumerable, configurable bool)
func (o *Object) Value() Value
```
`Exception` implements `error`, has `.Value Value` and a `.Stack string`.
The engine never calls `os.Exit`/prints; `console` is provided by `webapi`.

### js/regexp
```go
type Flags struct{ Global, IgnoreCase, Multiline, DotAll, Unicode, UnicodeSets, Sticky, HasIndices bool }
func Compile(pattern []uint16, flags Flags) (*Regexp, error)   // pattern & input are UTF-16 code units (JS strings)
func (re *Regexp) Exec(input []uint16, start int) *Match        // nil if no match; anchored at start if Sticky, else scans
type Match struct{ Indices [][2]int /* -1,-1 for unmatched groups */; Names map[string]int }
func (re *Regexp) GroupCount() int; func (re *Regexp) GroupNames() []string
```
Must have a step budget / interrupt hook to avoid catastrophic-backtracking hangs
(`ExecContext(ctx, ...)` or `SetStepLimit`).

### dom (package `browser/dom`)
Plain Go tree, no JS knowledge. Key types:
```go
type NodeType int  // ElementNode=1, TextNode=3, CommentNode=8, DocumentNode=9, DocumentTypeNode=10, DocumentFragmentNode=11, ...
type Node struct {
    Type NodeType
    Parent, FirstChild, LastChild, PrevSibling, NextSibling *Node
    OwnerDocument *Document
    // element fields
    Namespace string      // dom.NamespaceHTML / NamespaceSVG / NamespaceMathML
    LocalName string      // lowercase for HTML elements
    Attrs []Attr
    // character data
    Data string
    // misc
    Wrapper any           // JS wrapper cache, owned by webapi
    LayoutData any        // owned by layout
    TemplateContent *Node // <template> contents (DocumentFragment)
}
type Attr struct{ Namespace, Prefix, Name, Value string }
type Document struct{ *Node is embedded or a root *Node; URL; ContentType; Mode (quirks/limited/no); Listeners for mutations }
func (n *Node) AppendChild(c *Node) error; InsertBefore(c, ref *Node) error; RemoveChild(c *Node) error; ReplaceChild
func (n *Node) GetAttribute(name string) (string, bool); SetAttribute(name, value string); RemoveAttribute(name string)
func (n *Node) ID() string; ClassList() []string; HasClass(string) bool
func (n *Node) TextContent() string; SetTextContent(string)
func (d *Document) CreateElement(local string) *Node; CreateElementNS(ns, qname string); CreateTextNode(s string); CreateComment
func (d *Document) GetElementByID(id string) *Node; DocumentElement(); Head(); Body(); Title()
func (n *Node) Walk(fn func(*Node) bool)   // pre-order, return false to skip children
```
Mutation notification: `Document.AddObserver(func(MutationRecord))` so layout
can invalidate and webapi can implement MutationObserver.
Events (Go side): `dom.Event` struct (Type, Target, CurrentTarget, Bubbles,
Cancelable, DefaultPrevented, phase, stop flags, `Detail any`) and
`dom.Dispatch(target *Node, ev *Event, invoke func(listener *Listener, ev *Event))`
implementing capture/target/bubble path; listeners stored per node
(`n.AddEventListener(type string, l *Listener)`, Listener has `Callback any`,
`Capture, Once, Passive bool`). The window is a pseudo-target at the top of
the path supplied by the caller.

### html (package `browser/html`)
```go
func Parse(r io.Reader, opts ParseOptions) (*dom.Document, error)   // full WHATWG tree construction incl. adoption agency, foster parenting, foreign content (svg/math), quirks mode
func ParseFragment(r io.Reader, context *dom.Node) ([]*dom.Node, error)
func Serialize(n *dom.Node) string   // outerHTML; SerializeChildren for innerHTML
type ParseOptions struct{ URL string; ScriptingEnabled bool; OnScript func(script *dom.Node) }  // OnScript is called when </script> is processed so the engine can execute parser-blocking scripts (document.write may be a stub)
```
Charset decoding happens before `Parse` (netload) — input is UTF-8.

### css (package `browser/css`)
Must not import `dom`. Matching works against an interface:
```go
type Element interface {
    LocalName() string; Namespace() string; ID() string
    HasClass(name string) bool
    Attr(name string) (string, bool)          // case per HTML rules
    Parent() Element                          // nil at root
    PrevElementSibling() Element; NextElementSibling() Element
    FirstElementChild() Element; LastElementChild() Element
    IsRoot() bool; IsEmpty() bool              // :empty (no element or non-empty text children)
    State(s ElementState) bool                 // hover, active, focus, focus-visible, focus-within, checked, disabled, enabled, link, visited, target, placeholder-shown...
    Lang() string
}
func ParseStylesheet(src string, baseURL string, origin Origin) *Stylesheet  // never fails; error-recovering
func ParseDeclarations(src string) []Declaration                             // for style="" attribute
func ParseSelector(src string) (SelectorList, error); func (s SelectorList) Matches(e Element) bool
type Engine struct{...}  // holds UA sheet + author sheets, media environment, rule hash index
func NewEngine(ua *Stylesheet) *Engine; (*Engine).SetSheets([]*Stylesheet); SetMedia(MediaEnv{Width, Height, DPR, PrefersDark, Print})
func (e *Engine) Compute(el Element, inline []Declaration, parent *ComputedStyle, pseudo PseudoElement) *ComputedStyle
func DefaultUAStylesheet() *Stylesheet   // HTML UA stylesheet (embedded .css), plus SVG presentation defaults
```
`ComputedStyle` has typed fields for every supported property (display,
position, float, clear, box-sizing, width/height/min/max, margin/padding/border
(width/style/color/radius), inset, z-index, overflow-x/y, color, background
(color, image layers incl. gradients, position/size/repeat/clip/origin),
font (family list, size, weight, style, stretch, line-height), text-align,
text-decoration, text-transform, text-indent, white-space, word-break,
overflow-wrap, letter/word-spacing, vertical-align, list-style, opacity,
visibility, transform + transform-origin, box-shadow, text-shadow, cursor,
flex-* , grid-*, gap, align-*/justify-*, order, table props, content (for
::before/::after), counters, outline, filter (basic), SVG props (fill, stroke,
stroke-*, fill-rule, opacity variants, stop-color, marker, paint-order, etc.),
custom properties (`--x`) with `var()` substitution, `calc()`/min/max/clamp,
`inherit`/`initial`/`unset`/`revert`. Lengths that depend on layout are kept
as `css.Length{Value, Unit}` / percentages and resolved by `layout` via
`l.Resolve(base, fontSize, rootFontSize, viewport)`; font-relative units are
resolved during computation.

### gfx (package `browser/gfx`)
Pure-Go anti-aliased rasterizer over `*image.RGBA` (premultiplied).
```go
type Path struct{...}   // MoveTo, LineTo, QuadTo, CubicTo, ArcTo (canvas semantics), Arc(cx,cy,r,a0,a1,ccw), Ellipse, Rect, RoundRect, Close, Transform(m), Bounds(), Append
type FillRule int       // NonZero, EvenOdd
type Paint interface{}  // Solid(color.RGBA premultiplied or NRGBA), *LinearGradient, *RadialGradient (two-circle canvas semantics), *ConicGradient, *Pattern (image + repeat + matrix). Gradients have stops, spread (pad/repeat/reflect), and a gradient transform.
type StrokeStyle struct{ Width float64; Cap (Butt/Round/Square); Join (Miter/Round/Bevel); MiterLimit float64; Dash []float64; DashOffset float64 }
type Canvas struct{...}
func NewCanvas(img *image.RGBA) *Canvas
func (c *Canvas) Save(); Restore()
func (c *Canvas) SetTransform(m geom.Matrix); Transform() geom.Matrix
func (c *Canvas) ClipPath(p *Path, rule FillRule); ClipRect(r geom.Rect)
func (c *Canvas) SetGlobalAlpha(a float64); SetCompositeOp(op CompositeOp)  // all Porter-Duff + blend modes (multiply, screen, overlay, darken, lighten, ...)
func (c *Canvas) Fill(p *Path, rule FillRule, paint Paint)
func (c *Canvas) Stroke(p *Path, s StrokeStyle, paint Paint)
func (c *Canvas) FillRect(r geom.Rect, paint Paint)        // fast path for axis-aligned
func (c *Canvas) DrawImage(src image.Image, srcRect, dstRect geom.Rect, smooth bool)
func (c *Canvas) SetShadow(Shadow{OffsetX, OffsetY, Blur float64; Color})   // gaussian-ish blur
func (c *Canvas) PushLayer(opacity float64) / PopLayer()   // group opacity / isolation for CSS opacity, SVG groups, masks
func (c *Canvas) PushMask(mask *image.Alpha) / PopMask()
func StrokeToPath(p *Path, s StrokeStyle, tolerance float64) *Path  // reusable stroker (used by SVG hit testing, canvas isPointInStroke)
func (p *Path) Contains(pt geom.Point, rule FillRule) bool
func DecodeImage(r io.Reader) (image.Image, string, error)  // PNG, JPEG, GIF (first frame; DecodeAll for animation), WebP, BMP, ICO via stdlib/x/image; enforce max pixel count
```

### gfx/text
```go
type Face interface{ Metrics() Metrics /*Ascent, Descent, LineGap, XHeight, CapHeight, UnderlinePos/Thickness*/; ... }
type FontDB struct{...}    // embedded Go fonts (x/image/font/gofont) as guaranteed fallback + system fonts discovered by scanning /usr/share/fonts, ~/.fonts (TTF/OTF/TTC parsed by sfnt in pure Go); @font-face web fonts (TTF/OTF/WOFF; WOFF2 if feasible) added at runtime
func (db *FontDB) Match(families []string, weight int, style Style, stretch int) Face   // CSS font matching incl. generic families serif/sans-serif/monospace/system-ui
func Shape(face Face, size float64, s string, opts ShapeOptions) []Glyph  // glyph IDs + advances + kerning; per-rune fallback across faces; letter/word spacing
func (g Glyphs) Path(origin geom.Point) *gfx.Path                       // outlines for gfx fill
func DrawText(c *gfx.Canvas, run ShapedRun, origin geom.Point, paint gfx.Paint)  // with a glyph cache
func Measure(...) width; line breaking helper: BreakOpportunities(s string) []int (UAX #14 subset)
```

### netload
```go
type Loader struct{ Client *http.Client; Jar http.CookieJar; ... }
func (l *Loader) Fetch(ctx context.Context, req Request) (*Response, error)  // http, https, file, data:, about:blank; redirects; size limits; timeouts
type Response struct{ URL *url.URL; Status int; Header http.Header; Body []byte; ContentType, Charset string }
func DecodeHTML(body []byte, contentType string) (string, error)   // BOM / meta charset prescan / Content-Type → UTF-8 via x/text
func DecodeText(body []byte, label string) (string, error)
```

### platform
```go
type Window interface {
    Size() (w, h int)
    Present(img *image.RGBA, dirty image.Rectangle) error
    SetTitle(string); SetCursor(Cursor)
    Events() <-chan Event   // Key, Text input, MouseMove/Down/Up/Wheel, Resize, Close, Expose
    Close() error
}
func Open(title string, w, h int) (Window, error)   // picks x11 when $DISPLAY set; error otherwise
```
`platform/x11` speaks the X11 wire protocol directly over the unix socket
(MIT-MAGIC-COOKIE auth from ~/.Xauthority, PutImage in chunks/BIG-REQUESTS,
keymap → keysym → text, WM_DELETE_WINDOW, clipboard optional). No xgb, no Xlib.
`platform/headless` renders into memory for tests and screenshots.

### layout, svg, canvas, webapi, engine — Phase 2/3
Specified when those phases start; they consume the contracts above.
