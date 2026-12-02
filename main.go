// Focus Buddy: a tiny timer and friendly reminders, all local.
package main

import (
	"flag"
	"fmt"
	"github.com/lumiocraft/focusbuddy/internal/buddy"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

var version = "1.0.1"

func main() {
	gifOut := flag.String("export-gif", "", "export a scripted demo GIF")
	sheet := flag.String("export-sheet", "", "export a PNG showing the buddies")
	scale := flag.Float64("scale", 0, "size multiplier, 0.6 to 1.4 (0 uses your saved size)")
	self := flag.Bool("selftest", false, "automatic window and timer check")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()
	if err := checkScale(*scale); err != nil {
		fmt.Fprintln(os.Stderr, "focusbuddy:", err)
		os.Exit(2)
	}
	switch {
	case *ver:
		fmt.Println("Focus Buddy", version)
	case *sheet != "":
		check(writeSheet(*sheet))
	case *gifOut != "":
		r := buddy.NewRenderer(1, 0.9)
		var frames []*image.RGBA
		for mode := 0; mode < 5; mode++ {
			m := buddy.NewModel(7, buddy.Kind(mode), buddy.DefaultSettings())
			if mode != 0 {
				m.Start()
			}
			if mode == 2 {
				m.Skip()
			}
			if mode == 3 {
				m.Set.WaterMin = 1
				m.Update(60)
			}
			if mode == 4 {
				m.Update(1500)
			}
			for i := 0; i < 45; i++ {
				m.Update(0.04)
				frames = append(frames, composite(r.Render(m.Scene())))
			}
		}
		f, e := os.Create(*gifOut)
		check(e)
		defer f.Close()
		check(buddy.WriteGIF(f, frames, 4))
	default:
		check(run(*scale, *self))
	}
}

// checkScale accepts 0 (use the saved size) or a value in 0.6 to 1.4.
func checkScale(v float64) error {
	if v != 0 && (v < 0.6 || v > 1.4) {
		return fmt.Errorf("-scale must be between 0.6 and 1.4 (0 uses your saved size)")
	}
	return nil
}

func composite(src *image.RGBA) *image.RGBA {
	o := image.NewRGBA(src.Bounds())
	draw.Draw(o, o.Bounds(), &image.Uniform{color.RGBA{245, 241, 232, 255}}, image.Point{}, draw.Src)
	draw.Draw(o, o.Bounds(), src, image.Point{}, draw.Over)
	return o
}
func writeSheet(path string) error {
	const w, h = 170, 250
	img := image.NewRGBA(image.Rect(0, 0, w*4, h*2))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{245, 241, 232, 255}}, image.Point{}, draw.Src)
	r := buddy.NewRenderer(1, 1)
	for k := buddy.Kind(0); k < buddy.NumKinds; k++ {
		m := buddy.NewModel(5, k, buddy.DefaultSettings())
		m.Start()
		m.Update(3.4)
		if k%4 == 1 {
			m.Skip()
		}
		if k%4 == 2 {
			m.Set.WaterMin = 1
			m.Update(60)
		}
		if k%4 == 3 {
			m.Set.StretchMin = 1
			m.Update(60)
		}
		pt := image.Pt(int(k)%4*w, int(k)/4*h)
		draw.Draw(img, image.Rect(pt.X, pt.Y, pt.X+w, pt.Y+h), r.Render(m.Scene()), image.Point{}, draw.Over)
	}
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return png.Encode(f, img)
}
func check(e error) {
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
