package buddy

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/vector"
)

// Design units. Every pet is drawn in a PetW x PetH box; the real pixel size is units * scale.
const (
	PetW = 170
	PetH = 200
	// HudH is the strip above the pet for the timer bubble.
	HudH = 50
)

// Lumio palette.
var (
	cOutline = color.RGBA{0x4a, 0x34, 0x45, 0xff}
	cWhite   = color.RGBA{0xff, 0xff, 0xff, 0xff}
	cPink    = color.RGBA{0xff, 0xb3, 0xc7, 0xff}
	cNose    = color.RGBA{0xff, 0x8f, 0xa3, 0xff}
	cEye     = color.RGBA{0x3a, 0x2a, 0x3a, 0xff}
	cMouth   = color.RGBA{0x7a, 0x2e, 0x4a, 0xff}
	cPhone   = color.RGBA{0x6f, 0x4f, 0xe8, 0xff}
	cPhoneLt = color.RGBA{0x9d, 0x86, 0xff, 0xff}
	// Palette colours the notes and the beat glow cycle through.
	Palette = []color.RGBA{{0xff, 0x6b, 0x9a, 0xff}, {0x6f, 0x4f, 0xe8, 0xff}, {0x2e, 0xc4, 0xb6, 0xff}, {0xff, 0xc9, 0x4d, 0xff}, {0x4d, 0xa3, 0xff, 0xff}, {0xff, 0x8f, 0x4d, 0xff}}
)

type body struct{ fur, dark, inner color.RGBA }

var bodies = [NumKinds]body{
	Cat:     {color.RGBA{0xff, 0xcf, 0x9e, 0xff}, color.RGBA{0xf2, 0x93, 0x4c, 0xff}, cPink},
	Bunny:   {color.RGBA{0xff, 0xf7, 0xfb, 0xff}, color.RGBA{0xe9, 0xd5, 0xe6, 0xff}, cPink},
	Panda:   {color.RGBA{0xff, 0xff, 0xff, 0xff}, color.RGBA{0x3a, 0x2f, 0x3a, 0xff}, color.RGBA{0x3a, 0x2f, 0x3a, 0xff}},
	Robot:   {color.RGBA{0xb8, 0xc4, 0xff, 0xff}, color.RGBA{0x4d, 0x5a, 0xa8, 0xff}, color.RGBA{0x1f, 0x2a, 0x55, 0xff}},
	Ghost:   {color.RGBA{0xf3, 0xf0, 0xff, 0xff}, color.RGBA{0xcf, 0xc6, 0xf5, 0xff}, cPink},
	Penguin: {color.RGBA{0x4a, 0x5a, 0x80, 0xff}, color.RGBA{0xff, 0xa8, 0x3c, 0xff}, color.RGBA{0xff, 0xff, 0xff, 0xff}},
	Frog:    {color.RGBA{0x84, 0xdc, 0x6a, 0xff}, color.RGBA{0x4c, 0xb0, 0x4a, 0xff}, color.RGBA{0xff, 0xf3, 0x9a, 0xff}},
	Axolotl: {color.RGBA{0xff, 0xc2, 0xd8, 0xff}, color.RGBA{0xff, 0x7f, 0xa8, 0xff}, color.RGBA{0xff, 0xe3, 0xee, 0xff}},
}

// Renderer draws scenes. It reuses one image, so the result is only valid until the next Render.
type Renderer struct {
	Scale float64
	N     int // number of pets
	W, H  int
	img   *image.RGBA
	rz    *vector.Rasterizer

	// current transform (design units)
	ox, oy     float64
	sx, sy     float64
	cs, sn     float64
	pivX, pivY float64
}

// NewRenderer makes a renderer for n pets at the given scale (1.0 = 170x200 px per pet).
func NewRenderer(n int, scale float64) *Renderer {
	if n < 1 {
		n = 1
	}
	if scale < 0.3 {
		scale = 0.3
	}
	w := int(math.Round(PetW * float64(n) * scale))
	h := int(math.Round((PetH + HudH) * scale))
	r := &Renderer{Scale: scale, N: n, W: w, H: h, img: image.NewRGBA(image.Rect(0, 0, w, h)), rz: vector.NewRasterizer(w, h)}
	r.reset()
	return r
}

