// Draws Librarian's app icon (1024px) and menu bar template icon (36px).
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

type rgba struct{ r, g, b, a float64 }

func hex(s string) rgba {
	var v [3]float64
	for i := 0; i < 3; i++ {
		var x int
		for _, c := range s[1+2*i : 3+2*i] {
			x *= 16
			switch {
			case c >= '0' && c <= '9':
				x += int(c - '0')
			default:
				x += int(c-'a') + 10
			}
		}
		v[i] = float64(x) / 255
	}
	return rgba{v[0], v[1], v[2], 1}
}

func over(dst, src rgba) rgba {
	a := src.a + dst.a*(1-src.a)
	if a == 0 {
		return rgba{}
	}
	f := func(s, d float64) float64 { return (s*src.a + d*dst.a*(1-src.a)) / a }
	return rgba{f(src.r, dst.r), f(src.g, dst.g), f(src.b, dst.b), a}
}

// Signed distance to a rounded rectangle centred at (cx,cy), half size (hw,hh), radius r, rotated by ang.
func rrect(x, y, cx, cy, hw, hh, r, ang float64) float64 {
	dx, dy := x-cx, y-cy
	c, s := math.Cos(-ang), math.Sin(-ang)
	px, py := math.Abs(dx*c-dy*s), math.Abs(dx*s+dy*c)
	qx, qy := px-hw+r, py-hh+r
	out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	return out + math.Min(math.Max(qx, qy), 0) - r
}

// local coordinates inside a rotated card, origin at card centre
func local(x, y, cx, cy, ang float64) (float64, float64) {
	dx, dy := x-cx, y-cy
	c, s := math.Cos(-ang), math.Sin(-ang)
	return dx*c - dy*s, dx*s + dy*c
}

func inTri(px, py, ax, ay, bx, by, cx, cy float64) bool {
	d := func(x1, y1, x2, y2, x3, y3 float64) float64 { return (x1-x3)*(y2-y3) - (x2-x3)*(y1-y3) }
	d1, d2, d3 := d(px, py, ax, ay, bx, by), d(px, py, bx, by, cx, cy), d(px, py, cx, cy, ax, ay)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func render(size, ss int, shade func(x, y float64) rgba) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var acc rgba
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := shade(float64(x)+(float64(sx)+0.5)/float64(ss), float64(y)+(float64(sy)+0.5)/float64(ss))
					acc.r += c.r * c.a
					acc.g += c.g * c.a
					acc.b += c.b * c.a
					acc.a += c.a
				}
			}
			n := float64(ss * ss)
			if acc.a > 0 {
				acc.r, acc.g, acc.b = acc.r/acc.a, acc.g/acc.a, acc.b/acc.a
			}
			acc.a /= n
			img.SetNRGBA(x, y, color.NRGBA{uint8(acc.r*255 + .5), uint8(acc.g*255 + .5), uint8(acc.b*255 + .5), uint8(acc.a*255 + .5)})
		}
	}
	return img
}

func lerp(a, b rgba, t float64) rgba {
	return rgba{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

func appIcon(x, y float64) rgba {
	var c rgba
	// macOS icon grid: 824px squircle-ish tile centred in 1024
	if d := rrect(x, y, 512, 512, 412, 412, 185, 0); d <= 0 {
		c = lerp(hex("#2c3140"), hex("#15161a"), y/1024)
	} else {
		// soft drop shadow
		if d2 := rrect(x, y-12, 512, 512, 412, 412, 185, 0); d2 < 28 {
			return rgba{0, 0, 0, 0.28 * (1 - math.Max(d2, 0)/28)}
		}
		return rgba{}
	}
	type card struct {
		cx, cy, ang float64
		fill        rgba
	}
	deg := math.Pi / 180
	cards := []card{
		{470, 470, -14 * deg, hex("#f0a24a")},
		{548, 488, 10 * deg, hex("#4c8dff")},
	}
	for _, k := range cards {
		if d := rrect(x, y, k.cx, k.cy, 230, 180, 36, k.ang); d < 18 {
			if d > 0 {
				c = over(c, rgba{0, 0, 0, 0.25 * (1 - d/18)})
			} else {
				c = over(c, k.fill)
			}
		}
	}
	// front photo
	fx, fy, fa := 512.0, 560.0, -3*deg
	if d := rrect(x, y, fx, fy, 260, 205, 34, fa); d < 22 {
		if d > 0 {
			return over(c, rgba{0, 0, 0, 0.35 * (1 - d/22)})
		}
		c = hex("#f4f5f7")
		lx, ly := local(x, y, fx, fy, fa)
		if rrect(lx, ly, 0, -8, 226, 171, 14, 0) <= 0 {
			// photo: sky, sun, mountains
			c = lerp(hex("#7fb2ff"), hex("#d9e8ff"), (ly+179)/342)
			if math.Hypot(lx-110, ly+80) < 42 {
				c = hex("#ffd166")
			}
			if inTri(lx, ly, -226, 163, -60, -60, 110, 163) {
				c = hex("#3a4f7a")
			}
			if inTri(lx, ly, -10, 163, 100, 10, 226, 163) {
				c = hex("#2a3a5e")
			}
			if inTri(lx, ly, -97, -11, -60, -60, -23, -11) {
				c = hex("#eef3ff")
			}
		}
	}
	return c
}

func trayIcon(x, y float64) rgba {
	ink := rgba{0, 0, 0, 1}
	// back card outline (offset up-right)
	if d := rrect(x, y, 20.5, 14, 11, 8.5, 2.5, 0); math.Abs(d) < 1.4 && !(rrect(x, y, 16, 19, 13.5, 11, 3.5, 0) < 1.6) {
		return ink
	}
	// front card outline
	d := rrect(x, y, 16, 19, 12.5, 10, 2.5, 0)
	if math.Abs(d) < 1.5 {
		return ink
	}
	if d < 0 {
		if inTri(x, y, 5.5, 27, 13, 17, 20.5, 27) || inTri(x, y, 14, 27, 20.5, 20, 27, 27) {
			return ink
		}
		if math.Hypot(x-22, y-14.5) < 2.4 {
			return ink
		}
	}
	return rgba{}
}

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func main() {
	out := os.Args[1]
	save(out+"/AppIcon-1024.png", render(1024, 3, appIcon))
	save(out+"/tray.png", render(36, 6, trayIcon))
}
