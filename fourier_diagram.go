// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"html"
	"math/big"
	"strings"
)

// FourierHTML draws the 4f cascade and the transmitted grating rulings.
// Groove spacing is Λ across a window 8λ wide. Order +1 has the steep
// face on the right of each groove; order −1 is the mirror image.
func FourierHTML(m Machine) string {
	frames, halted, ones := fourierFrames(m, 8)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>Fourier cascade for %s</title>\n", html.EscapeString(m.String()))
	b.WriteString("<style>\n")
	b.WriteString(fourierCSS)
	b.WriteString("</style>\n</head>\n<body>\n<main>\n")
	fmt.Fprintf(&b, "<h1>Fourier cascade for %s</h1>\n", html.EscapeString(m.String()))
	b.WriteString("<p class=\"lead\">Each quadrant is one 4f stage. Lens ratio f2/f1 magnifies the spot. A grating in the Fourier plane shifts it by one transmitted order, shift = f2·λ/Λ. The image-plane mask reads the leading bits and includes the boundary in the 1-port.</p>\n")
	b.WriteString(fourierAnatomy)
	b.WriteString("<section>\n<h2>Diffraction gratings</h2>\n")
	b.WriteString("<p class=\"note\">The window is 8λ wide. Order +1 rises to the right, steep face on the right. Order −1 is mirrored. Order 0 is an empty Fourier plane.</p>\n")
	b.WriteString("<div class=\"plates\">\n")
	for _, p := range fourierPlates(m) {
		b.WriteString("<figure class=\"plate\">\n")
		b.WriteString(gratingSVG(p.axis, 240, 72))
		fmt.Fprintf(&b, "<figcaption>%s", html.EscapeString(plateTitle(p.axis)))
		for _, where := range p.where {
			fmt.Fprintf(&b, "<br>%s", html.EscapeString(where))
		}
		b.WriteString("</figcaption>\n")
		b.WriteString("</figure>\n")
	}
	b.WriteString("</div>\n</section>\n")
	b.WriteString("<section>\n<h2>Blank-tape spot</h2>\n")
	if halted {
		fmt.Fprintf(&b, "<p class=\"halt\">Halt-port detector after %d stages. Spot (%s, %s) decodes to %d ones.</p>\n",
			len(frames), html.EscapeString(frames[len(frames)-1].outY), html.EscapeString(frames[len(frames)-1].outZ), ones)
	}
	for _, f := range frames {
		fmt.Fprintf(&b, "<article class=\"stage\">\n<header>Stage %d · slab %s · left bit %d · symbol %d · head %d → %d</header>\n",
			f.n, html.EscapeString(f.slab), f.left, f.sym, f.headIn, f.headOut)
		fmt.Fprintf(&b, "<p class=\"spots\">spot (%s, %s) → (%s, %s) · %s</p>\n",
			html.EscapeString(f.inY), html.EscapeString(f.inZ), html.EscapeString(f.outY), html.EscapeString(f.outZ), html.EscapeString(f.route))
		b.WriteString("<div class=\"axes\">\n")
		writeAxis(&b, "y", f.yOpt)
		writeAxis(&b, "z", f.zOpt)
		b.WriteString("</div>\n</article>\n")
	}
	b.WriteString("</section>\n<section>\n<h2>All quadrants</h2>\n<div class=\"quads\">\n")
	sc := compileScene(m)
	onPath := map[[3]int]bool{}
	for _, f := range frames {
		onPath[[3]int{f.q, f.left, f.sym}] = true
	}
	for q := 0; q < m.N; q++ {
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				cls := "quad"
				if onPath[[3]int{q, left, sym}] {
					cls = "quad onpath"
				}
				fmt.Fprintf(&b, "<article class=\"%s\">\n<h3>slab %s · left bit %d · symbol %d</h3>\n",
					cls, html.EscapeString(string(stateLetter(q, m.N))), left, sym)
				if !p.defined {
					b.WriteString("<p>escape</p>\n</article>\n")
					continue
				}
				o, ok := opticOf(p)
				if !ok {
					b.WriteString("<p>not a telescope and grating</p>\n</article>\n")
					continue
				}
				b.WriteString("<div class=\"axes\">\n")
				writeAxis(&b, "y", o.y)
				writeAxis(&b, "z", o.z)
				b.WriteString("</div>\n")
				dest := "absorber"
				if !o.absorb {
					dest = "slab " + string(stateLetter(o.next, m.N))
				}
				defl := fmt.Sprintf("head + %d", p.dH)
				if p.dH < 0 {
					defl = fmt.Sprintf("head - %d", -p.dH)
				}
				fmt.Fprintf(&b, "<p class=\"route\">%s · %s</p>\n</article>\n", html.EscapeString(defl), html.EscapeString(dest))
			}
		}
	}
	b.WriteString("</div>\n</section>\n</main>\n</body>\n</html>\n")
	return b.String()
}