func (r *Renderer) reset() {
	r.ox, r.oy, r.sx, r.sy, r.cs, r.sn, r.pivX, r.pivY = 0, 0, 1, 1, 1, 0, 0, 0
}

// xf applies the current pet transform to a design point.
func (r *Renderer) xf(x, y float64) (float64, float64) {
	x, y = (x-r.pivX)*r.sx, (y-r.pivY)*r.sy
	x, y = x*r.cs-y*r.sn, x*r.sn+y*r.cs
	return x + r.pivX + r.ox, y + r.pivY + r.oy
}

// path records one shape in design units; fill rasterises it inside its own
// small bounding box so a frame costs a fraction of a full-canvas pass.
type path struct {
	r          *Renderer
	ops        []op
	minX, minY float32
	maxX, maxY float32
}

type op struct {
	kind int // 0 move, 1 line, 2 quad, 3 cube, 4 close
	v    [6]float32
}

func (r *Renderer) begin() *path {
	return &path{r: r, ops: make([]op, 0, 12), minX: 1e9, minY: 1e9, maxX: -1e9, maxY: -1e9}
}

func (p *path) pt(x, y float64) (float32, float32) {
	x, y = p.r.xf(x, y)
	fx, fy := float32(x*p.r.Scale), float32(y*p.r.Scale)
	if fx < p.minX {
		p.minX = fx
	}
	if fy < p.minY {
		p.minY = fy
	}
	if fx > p.maxX {
		p.maxX = fx
	}
	if fy > p.maxY {
		p.maxY = fy
	}
	return fx, fy
}
func (p *path) move(x, y float64) {
	a, b := p.pt(x, y)
	p.ops = append(p.ops, op{0, [6]float32{a, b}})
}
func (p *path) line(x, y float64) {
	a, b := p.pt(x, y)
	p.ops = append(p.ops, op{1, [6]float32{a, b}})
}
func (p *path) quad(cx, cy, x, y float64) {
	a, b := p.pt(cx, cy)
	c, d := p.pt(x, y)
	p.ops = append(p.ops, op{2, [6]float32{a, b, c, d}})
}
func (p *path) cube(ax, ay, bx, by, x, y float64) {
	a, b := p.pt(ax, ay)
	c, d := p.pt(bx, by)
	e, f := p.pt(x, y)
	p.ops = append(p.ops, op{3, [6]float32{a, b, c, d, e, f}})
}
func (p *path) close() { p.ops = append(p.ops, op{4, [6]float32{}}) }

func (p *path) fill(c color.RGBA) {
	r := p.r
	b := image.Rect(int(math.Floor(float64(p.minX)))-1, int(math.Floor(float64(p.minY)))-1,
		int(math.Ceil(float64(p.maxX)))+1, int(math.Ceil(float64(p.maxY)))+1).Intersect(r.img.Bounds())
	if b.Empty() {
		return
	}
	ox, oy := float32(b.Min.X), float32(b.Min.Y)
	r.rz.Reset(b.Dx(), b.Dy())
	for _, o := range p.ops {
		v := o.v
		switch o.kind {
		case 0:
			r.rz.MoveTo(v[0]-ox, v[1]-oy)
		case 1:
			r.rz.LineTo(v[0]-ox, v[1]-oy)
		case 2:
			r.rz.QuadTo(v[0]-ox, v[1]-oy, v[2]-ox, v[3]-oy)
		case 3:
			r.rz.CubeTo(v[0]-ox, v[1]-oy, v[2]-ox, v[3]-oy, v[4]-ox, v[5]-oy)
		case 4:
			r.rz.ClosePath()
		}
	}
	r.rz.Draw(r.img, b, image.NewUniform(c), image.Point{})
}

const kappa = 0.5522847498

