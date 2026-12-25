package rs2

import "strings"

// The upper halves of the PC code pages OS/2 text uses.
const (
	cp850 = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜø£Ø×ƒáíóúñÑªº¿®¬½¼¡«»░▒▓│┤ÁÂÀ©╣║╗╝¢¥┐└┴┬├─┼ãÃ╚╔╩╦╠═╬¤ðÐÊËÈıÍÎÏ┘┌█▄¦Ì▀ÓßÔÒõÕµþÞÚÛÙýÝ¯´\u00ad±‗¾¶§÷¸°¨·¹³²■\u00a0"
	cp437 = "ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0"
)

// lookalikes stand for characters the code page lacks.
var lookalikes = strings.NewReplacer(
	"\u2018", "'", "\u2019", "'", "\u201a", "'", "\u2032", "'",
	"\u201c", `"`, "\u201d", `"`, "\u201e", `"`, "\u2033", `"`,
	"\u2010", "-", "\u2011", "-", "\u2012", "-", "\u2013", "-", "\u2212", "-", "\u2014", "--", "\u2015", "--",
	"\u2026", "...", "\u2022", "*", "\u25cf", "*", "\u2122", "TM", "\u20ac", "EUR",
	"\u2190", "<-", "\u2192", "->", "\u2002", " ", "\u2003", " ", "\u2009", " ", "\u202f", " ",
	"\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "")

// codepage is one of them, both ways.
type codepage struct {
	high [128]rune
	back map[rune]byte
}

func newCodepage(cp uint32) *codepage {
	t := cp850
	if cp == 437 {
		t = cp437
	}
	c := &codepage{back: map[rune]byte{}}
	i := 0
	for _, r := range t {
		c.high[i] = r
		c.back[r] = byte(0x80 + i)
		i++
	}
	return c
}

func (c *codepage) decode(b []byte) string {
	var s strings.Builder
	for _, x := range b {
		if x < 0x80 {
			s.WriteByte(x)
		} else {
			s.WriteRune(c.high[x-0x80])
		}
	}
	return s.String()
}

func (c *codepage) encode(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 0x80 {
			out = append(out, byte(r))
		} else if b, ok := c.back[r]; ok {
			out = append(out, b)
		} else if l := lookalikes.Replace(string(r)); l != string(r) {
			out = append(out, l...)
		} else {
			out = append(out, '?')
		}
	}
	return out
}
