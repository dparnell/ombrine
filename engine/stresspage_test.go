package engine

import (
	"fmt"
	"strings"
)

// stressPage returns a deterministic page that exercises the whole
// pipeline: hundreds of selectors (class, descendant, child, sibling,
// attribute, :nth-child, :not, pseudo-elements, custom properties), flex,
// grid and table layout, multilingual text (Latin, Greek, Cyrillic, CJK,
// Arabic/Hebrew RTL, Devanagari, emoji), inline SVG and <canvas>. cards
// controls the size; 100 cards give about 5k elements.
func stressPage(cards int) string {
	palette := []string{"#204060", "#9b3154", "#2f7046", "#805b18", "#604090", "#17677a", "#80402a", "#425b91"}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Pipeline stress</title><style>
:root { --gap: 7px; --ink: #18202a; --paper: #f7f5ef }
* { box-sizing: border-box }
body { margin: 0; color: var(--ink); background: var(--paper); font: 15px/1.35 sans-serif }
#root { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--gap); padding: 12px }
.cluster { display: contents }
.card { min-width: 0; padding: 6px; border: 1px solid #789; background: white; border-radius: 4px }
.card:nth-child(3n+1) { border-width: 2px }
.card:nth-child(4n+2) { background: #eef4fa }
.card:hover { outline: 2px solid orange }
.card > header { display: flex; justify-content: space-between; align-items: baseline; font-weight: bold }
.card > header a::after { content: " \2192"; color: #888 }
.card[data-kind~=even] header + p span.em { color: #315a91; font-style: italic }
.card[data-kind^=odd] p { text-align: justify }
.card ul { display: grid; grid-template-columns: 1fr 1fr; margin: 3px 0; padding-left: 18px }
.card li:first-child { font-weight: bold }
.card li:not(:first-child) { color: #354052 }
.card li:nth-last-child(2)::marker { color: red }
.card table { width: 100%; border-collapse: collapse }
.card td { padding: 1px 2px; border-bottom: 1px solid #ccd }
.card tr:nth-child(even) td { background: #f4f4f8 }
.card td:empty::before { content: "-" }
.card svg { width: 100%; height: 54px; background: #f8f8ff }
.card canvas { width: 100%; height: 40px; display: block }
.row { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px }
.row > .pill { flex: 1 1 40px; padding: 2px 4px; border-radius: 8px; background: #e3e8f0; font-size: 12px; box-shadow: 0 1px 2px rgba(0,0,0,.2) }
.row > .pill:nth-of-type(odd) { background: linear-gradient(#fff, #dde) }
.rtl { direction: rtl; unicode-bidi: isolate; font-size: 13px }
.cjk { line-break: strict; word-break: normal }
p::first-line { letter-spacing: .2px }
@media (min-width: 700px) { .card p { line-height: 1.25 } }
@media (max-width: 400px) { .card { display: none } }
`)
	for i := 0; i < 160; i++ {
		fmt.Fprintf(&b, ".tone%d .depth3 > span[data-slot='%d'] { color: %s; margin-left: %dpx }\n",
			i%96, i%7, palette[i%len(palette)], i%5)
	}
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&b, "#root > .cluster:nth-child(%d) .card:not(.tone%d) .depth%d span:nth-child(%dn+%d) { font-weight: %d }\n",
			i%9+1, i%96, i%3+1, i%4+2, i%3, 400+100*(i%3))
	}
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, ".c%d > .pill[data-n$='%d'] ~ .pill { text-decoration: underline dotted %s }\n", i, i%10, palette[i%len(palette)])
	}
	b.WriteString("</style></head><body><main id=\"root\">")
	const svg = `<svg viewBox="0 0 240 54" aria-label="chart"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1">` +
		`<stop offset="0" stop-color="#4a8"/><stop offset="1" stop-color="#426"/></linearGradient></defs>` +
		`<path d="M2 49 C35 2 65 2 92 45 S150 8 178 42 S220 4 238 30" fill="none" stroke="url(#g)" stroke-width="3"/>` +
		`<path d="M2 50 L25 33 L48 44 L70 15 L95 38 L120 7 L145 42 L170 18 L195 35 L238 4 L238 52 L2 52 Z" fill="#79a6d244"/>` +
		`<circle cx="200" cy="20" r="9" fill="#d84" stroke="#333"/><text x="8" y="18" font-size="12" font-weight="bold">SVG 0123456789</text></svg>`
	texts := []string{
		"Latin ligatures office fluff and wrapping; Ελληνικά· Русский текст; symbols ★→∞ and emoji 🙂🚀.",
		"日本語の改行と漢字のテキスト、中文排版测试，한국어 문장도 포함합니다。",
		"हिन्दी देवनागरी लिपि में पाठ, संयुक्ताक्षर क्ष त्र ज्ञ.",
	}
	for i := 0; i < cards; i++ {
		if i%20 == 0 {
			b.WriteString(`<section class="cluster">`)
		}
		kind := "odd dense"
		if i%2 == 0 {
			kind = "even dense"
		}
		fmt.Fprintf(&b, `<article class="card tone%d" data-kind="%s"><header><span>Card %d</span><a href="#item%d">link</a></header>`,
			i*17%96, kind, i, i)
		b.WriteString(`<div class="depth1"><div class="depth2"><div class="depth3">`)
		for s := 0; s < 7; s++ {
			fmt.Fprintf(&b, `<span data-slot="%d">s%d </span>`, s, s)
		}
		b.WriteString(`</div></div></div>`)
		cls := ""
		if i%3 == 1 {
			cls = ` class="cjk"`
		}
		fmt.Fprintf(&b, `<p id="item%d"%s>%s <span class="em">Repeated selector and line-breaking workload.</span></p>`, i, cls, texts[i%3])
		if i%4 == 3 {
			b.WriteString(`<p class="rtl">العربية: نص تجريبي للتخطيط. עברית: טקסט לבדיקה 123.</p>`)
		}
		b.WriteString(`<ul><li>alpha<li>beta<li>gamma<li>delta<li>epsilon<li>zeta</ul>`)
		fmt.Fprintf(&b, `<div class="row c%d">`, i%60)
		for k := 0; k < 4; k++ {
			fmt.Fprintf(&b, `<span class="pill" data-n="%d">p%d</span>`, i*4+k, k)
		}
		b.WriteString(`</div><table><tbody>`)
		for r := 0; r < 5; r++ {
			b.WriteString("<tr>")
			for c := 0; c < 4; c++ {
				if (i+r+c)%11 == 0 {
					b.WriteString("<td></td>")
				} else {
					fmt.Fprintf(&b, "<td>%d.%d.%d</td>", i, r, c)
				}
			}
			b.WriteString("</tr>")
		}
		b.WriteString(`</tbody></table>`)
		if i%8 == 0 {
			b.WriteString(svg)
		}
		if i%25 == 12 {
			fmt.Fprintf(&b, `<canvas id="cv%d" width="240" height="40"></canvas>`, i)
		}
		b.WriteString(`</article>`)
		if i%20 == 19 || i == cards-1 {
			b.WriteString(`</section>`)
		}
	}
	b.WriteString(`</main><script>
for (const c of document.querySelectorAll("canvas")) {
  const g = c.getContext("2d");
  g.fillStyle = "#cde"; g.fillRect(0, 0, 240, 40);
  g.fillStyle = "#357"; g.beginPath(); g.arc(20, 20, 15, 0, 6.283); g.fill();
  g.fillText("canvas " + c.id, 45, 25);
}
</script></body></html>`)
	return b.String()
}