func (r *Renderer) ellipse(cx, cy, rx, ry float64, c color.RGBA) {
	p := r.begin()
	p.move(cx+rx, cy)
	p.cube(cx+rx, cy+ry*kappa, cx+rx*kappa, cy+ry, cx, cy+ry)
	p.cube(cx-rx*kappa, cy+ry, cx-rx, cy+ry*kappa, cx-rx, cy)
	p.cube(cx-rx, cy-ry*kappa, cx-rx*kappa, cy-ry, cx, cy-ry)
	p.cube(cx+rx*kappa, cy-ry, cx+rx, cy-ry*kappa, cx+rx, cy)
	p.close()
	p.fill(c)
}

// outlined draws a shape twice: slightly bigger in outline colour, then in fill.
func (r *Renderer) outlinedEllipse(cx, cy, rx, ry, o float64, c color.RGBA) {
	r.ellipse(cx, cy, rx+o, ry+o, cOutline)
	r.ellipse(cx, cy, rx, ry, c)
}

func (r *Renderer) poly(pts [][2]float64, c color.RGBA) {
	p := r.begin()
	for i, q := range pts {
		if i == 0 {
			p.move(q[0], q[1])
		} else {
			p.line(q[0], q[1])
		}
	}
	p.close()
	p.fill(c)
}

func (r *Renderer) roundRect(x, y, w, h, rad float64, c color.RGBA) {
	p := r.begin()
	k := rad * (1 - kappa)
	p.move(x+rad, y)
	p.line(x+w-rad, y)
	p.cube(x+w-k, y, x+w, y+k, x+w, y+rad)
	p.line(x+w, y+h-rad)
	p.cube(x+w, y+h-k, x+w-k, y+h, x+w-rad, y+h)
	p.line(x+rad, y+h)
	p.cube(x+k, y+h, x, y+h-k, x, y+h-rad)
	p.line(x, y+rad)
	p.cube(x, y+k, x+k, y, x+rad, y)
	p.close()
	p.fill(c)
}

// capsule draws a thick line with round caps.
func (r *Renderer) capsule(x1, y1, x2, y2, w float64, c color.RGBA) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l < 1e-6 {
		r.ellipse(x1, y1, w/2, w/2, c)
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	r.poly([][2]float64{{x1 + nx, y1 + ny}, {x2 + nx, y2 + ny}, {x2 - nx, y2 - ny}, {x1 - nx, y1 - ny}}, c)
	r.ellipse(x1, y1, w/2, w/2, c)
	r.ellipse(x2, y2, w/2, w/2, c)
}

func (r *Renderer) polyline(pts [][2]float64, w float64, c color.RGBA) {
	for i := 1; i < len(pts); i++ {
		r.capsule(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], w, c)
	}
}

func quadPts(x0, y0, cx, cy, x1, y1 float64, n int) [][2]float64 {
	out := make([][2]float64, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		a, b, c := (1-t)*(1-t), 2*(1-t)*t, t*t
		out = append(out, [2]float64{a*x0 + b*cx + c*x1, a*y0 + b*cy + c*y1})
	}
	return out
}

func withAlpha(c color.RGBA, a float64) color.RGBA {
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(255 * a)}
}

func (r *Renderer) heart(cx, cy, s float64, c color.RGBA) {
	r.ellipse(cx-s*0.5, cy-s*0.25, s*0.55, s*0.55, c)
	r.ellipse(cx+s*0.5, cy-s*0.25, s*0.55, s*0.55, c)
	r.poly([][2]float64{{cx - s*1.0, cy - s*0.05}, {cx + s*1.0, cy - s*0.05}, {cx, cy + s*1.15}}, c)
}

// letterZ draws a small "Z".
func (r *Renderer) letterZ(cx, cy, s float64, c color.RGBA) {
	r.polyline([][2]float64{{cx - s, cy - s}, {cx + s, cy - s}, {cx - s, cy + s}, {cx + s, cy + s}}, math.Max(1.8, s*0.45), c)
}

func (r *Renderer) part(cx, cy, rx, ry float64, c color.RGBA) {
	r.ellipse(cx, cy, rx+2.6, ry+2.6, cOutline)
	r.ellipse(cx, cy, rx, ry, c)
}

func (r *Renderer) limb(x1, y1, x2, y2, w float64, c color.RGBA) {
	r.capsule(x1, y1, x2, y2, w+5, cOutline)
	r.capsule(x1, y1, x2, y2, w, c)
}

