package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// GPS tracks: GPX files recorded on a phone during a trip. Their points give
// shots without GPS an exact location, matched by capture time.

const (
	trackMaxSpan    = 15 * 60 // seconds: interpolate between points at most this far apart
	trackMaxNearest = 10 * 60 // seconds: otherwise use the nearest point if this close
)

type TrackInfo struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Points int    `json:"points"`
	Start  int64  `json:"start"`
	End    int64  `json:"end"`
	Added  int64  `json:"added"`
}

type trackPoint struct {
	t        int64
	lat, lon float64
	ele      *float64
}

type gpxDoc struct {
	Name string `xml:"metadata>name"`
	Trk  []struct {
		Name string `xml:"name"`
		Seg  []struct {
			Pt []gpxPt `xml:"trkpt"`
		} `xml:"trkseg"`
	} `xml:"trk"`
	Wpt []gpxPt `xml:"wpt"`
}

type gpxPt struct {
	Lat  float64  `xml:"lat,attr"`
	Lon  float64  `xml:"lon,attr"`
	Ele  *float64 `xml:"ele"`
	Time string   `xml:"time"`
}

// parseGPX reads the timed points of a GPX file, oldest first. Points without
// a time can't be matched to photos and are skipped.
func parseGPX(r io.Reader) ([]trackPoint, string, error) {
	var doc gpxDoc
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, "", fmt.Errorf("not a GPX file: %w", err)
	}
	var pts []trackPoint
	add := func(p gpxPt) {
		t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(p.Time))
		if err != nil || p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 || (p.Lat == 0 && p.Lon == 0) {
			return
		}
		pts = append(pts, trackPoint{t: t.Unix(), lat: p.Lat, lon: p.Lon, ele: p.Ele})
	}
	name := doc.Name
	for _, trk := range doc.Trk {
		if name == "" {
			name = trk.Name
		}
		for _, seg := range trk.Seg {
			for _, p := range seg.Pt {
				add(p)
			}
		}
	}
	for _, p := range doc.Wpt {
		add(p)
	}
	if len(pts) == 0 {
		return nil, "", errors.New("the GPX file has no points with times")
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].t < pts[j].t })
	return pts, strings.TrimSpace(name), nil
}

var unsafeName = regexp.MustCompile(`[^\w.\- ]+`)

