package layout

import (
	"image"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"browser/gfx"
	"browser/html"
	"browser/internal/geom"
	"browser/resource"
	"browser/style"
)

var randProps = []string{
	"display:block", "display:inline", "display:inline-block", "display:flex", "display:inline-flex", "display:grid",
	"display:table", "display:table-row", "display:table-cell", "display:list-item", "display:none", "display:contents",
	"display:flow-root", "display:table-caption", "display:table-row-group", "display:table-column",
	"float:left", "float:right", "clear:both", "position:relative", "position:absolute", "position:fixed", "position:sticky",
	"top:10px", "left:-5px", "right:20%", "bottom:0", "width:100px", "width:50%", "width:auto", "width:min-content",
	"width:max-content", "width:fit-content", "height:30px", "height:100%", "min-width:200px", "max-width:10px",
	"min-height:50px", "max-height:5px", "margin:10px", "margin:-20px", "margin:auto", "padding:5px", "padding:10%",
	"border:3px solid red", "border:5px dashed blue", "border-radius:10px", "border-collapse:collapse",
	"overflow:hidden", "overflow:auto", "overflow:scroll", "overflow:clip", "white-space:nowrap", "white-space:pre",
	"white-space:pre-wrap", "word-break:break-all", "overflow-wrap:anywhere", "text-align:center", "text-align:justify",
	"text-align:right", "direction:rtl", "vertical-align:top", "vertical-align:middle", "vertical-align:-10px",
	"vertical-align:super", "line-height:0", "line-height:3", "font-size:0", "font-size:40px", "letter-spacing:5px",
	"word-spacing:-10px", "text-indent:50px", "text-transform:uppercase", "text-decoration:underline wavy",
	"text-overflow:ellipsis", "transform:rotate(30deg)", "transform:scale(0)", "transform:matrix(0,0,0,0,0,0)",
	"opacity:0", "opacity:.5", "filter:blur(3px)", "filter:drop-shadow(2px 2px 2px red)", "z-index:-1", "z-index:5",
	"visibility:hidden", "visibility:collapse", "box-shadow:0 0 5px black", "box-shadow:inset 0 0 5px 50px red",
	"background:linear-gradient(red,blue)", "background:radial-gradient(red,blue) 0 0/0 0", "background:conic-gradient(red,blue)",
	"flex:1", "flex-wrap:wrap", "flex-direction:column", "flex-direction:row-reverse", "align-items:baseline",
	"justify-content:space-evenly", "order:-1", "grid-template-columns:repeat(auto-fill,minmax(50px,1fr))",
	"grid-column:span 3", "grid-row:-1/1", "gap:10px", "aspect-ratio:2", "box-sizing:border-box", "columns:2",
	"list-style:inside square", "content:'x'", "outline:2px solid green", "outline-offset:-5px", "cursor:pointer",
	"pointer-events:none", "writing-mode:vertical-rl", "table-layout:fixed", "caption-side:bottom",
	"text-shadow:1px 1px 3px red", "mix-blend-mode:multiply", "isolation:isolate", "clip:rect(0,10px,10px,0)",
	"object-fit:cover", "background-attachment:fixed", "background-repeat:space", "background-size:cover",
}

var randTags = []string{"div", "span", "p", "b", "table", "tr", "td", "th", "ul", "li", "ol", "img", "input", "button",
	"select", "textarea", "br", "wbr", "a", "h1", "pre", "canvas", "svg", "video", "iframe", "hr", "caption", "colgroup",
	"col", "thead", "tbody", "label", "sup", "sub", "details", "summary", "fieldset", "legend", "q", "progress", "meter"}

func randomDoc(rng *rand.Rand) string {
	var sb strings.Builder
	sb.WriteString("<!doctype html><style>*::before{content:counter(x) 'a'} li::marker{color:red} .x::after{content:attr(class) open-quote}</style><body>")
	open := 0
	for i := 0; i < 120; i++ {
		switch rng.Intn(5) {
		case 0, 1:
			tag := randTags[rng.Intn(len(randTags))]
			sb.WriteString("<" + tag)
			if rng.Intn(2) == 0 {
				sb.WriteString(` class=x style="`)
				for k := rng.Intn(5); k >= 0; k-- {
					sb.WriteString(randProps[rng.Intn(len(randProps))] + ";")
				}
				sb.WriteString(`"`)
			}
			if rng.Intn(4) == 0 {
				sb.WriteString(` colspan=3 rowspan=2 width=50 type=checkbox checked value="v"`)
			}
			sb.WriteString(">")
			open++
		case 2:
			if open > 0 {
				sb.WriteString("</" + randTags[rng.Intn(len(randTags))] + ">")
				open--
			}
		default:
			words := []string{"hello ", "world", " ", "שלום ", "مرحبا", "日本語テキスト", "\n", "averyveryverylongwordwithoutbreaks", "\t", "  "}
			sb.WriteString(words[rng.Intn(len(words))])
		}
	}
	return sb.String()
}

func TestRandomDocuments(t *testing.T) {
	n := 300
	if s := os.Getenv("LAYOUT_RANDOM_N"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	if testing.Short() {
		n = 50
	}
	seed := int64(1)
	if s := os.Getenv("LAYOUT_RANDOM_SEED"); s != "" {
		seed, _ = strconv.ParseInt(s, 10, 64)
	}
	rng := rand.New(rand.NewSource(seed))
	img := image.NewRGBA(image.Rect(0, 0, 200, 150))
	for i := 0; i < n; i++ {
		src := randomDoc(rng)
		doc := html.ParseString(src, html.ParseOptions{})
		r := style.NewResolver(doc)
		w := float64(50 + rng.Intn(800))
		tr := Layout(doc, r, resource.Null{}, Viewport{W: w, H: 300, DPR: 1})
		if tr.err != nil {
			t.Fatalf("doc %d: %v\n%s", i, tr.err, src)
		}
		c := gfx.NewCanvas(img)
		c.SetTransform(geom.Scale(0.5, 0.5))
		tr.Paint(c, geom.RectXYWH(0, 0, w, 600))
		tr.HitTest(float64(rng.Intn(400)), float64(rng.Intn(300)))
		walkBoxes(tr.Root, func(b *Box) bool {
			if b.Node != nil {
				tr.ClientRects(b.Node)
				tr.Offset(b.Node)
			}
			return true
		})
		if tr.err != nil {
			t.Fatalf("doc %d (paint): %v\n%s", i, tr.err, src)
		}
	}
}