func (r *Renderer) eighth(cx, cy, s float64, c color.RGBA) {
	r.capsule(cx+s*0.8, cy, cx+s*0.8, cy-s*3.2, s*0.45, c)
	r.ellipse(cx, cy, s*1.05, s*0.8, c)
	r.polyline([][2]float64{{cx + s*0.8, cy - s*3.2}, {cx + s*2.2, cy - s*2.2}, {cx + s*2.0, cy - s*1.2}}, s*0.5, c)
}

func (r *Renderer) beamed(cx, cy, s float64, c color.RGBA) {
	r.ellipse(cx-s, cy, s*0.95, s*0.75, c)
	r.ellipse(cx+s*1.6, cy-s*0.5, s*0.95, s*0.75, c)
	r.capsule(cx-s*0.2, cy, cx-s*0.2, cy-s*3, s*0.4, c)
	r.capsule(cx+s*2.4, cy-s*0.5, cx+s*2.4, cy-s*3.5, s*0.4, c)
	r.capsule(cx-s*0.2, cy-s*3, cx+s*2.4, cy-s*3.5, s*0.8, c)
}

func (r *Renderer) star(cx, cy, s float64, c color.RGBA) {
	var pts [][2]float64
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		d := s
		if i%2 == 1 {
			d = s * 0.4
		}
		pts = append(pts, [2]float64{cx + d*math.Sin(a), cy - d*math.Cos(a)})
	}
	r.poly(pts, c)
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	if t > 1 {
		t = 1
	}
	if t < 0 {
		t = 0
	}
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

// Render draws the scene on a transparent background (premultiplied RGBA).
func (r *Renderer) Render(sc Scene) *image.RGBA {
	draw.Draw(r.img, r.img.Bounds(), image.Transparent, image.Point{}, draw.Src)
	for i := 0; i < r.N && i < len(sc.Poses); i++ {
		r.drawPet(sc.Poses[i], float64(i)*PetW, sc)
	}
	r.reset()
	r.oy = HudH
	for _, n := range sc.Notes {
		a := 1 - math.Pow(n.Age/1.7, 2.2)
		c := withAlpha(Palette[n.Col%len(Palette)], a)
		s := 5.0 + 1.2*math.Min(1, n.Age*4)
		switch n.Shape {
		case 0:
			r.eighth(n.X, n.Y, s, c)
		case 1:
			r.beamed(n.X, n.Y, s*0.9, c)
		case 2:
			r.heart(n.X, n.Y, s*1.1, c)
		default:
			r.star(n.X, n.Y, s*1.5, c)
		}
	}
	r.reset()
	r.drawHud(sc.Hud)
	r.oy = HudH
	if sc.Zs > 0.45 {
		for i := 0; i < r.N; i++ {
			cx := float64(i)*PetW + PetW/2
			for k := 0; k < 3; k++ {
				f := math.Mod(float64(k)*0.33, 1)
				r.letterZ(cx+34+float64(k)*9, 54-float64(k)*16-f*0, 4+float64(k)*2, withAlpha(Palette[1], 0.9-0.2*float64(k)))
			}
		}
	}
	return r.img
}

func (r *Renderer) drawPet(p Pose, ox float64, sc Scene) {
	const cx, floor = 85.0, 190.0
	b := bodies[p.Kind]
	// transform: squash about the feet, lean about the feet, hop
	r.reset()
	r.ox, r.oy = ox, HudH-p.Jump
	r.pivX, r.pivY = cx, floor
	r.sy = 1 - p.Squash
	r.sx = p.Turn * (1 + p.Squash*0.6)
	r.cs, r.sn = math.Cos(p.Lean), math.Sin(p.Lean)

	// beat glow behind the pet
	if sc.Glow > 0.03 {
		g := Palette[sc.Col%len(Palette)]
		r.ellipse(cx, 130, 72, 78, withAlpha(g, 0.16*sc.Glow))
		r.ellipse(cx, 130, 54, 60, withAlpha(g, 0.14*sc.Glow))
	}
	// floor shadow stays on the floor
	saveOy := r.oy
	r.oy = HudH
	r.ellipse(cx, floor-1, 36-p.Jump*0.25, 6, withAlpha(cOutline, 0.16))
	r.oy = saveOy

	switch p.Kind {
	case Ghost:
		r.drawGhost(p, b)
	case Robot:
		r.drawRobot(p, b)
	default:
		r.drawAnimal(p, b)
	}
}