// ImportTrack stores a GPX file's points and keeps a copy of the file in
// .librarian/tracks. Locations are refreshed afterwards.
func (a *App) ImportTrack(fileName string, data []byte) (*TrackInfo, error) {
	pts, docName, err := parseGPX(strings.NewReader(string(data)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	base := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	name := base
	if name == "" {
		name = docName
	}
	dir := filepath.Join(a.Data, "tracks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	safe := strings.TrimSpace(unsafeName.ReplaceAllString(base, "_"))
	if safe == "" {
		safe = "track"
	}
	copyName := fmt.Sprintf("%s-%d.gpx", safe, time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(dir, copyName), data, 0o644); err != nil {
		return nil, err
	}
	info, err := a.DB.AddTrack(name, copyName, pts)
	if err != nil {
		os.Remove(filepath.Join(dir, copyName))
		return nil, err
	}
	return info, nil
}

func (a *App) DeleteTrack(id int64) error {
	file, err := a.DB.DeleteTrack(id)
	if err != nil {
		return err
	}
	if file != "" {
		os.Remove(filepath.Join(a.Data, "tracks", filepath.Base(file)))
	}
	return nil
}

// ---- database ----

const tracksSchema = `
CREATE TABLE IF NOT EXISTS tracks (
  id     INTEGER PRIMARY KEY,
  name   TEXT NOT NULL,
  file   TEXT NOT NULL DEFAULT '',   -- copy in .librarian/tracks
  added  INTEGER NOT NULL,
  points INTEGER NOT NULL,
  start  INTEGER NOT NULL,
  end    INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS track_points (
  track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
  t   INTEGER NOT NULL,             -- unix seconds (UTC)
  lat REAL NOT NULL,
  lon REAL NOT NULL,
  ele REAL
);
CREATE INDEX IF NOT EXISTS track_points_t ON track_points(t);
`

func (d *DB) AddTrack(name, file string, pts []trackPoint) (*TrackInfo, error) {
	tx, err := d.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	info := &TrackInfo{Name: name, Points: len(pts), Start: pts[0].t, End: pts[len(pts)-1].t, Added: time.Now().Unix()}
	res, err := tx.Exec(`INSERT INTO tracks(name,file,added,points,start,end) VALUES(?,?,?,?,?,?)`,
		info.Name, file, info.Added, info.Points, info.Start, info.End)
	if err != nil {
		return nil, err
	}
	info.ID, _ = res.LastInsertId()
	st, err := tx.Prepare(`INSERT INTO track_points(track_id,t,lat,lon,ele) VALUES(?,?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	for _, p := range pts {
		if _, err := st.Exec(info.ID, p.t, p.lat, p.lon, p.ele); err != nil {
			return nil, err
		}
	}
	return info, tx.Commit()
}

func (d *DB) DeleteTrack(id int64) (string, error) {
	var file string
	if err := d.db.QueryRow(`SELECT file FROM tracks WHERE id=?`, id).Scan(&file); err != nil {
		return "", err
	}
	if _, err := d.db.Exec(`DELETE FROM track_points WHERE track_id=?`, id); err != nil {
		return "", err
	}
	_, err := d.db.Exec(`DELETE FROM tracks WHERE id=?`, id)
	return file, err
}

func (d *DB) Tracks() ([]TrackInfo, error) {
	rows, err := d.db.Query(`SELECT id,name,points,start,end,added FROM tracks ORDER BY start DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrackInfo{}
	for rows.Next() {
		var t TrackInfo
		if err := rows.Scan(&t.ID, &t.Name, &t.Points, &t.Start, &t.End, &t.Added); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// trackPoints loads every point of every track, oldest first; name is the track's.
func (d *DB) trackPoints() ([]located, error) {
	rows, err := d.db.Query(`SELECT p.t, p.lat, p.lon, t.name FROM track_points p JOIN tracks t ON t.id = p.track_id ORDER BY p.t`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []located
	for rows.Next() {
		var l located
		if err := rows.Scan(&l.at, &l.lat, &l.lon, &l.name); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// onTrack finds where the track was at unix time at: between two points not
// too far apart, or at the nearest point if it is close enough.
func onTrack(pts []located, at int64) (located, int64, bool) {
	i := sort.Search(len(pts), func(i int) bool { return pts[i].at >= at })
	if i < len(pts) && pts[i].at == at {
		return pts[i], 0, true
	}
	if i > 0 && i < len(pts) {
		a, b := pts[i-1], pts[i]
		if b.at-a.at <= trackMaxSpan && a.name == b.name {
			f := float64(at-a.at) / float64(b.at-a.at)
			gap := min(at-a.at, b.at-at)
			return located{at: at, lat: round(a.lat+(b.lat-a.lat)*f, 6), lon: round(a.lon+(b.lon-a.lon)*f, 6), name: a.name}, gap, true
		}
	}
	p, gap, ok := nearest(pts, at)
	return p, gap, ok && gap <= trackMaxNearest
}

// ---- HTTP ----

func (a *App) hTracks(w http.ResponseWriter, r *http.Request) {
	t, err := a.DB.Tracks()
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	writeJSON(w, t)
}

// hAddTracks takes either paths on this computer (native file picker) or the
// files' contents (browser upload).
func (a *App) hAddTracks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		Files []struct {
			Name string `json:"name"`
			Data string `json:"data"`
		} `json:"files"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<20)).Decode(&req); err != nil {
		httpErr(w, err, 400)
		return
	}
	var added []*TrackInfo
	var errs []string
	for _, p := range req.Paths {
		b, err := os.ReadFile(p)
		if err == nil {
			var t *TrackInfo
			if t, err = a.ImportTrack(filepath.Base(p), b); err == nil {
				added = append(added, t)
			}
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	for _, f := range req.Files {
		t, err := a.ImportTrack(f.Name, []byte(f.Data))
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		added = append(added, t)
	}
	matched := 0
	if len(added) > 0 {
		matched = a.InferLocations()
	}
	writeJSON(w, map[string]any{"added": added, "errors": errs, "fromTracks": matched})
}

func (a *App) hDeleteTrack(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if err := a.DeleteTrack(req.ID); err != nil {
		httpErr(w, err, 400)
		return
	}
	a.InferLocations()
	writeJSON(w, map[string]bool{"ok": true})
}

// ---- map tiles ----

// hTile serves OpenStreetMap tiles for the small map in the info panel. Tiles
// are fetched with an identifying User-Agent, as OSM's tile policy asks, and
// kept in .librarian/tiles so each is downloaded once.
func (a *App) hTile(w http.ResponseWriter, r *http.Request) {
	var z, x, y int
	if _, err := fmt.Sscanf(r.PathValue("z")+" "+r.PathValue("x")+" "+r.PathValue("y"), "%d %d %d", &z, &x, &y); err != nil || z < 0 || z > 19 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(a.Data, "tiles", fmt.Sprint(z), fmt.Sprint(x), fmt.Sprintf("%d.png", y))
	w.Header().Set("Cache-Control", "max-age=604800")
	if b, err := os.ReadFile(path); err == nil {
		w.Header().Set("Content-Type", "image/png")
		w.Write(b)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), "GET", fmt.Sprintf("https://tile.openstreetmap.org/%d/%d/%d.png", z, x, y), nil)
	req.Header.Set("User-Agent", "Librarian/1.0 (+https://github.com/OmarUsman/librarian)")
	res, err := tileClient.Do(req)
	if err != nil {
		httpErr(w, err, 502)
		return
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil || res.StatusCode != 200 {
		http.Error(w, "tile unavailable", 502)
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		os.WriteFile(path, b, 0o644)
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(b)
}

var tileClient = &http.Client{Timeout: 15 * time.Second}
