package buddy

import (
	"image/color"
	"math"
)

// 7 segment layout: a b c d e f g
var segs = [10][7]bool{
	{true, true, true, true, true, true, false},
	{false, true, true, false, false, false, false},
	{true, true, false, true, true, false, true},
	{true, true, true, true, false, false, true},
	{false, true, true, false, false, true, true},
	{true, false, true, true, false, true, true},
	{true, false, true, true, true, true, true},
	{true, true, true, false, false, false, false},
	{true, true, true, true, true, true, true},
	{true, true, true, true, false, true, true},
}

func (r *Renderer) digit(x, y, w, h float64, d int, c color.RGBA) {
	if d < 0 || d > 9 {
		return
	}
	hh := h / 2
	t := w * 0.26
	pt := [][4]float64{
		{x + t, y, x + w - t, y},
		{x + w, y + t, x + w, y + hh - t*0.5},
		{x + w, y + hh + t*0.5, x + w, y + h - t},
		{x + t, y + h, x + w - t, y + h},
		{x, y + hh + t*0.5, x, y + h - t},
		{x, y + t, x, y + hh - t*0.5},
		{x + t, y + hh, x + w - t, y + hh},
	}
	for i, on := range segs[d] {
		if on {
			r.capsule(pt[i][0], pt[i][1], pt[i][2], pt[i][3], t*1.15, c)
		}
	}
}

var (
	cBrown  = color.RGBA{0x8b, 0x5e, 0x3c, 0xff}
	cTomato = color.RGBA{0xff, 0x5a, 0x5f, 0xff}
	cCoral   = color.RGBA{0xe0, 0x78, 0x56, 0xff}
	cGreen  = color.RGBA{0x4c, 0xb0, 0x4a, 0xff}
	cInk    = color.RGBA{0x45, 0x3b, 0x31, 0xff}
)

func (r *Renderer) drawHud(h Hud) {
	if !h.Show {
		return
	}
	r.reset()
	col := cPhone
	switch h.Icon {
	case 1:
		col = cGreen
	case 2:
		col = cCoral
	case 3:
		col = Palette[3]
	case 4:
		col = cGreen
	}
	if h.Paused {
		col = mix(col, cWhite, 0.55)
	}
	const bx, by, bw, bh = 24.0, 4.0, 122.0, 34.0
	r.roundRect(bx-2.4, by-2.4, bw+4.8, bh+4.8, 15, cOutline)
	r.roundRect(bx, by, bw, bh, 13, color.RGBA{0xff, 0xff, 0xff, 0xff})
	// little tail pointing at the pet
	r.poly([][2]float64{{78, by + bh - 1}, {92, by + bh - 1}, {85, by + bh + 7}}, cOutline)
	r.poly([][2]float64{{80, by + bh - 2}, {90, by + bh - 2}, {85, by + bh + 4}}, color.RGBA{0xff, 0xff, 0xff, 0xff})
	// icon
	ix, iy := bx+17, by+bh/2
	r.icon(h.Icon, ix, iy, col)
	if h.Alert {
		// reminder: no digits, a pulsing bar and dots
		for i := 0; i < 3; i++ {
			s := 3.2 + 1.6*math.Abs(math.Sin(float64(i)))
			r.ellipse(bx+48+float64(i)*16, iy, s, s, col)
		}
		return
	}
	// MM:SS
	m, s := h.Secs/60, h.Secs%60
	if m > 99 {
		m = 99
	}
	x0 := bx + 38
	dw, dh, gap := 10.0, 17.0, 5.0
	y0 := iy - dh/2 - 1.5
	digs := []int{m / 10, m % 10, s / 10, s % 10}
	x := x0
	for i, d := range digs {
		r.digit(x, y0, dw, dh, d, cInk)
		x += dw + gap
		if i == 1 {
			r.ellipse(x-1, y0+dh*0.3, 1.9, 1.9, cInk)
			r.ellipse(x-1, y0+dh*0.72, 1.9, 1.9, cInk)
			x += 5
		}
	}
	// progress bar
	px, py, pw := bx+10, by+bh-6.5, bw-20
	r.roundRect(px, py, pw, 4, 2, mix(col, cWhite, 0.78))
	f := math.Max(0, math.Min(1, h.Progress))
	if f > 0.02 {
		r.roundRect(px, py, pw*f, 4, 2, col)
	}
	// cycle dots
	if h.Cycles > 0 && h.Cycles <= 8 {
		for i := 0; i < h.Cycles; i++ {
			c := mix(col, cWhite, 0.78)
			if i < h.Dots {
				c = col
			}
			r.ellipse(109+float64(i)*7, 46, 1.8, 1.8, c)
		}
	}
}

func (r *Renderer) icon(kind int, x, y float64, c color.RGBA) {
	switch kind {
	case 0: // tomato
		r.ellipse(x, y+1, 10.5, 9.5, cOutline)
		r.ellipse(x, y+1, 8.6, 7.6, cTomato)
		r.poly([][2]float64{{x - 6, y - 5}, {x - 1, y - 3}, {x, y - 9}, {x + 2, y - 3}, {x + 7, y - 5}, {x + 2, y - 1}, {x - 2, y - 1}}, cGreen)
	case 1: // coffee
		r.roundRect(x-8-1.6, y-5.6, 16+3.2, 14.2, 5, cOutline)
		r.roundRect(x-8, y-4, 16, 11, 4, cWhite)
		r.roundRect(x-6, y-2, 12, 7, 3, mix(cBrown, cWhite, 0.2))
		r.polyline(quadPts(x+8, y-1, x+14, y+2, x+8, y+6, 5), 2.6, cOutline)
		r.polyline(quadPts(x-3, y-8, x-1, y-11, x-3, y-14, 4), 1.8, mix(cOutline, cWhite, 0.4))
		r.polyline(quadPts(x+3, y-8, x+5, y-11, x+3, y-14, 4), 1.8, mix(cOutline, cWhite, 0.4))
	case 2: // water drop
		r.drop(x, y, 9, cOutline)
		r.drop(x, y, 7.2, cCoral)
		r.ellipse(x-2.5, y+1.5, 1.6, 2.4, cWhite)
	case 3: // stretch: a figure with arms up
		r.ellipse(x, y-7, 3.4, 3.4, c)
		r.capsule(x, y-3, x, y+4, 4, c)
		r.polyline([][2]float64{{x - 9, y - 11}, {x - 3, y - 2}}, 3, c)
		r.polyline([][2]float64{{x + 9, y - 11}, {x + 3, y - 2}}, 3, c)
		r.polyline([][2]float64{{x - 1, y + 4}, {x - 4, y + 11}}, 3, c)
		r.polyline([][2]float64{{x + 1, y + 4}, {x + 4, y + 11}}, 3, c)
	case 4: // check
		r.ellipse(x, y, 10.5, 10.5, cOutline)
		r.ellipse(x, y, 8.6, 8.6, cGreen)
		r.polyline([][2]float64{{x - 4.5, y}, {x - 1, y + 3.6}, {x + 5, y - 3.8}}, 3, cWhite)
	}
}

// drop draws a water drop centred at (x,y), s is its half width.
func (r *Renderer) drop(x, y, s float64, c color.RGBA) {
	r.ellipse(x, y+s*0.35, s, s, c)
	r.poly([][2]float64{{x - s*0.92, y + s*0.1}, {x, y - s*1.55}, {x + s*0.92, y + s*0.1}}, c)
}