func (r *Renderer) arms(p Pose, c color.RGBA, y float64) {
	for side := -1.0; side <= 1.0; side += 2 {
		u := p.ArmR
		if side < 0 {
			u = p.ArmL
		}
		phi := 0.3 + u*2.7
		sx0 := 85 + side*30
		hx, hy := sx0+side*math.Sin(phi)*30, y+math.Cos(phi)*30
		r.limb(sx0, y, hx, hy, 12, c)
		if side > 0 && p.Prop == 1 {
			r.drop(hx, hy-9, 8.6, cOutline)
			r.drop(hx, hy-9, 6.5, cBlue)
		}
	}
}

func (r *Renderer) eyes(p Pose, y float64, spread float64, patch bool) {
	for side := -1.0; side <= 1.0; side += 2 {
		x := 85 + side*spread
		if patch {
			r.ellipse(x, y, 10, 12.5, cEye)
		}
		switch p.Eyes {
		case 0:
			if patch {
				r.ellipse(x, y, 5.2, 6.2, cWhite)
				r.ellipse(x+side*-0.5, y+0.5, 3, 3.6, cEye)
			} else {
				r.ellipse(x, y, 4.6, 6.2, cEye)
				r.ellipse(x+1.4, y-2, 1.7, 1.9, cWhite)
			}
		case 1:
			c := cEye
			if patch {
				c = cWhite
			}
			r.polyline(quadPts(x-6, y+3, x, y-8, x+6, y+3, 6), 3, c)
		default:
			c := cEye
			if patch {
				c = cWhite
			}
			r.polyline([][2]float64{{x - 5.5, y + 1}, {x + 5.5, y + 1}}, 2.8, c)
		}
	}
}

func (r *Renderer) mouth(p Pose, y float64) {
	if p.Mouth < 0.12 {
		r.polyline(quadPts(79, y-1, 85, y+4, 91, y-1, 6), 2.6, cEye)
		return
	}
	h := 2 + 7*p.Mouth
	r.ellipse(85, y+h*0.3, 4.5+3*p.Mouth, h, cMouth)
	r.ellipse(85, y+h*0.3+h*0.55, 3+1.5*p.Mouth, h*0.4, cNose)
}

func (r *Renderer) headphones(p Pose, y, half float64) {
	pu := 2.2 * p.Pulse
	r.polyline(quadPts(85-half-2, y, 85, y-half*1.45, 85+half+2, y, 10), 6.5, cOutline)
	r.polyline(quadPts(85-half-2, y, 85, y-half*1.45, 85+half+2, y, 10), 3.6, cPhone)
	for side := -1.0; side <= 1.0; side += 2 {
		x := 85 + side*(half+2)
		r.ellipse(x, y+3, 8+pu+2.4, 12+pu+2.4, cOutline)
		r.ellipse(x, y+3, 8+pu, 12+pu, cPhone)
		r.ellipse(x, y+3, 4, 7, cPhoneLt)
	}
}

