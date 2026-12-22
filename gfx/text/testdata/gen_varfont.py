#!/usr/bin/env python3
"""Generate the variable test fonts and fontTools reference data used by
gfx/text/otvar and gfx/text/variable_test.go.

Run at development time only (tests never run Python):

    python3 gfx/text/testdata/gen_varfont.py gfx/text/testdata

Outputs (in the given directory):
    otvar_hvar.ttf    wght 100..900 (default 400, avar mapping 700->650
                      design) and wdth 75..125; gvar (shared tuples,
                      intermediate region, private/shared points, IUP),
                      HVAR, MVAR, avar, named instances.
    otvar_nohvar.ttf  the same font without HVAR (advances come from gvar
                      phantom points).
    otvar_expected.json  fontTools reference: normalized coordinates and
                      per-glyph instanced points / advances (computed with
                      fontTools.varLib.instancer, i.e. rounded to integer
                      font units), plus MVAR-affected metrics.
"""

import io
import json
import os
import sys

from fontTools.designspaceLib import AxisDescriptor, DesignSpaceDocument, InstanceDescriptor, SourceDescriptor
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont
from fontTools.ttLib.tables._g_l_y_f import USE_MY_METRICS
from fontTools import varLib
from fontTools.varLib import instancer
from fontTools.varLib.models import normalizeLocation, piecewiseLinearMap

ORDER = [".notdef", "space", "A", "B", "I", "O", "C", "E"]
CMAP = {ord(" "): "space", ord("A"): "A", ord("B"): "B", ord("I"): "I", ord("O"): "O", ord("C"): "C", ord("E"): "E"}


def stem_for(wght):
    # deliberately non-linear at the 650 master (intermediate region)
    return {100: 30, 400: 90, 650: 170, 900: 210}[wght]


