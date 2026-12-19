package main

// Minimal EXIF reader for JPEG and HEIC/HEIF: capture date (camera wall-clock),
// timezone offset if recorded, orientation and pixel size. No dependencies.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

type ExifInfo struct {
	DateTime    string // "2006:01:02 15:04:05", camera wall-clock
	Offset      string // "+08:00" when the camera recorded it
	Orientation int
	Width       int
	Height      int
	Meta        Meta // camera, lens, exposure and GPS, for the info panel
}

var errNoExif = errors.New("no exif")

// Day returns YYYY-MM-DD from the camera clock, or "" if missing or implausible.
func (e *ExifInfo) Day() string {
	if e == nil || len(e.DateTime) < 10 {
		return ""
	}
	y, err := strconv.Atoi(e.DateTime[:4])
	if err != nil || !validYear(y) {
		return ""
	}
	return strings.ReplaceAll(e.DateTime[:10], ":", "-")
}

func (e *ExifInfo) Taken() string {
	if e == nil || len(e.DateTime) < 19 || e.Day() == "" {
		return ""
	}
	t := e.Day() + "T" + e.DateTime[11:19]
	if len(e.Offset) == 6 {
		t += e.Offset
	}
	return t
}

func readExif(path string) (*ExifInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 12)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, errNoExif
	}
	switch {
	case head[0] == 0xFF && head[1] == 0xD8:
		return readJPEGExif(f)
	case string(head[4:8]) == "ftyp":
		return readHEIFExif(f)
	}
	return nil, errNoExif
}

func readJPEGExif(f *os.File) (*ExifInfo, error) {
	if _, err := f.Seek(2, io.SeekStart); err != nil {
		return nil, err
	}
	r := bufio.NewReaderSize(f, 64<<10)
	var info *ExifInfo
	w, h := 0, 0
	for {
		b, err := r.ReadByte()
		if err != nil {
			break
		}
		if b != 0xFF {
			continue
		}
		m, err := r.ReadByte()
		for err == nil && m == 0xFF {
			m, err = r.ReadByte()
		}
		if err != nil {
			break
		}
		if m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7) {
			continue
		}
		if m == 0xD9 || m == 0xDA { // end of image / start of scan
			break
		}
		var lb [2]byte
		if _, err := io.ReadFull(r, lb[:]); err != nil {
			break
		}
		n := int(binary.BigEndian.Uint16(lb[:])) - 2
		if n < 0 {
			break
		}
		isSOF := m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC
		if (m == 0xE1 && info == nil) || isSOF {
			seg := make([]byte, n)
			if _, err := io.ReadFull(r, seg); err != nil {
				break
			}
			if m == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
				info = parseTIFF(seg[6:])
			} else if isSOF && n >= 5 {
				h = int(binary.BigEndian.Uint16(seg[1:3]))
				w = int(binary.BigEndian.Uint16(seg[3:5]))
			}
			continue
		}
		if _, err := r.Discard(n); err != nil {
			break
		}
	}
	if info == nil {
		info = &ExifInfo{}
	}
	if w > 0 && h > 0 {
		info.Width, info.Height = w, h
	}
	if info.DateTime == "" && info.Width == 0 {
		return nil, errNoExif
	}
	return info, nil
}

// --- HEIF (ISO BMFF) ----------------------------------------------------------

type isoBox struct {
	typ  string
	body []byte
}

func parseBoxes(b []byte) []isoBox {
	var out []isoBox
	for len(b) >= 8 {
		sz := uint64(binary.BigEndian.Uint32(b[0:4]))
		typ := string(b[4:8])
		hdr := uint64(8)
		if sz == 1 {
			if len(b) < 16 {
				break
			}
			sz = binary.BigEndian.Uint64(b[8:16])
			hdr = 16
		} else if sz == 0 {
			sz = uint64(len(b))
		}
		if sz < hdr || sz > uint64(len(b)) {
			break
		}
		out = append(out, isoBox{typ, b[hdr:sz]})
		b = b[sz:]
	}
	return out
}

func readHEIFExif(f *os.File) (*ExifInfo, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := st.Size()
	var off int64
	hdr := make([]byte, 16)
	for off+8 <= size {
		if _, err := f.ReadAt(hdr[:8], off); err != nil {
			return nil, err
		}
		bsize := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		hlen := int64(8)
		if bsize == 1 {
			if _, err := f.ReadAt(hdr[8:16], off+8); err != nil {
				return nil, err
			}
			bsize = int64(binary.BigEndian.Uint64(hdr[8:16]))
			hlen = 16
		} else if bsize == 0 {
			bsize = size - off
		}
		if bsize < hlen {
			return nil, errNoExif
		}
		if typ == "meta" {
			if bsize > 32<<20 {
				return nil, errNoExif
			}
			buf := make([]byte, bsize-hlen)
			if _, err := f.ReadAt(buf, off+hlen); err != nil {
				return nil, err
			}
			return exifFromMeta(f, buf)
		}
		off += bsize
	}
	return nil, errNoExif
}

