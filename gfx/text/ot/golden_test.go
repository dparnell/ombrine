package ot

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/golden_shaping.txt with current output")

// goldenCase is one line of testdata/golden_shaping.txt:
//
//	font-path|face-index|options|text|expected
//
// options: comma-separated rtl, lang=xx, script=Xxxx, feat=tag:value.
// expected is in hb-shape notation: [glyphname=cluster@dx,dy+advance|...]
// (font units, logical byte clusters, visual order).
type goldenCase struct {
	font, opts, text, want string
	index                  int
}

var goldenInputs = []struct{ font, opts, text string }{
	// Latin: kerning, ligatures, composition, mark positioning
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "", "AVATAR Typography"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "", "office ffi fl"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "feat=liga:0,feat=kern:0", "office AV"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "", "e\u0301 a\u0308\u0323 q\u0303"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSerif.ttf", "", "Tŷ Wáter"},
	{"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf", "", "AVATAR LT Yo"},
	{"/usr/share/fonts/truetype/lato/Lato-Regular.ttf", "", "fi fl ffi"},
	// Arabic joining, lam-alef, marks
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "rtl", "مرحبا بالعالم"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "rtl", "لا إله"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "rtl", "بِسْمِ"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "rtl", "سلام عليكم"},
	{"/usr/share/fonts/truetype/freefont/FreeSans.ttf", "rtl", "ܫܠܡܐ"},
	// Hebrew marks
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "rtl", "שָׁלוֹם"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "rtl", "בְּרֵאשִׁית"},
	// Indic
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "हिन्दी"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "कर्म धर्म्य र्कि"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "क्षत्रिय श्री द्ध"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "क़ ि"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "রবীন্দ্রনাথ কৌ ক্র"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "தமிழ் தொ"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "ਪੰਜਾਬੀ ગુજરાતી"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "ಕನ್ನಡ മലയാളം ଓଡ଼ିଆ"},
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "සිංහල"},
	// Thai
	{"/usr/share/fonts/truetype/freefont/FreeSerif.ttf", "", "สวัสดี น้ำ"},
	{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "", "ກິນ ນ້ຳ"},
	// Hangul
	{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "", "한국어 \u1112\u1161\u11AB"},
	// Emoji (CBDT font, GSUB ligatures for sequences)
	{"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf", "", "😀👍🏽👨\u200d👩\u200d👧🇫🇷1\uFE0F\u20E3"},
}

func parseOpts(s string) Params {
	var p Params
	for _, o := range strings.Split(s, ",") {
		switch {
		case o == "rtl":
			p.RTL = true
		case strings.HasPrefix(o, "lang="):
			p.Language = o[5:]
		case strings.HasPrefix(o, "script="):
			p.Script = Script(o[7:])
		case strings.HasPrefix(o, "feat="):
			kv := strings.SplitN(o[5:], ":", 2)
			v := 1
			if len(kv) == 2 {
				fmt.Sscan(kv[1], &v)
			}
			p.Features = append(p.Features, FeatureSetting{Tag: kv[0], Value: v})
		}
	}
	return p
}

const goldenFile = "testdata/golden_shaping.txt"

func readGolden(t *testing.T) map[string]string {
	m := map[string]string{}
	f, err := os.Open(goldenFile)
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) != 4 {
			t.Fatalf("bad golden line %q", line)
		}
		m[p[0]+"\t"+p[1]+"\t"+p[2]] = p[3]
	}
	return m
}

// TestGoldenShaping compares glyph names, clusters, advances and offsets
// on installed system fonts against reviewed expectations. Cases whose
// font is missing are skipped.
func TestGoldenShaping(t *testing.T) {
	golden := readGolden(t)
	var out []string
	fonts := map[string]*testFont{}
	ran := 0
	for _, in := range goldenInputs {
		if _, err := os.Stat(in.font); err != nil {
			continue
		}
		tf := fonts[in.font]
		if tf == nil {
			idx := 0
			if strings.HasSuffix(in.font, ".ttc") {
				idx = 1 // Noto Sans CJK KR in the collection's usual order is index 1 (JP=0)
			}
			tf = loadTestFont(t, in.font, idx)
			fonts[in.font] = tf
		}
		got := tf.hbFormat(tf.shape(in.text, parseOpts(in.opts)))
		key := in.font + "\t" + in.opts + "\t" + in.text
		out = append(out, key+"\t"+got)
		ran++
		if *updateGolden {
			continue
		}
		want, ok := golden[key]
		if !ok {
			t.Errorf("no golden for %q (%s); run go test -run TestGoldenShaping -update", in.text, in.font)
			continue
		}
		if got != want {
			t.Errorf("%s %q:\n got %s\nwant %s", in.font, in.text, got, want)
		}
	}
	if ran == 0 {
		t.Skip("no test fonts installed")
	}
	if *updateGolden {
		data := "# Generated by go test -run TestGoldenShaping -update; reviewed by eye and by rendering.\n" + strings.Join(out, "\n") + "\n"
		if err := os.WriteFile(goldenFile, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
