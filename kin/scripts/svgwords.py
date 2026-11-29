#!/usr/bin/env python3
"""Generate kin/svgwords.kin: the byte strings of P5.15's SVG page writer
(`nome.svgout`, B13) -- the document head, element and attribute pieces, the
sixteen CSS blend-mode names in `nome.blend`'s order, and XML escapes."""
from pathlib import Path
import sys
HEAD = ('<?xml version="1.0" encoding="UTF-8"?>\n'
        '<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" '
        'version="1.1" width="')
BLENDS = ['normal', 'multiply', 'screen', 'overlay', 'darken', 'lighten', 'color-dodge',
          'color-burn', 'hard-light', 'soft-light', 'difference', 'exclusion', 'hue',
          'saturation', 'color', 'luminosity']
WORDS = [
 # the document
 ('head', HEAD), ('height', 'pt" height="'), ('viewbox', 'pt" viewBox="0 0 '),
 ('tag-end', '">\n'), ('svg-end', '</svg>\n'),
 ('style-open', '<defs><style type="text/css"><![CDATA[\n'),
 ('font-face', '@font-face{font-family:n'), ('font-src', ';src:url(data:font/'),
 ('font-ttf', 'ttf;base64,'), ('font-otf', 'otf;base64,'), ('font-end', ')}\n'),
 ('style-close', ']]></style></defs>\n'),
 # scopes
 ('transform', '<g transform="matrix('), ('open-end', ')">\n'), ('g-close', '</g>\n'),
 ('clip-open', '<clipPath id="c'), ('clip-d', '" clipPathUnits="userSpaceOnUse"><path d="'),
 ('clip-evenodd', '" clip-rule="evenodd'), ('clip-use', '"/></clipPath>\n<g clip-path="url(#c'),
 ('g-isolate', '<g style="isolation:isolate'), ('semi-blend', ';mix-blend-mode:'),
 ('opacity', ' opacity="'), ('gt-nl', '>\n'), ('g-open', '<g'),
 ('mask-open', '<mask id="m'),
 ('mask-attrs', '" maskUnits="userSpaceOnUse" x="-100000" y="-100000" width="200000" height="200000"'),
 ('mask-alpha', ' style="mask-type:alpha"'), ('mask-close', '</mask>\n'),
 ('mask-use', '<g mask="url(#m'), ('mask-use-end', ')"'),
 # paint
 ('path-open', '<path d="'), ('fill-evenodd', ' fill-rule="evenodd"'),
 ('fill', ' fill="'), ('fill-opacity', '" fill-opacity="'),
 ('stroke', ' fill="none" stroke="'), ('stroke-opacity', '" stroke-opacity="'),
 ('blend-style', ' style="mix-blend-mode:'), ('empty-end', '/>\n'),
 ('stroke-width', ' stroke-width="'), ('cap-round', '" stroke-linecap="round'),
 ('cap-square', '" stroke-linecap="square'), ('join-round', '" stroke-linejoin="round'),
 ('join-bevel', '" stroke-linejoin="bevel'), ('miter', '" stroke-miterlimit="'),
 ('dash', '" stroke-dasharray="'), ('dash-offset', '" stroke-dashoffset="'),
 # gradients
 ('linear', '<defs><linearGradient id="p'), ('radial', '<defs><radialGradient id="p'),
 ('grad-units', '" gradientUnits="userSpaceOnUse"'),
 ('x1', ' x1="'), ('y1', '" y1="'), ('x2', '" x2="'), ('y2', '" y2="'),
 ('fx', ' fx="'), ('fy', '" fy="'), ('fr', '" fr="'), ('cx', '" cx="'), ('cy', '" cy="'),
 ('r', '" r="'), ('grad-transform', ' gradientTransform="matrix('), ('grad-transform-end', ')"'),
 ('spread-repeat', ' spreadMethod="repeat"'), ('spread-reflect', ' spreadMethod="reflect"'),
 ('stop', '<stop offset="'), ('stop-color', '" stop-color="'),
 ('stop-opacity', '" stop-opacity="'), ('stop-end', '"/>'),
 ('linear-end', '</linearGradient></defs>\n'), ('radial-end', '</radialGradient></defs>\n'),
 ('pattern-open', '<defs><pattern id="p'),
 ('pattern-units', '" patternUnits="userSpaceOnUse" x="0" y="0'),
 ('pattern-transform', '" patternTransform="matrix('), ('pattern-end', '</pattern></defs>\n'),
 ('url-fill', ' fill="url(#p'), ('url-stroke', ' fill="none" stroke="url(#p'), ('url-end', ')"'),
 # images
 ('image-def', '<defs><image id="i'), ('width', '" width="'), ('height2', '" height="'),
 ('par', '" preserveAspectRatio="none"'), ('crisp', ' style="image-rendering:pixelated"'),
 ('smooth', ' style="image-rendering:optimizeQuality"'),
 ('href-png', ' xlink:href="data:image/png;base64,'), ('href-jpeg', ' xlink:href="data:image/jpeg;base64,'),
 ('def-end', '"/></defs>\n'), ('svg-cell', '<svg x="'), ('cell-y', '" y="'),
 ('viewbox2', '" viewBox="'), ('overflow', ' overflow="visible"'), ('nested-end', '</svg>\n'),
 ('use-image', '<use xlink:href="#i'), ('image-x', '<image x="'),
 # text and glyphs
 ('text-open', '<text xml:space="preserve" direction="ltr" unicode-bidi="bidi-override" font-family="n'),
 ('font-size', '" font-size="'), ('text-x', '" x="'), ('text-y', '" y="'), ('text-end', '</text>\n'),
 ('glyph-def', '<defs><path id="g'), ('d', '" d="'), ('use-glyph', '<use xlink:href="#g'),
 ('use-end', '"/>\n'),
 # links
 ('link-open', '<a xlink:href="'), ('link-rect', '"><rect x="'),
 ('link-end', '" fill="#000" fill-opacity="0"/></a>\n'),
 # D1401: native filter graphs
 ('filter-open', '<defs><filter id="f'),
 ('filter-attrs', '" filterUnits="userSpaceOnUse" primitiveUnits="userSpaceOnUse" x="'),
 ('filter-close', '</filter></defs>\n'), ('filter-use', '<g filter="url(#f'),
 ('fe-x', ' x="'), ('fe-cif-srgb', '" color-interpolation-filters="sRGB'),
 ('fe-cif-linear', '" color-interpolation-filters="linearRGB'),
 ('fe-result', '" result="r'), ('fe-in', '" in="'), ('fe-in2', '" in2="'),
 ('fe-source', 'SourceGraphic'), ('fe-alpha', 'SourceAlpha'), ('fe-r', 'r'),
 ('fe-end', '"/>\n'), ('fe-open-end', '">\n'),
 ('fe-flood', '<feFlood'), ('fe-offset', '<feOffset'), ('fe-blur', '<feGaussianBlur'),
 ('fe-composite', '<feComposite'), ('fe-merge', '<feMerge'), ('fe-matrix', '<feColorMatrix'),
 ('fe-blend', '<feBlend'), ('fe-shadow', '<feDropShadow'), ('fe-transfer', '<feComponentTransfer'),
 ('fe-morph', '<feMorphology'), ('fe-tile', '<feTile'), ('fe-turbulence', '<feTurbulence'),
 ('fe-displace', '<feDisplacementMap'),
 ('flood-color', '" flood-color="'), ('flood-opacity', '" flood-opacity="'),
 ('fe-dx', '" dx="'), ('fe-dy', '" dy="'), ('std', '" stdDeviation="'),
 ('edge-duplicate', '" edgeMode="duplicate'), ('edge-wrap', '" edgeMode="wrap'),
 ('operator', '" operator="'), ('op-over', 'over'), ('op-in', 'in'), ('op-out', 'out'),
 ('op-atop', 'atop'), ('op-xor', 'xor'), ('op-arithmetic', 'arithmetic'), ('op-lighter', 'lighter'),
 ('k1', '" k1="'), ('k2', '" k2="'), ('k3', '" k3="'), ('k4', '" k4="'),
 ('merge-node', '<feMergeNode in="'), ('merge-close', '</feMerge>\n'),
 ('matrix-values', '" type="matrix" values="'), ('fe-mode', '" mode="'),
 ('func-r', '<feFuncR type="table" tableValues="'), ('func-g', '<feFuncG type="table" tableValues="'),
 ('func-b', '<feFuncB type="table" tableValues="'), ('func-a', '<feFuncA type="table" tableValues="'),
 ('transfer-close', '</feComponentTransfer>\n'),
 ('op-dilate', '" operator="dilate'), ('op-erode', '" operator="erode'), ('fe-radius', '" radius="'),
 ('base-frequency', '" baseFrequency="'), ('octaves', '" numOctaves="'), ('fe-seed', '" seed="'),
 ('stitch', '" stitchTiles="stitch'), ('type-fractal', '" type="fractalNoise'),
 ('type-turbulence', '" type="turbulence'),
 ('fe-scale', '" scale="'), ('x-channel', '" xChannelSelector="'), ('y-channel', '" yChannelSelector="'),
 ('channel-r', 'R'), ('channel-g', 'G'), ('channel-b', 'B'), ('channel-a', 'A'),
 # XML escapes
 ('amp', '&amp;'), ('lt', '&lt;'), ('gt', '&gt;'), ('quot', '&quot;'),
] + [('blend-' + str(i), name) for i, name in enumerate(BLENDS)]
lines = [';; Generated by kin/scripts/svgwords.py (P5.15) -- do not edit.',
 '(ns nome.svgwords',
 '  (:require [nome.lang :refer [I32 Cells]]',
 '            [nome.port :refer [cells-push]]',
 '            [kin.lang :refer [defdata defn return let set while if do + < ]]))', '']