func exifFromMeta(f *os.File, meta []byte) (*ExifInfo, error) {
	if len(meta) < 4 {
		return nil, errNoExif
	}
	var exifID uint32
	found := false
	var iloc []byte
	for _, c := range parseBoxes(meta[4:]) { // skip FullBox version/flags
		switch c.typ {
		case "iinf":
			if id, ok := findExifItem(c.body); ok {
				exifID, found = id, true
			}
		case "iloc":
			iloc = c.body
		}
	}
	if !found || iloc == nil {
		return nil, errNoExif
	}
	data, err := readIlocItem(f, iloc, exifID)
	if err != nil || len(data) < 4 {
		return nil, errNoExif
	}
	skip := int(binary.BigEndian.Uint32(data[0:4]))
	tiff := data[4:]
	if skip > 0 && skip < len(tiff) {
		tiff = tiff[skip:]
	}
	if !isTIFF(tiff) {
		k := -1
		if i := bytes.Index(data, []byte("II*\x00")); i >= 0 {
			k = i
		}
		if j := bytes.Index(data, []byte("MM\x00*")); j >= 0 && (k < 0 || j < k) {
			k = j
		}
		if k < 0 {
			return nil, errNoExif
		}
		tiff = data[k:]
	}
	info := parseTIFF(tiff)
	if info == nil {
		return nil, errNoExif
	}
	return info, nil
}

func findExifItem(b []byte) (uint32, bool) {
	if len(b) < 6 {
		return 0, false
	}
	p := 4
	if b[0] == 0 {
		p += 2
	} else {
		p += 4
	}
	if p > len(b) {
		return 0, false
	}
	for _, e := range parseBoxes(b[p:]) {
		if e.typ != "infe" || len(e.body) < 4 {
			continue
		}
		q := 4
		var id uint32
		switch e.body[0] {
		case 2:
			if len(e.body) < q+2 {
				continue
			}
			id = uint32(binary.BigEndian.Uint16(e.body[q:]))
			q += 2
		case 3:
			if len(e.body) < q+4 {
				continue
			}
			id = binary.BigEndian.Uint32(e.body[q:])
			q += 4
		default:
			continue
		}
		q += 2 // item_protection_index
		if len(e.body) >= q+4 && string(e.body[q:q+4]) == "Exif" {
			return id, true
		}
	}
	return 0, false
}

func readN(b []byte, p *int, n int) (uint64, bool) {
	if n == 0 {
		return 0, true
	}
	if n > 8 || *p+n > len(b) {
		return 0, false
	}
	var v uint64
	for i := 0; i < n; i++ {
		v = v<<8 | uint64(b[*p+i])
	}
	*p += n
	return v, true
}

func readIlocItem(f *os.File, b []byte, want uint32) ([]byte, error) {
	if len(b) < 8 {
		return nil, errNoExif
	}
	v := b[0]
	p := 4
	offSize, lenSize := int(b[p]>>4), int(b[p]&0xF)
	p++
	baseSize, idxSize := int(b[p]>>4), 0
	if v == 1 || v == 2 {
		idxSize = int(b[p] & 0xF)
	}
	p++
	var count uint64
	var ok bool
	if v < 2 {
		count, ok = readN(b, &p, 2)
	} else {
		count, ok = readN(b, &p, 4)
	}
	if !ok {
		return nil, errNoExif
	}
	for i := uint64(0); i < count; i++ {
		var id uint64
		if v < 2 {
			id, ok = readN(b, &p, 2)
		} else {
			id, ok = readN(b, &p, 4)
		}
		if !ok {
			return nil, errNoExif
		}
		method := uint64(0)
		if v == 1 || v == 2 {
			x, ok := readN(b, &p, 2)
			if !ok {
				return nil, errNoExif
			}
			method = x & 0xF
		}
		if _, ok = readN(b, &p, 2); !ok { // data_reference_index
			return nil, errNoExif
		}
		base, ok := readN(b, &p, baseSize)
		if !ok {
			return nil, errNoExif
		}
		extents, ok := readN(b, &p, 2)
		if !ok {
			return nil, errNoExif
		}
		var data []byte
		for e := uint64(0); e < extents; e++ {
			if idxSize > 0 {
				if _, ok = readN(b, &p, idxSize); !ok {
					return nil, errNoExif
				}
			}
			eo, ok1 := readN(b, &p, offSize)
			el, ok2 := readN(b, &p, lenSize)
			if !ok1 || !ok2 {
				return nil, errNoExif
			}
			if uint32(id) == want && method == 0 {
				if el == 0 || el > 8<<20 {
					return nil, errNoExif
				}
				chunk := make([]byte, el)
				if _, err := f.ReadAt(chunk, int64(base+eo)); err != nil {
					return nil, err
				}
				data = append(data, chunk...)
			}
		}
		if uint32(id) == want {
			if data == nil {
				return nil, errNoExif
			}
			return data, nil
		}
	}
	return nil, errNoExif
}

// --- TIFF / EXIF ----------------------------------------------------------------

