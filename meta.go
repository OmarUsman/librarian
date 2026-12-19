package main

// Meta is the extra detail shown in the info panel: camera, lens, exposure,
// location and video stream details. Stored as JSON in files.meta.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Meta struct {
	Make       string   `json:"make,omitempty"`
	Model      string   `json:"model,omitempty"`
	Lens       string   `json:"lens,omitempty"`
	Screenshot bool     `json:"ss,omitempty"` // the device marked it as a screenshot
	Software   string   `json:"sw,omitempty"`
	ISO        int      `json:"iso,omitempty"`
	FNumber    float64  `json:"f,omitempty"`
	Exposure   string   `json:"exp,omitempty"` // "1/120"
	Focal      float64  `json:"mm,omitempty"`
	Focal35    int      `json:"mm35,omitempty"`
	Lat        *float64 `json:"lat,omitempty"`
	Lon        *float64 `json:"lon,omitempty"`
	Alt        *float64 `json:"alt,omitempty"`
	FPS        float64  `json:"fps,omitempty"`
	Bitrate    int64    `json:"br,omitempty"` // bits per second
	Color      string   `json:"color,omitempty"`
	Bits       int      `json:"bits,omitempty"`
	Audio      string   `json:"audio,omitempty"`
	// Approximate location borrowed from the nearest shot with GPS (see InferLocations).
	ALat  *float64 `json:"alat,omitempty"`
	ALon  *float64 `json:"alon,omitempty"`
	AGap  int      `json:"agap,omitempty"`  // seconds between the two shots
	AFrom string   `json:"afrom,omitempty"` // file or track name it came from
	ASrc  string   `json:"asrc,omitempty"`  // "track" or "shot"
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func (m *Meta) SetGPS(lat, lon, alt float64) {
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return
	}
	la, lo := round(lat, 6), round(lon, 6)
	m.Lat, m.Lon = &la, &lo
	if alt != 0 {
		a := round(alt, 1)
		m.Alt = &a
	}
}

// exposureText turns 0.008333 into "1/120" and 2.5 into "2.5".
func exposureText(s float64) string {
	if s <= 0 {
		return ""
	}
	if s >= 1 {
		return strconv.FormatFloat(round(s, 1), 'f', -1, 64)
	}
	return fmt.Sprintf("1/%d", int(math.Round(1/s)))
}

// ISO 6709 location, as phones and some cameras write it: "+31.2304+121.4737+012.000/".
var iso6709 = regexp.MustCompile(`^([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)?`)

func parseISO6709(s string) (lat, lon, alt float64, ok bool) {
	g := iso6709.FindStringSubmatch(strings.TrimSpace(s))
	if g == nil {
		return 0, 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(g[1], 64)
	lon, err2 := strconv.ParseFloat(g[2], 64)
	if err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	if g[3] != "" {
		alt, _ = strconv.ParseFloat(g[3], 64)
	}
	return lat, lon, alt, true
}

// fraction parses ffprobe's "30000/1001".
func fraction(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	if !ok {
		v, _ := strconv.ParseFloat(s, 64)
		return v
	}
	a, _ := strconv.ParseFloat(n, 64)
	b, _ := strconv.ParseFloat(d, 64)
	if b == 0 {
		return 0
	}
	return a / b
}

// guessMake names the camera maker from file naming conventions when the file doesn't say.
func guessMake(name, brand string) string {
	base := strings.ToUpper(filepath.Base(name))
	switch {
	case strings.HasPrefix(base, "DJI_"):
		return "DJI"
	case strings.EqualFold(strings.TrimSpace(brand), "XAVC"):
		return "Sony"
	}
	return ""
}

// Sony cameras write an XML block (NonRealTimeMeta) inside each MP4 with the
// camera model and picture profile; ffprobe doesn't show it. It sits near the
// start or the end of the file, so only those parts are read.
var (
	sonyDevice = regexp.MustCompile(`<Device manufacturer="([^"]*)" modelName="([^"]*)"`)
	sonyGamma  = regexp.MustCompile(`captureGammaEquation="([^"]*)"`)
)

func readSonyXML(path string, m *Meta) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	const chunk = 256 << 10
	try := func(off int64) bool {
		if off < 0 {
			off = 0
		}
		buf := make([]byte, chunk)
		n, _ := f.ReadAt(buf, off)
		if n == 0 {
			return false
		}
		buf = buf[:n]
		g := sonyDevice.FindSubmatch(buf)
		if g == nil {
			return false
		}
		m.Make, m.Model = string(g[1]), string(g[2])
		if c := sonyGamma.FindSubmatch(buf); c != nil {
			switch gamma := strings.ToLower(string(c[1])); {
			case strings.Contains(gamma, "hlg"):
				m.Color = "HDR (HLG)"
			case strings.HasPrefix(gamma, "s-log"):
				m.Color = strings.ToUpper(gamma[:1]) + gamma[1:]
			}
		}
		return true
	}
	if !try(st.Size() - chunk) {
		try(0)
	}
}