allbytes = bytearray(); index = []
for name, word in WORDS:
    b = word.encode(); index.extend((len(allbytes), len(b))); allbytes.extend(b)
for i, (name, _) in enumerate(WORDS): lines.append(f'(defn ^:pub ^I32 sw-{name} [] (return {i}))')
def data(name, vals, accessors):
    lines.append(f'(defdata {name}\n  :emitter kin.lang/flat-array\n  :data [')
    lines.extend('    ' + ' '.join(map(str, vals[i:i+20])) for i in range(0, len(vals), 20))
    lines.append('  ]\n  :accessors ' + accessors + ')\n')
data('sw-bytes', list(allbytes), '{^I32 sw-byte [^I32 ignored ^I32 i]}')
data('sw-index', index, '{^I32 sw-index-at [^I32 ignored ^I32 i]}')
lines.append('''(defn ^:pub ^I32 sw-write [^:mut ^Cells out ^I32 word]
  (let [^I32 at (sw-index-at 0 (+ word word)) ^I32 n (sw-index-at 0 (+ (+ word word) 1)) ^:mut ^I32 i 0]
    (while (< i n)
      (do (cells-push out (sw-byte 0 (+ at i))) (set i (+ i 1)))))
  (return 0))''')
text = '\n'.join(lines) + '\n'
print(text, end='') if '--stdout' in sys.argv else Path('kin/svgwords.kin').write_text(text)