func isTIFF(b []byte) bool {
	return len(b) >= 8 && (string(b[:4]) == "II*\x00" || string(b[:4]) == "MM\x00*")
}

func parseTIFF(b []byte) *ExifInfo {
	if !isTIFF(b) {
		return nil
	}
	var bo binary.ByteOrder = binary.BigEndian
	if b[0] == 'I' {
		bo = binary.LittleEndian
	}
	u16 := func(o int) (int, bool) {
		if o < 0 || o+2 > len(b) {
			return 0, false
		}
		return int(bo.Uint16(b[o:])), true
	}
	u32 := func(o int) (int, bool) {
		if o < 0 || o+4 > len(b) {
			return 0, false
		}
		return int(bo.Uint32(b[o:])), true
	}
	ascii := func(e int) string {
		count, ok := u32(e + 4)
		if !ok || count <= 0 || count > 64 {
			return ""
		}
		var s []byte
		if count <= 4 {
			s = b[e+8 : e+8+count]
		} else {
			off, ok := u32(e + 8)
			if !ok || off < 0 || off+count > len(b) {
				return ""
			}
			s = b[off : off+count]
		}
		return strings.TrimRight(string(s), "\x00 ")
	}
	num := func(e int) int {
		typ, _ := u16(e + 2)
		if typ == 3 { // SHORT
			v, _ := u16(e + 8)
			return v
		}
		v, _ := u32(e + 8)
		return v
	}
	// rat reads the i-th unsigned rational an entry points at.
	rat := func(e, i int) float64 {
		off, ok := u32(e + 8)
		if !ok {
			return 0
		}
		n, ok1 := u32(off + i*8)
		d, ok2 := u32(off + i*8 + 4)
		if !ok1 || !ok2 || d == 0 {
			return 0
		}
		return float64(n) / float64(d)
	}
	walk := func(ifd int, fn func(tag, entry int)) {
		n, ok := u16(ifd)
		if !ok || n > 1000 {
			return
		}
		for i := 0; i < n; i++ {
			e := ifd + 2 + i*12
			if e+12 > len(b) {
				return
			}
			tag, _ := u16(e)
			fn(tag, e)
		}
	}
	info := &ExifInfo{}
	ifd0, ok := u32(4)
	if !ok {
		return nil
	}
	exifIFD, gpsIFD := 0, 0
	var dt0, digitized string
	m := &info.Meta
	walk(ifd0, func(tag, e int) {
		switch tag {
		case 0x0112:
			info.Orientation = num(e)
		case 0x8769:
			exifIFD = num(e)
		case 0x8825:
			gpsIFD = num(e)
		case 0x0132:
			dt0 = ascii(e)
		case 0x010F:
			m.Make = ascii(e)
		case 0x0110:
			m.Model = ascii(e)
		case 0x0131:
			m.Software = ascii(e)
		}
	})
	if exifIFD > 0 {
		walk(exifIFD, func(tag, e int) {
			switch tag {
			case 0x9003:
				info.DateTime = ascii(e)
			case 0x9004:
				digitized = ascii(e)
			case 0x9011:
				info.Offset = ascii(e)
			case 0xA002:
				info.Width = num(e)
			case 0xA003:
				info.Height = num(e)
			case 0x8827:
				m.ISO = num(e)
			case 0x829D:
				m.FNumber = round(rat(e, 0), 1)
			case 0x829A:
				m.Exposure = exposureText(rat(e, 0))
			case 0x920A:
				m.Focal = round(rat(e, 0), 1)
			case 0xA405:
				m.Focal35 = num(e)
			case 0xA434:
				m.Lens = ascii(e)
			case 0x9286: // UserComment: iPhones write "Screenshot" here
				if strings.Contains(ascii(e), "Screenshot") {
					m.Screenshot = true
				}
			}
		})
	}
	if gpsIFD > 0 {
		var latRef, lonRef string
		var lat, lon, alt float64
		hasLat, hasLon, below := false, false, false
		walk(gpsIFD, func(tag, e int) {
			switch tag {
			case 1:
				latRef = ascii(e)
			case 2:
				lat, hasLat = rat(e, 0)+rat(e, 1)/60+rat(e, 2)/3600, true
			case 3:
				lonRef = ascii(e)
			case 4:
				lon, hasLon = rat(e, 0)+rat(e, 1)/60+rat(e, 2)/3600, true
			case 5:
				below = e+8 < len(b) && b[e+8] == 1 // BYTE: 1 means below sea level
			case 6:
				alt = rat(e, 0)
			}
		})
		if hasLat && hasLon && (lat != 0 || lon != 0) {
			if latRef == "S" {
				lat = -lat
			}
			if lonRef == "W" {
				lon = -lon
			}
			if below {
				alt = -alt
			}
			m.SetGPS(lat, lon, alt)
		}
	}
	for _, cand := range []string{info.DateTime, digitized, dt0} {
		if (&ExifInfo{DateTime: cand}).Day() != "" {
			info.DateTime = cand
			break
		}
		info.DateTime = ""
	}
	if info.DateTime == "" {
		info.Offset = ""
	}
	return info
}
