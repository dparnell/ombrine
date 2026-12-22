#!/usr/bin/env python3
"""Generates the small COLR test fonts used by gfx/text tests.

Run at development time only (tests never run Python):

    python3 gfx/text/testdata/gen_colrfont.py gfx/text/testdata

Requires fontTools (tested with 4.57). Outputs colrv0.ttf and colrv1.ttf.

Geometry (units per em 1000, every glyph advance 1000):
  sqL  = rectangle (100,0)-(500,700)   left half
  sqR  = rectangle (500,0)-(900,700)   right half
  full = rectangle (100,0)-(900,700)

Palette 0: 0 red, 1 green, 2 blue, 3 half-transparent black.

colrv0.ttf (family "ColrTest V0"):
  A (U+0041): [sqL red, sqR foreground]
  B (U+0042): [full green, sqR blue]          (layer order)
  C (U+0043): plain outline glyph (full), not a color glyph

colrv1.ttf (family "ColrTest V1"):
  A: PaintGlyph(full, linear gradient red (x=100) -> blue (x=900)), clip box
  B: PaintColrLayers[PaintGlyph(sqL, solid green), PaintGlyph(sqR, foreground)]
  C: PaintGlyph(full, radial gradient)
  D: PaintGlyph(full, PaintRotateAroundCenter(sweep gradient))
  E: PaintComposite(src_in, source=PaintGlyph(full, red), backdrop=PaintGlyph(sqL, blue))
  F: PaintTranslate(dx=0, dy=0, PaintColrGlyph(A))
  G: PaintColrGlyph(G)  (cycle; must not hang; the renderer falls back to the outline)
  H: PaintGlyph(full, PaintScale/Skew/Transform chain over solid green)
  I: PaintGlyph(full, PaintVarSolid blue)
  X (U+0058): plain outline glyph, not a color glyph
"""
import os
import sys

from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.colorLib.builder import buildCOLR, buildCPAL
from fontTools.ttLib.tables import otTables as ot


def rect(x0, y0, x1, y1):
    pen = TTGlyphPen(None)
    pen.moveTo((x0, y0))
    pen.lineTo((x0, y1))
    pen.lineTo((x1, y1))
    pen.lineTo((x1, y0))
    pen.closePath()
    return pen.glyph()


def empty():
    return TTGlyphPen(None).glyph()


PALETTE = [[(1, 0, 0, 1), (0, 1, 0, 1), (0, 0, 1, 1), (0, 0, 0, 0.5)]]


def base_font(family, names, cmap):
    order = [".notdef", "sqL", "sqR", "full"] + names
    fb = FontBuilder(1000, isTTF=True)
    fb.setupGlyphOrder(order)
    fb.setupCharacterMap(cmap)
    glyphs = {".notdef": rect(100, 0, 900, 700), "sqL": rect(100, 0, 500, 700),
              "sqR": rect(500, 0, 900, 700), "full": rect(100, 0, 900, 700)}
    for n in names:
        glyphs[n] = rect(100, 0, 900, 700)
    fb.setupGlyf(glyphs)
    fb.setupHorizontalMetrics({n: (1000, 100) for n in order})
    fb.setupHorizontalHeader(ascent=800, descent=-200)
    fb.setupNameTable({"familyName": family, "styleName": "Regular"})
    fb.setupOS2(sTypoAscender=800, sTypoDescender=-200, sTypoLineGap=0,
                usWinAscent=800, usWinDescent=200, sxHeight=500, sCapHeight=700)
    fb.setupPost()
    return fb


def stops(*s):
    return [{"StopOffset": o, "PaletteIndex": i, "Alpha": a} for (o, i, a) in s]


def solid(idx, alpha=1.0):
    return {"Format": ot.PaintFormat.PaintSolid, "PaletteIndex": idx, "Alpha": alpha}


def glyph(name, paint):
    return {"Format": ot.PaintFormat.PaintGlyph, "Glyph": name, "Paint": paint}


def v0(out):
    fb = base_font("ColrTest V0", ["A", "B", "C"], {0x41: "A", 0x42: "B", 0x43: "C"})
    fb.font["COLR"] = buildCOLR({
        "A": [("sqL", 0), ("sqR", 0xFFFF)],
        "B": [("full", 1), ("sqR", 2)],
    }, version=0)
    fb.font["CPAL"] = buildCPAL(PALETTE)
    fb.save(os.path.join(out, "colrv0.ttf"))


def v1(out):
    names = ["A", "B", "C", "D", "E", "F", "G", "H", "I", "X"]
    fb = base_font("ColrTest V1", names, {ord(n): n for n in names})
    PF = ot.PaintFormat
    colr = {
        "A": glyph("full", {
            "Format": PF.PaintLinearGradient,
            "ColorLine": {"Extend": "pad", "ColorStop": stops((0, 0, 1), (1, 2, 1))},
            "x0": 100, "y0": 0, "x1": 900, "y1": 0, "x2": 100, "y2": 700}),
        "B": (PF.PaintColrLayers, [glyph("sqL", solid(1)), glyph("sqR", solid(0xFFFF))]),
        "C": glyph("full", {
            "Format": PF.PaintRadialGradient,
            "ColorLine": {"Extend": "reflect", "ColorStop": stops((0, 0, 1), (0.5, 1, 1), (1, 2, 1))},
            "x0": 500, "y0": 350, "r0": 0, "x1": 500, "y1": 350, "r1": 300}),
        "D": glyph("full", {
            "Format": PF.PaintRotateAroundCenter, "angle": 30, "centerX": 500, "centerY": 350,
            "Paint": {"Format": PF.PaintSweepGradient,
                      "ColorLine": {"Extend": "pad", "ColorStop": stops((0, 0, 1), (0.5, 1, 1), (1, 2, 1))},
                      "centerX": 500, "centerY": 350, "startAngle": 0, "endAngle": 360}}),
        "E": {"Format": PF.PaintComposite, "CompositeMode": "src_in",
              "SourcePaint": glyph("full", solid(0)),
              "BackdropPaint": glyph("sqL", solid(2))},
        "F": {"Format": PF.PaintTranslate, "dx": 0, "dy": 0,
              "Paint": {"Format": PF.PaintColrGlyph, "Glyph": "A"}},
        "G": {"Format": PF.PaintColrGlyph, "Glyph": "G"},
        "H": glyph("full", {
            "Format": PF.PaintScaleAroundCenter, "scaleX": 1.5, "scaleY": 0.5, "centerX": 500, "centerY": 350,
            "Paint": {"Format": PF.PaintSkew, "xSkewAngle": 10, "ySkewAngle": -5,
                      "Paint": {"Format": PF.PaintTransform,
                                "Transform": {"xx": 1, "yx": 0, "xy": 0, "yy": 1, "dx": 5, "dy": 0},
                                "Paint": solid(1)}}}),
        "I": glyph("full", {"Format": PF.PaintVarSolid, "PaletteIndex": 2, "Alpha": 1.0, "VarIndexBase": 0}),
    }
    fb.font["COLR"] = buildCOLR(colr, version=1, clipBoxes={"A": (100, 0, 900, 700)})
    fb.font["CPAL"] = buildCPAL(PALETTE)
    fb.save(os.path.join(out, "colrv1.ttf"))


if __name__ == "__main__":
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.dirname(os.path.abspath(__file__))
    v0(out)
    v1(out)
