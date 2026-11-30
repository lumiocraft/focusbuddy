package buddy

import (
	"image"
	"image/color"
)

// Icon renders a square face icon (size x size, premultiplied RGBA) for the tray and the exe.
func Icon(size int) *image.RGBA {
	r := NewRenderer(1, 4)
	m := NewModel(1, Cat, DefaultSettings())
	m.Update(0.1)
	p := m.Scene()
	p.Poses[0].Eyes = 1
	p.Poses[0].Mouth = 0.5
	p.Poses[0].Pulse = 0.6
	big := r.Render(p)
	x0, y0, side := 34*4, (36+HudH)*4, 102*4
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sr, sg, sb, sa, n int
			ax0, ax1 := x0+x*side/size, x0+(x+1)*side/size
			ay0, ay1 := y0+y*side/size, y0+(y+1)*side/size
			for yy := ay0; yy < ay1; yy++ {
				for xx := ax0; xx < ax1; xx++ {
					c := big.RGBAAt(xx, yy)
					sr += int(c.R)
					sg += int(c.G)
					sb += int(c.B)
					sa += int(c.A)
					n++
				}
			}
			if n > 0 {
				out.SetRGBA(x, y, color.RGBA{uint8(sr / n), uint8(sg / n), uint8(sb / n), uint8(sa / n)})
			}
		}
	}
	return out
}