type fourierFrame struct {
	n               int
	q, left, sym    int
	slab            string
	inY, inZ        string
	outY, outZ      string
	headIn, headOut int
	route           string
	yOpt, zOpt      axisOptic
}

func fourierFrames(m Machine, limit int) (frames []fourierFrame, halted bool, ones int) {
	sc := compileScene(m)
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	q, h := 0, 0
	for n := 1; n <= limit; n++ {
		left, okL := quadrantBit(y)
		sym, okS := quadrantBit(z)
		if !okL || !okS || q < 0 || q >= sc.n {
			return frames, false, 0
		}
		p := sc.pieces[((q*2+left)*2 + sym)]
		if !p.defined {
			return frames, false, 0
		}
		o, ok := opticOf(p)
		if !ok {
			return frames, false, 0
		}
		y2, z2 := o.deflect(y, z)
		h2, okH := addHead(h, p.dH)
		if !okH {
			return frames, false, 0
		}
		route := "absorber"
		if !o.absorb {
			route = "route slab " + string(stateLetter(o.next, m.N))
		}
		frames = append(frames, fourierFrame{
			n: n, q: q, left: left, sym: sym,
			slab: string(stateLetter(q, m.N)),
			inY:  y.RatString(), inZ: z.RatString(),
			outY: y2.RatString(), outZ: z2.RatString(),
			headIn: h, headOut: h2,
			route: route,
			yOpt:  o.y, zOpt: o.z,
		})
		if o.absorb {
			L, okY := decodeDyadic(y2)
			R, okZ := decodeDyadic(z2)
			if !okY || !okZ {
				return frames, false, 0
			}
			return frames, true, Popcount(L) + Popcount(R)
		}
		y, z = y2, z2
		q, h = o.next, h2
	}
	return frames, false, 0
}

type gratingPlate struct {
	axis  axisOptic
	where []string
}

func fourierPlates(m Machine) []gratingPlate {
	sc := compileScene(m)
	var plates []gratingPlate
	index := map[string]int{}
	for q := 0; q < m.N; q++ {
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				o, ok := opticOf(p)
				if !ok {
					continue
				}
				for _, item := range []struct {
					name string
					axis axisOptic
				}{{"y", o.y}, {"z", o.z}} {
					key := plateKey(item.axis)
					where := fmt.Sprintf("slab %s %s, left %d symbol %d", string(stateLetter(q, m.N)), item.name, left, sym)
					if i, ok := index[key]; ok {
						plates[i].where = append(plates[i].where, where)
						continue
					}
					index[key] = len(plates)
					plates = append(plates, gratingPlate{axis: item.axis, where: []string{where}})
				}
			}
		}
	}
	return plates
}

func plateKey(a axisOptic) string {
	if a.order == 0 || a.period == nil {
		return "0"
	}
	return fmt.Sprintf("%s/%+d", a.period.RatString(), a.order)
}

func plateTitle(a axisOptic) string {
	if a.order == 0 {
		return "order 0 · empty Fourier plane"
	}
	return fmt.Sprintf("Λ/λ=%s · order %+d · shift %s", a.period.RatString(), a.order, a.shift.RatString())
}

func writeAxis(b *strings.Builder, name string, a axisOptic) {
	b.WriteString("<figure>\n")
	fmt.Fprintf(b, "<figcaption>%s · %s</figcaption>\n", html.EscapeString(name), html.EscapeString(a.String()))
	b.WriteString(gratingSVG(a, 168, 48))
	b.WriteString("</figure>\n")
}

// grooveCount is the number of grooves in a window 8λ wide.
func grooveCount(period *big.Rat) int {
	if period == nil || period.Sign() <= 0 {
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(8), new(big.Int).Abs(period.Denom()))
	n.Quo(n, new(big.Int).Abs(period.Num()))
	if !n.IsInt64() {
		return 0
	}
	return int(n.Int64())
}

