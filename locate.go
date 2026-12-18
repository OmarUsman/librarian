package main

import (
	"encoding/json"
	"log"
	"math"
	"sort"
	"time"
)

// maxLocationGap is how far apart two shots can be for one to lend the other its location.
const maxLocationGap = 30 * time.Minute

type located struct {
	at       int64 // unix seconds
	lat, lon float64
	name     string
}

// parseTaken reads a stored capture time. zoned is false when the file had no
// UTC offset (DJI, Canon): then the time is the camera's wall clock.
func parseTaken(s string) (t time.Time, zoned bool, ok bool) {
	for _, l := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true, true
		}
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t, false, true
	}
	return time.Time{}, false, false
}

// wall turns a time into its wall-clock reading, counted as if it were UTC.
func wall(t time.Time) int64 {
	_, off := t.Zone()
	return t.Unix() + int64(off)
}

func nearest(list []located, at int64) (located, int64, bool) {
	i := sort.Search(len(list), func(i int) bool { return list[i].at >= at })
	best, gap, found := located{}, int64(math.MaxInt64), false
	for _, j := range []int{i - 1, i} {
		if j >= 0 && j < len(list) {
			d := list[j].at - at
			if d < 0 {
				d = -d
			}
			if d < gap {
				best, gap, found = list[j], d, true
			}
		}
	}
	return best, gap, found
}

// InferLocations gives files without GPS the location of the nearest shot that
// has GPS, if one was taken within maxLocationGap. Only Librarian's database is
// changed, never the files. Run again after imports, since new shots can be closer.
func (a *App) InferLocations() {
	rows, err := a.DB.db.Query(`SELECT id, name, taken, meta FROM files WHERE meta != '' AND kind IN ('photo','video')`)
	if err != nil {
		log.Println("locations:", err)
		return
	}
	type item struct {
		id          int64
		name, taken string
		meta        Meta
		raw         string
	}
	var items []*item
	var byInstant, byWall []located
	for rows.Next() {
		it := &item{}
		if err := rows.Scan(&it.id, &it.name, &it.taken, &it.raw); err != nil {
			continue
		}
		if json.Unmarshal([]byte(it.raw), &it.meta) != nil {
			continue
		}
		items = append(items, it)
		if it.meta.Lat == nil || it.meta.Lon == nil {
			continue
		}
		t, zoned, ok := parseTaken(it.taken)
		if !ok || !zoned {
			continue
		}
		l := located{lat: *it.meta.Lat, lon: *it.meta.Lon, name: it.name}
		l.at = t.Unix()
		byInstant = append(byInstant, l)
		l.at = wall(t)
		byWall = append(byWall, l)
	}
	rows.Close()
	sort.Slice(byInstant, func(i, j int) bool { return byInstant[i].at < byInstant[j].at })
	sort.Slice(byWall, func(i, j int) bool { return byWall[i].at < byWall[j].at })

	changed := 0
	for _, it := range items {
		m := it.meta
		m.ALat, m.ALon, m.AGap, m.AFrom = nil, nil, 0, ""
		if m.Lat == nil {
			if t, zoned, ok := parseTaken(it.taken); ok {
				var src located
				var gap int64
				var found bool
				if zoned {
					src, gap, found = nearest(byInstant, t.Unix())
				} else {
					src, gap, found = nearest(byWall, t.Unix()) // no offset: compare wall clocks
				}
				if found && gap <= int64(maxLocationGap/time.Second) {
					lat, lon := src.lat, src.lon
					m.ALat, m.ALon, m.AGap, m.AFrom = &lat, &lon, int(gap), src.name
				}
			}
		}
		b, err := json.Marshal(m)
		if err != nil || string(b) == it.raw {
			continue
		}
		if err := a.DB.SetMeta(it.id, string(b)); err != nil {
			log.Println("locations:", err)
			continue
		}
		changed++
	}
	if changed > 0 {
		log.Printf("locations: updated %d files", changed)
	}
}
