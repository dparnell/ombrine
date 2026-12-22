package regexp

import (
	"strings"
	"sync"
)

// Properties of strings (v-mode only). Exact data for the emoji sequence
// properties is not available offline, so these are reconstructed:
// Emoji_Keycap_Sequence and RGI_Emoji_Tag_Sequence are exact,
// RGI_Emoji_Flag_Sequence uses the ISO 3166 region list plus the extra
// RGI regions, RGI_Emoji_Modifier_Sequence pairs every Emoji_Modifier_Base
// with every modifier, Basic_Emoji is derived from Emoji/Emoji_Presentation,
// and RGI_Emoji_ZWJ_Sequence is empty (see TODO.md).

const rgiRegions = "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ " +
	"CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR " +
	"GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP " +
	"KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT " +
	"MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW " +
	"SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG " +
	"UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW AC CP CQ DG EA EU IC TA UN XK"

var stringProps = sync.OnceValue(func() map[string][][]rune {
	m := map[string][][]rune{}
	var keycap [][]rune
	for _, c := range "#*0123456789" {
		keycap = append(keycap, []rune{c, 0xFE0F, 0x20E3})
	}
	m["Emoji_Keycap_Sequence"] = keycap

	var tags [][]rune
	for _, sub := range []string{"gbeng", "gbsct", "gbwls"} {
		s := []rune{0x1F3F4}
		for _, c := range sub {
			s = append(s, 0xE0000+c)
		}
		tags = append(tags, append(s, 0xE007F))
	}
	m["RGI_Emoji_Tag_Sequence"] = tags

	var flags [][]rune
	for _, r := range strings.Fields(rgiRegions) {
		flags = append(flags, []rune{0x1F1E6 + rune(r[0]-'A'), 0x1F1E6 + rune(r[1]-'A')})
	}
	m["RGI_Emoji_Flag_Sequence"] = flags

	var mods [][]rune
	for _, x := range binarySet("Emoji_Modifier_Base") {
		for c := x.lo; c <= x.hi; c++ {
			for mod := rune(0x1F3FB); mod <= 0x1F3FF; mod++ {
				mods = append(mods, []rune{c, mod})
			}
		}
	}
	m["RGI_Emoji_Modifier_Sequence"] = mods

	var basic [][]rune
	pres := binarySet("Emoji_Presentation")
	comp := binarySet("Emoji_Component")
	for _, x := range pres {
		for c := x.lo; c <= x.hi; c++ {
			if !comp.has(c) {
				basic = append(basic, []rune{c})
			}
		}
	}
	for _, x := range subtract(subtract(binarySet("Emoji"), pres), comp) {
		for c := x.lo; c <= x.hi; c++ {
			basic = append(basic, []rune{c, 0xFE0F})
		}
	}
	m["Basic_Emoji"] = basic
	m["RGI_Emoji_ZWJ_Sequence"] = nil

	var all [][]rune
	for _, k := range []string{"Basic_Emoji", "Emoji_Keycap_Sequence", "RGI_Emoji_Flag_Sequence",
		"RGI_Emoji_Modifier_Sequence", "RGI_Emoji_Tag_Sequence", "RGI_Emoji_ZWJ_Sequence"} {
		all = append(all, m[k]...)
	}
	m["RGI_Emoji"] = all
	return m
})

func stringProperty(name string) ([][]rune, bool) {
	s, ok := stringProps()[name]
	return s, ok
}