func (r *Renderer) drawAnimal(p Pose, b body) {
	// tail (cat) behind
	if p.Kind == Cat {
		tx := 114 + p.Tail*8
		r.polyline(quadPts(110, 170, 138, 160+p.Tail*8, tx+14, 120+p.Tail*12, 10), 15, cOutline)
		r.polyline(quadPts(110, 170, 138, 160+p.Tail*8, tx+14, 120+p.Tail*12, 10), 10, b.dark)
	}
	// ears behind the head
	earPulse := 3 * p.Pulse
	switch p.Kind {
	case Cat:
		r.poly([][2]float64{{49, 86}, {54, 52 - earPulse}, {80, 70}}, cOutline)
		r.poly([][2]float64{{121, 86}, {116, 52 - earPulse}, {90, 70}}, cOutline)
		r.poly([][2]float64{{53, 80}, {57, 58 - earPulse}, {74, 70}}, b.fur)
		r.poly([][2]float64{{117, 80}, {113, 58 - earPulse}, {96, 70}}, b.fur)
		r.poly([][2]float64{{58, 76}, {60, 63 - earPulse}, {70, 71}}, b.inner)
		r.poly([][2]float64{{112, 76}, {110, 63 - earPulse}, {100, 71}}, b.inner)
	case Bunny:
		for side := -1.0; side <= 1.0; side += 2 {
			bx := 85 + side*18
			tipX := bx + side*(4+6*p.Pulse) + p.Lean*-20
			r.limb(bx, 74, tipX, 20-earPulse, 20, b.fur)
			r.capsule(bx, 70, tipX-side*0.5, 28-earPulse, 8, b.inner)
		}
	case Panda:
		r.part(54, 72, 12, 12, b.dark)
		r.part(116, 72, 12, 12, b.dark)
	case Axolotl:
		for side := -1.0; side <= 1.0; side += 2 {
			for k := 0; k < 3; k++ {
				a := 0.5 + float64(k)*0.42 + 0.12*p.Pulse
				ex, ey := 85+side*(34+math.Sin(a)*22), 92-float64(k)*12-math.Cos(a)*6
				r.limb(85+side*30, 98-float64(k)*5, ex, ey, 7, b.dark)
				r.ellipse(ex, ey, 5.5, 4.2, mix(b.dark, cWhite, 0.25))
			}
		}
	}
	// feet and torso
	foot := b.fur
	arm := b.fur
	if p.Kind == Panda {
		foot, arm = b.dark, b.dark
	}
	if p.Kind == Penguin {
		foot = b.dark
	}
	if p.Kind == Frog {
		foot = b.dark
	}
	r.part(68, 184, 14, 8, foot)
	r.part(102, 184, 14, 8, foot)
	r.part(85, 150, 34, 33, b.fur)
	if p.Kind == Cat {
		for _, y := range []float64{140, 150, 160} {
			r.polyline([][2]float64{{60, y}, {68, y + 1}}, 3, b.dark)
			r.polyline([][2]float64{{110, y + 1}, {102, y}}, 3, b.dark)
		}
	}
	belly := mix(b.fur, cWhite, 0.55)
	switch p.Kind {
	case Penguin:
		belly = cWhite
	case Frog:
		belly = b.inner
	}
	r.ellipse(85, 156, 19, 21, belly)
	r.arms(p, arm, 140)
	// head
	r.part(85, 98, 40, 33, b.fur)
	eyeCol := p.Kind == Panda
	eyeY, eyeSp := 99.0, 17.0
	switch p.Kind {
	case Penguin:
		r.ellipse(85, 104, 30, 25, cWhite)
		r.ellipse(70, 96, 13, 12, cWhite)
		r.ellipse(100, 96, 13, 12, cWhite)
	case Frog:
		for _, x := range []float64{63, 107} {
			r.part(x, 74, 14, 13, b.fur)
			r.ellipse(x, 76, 9.5, 9.5, cWhite)
		}
		eyeY, eyeSp = 76, 22
	}
	if p.Kind == Cat {
		r.polyline([][2]float64{{66, 84}, {70, 78}}, 3, b.dark)
		r.polyline([][2]float64{{85, 80}, {85, 73}}, 3, b.dark)
		r.polyline([][2]float64{{104, 84}, {100, 78}}, 3, b.dark)
	}
	r.eyes(p, eyeY, eyeSp, eyeCol)
	// cheeks
	if p.Kind != Panda {
		r.ellipse(60, 112, 7, 4.5, withAlpha(cNose, 0.45))
		r.ellipse(110, 112, 7, 4.5, withAlpha(cNose, 0.45))
	}
	switch p.Kind {
	case Cat:
		r.poly([][2]float64{{81, 104}, {89, 104}, {85, 109}}, cNose)
		for side := -1.0; side <= 1.0; side += 2 {
			for k := -1.0; k <= 1.0; k++ {
				r.polyline([][2]float64{{85 + side*30, 108 + k*4}, {85 + side*45, 105 + k*7}}, 1.6, cOutline)
			}
		}
	case Bunny:
		r.ellipse(85, 106, 4, 3, cNose)
	case Panda:
		r.ellipse(85, 107, 5, 3.6, cEye)
	case Penguin:
		r.poly([][2]float64{{77, 105}, {93, 105}, {85, 115}}, b.dark)
		r.poly([][2]float64{{78, 105}, {92, 105}, {85, 109}}, mix(b.dark, cWhite, 0.3))
	}
	if p.Kind != Penguin {
		r.mouth(p, 115)
	}
	r.headphones(p, 96, 41)
}

