package main

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// Some files only know when they were taken in UTC (most camera video). To
// put them on the right day we need the time zone the camera was in. In order:
//  1. an iPhone shot (in the library or this import), since phones always
//     record their real offset: one up to 6 hours later, else the last one
//     up to 14 days before (you stay where you were), else one up to 36 hours
//     later;
//  2. the zone the camera itself recorded (Sony), unless it is within an hour
//     of home, which usually means the camera just missed daylight saving;
//  3. home: this computer's time zone.

type zoneHint struct {
	at  int64 // unix seconds
	off int   // seconds east of UTC
}

type zoneFinder struct {
	hints []zoneHint
	home  *time.Location
}

func newZoneFinder(home *time.Location) *zoneFinder { return &zoneFinder{home: home} }

// add records a shot whose capture time carries its real offset.
func (z *zoneFinder) add(taken string) {
	if t, zoned, ok := parseTaken(taken); ok && zoned {
		_, off := t.Zone()
		z.hints = append(z.hints, zoneHint{t.Unix(), off})
	}
}

func (z *zoneFinder) sort() {
	sort.Slice(z.hints, func(i, j int) bool { return z.hints[i].at < z.hints[j].at })
}

// addLibrary loads every iPhone shot already in the library.
func (z *zoneFinder) addLibrary(db *DB) {
	rows, err := db.db.Query(`SELECT taken FROM files WHERE meta LIKE '%"make":"Apple"%' AND taken != ''`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			z.add(s)
		}
	}
}

// zone picks the zone for a UTC instant. cam is the camera's own offset, if any.
// It returns the zone and how it was chosen ("iphone", "camera" or "home").
func (z *zoneFinder) zone(at time.Time, cam *int) (*time.Location, string) {
	u := at.Unix()
	i := sort.Search(len(z.hints), func(i int) bool { return z.hints[i].at >= u })
	var before, after *zoneHint
	if i > 0 && u-z.hints[i-1].at <= 14*24*3600 {
		before = &z.hints[i-1]
	}
	if i < len(z.hints) && z.hints[i].at-u <= 36*3600 {
		after = &z.hints[i]
	}
	switch {
	case after != nil && after.at-u <= 6*3600:
		return time.FixedZone("", after.off), "iphone"
	case before != nil:
		return time.FixedZone("", before.off), "iphone"
	case after != nil:
		return time.FixedZone("", after.off), "iphone"
	}
	if cam != nil {
		_, home := at.In(z.home).Zone()
		if d := *cam - home; d > 3600 || d < -3600 {
			return time.FixedZone("", *cam), "camera"
		}
	}
	return z.home, "home"
}

var sonyCreated = regexp.MustCompile(`<CreationDate value="\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d([+-])(\d\d):(\d\d)"`)

// cameraOffset reads the UTC offset a Sony camera wrote into its clip.
func cameraOffset(path string) *int {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	const chunk = 256 << 10
	for _, off := range []int64{st.Size() - chunk, 0} {
		if off < 0 {
			off = 0
		}
		buf := make([]byte, chunk)
		n, _ := f.ReadAt(buf, off)
		if g := sonyCreated.FindSubmatch(buf[:n]); g != nil {
			h, _ := strconv.Atoi(string(g[2]))
			m, _ := strconv.Atoi(string(g[3]))
			s := (h*60 + m) * 60
			if g[1][0] == '-' {
				s = -s
			}
			return &s
		}
	}
	return nil
}

type ZoneChange struct {
	ID       int64  `json:"id"`
	Path     string `json:"path"`
	From     string `json:"from"`
	To       string `json:"to"`
	How      string `json:"how"`
	NewMonth bool   `json:"new_month"`
}

// FixZones re-zones camera photos and videos (not iPhone) whose real moment is
// known (a UTC time, or a camera time with its offset), using
// the same rules as imports. Only the database changes; files are never moved,
// so a clip that would land in another month is reported and left as is.
func (a *App) FixZones(dry bool) ([]ZoneChange, error) {
	rows, err := a.DB.db.Query(`SELECT id, path, name, kind, day, taken FROM files WHERE kind IN ('photo','video') AND taken != '' AND meta NOT LIKE '%"make":"Apple"%'`)
	if err != nil {
		return nil, err
	}
	type row struct {
		id                           int64
		path, name, kind, day, taken string
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.path, &r.name, &r.kind, &r.day, &r.taken) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	z := newZoneFinder(time.Local)
	z.addLibrary(a.DB)
	z.sort()
	var out []ZoneChange
	for _, r := range list {
		if djiRe.MatchString(r.name) {
			continue // DJI names carry the local time
		}
		at, zoned, ok := parseTaken(r.taken)
		if !ok || !zoned {
			continue
		}
		var cam *int
		if r.kind == "video" {
			cam = cameraOffset(a.abs(r.path))
		} else {
			_, off := at.Zone() // the zone the camera wrote into the photo
			cam = &off
		}
		loc, how := z.zone(at, cam)
		lt := at.In(loc)
		taken := lt.Format("2006-01-02T15:04:05-07:00")
		if taken == r.taken {
			continue
		}
		c := ZoneChange{r.id, r.path, r.taken, taken, how, lt.Format("2006-01") != r.day[:7]}
		out = append(out, c)
		if dry {
			continue
		}
		day := lt.Format("2006-01-02")
		if c.NewMonth {
			day = r.day // keep it with its folder
		}
		if _, err := a.DB.db.Exec(`UPDATE files SET taken = ?, day = ? WHERE id = ?`, taken, day, r.id); err != nil {
			return out, err
		}
	}
	return out, nil
}
