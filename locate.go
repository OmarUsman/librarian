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

// InferLocations gives files without GPS a location: from a GPS track when one
// covers the capture time, else from the nearest shot with GPS taken within
// maxLocationGap. Only Librarian's database is changed, never the files. Run
// again after imports, since new shots or tracks can be closer. Returns how many
// files got their location from a track.
func (a *App) InferLocations() int {
	a.locMu.Lock()
	defer a.locMu.Unlock()
	track, err := a.DB.trackPoints()
	if err != nil {
		log.Println("locations:", err)
	}
	rows, err := a.DB.db.Query(`SELECT id, name, taken, meta FROM files WHERE meta != '' AND kind IN ('photo','video')`)
	if err != nil {
		log.Println("locations:", err)
		return 0
	}
	type item struct {
		id          int64
		name, taken string
		meta        Meta
		raw         string
	}
	var items []*item
	var byInstant, byWall []located
	var offsets []located // Apple shots: wall clock (at) and their real UTC offset (lat)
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
	for _, it := range items {
		if it.meta.Make != "Apple" {
			continue
		}
		if t, zoned, ok := parseTaken(it.taken); ok && zoned {
			_, off := t.Zone()
			offsets = append(offsets, located{at: wall(t), lat: float64(off)})
		}
	}
	rows.Close()
	sort.Slice(byInstant, func(i, j int) bool { return byInstant[i].at < byInstant[j].at })
	sort.Slice(byWall, func(i, j int) bool { return byWall[i].at < byWall[j].at })
	sort.Slice(offsets, func(i, j int) bool { return offsets[i].at < offsets[j].at })
	// instant turns a time without an offset (camera wall clock) into unix time,
	// using the offset of the nearest iPhone shot, else this computer's zone.
	instant := func(t time.Time) int64 {
		if o, gap, ok := nearest(offsets, t.Unix()); ok && gap <= 36*3600 {
			return t.Unix() - int64(o.lat)
		}
		lt := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
		return lt.Unix()
	}
	fromTracks := 0

	changed := 0
	for _, it := range items {
		m := it.meta
		m.ALat, m.ALon, m.AGap, m.AFrom, m.ASrc = nil, nil, 0, "", ""
		if m.Lat == nil {
			if t, zoned, ok := parseTaken(it.taken); ok {
				at := t.Unix()
				if !zoned {
					at = instant(t)
				}
				if p, gap, found := onTrack(track, at); found {
					lat, lon := p.lat, p.lon
					m.ALat, m.ALon, m.AGap, m.AFrom, m.ASrc = &lat, &lon, int(gap), p.name, "track"
					fromTracks++
					goto save
				}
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
					m.ALat, m.ALon, m.AGap, m.AFrom, m.ASrc = &lat, &lon, int(gap), src.name, "shot"
				}
			}
		}
	save:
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
	return fromTracks
}