func (r *Renderer) drawRobot(p Pose, b body) {
	r.limb(70, 176, 70, 184, 14, b.dark)
	r.limb(100, 176, 100, 184, 14, b.dark)
	r.part(68, 186, 14, 6, b.dark)
	r.part(102, 186, 14, 6, b.dark)
	r.roundRect(48.4, 118.4, 73.2, 56.2, 14, cOutline)
	r.roundRect(51, 121, 68, 51, 12, b.fur)
	// chest light bars follow the level
	for i := 0; i < 5; i++ {
		on := float64(i)/5 < p.Level
		c := mix(b.dark, Palette[2], 0)
		if on {
			c = Palette[(i+1)%len(Palette)]
		}
		r.roundRect(60+float64(i)*10, 144, 7, 18, 3, c)
	}
	r.arms(p, b.dark, 136)
	// head
	ant := 4 + 2*p.Pulse
	r.limb(85, 64, 85, 46, 4, b.dark)
	r.ellipse(85, 42, ant+2.4, ant+2.4, cOutline)
	r.ellipse(85, 42, ant, ant, mix(Palette[0], cWhite, p.Pulse*0.6))
	r.roundRect(44.4, 62.4, 81.2, 62.2, 18, cOutline)
	r.roundRect(47, 65, 76, 57, 16, b.fur)
	r.roundRect(54, 72, 62, 40, 10, b.inner)
	cy := 90.0
	for side := -1.0; side <= 1.0; side += 2 {
		x := 85 + side*15
		g := Palette[2]
		switch p.Eyes {
		case 1:
			r.polyline(quadPts(x-7, cy+4, x, cy-9, x+7, cy+4, 6), 3.6, g)
		case 2:
			r.polyline([][2]float64{{x - 6, cy + 1}, {x + 6, cy + 1}}, 3.2, g)
		default:
			r.roundRect(x-5.5, cy-8, 11, 16, 5, g)
		}
	}
	// speaker mouth: a tiny equaliser
	for i := 0; i < 5; i++ {
		h := 2 + 6*p.Mouth*(0.5+0.5*math.Sin(float64(i)*1.9+p.Level*9))
		r.roundRect(72+float64(i)*7, 106-h/2, 4, h, 2, Palette[3])
	}
	r.ellipse(57, 100, 4, 3, withAlpha(cNose, 0.5))
	r.ellipse(113, 100, 4, 3, withAlpha(cNose, 0.5))
	r.headphones(p, 94, 42)
}

func (r *Renderer) drawGhost(p Pose, b body) {
	r.arms(p, b.fur, 124)
	// body: dome + straight sides + wavy hem
	wob := math.Sin(p.Lean*6+p.Level*4) * 3
	r.part(85, 110, 40, 48, b.fur)
	r.roundRect(43-2.6, 110-2.6, 84+5.2, 62+2.6, 4, cOutline)
	for i := 0; i < 3; i++ {
		x := 59 + float64(i)*26
		r.ellipse(x, 172+wob*float64(i%2*2-1), 15.6, 12.4, cOutline)
	}
	r.roundRect(45, 108, 80, 62, 3, b.fur)
	for i := 0; i < 3; i++ {
		x := 59 + float64(i)*26
		r.ellipse(x, 172+wob*float64(i%2*2-1), 13, 10, b.fur)
	}
	r.ellipse(85, 112, 40, 46, b.fur)
	r.eyes(p, 100, 16, false)
	r.ellipse(61, 114, 7, 4.5, withAlpha(cNose, 0.5))
	r.ellipse(109, 114, 7, 4.5, withAlpha(cNose, 0.5))
	r.mouth(p, 118)
	r.headphones(p, 96, 42)
}