def build_master(wght, wdth):
    stem = stem_for(wght)
    k = wdth / 100.0
    sb = round(50 * k)
    glyphs = {}
    adv = {}

    # .notdef: box with counter
    p = TTGlyphPen(None)
    w = round(500 * k)
    p.moveTo((sb, 0)); p.lineTo((sb, 700)); p.lineTo((sb + w, 700)); p.lineTo((sb + w, 0)); p.closePath()
    t = max(10, stem // 2)
    p.moveTo((sb + t, t)); p.lineTo((sb + w - t, t)); p.lineTo((sb + w - t, 700 - t)); p.lineTo((sb + t, 700 - t)); p.closePath()
    glyphs[".notdef"] = p.glyph(); adv[".notdef"] = w + 2 * sb

    # space: empty, advance varies
    glyphs["space"] = TTGlyphPen(None).glyph(); adv["space"] = round((200 + stem) * k)

    # I: a stem
    p = TTGlyphPen(None)
    p.moveTo((sb, 0)); p.lineTo((sb, 700)); p.lineTo((sb + stem, 700)); p.lineTo((sb + stem, 0)); p.closePath()
    glyphs["I"] = p.glyph(); adv["I"] = stem + 2 * sb

    # A: triangle with a counter
    p = TTGlyphPen(None)
    aw = round(600 * k) + stem
    p.moveTo((sb, 0)); p.lineTo((sb + aw // 2, 700)); p.lineTo((sb + aw, 0)); p.closePath()
    p.moveTo((sb + aw // 2, 700 - 3 * stem)); p.lineTo((sb + aw - 2 * stem, 2 * stem // 3)); p.lineTo((sb + 2 * stem, 2 * stem // 3)); p.closePath()
    glyphs["A"] = p.glyph(); adv["A"] = aw + 2 * sb

    # B: stem plus quadratic bowls (several consecutive off-curve points)
    p = TTGlyphPen(None)
    bw = round(450 * k) + stem
    p.moveTo((sb, 0)); p.lineTo((sb, 700)); p.lineTo((sb + bw // 2, 700))
    p.qCurveTo((sb + bw, 700), (sb + bw, 525), (sb + bw // 2, 360))
    p.qCurveTo((sb + bw + 20, 340), (sb + bw + 20, 0), (sb + bw // 2, 0))
    p.closePath()
    glyphs["B"] = p.glyph(); adv["B"] = bw + 20 + 2 * sb

    # O: two all-off-curve contours (implied on-curve points only)
    p = TTGlyphPen(None)
    ow = round(600 * k) + stem
    p.qCurveTo((sb, 0), (sb, 700), (sb + ow, 700), (sb + ow, 0), None); p.closePath()
    p.qCurveTo((sb + stem, stem), (sb + ow - stem, stem), (sb + ow - stem, 700 - stem), (sb + stem, 700 - stem), None); p.closePath()
    glyphs["O"] = p.glyph(); adv["O"] = ow + 2 * sb

    # C: composite of I and a sheared, scaled I (2x2 transform)
    p = TTGlyphPen(glyphs)
    p.addComponent("I", (1, 0, 0, 1, 0, 0))
    p.addComponent("I", (0.5, 0, 0.25, 0.75, stem + 2 * sb, 100 + stem // 2))
    glyphs["C"] = p.glyph(); adv["C"] = 2 * stem + 4 * sb + 120

    # E: composite of B with USE_MY_METRICS and a varying offset
    p = TTGlyphPen(glyphs)
    p.addComponent("B", (1, 0, 0, 1, stem // 3, 0))
    g = p.glyph()
    g.components[0].flags |= USE_MY_METRICS
    glyphs["E"] = g; adv["E"] = adv["B"]

    fb = FontBuilder(1000, isTTF=True)
    fb.setupGlyphOrder(ORDER)
    fb.setupCharacterMap(CMAP)
    fb.setupGlyf(glyphs)
    glyf = fb.font["glyf"]
    metrics = {}
    for n in ORDER:
        gg = glyf[n]
        gg.recalcBounds(glyf)
        metrics[n] = (adv[n], getattr(gg, "xMin", 0))
    fb.setupHorizontalMetrics(metrics)
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({"familyName": "Otvar Test", "styleName": "Regular"})
    fb.setupOS2(sTypoAscender=800, sTypoDescender=-200, sTypoLineGap=0, usWinAscent=900, usWinDescent=250,
                sxHeight=480 + (wght - 400) // 10, sCapHeight=700 + (wght - 400) // 20, version=4,
                usWeightClass=wght, fsSelection=0x40 | 0x80)
    fb.setupPost(underlineThickness=40 + (wght - 400) // 10, underlinePosition=-100)
    buf = io.BytesIO()
    fb.save(buf)
    buf.seek(0)
    return TTFont(buf)


def build_vf():
    ds = DesignSpaceDocument()
    a = AxisDescriptor()
    a.tag, a.name, a.minimum, a.default, a.maximum = "wght", "Weight", 100, 400, 900
    a.map = [(100, 100), (400, 400), (700, 650), (900, 900)]
    ds.addAxis(a)
    b = AxisDescriptor()
    b.tag, b.name, b.minimum, b.default, b.maximum = "wdth", "Width", 75, 100, 125
    ds.addAxis(b)
    for wght, wdth in [(400, 100), (100, 100), (650, 100), (900, 100), (400, 75), (400, 125), (900, 125)]:
        s = SourceDescriptor()
        s.font = build_master(wght, wdth)
        s.location = {"Weight": wght, "Width": wdth}
        s.name = "m%d_%d" % (wght, wdth)
        ds.addSource(s)
    for name, loc in [("Thin", {"Weight": 100, "Width": 100}), ("Bold", {"Weight": 700, "Width": 100}),
                      ("Condensed Black", {"Weight": 900, "Width": 75})]:
        inst = InstanceDescriptor()
        inst.styleName = name
        inst.familyName = "Otvar Test"
        inst.designLocation = loc  # user == design except wght 700 -> map below
        if loc["Weight"] == 700:
            inst.designLocation = {"Weight": 650, "Width": 100}
        ds.addInstance(inst)
    vf, _, _ = varLib.build(ds)
    return vf


LOCATIONS = [
    {"wght": 400, "wdth": 100},
    {"wght": 100, "wdth": 100},
    {"wght": 250, "wdth": 100},
    {"wght": 550, "wdth": 100},
    {"wght": 700, "wdth": 100},
    {"wght": 800, "wdth": 100},
    {"wght": 900, "wdth": 100},
    {"wght": 400, "wdth": 75},
    {"wght": 700, "wdth": 125},
    {"wght": 900, "wdth": 125},
    {"wght": 300, "wdth": 110},
]


def main(out):
    vf = build_vf()
    hv = os.path.join(out, "otvar_hvar.ttf")
    vf.save(hv)
    nv = TTFont(hv)
    del nv["HVAR"]
    nv.save(os.path.join(out, "otvar_nohvar.ttf"))

    axes = {a.axisTag: (a.minValue, a.defaultValue, a.maxValue) for a in TTFont(hv)["fvar"].axes}
    avar = TTFont(hv)["avar"].segments
    cases = []
    for loc in LOCATIONS:
        norm = normalizeLocation(loc, axes)
        norm = {t: piecewiseLinearMap(v, avar[t]) if t in avar else v for t, v in norm.items()}
        inst = instancer.instantiateVariableFont(TTFont(hv), dict(loc), inplace=False)
        glyf = inst["glyf"]
        glyphs = {}
        for n in ORDER:
            coords, ends, flags = glyf[n].getCoordinates(glyf)
            glyphs[n] = {
                "gid": inst.getGlyphID(n),
                "advance": inst["hmtx"][n][0],
                "lsb": inst["hmtx"][n][1],
                "points": [[float(x), float(y)] for x, y in coords],
                "ends": list(ends),
                "on": [bool(f & 1) for f in flags],
            }
        os2 = inst["OS/2"]
        cases.append({
            "user": loc,
            "normalized": [norm["wght"], norm["wdth"]],
            "glyphs": glyphs,
            "xHeight": os2.sxHeight,
            "capHeight": os2.sCapHeight,
            "underlineThickness": inst["post"].underlineThickness,
        })
    with open(os.path.join(out, "otvar_expected.json"), "w") as f:
        json.dump({"axes": ["wght", "wdth"], "cases": cases}, f, indent=1)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else os.path.dirname(os.path.abspath(__file__)))