func gratingSVG(a axisOptic, width, height int) string {
	n := 0
	period := ""
	orderAttr := "0"
	if a.order != 0 && a.period != nil {
		n = grooveCount(a.period)
		period = a.period.RatString()
		orderAttr = fmt.Sprintf("%+d", a.order)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="grating" viewBox="0 0 %d %d" width="%d" height="%d" data-period="%s" data-order="%s" data-teeth="%d">`,
		width, height, width, height, html.EscapeString(period), orderAttr, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#d5e4f2" stroke="#1c2430"/>`, width, height)
	if n == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" font-size="12" fill="#1c2430">order 0</text></svg>`, width/2, height/2+4)
		return b.String()
	}
	pitch := float64(width) / float64(n)
	top := 3.0
	bot := float64(height - 3)
	for i := 0; i < n; i++ {
		x0 := float64(i) * pitch
		x1 := float64(i+1) * pitch
		var pts string
		if a.order >= 0 {
			pts = fmt.Sprintf("%.2f,%.2f %.2f,%.2f %.2f,%.2f", x0, bot, x1, top, x1, bot)
		} else {
			pts = fmt.Sprintf("%.2f,%.2f %.2f,%.2f %.2f,%.2f", x0, top, x1, bot, x0, bot)
		}
		fmt.Fprintf(&b, `<polygon points="%s" fill="#e07a3d" stroke="#1c2430" stroke-width="1"/>`, pts)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

const fourierAnatomy = `<section>
<h2>One stage</h2>
<div class="anatomy">
<div class="block"><span>object plane</span><strong>spot (y, z)</strong></div>
<div class="arrow">→</div>
<div class="lens" title="lens f1"><span>f1</span></div>
<div class="arrow">→</div>
<div class="block"><span>Fourier plane</span><strong>grating, one order</strong></div>
<div class="arrow">→</div>
<div class="lens" title="lens f2"><span>f2</span></div>
<div class="arrow">→</div>
<div class="mask" aria-label="image-plane mask, boundary in the 1-port">
<div>left 0<br>symbol 1</div>
<div class="hi">left 1<br>symbol 1</div>
<div>left 0<br>symbol 0</div>
<div class="hi">left 1<br>symbol 0</div>
</div>
<div class="arrow">→</div>
<div class="block port"><span>port</span><strong>next slab or absorber</strong></div>
</div>
<p class="note">Mask axes: y increases to the right, z increases upward. The right column and the boundary are left bit 1. The top row and the boundary are symbol 1.</p>
</section>
`

const fourierCSS = `
body { margin: 0; background: #f7f4ef; color: #1c2430; font-family: Georgia, "Iowan Old Style", Palatino, serif; }
main { max-width: 1040px; margin: 0 auto; padding: 28px 24px 56px; }
h1 { font-size: 26px; font-weight: 600; margin: 0 0 8px; }
h2 { font-size: 18px; font-weight: 600; margin: 0 0 8px; }
h3 { font-size: 14px; font-weight: 600; margin: 0 0 8px; }
p { margin: 0 0 10px; line-height: 1.4; }
.lead, .note { font-size: 14px; }
.halt { background: #f8e8e4; border: 1px solid #9b2c2c; padding: 8px 12px; }
.anatomy { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.block { border: 1px solid #1c2430; background: #fff; padding: 8px 10px; min-width: 96px; text-align: center; font-size: 13px; }
.block span, .lens span { display: block; font-size: 11px; letter-spacing: 0.02em; }
.block.port { background: #f8e8e4; }
.arrow { font-size: 18px; }
.lens { width: 22px; height: 78px; border: 2px solid #2c6e9b; border-radius: 50%; display: flex; align-items: center; justify-content: center; background: rgba(44,110,155,0.12); font-size: 11px; }
.mask { display: grid; grid-template-columns: 64px 64px; grid-template-rows: 36px 36px; border: 1px solid #1c2430; font-size: 10px; text-align: center; }
.mask div { display: flex; align-items: center; justify-content: center; background: #f6ecd4; border: 1px solid #c8b48a; }
.mask .hi { background: #f3d7a1; }
.plates { display: flex; flex-wrap: wrap; gap: 16px; }
.plate { margin: 0; width: 250px; }
.plate figcaption, figure figcaption { font-family: ui-monospace, Menlo, monospace; font-size: 11px; line-height: 1.35; margin-top: 4px; }
.stage, .quad { background: #fff; border: 1px solid #d5d0c8; padding: 10px 12px; margin: 0 0 10px; }
.stage header { font-weight: 600; font-size: 14px; }
.spots, .route { font-family: ui-monospace, Menlo, monospace; font-size: 12px; }
.axes { display: flex; flex-wrap: wrap; gap: 16px; }
figure { margin: 0; }
.quads { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.quad.onpath { border-color: #1f7a4d; background: #f3faf5; }
svg.grating { display: block; max-width: 100%; }
`
