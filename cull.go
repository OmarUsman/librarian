package main

// Culling: find the good and bad shots in a set of photos, all on this
// computer. Each photo is measured for sharpness and exposure (ffmpeg, any
// platform) and, on a Mac, scored by Apple's Vision framework (overall
// aesthetics, face quality, closed eyes). Then within each group of
// near-duplicates the best shot is picked, and clear failures get a reason.
// Results are tags ("pick", "reject") plus the measurements, which the info
// panel shows. Files are never changed.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type VisionResult struct {
	OK         bool
	Aesthetic  float64 // -1..1
	Utility    bool
	Faces      int
	FaceQ      float64 // 0..1
	EyesClosed int
	MinEye     float64
}

// Shot is everything measured about one photo.
type Shot struct {
	ID      int64
	Sharp   float64 // focus: Laplacian variance of the sharpest regions
	Mean    float64 // average brightness 0-255
	ClipHi  float64 // share of blown-out pixels
	ClipLo  float64 // share of crushed-black pixels
	Vision  VisionResult
	Verdict string // pick | reject | "" (fine, not the best)
	Reason  string
}

const cullSchema = `
CREATE TABLE IF NOT EXISTS shots (
  file_id   INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
  sharp     REAL, mean REAL, clip_hi REAL, clip_lo REAL,
  aesthetic REAL, utility INTEGER, faces INTEGER, face_q REAL, eyes_closed INTEGER, min_eye REAL, vision INTEGER,
  verdict   TEXT NOT NULL DEFAULT '',
  reason    TEXT NOT NULL DEFAULT '',
  checked   INTEGER NOT NULL
);
`

// measure reads a photo shrunk to 1024 px wide in grey and measures focus
// and exposure. Focus is judged on the sharpest parts of the frame, so a
// sharp subject against a soft background still counts as sharp.
func (m *Media) measure(ctx context.Context, src string) (sharp, mean, clipHi, clipLo float64, err error) {
	const w = 1024
	cmd := exec.CommandContext(ctx, m.ffmpeg, "-v", "error", "-i", src, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:-2,format=gray", w), "-f", "rawvideo", "-")
	hideWindow(cmd)
	px, err := cmd.Output()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	h := len(px) / w
	if h < 16 {
		return 0, 0, 0, 0, fmt.Errorf("could not read the picture")
	}
	var sum float64
	var hi, lo int
	for _, p := range px[:w*h] {
		sum += float64(p)
		if p >= 250 {
			hi++
		} else if p <= 5 {
			lo++
		}
	}
	n := float64(w * h)
	mean, clipHi, clipLo = sum/n, float64(hi)/n, float64(lo)/n

	// Laplacian variance per tile (8 x 6 grid); focus = mean of the 3 sharpest tiles
	const tx, ty = 8, 6
	var tsum, tsq [tx * ty]float64
	var tn [tx * ty]float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			l := 4*float64(px[i]) - float64(px[i-1]) - float64(px[i+1]) - float64(px[i-w]) - float64(px[i+w])
			t := (y*ty/h)*tx + x*tx/w
			tsum[t] += l
			tsq[t] += l * l
			tn[t]++
		}
	}
	vars := make([]float64, 0, tx*ty)
	for t := range tsum {
		if tn[t] > 0 {
			mu := tsum[t] / tn[t]
			vars = append(vars, tsq[t]/tn[t]-mu*mu)
		}
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(vars)))
	k := min(3, len(vars))
	for _, v := range vars[:k] {
		sharp += v
	}
	return sharp / float64(k), mean, clipHi, clipLo, nil
}

func (a *App) measureShot(ctx context.Context, f *FileRow) (*Shot, error) {
	src := a.abs(f.Path)
	s := &Shot{ID: f.ID}
	var err error
	if s.Sharp, s.Mean, s.ClipHi, s.ClipLo, err = a.Media.measure(ctx, src); err != nil {
		return nil, err
	}
	s.Vision = visionAnalyze(src)
	return s, nil
}

func (d *DB) saveShot(s *Shot) error {
	v := s.Vision
	_, err := d.db.Exec(`INSERT INTO shots(file_id, sharp, mean, clip_hi, clip_lo, aesthetic, utility, faces, face_q, eyes_closed, min_eye, vision, verdict, reason, checked)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(file_id) DO UPDATE SET sharp=excluded.sharp, mean=excluded.mean, clip_hi=excluded.clip_hi, clip_lo=excluded.clip_lo,
		aesthetic=excluded.aesthetic, utility=excluded.utility, faces=excluded.faces, face_q=excluded.face_q, eyes_closed=excluded.eyes_closed,
		min_eye=excluded.min_eye, vision=excluded.vision, verdict=excluded.verdict, reason=excluded.reason, checked=excluded.checked`,
		s.ID, s.Sharp, s.Mean, s.ClipHi, s.ClipLo, v.Aesthetic, b2i(v.Utility), v.Faces, v.FaceQ, v.EyesClosed, v.MinEye, b2i(v.OK),
		s.Verdict, s.Reason, time.Now().Unix())
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (d *DB) loadShots(ids []int64) (map[int64]*Shot, error) {
	out := map[int64]*Shot{}
	if len(ids) == 0 {
		return out, nil
	}
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = fmt.Sprint(id)
	}
	rows, err := d.db.Query(`SELECT file_id, sharp, mean, clip_hi, clip_lo, aesthetic, utility, faces, face_q, eyes_closed, min_eye, vision, verdict, reason
		FROM shots WHERE file_id IN (` + strings.Join(q, ",") + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		s := &Shot{}
		var util, ok int
		if err := rows.Scan(&s.ID, &s.Sharp, &s.Mean, &s.ClipHi, &s.ClipLo, &s.Vision.Aesthetic, &util, &s.Vision.Faces,
			&s.Vision.FaceQ, &s.Vision.EyesClosed, &s.Vision.MinEye, &ok, &s.Verdict, &s.Reason); err != nil {
			return nil, err
		}
		s.Vision.Utility, s.Vision.OK = util != 0, ok != 0
		out[s.ID] = s
	}
	return out, rows.Err()
}

// measureShots measures photos that have not been measured yet, four at a time.
func (a *App) measureShots(ids []int64, progress func()) error {
	have, err := a.DB.loadShots(ids)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, id := range ids {
		if a.stop.Load() {
			break
		}
		if have[id] != nil {
			progress()
			continue
		}
		f, err := a.DB.GetFile(id)
		if err != nil || f.Kind != "photo" {
			progress()
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; progress(); wg.Done() }()
			s, err := a.measureShot(context.Background(), f)
			if err == nil {
				err = a.DB.saveShot(s)
			}
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", f.Name, err)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return firstErr
}

// judge decides pick / reject for a set of measured photos, comparing each
// with the rest of the set and with its near-duplicates.
func judge(shots map[int64]*Shot, groups [][]int64) {
	var sharps, scores []float64
	for _, s := range shots {
		sharps = append(sharps, s.Sharp)
	}
	median := func(v []float64) float64 {
		if len(v) == 0 {
			return 0
		}
		c := append([]float64(nil), v...)
		sort.Float64s(c)
		return c[len(c)/2]
	}
	mSharp := median(sharps)
	score := func(s *Shot) float64 {
		v := s.Vision.Aesthetic
		if s.Vision.Faces > 0 {
			v += 0.3 * s.Vision.FaceQ
		}
		if mSharp > 0 {
			v += 0.3 * math.Min(1, s.Sharp/mSharp)
		}
		return v
	}
	for _, s := range shots {
		s.Verdict, s.Reason = "", ""
		scores = append(scores, score(s))
		switch {
		case s.Vision.Utility:
			s.Verdict, s.Reason = "reject", "screenshot or document"
		case mSharp > 0 && s.Sharp < 0.25*mSharp:
			s.Verdict, s.Reason = "reject", "out of focus or blurred"
		case s.Vision.EyesClosed > 0:
			s.Verdict, s.Reason = "reject", "eyes closed"
		case s.ClipHi > 0.3:
			s.Verdict, s.Reason = "reject", "blown out (too bright)"
		case s.Mean < 40 && s.ClipLo > 0.3:
			s.Verdict, s.Reason = "reject", "too dark"
		}
	}
	mScore := median(scores)
	grouped := map[int64]bool{}
	for _, g := range groups {
		var members []*Shot
		for _, id := range g {
			if s := shots[id]; s != nil {
				members = append(members, s)
				grouped[id] = true
			}
		}
		if len(members) < 2 {
			continue
		}
		var groupSharp float64
		for _, s := range members {
			groupSharp = math.Max(groupSharp, s.Sharp)
		}
		var ok []*Shot
		for _, s := range members {
			if s.Verdict == "" && s.Sharp < 0.4*groupSharp {
				s.Verdict, s.Reason = "reject", "softer than a similar shot"
			}
			if s.Verdict == "" {
				ok = append(ok, s)
			}
		}
		// the best shot of the group, plus one more for every six frames (long runs hold several poses)
		sort.Slice(ok, func(i, j int) bool { return score(ok[i]) > score(ok[j]) })
		keep := min(len(ok), 1+(len(members)-1)/6)
		for i, s := range ok {
			if i < keep {
				s.Verdict, s.Reason = "pick", fmt.Sprintf("best of %d similar shots", len(members))
			} else {
				s.Verdict, s.Reason = "reject", "a similar shot is better"
			}
		}
		var best *Shot
		if len(ok) > 0 {
			best = ok[0]
		}
		if len(members) >= 2 && best == nil {
			// every frame had a problem: keep the least bad one rather than lose the moment
			least := members[0]
			for _, s := range members {
				if score(s) > score(least) {
					least = s
				}
			}
			least.Verdict, least.Reason = "", "least bad of a set of weak shots"
		}
	}
	for id, s := range shots {
		if !grouped[id] && s.Verdict == "" && score(s) >= mScore {
			s.Verdict, s.Reason = "pick", "one of the stronger shots"
		}
	}
}

// Cull measures the photos among ids, judges them and tags them "pick" or
// "reject" (replacing earlier pick/reject tags on them).
func (a *App) Cull(ids []int64, progress func()) (picks, rejects int, err error) {
	if err := a.measureShots(ids, progress); err != nil {
		log.Println("cull:", err)
	}
	shots, err := a.DB.loadShots(ids)
	if err != nil || len(shots) == 0 {
		return 0, 0, err
	}
	a.HashThumbs()
	all, err := a.SimilarGroups(similarBits)
	if err != nil {
		return 0, 0, err
	}
	judge(shots, all)
	var pickIDs, rejectIDs, done []int64
	for id, s := range shots {
		if err := a.DB.saveShot(s); err != nil {
			return 0, 0, err
		}
		done = append(done, id)
		switch s.Verdict {
		case "pick":
			pickIDs = append(pickIDs, id)
		case "reject":
			rejectIDs = append(rejectIDs, id)
		}
	}
	if err := a.DB.setCullTags(done, pickIDs, rejectIDs); err != nil {
		return 0, 0, err
	}
	if err := a.DB.ensureCullFolders(); err != nil {
		log.Println("cull folders:", err)
	}
	return len(pickIDs), len(rejectIDs), nil
}

func (d *DB) setCullTags(all, picks, rejects []int64) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	pick, err := ensureTag(tx, "pick", "tag")
	if err != nil {
		return err
	}
	reject, err := ensureTag(tx, "reject", "tag")
	if err != nil {
		return err
	}
	for _, id := range all {
		if _, err := tx.Exec(`DELETE FROM file_tags WHERE file_id = ? AND tag_id IN (?, ?)`, id, pick, reject); err != nil {
			return err
		}
	}
	for _, set := range []struct {
		ids []int64
		tag int64
	}{{picks, pick}, {rejects, reject}} {
		for _, id := range set.ids {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO file_tags(file_id, tag_id, auto) VALUES(?, ?, 2)`, id, set.tag); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ensureCullFolders adds "Picks" and "Rejects" smart folders the first time.
func (d *DB) ensureCullFolders() error {
	for _, f := range []struct{ name, tag string }{{"Picks", "pick"}, {"Rejects", "reject"}} {
		var n int
		if err := d.db.QueryRow(`SELECT COUNT(*) FROM smart_folders WHERE name = ?`, f.name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := d.db.Exec(`INSERT INTO smart_folders(name, rules) VALUES(?, ?)`, f.name, `{"tags":["`+f.tag+`"],"tagMode":"any"}`); err != nil {
				return err
			}
		}
	}
	return nil
}

// StartCull runs Cull as a background job.
func (a *App) StartCull(ids []int64) error {
	if !a.Jobs.Start("cull", "Checking shots") {
		return errBusy
	}
	a.Jobs.SetTotal("cull", len(ids))
	go func() {
		p, r, err := a.Cull(ids, func() { a.Jobs.Inc("cull") })
		a.Jobs.Finish("cull", map[string]int{"picks": p, "rejects": r}, err)
	}()
	return nil
}

// ShotJSON is what the info panel shows.
type ShotJSON struct {
	Verdict   string   `json:"verdict"`
	Reason    string   `json:"reason"`
	Sharp     float64  `json:"sharp"`
	SharpRel  float64  `json:"sharp_rel"` // compared with the median of the photos it was checked with
	Mean      float64  `json:"mean"`
	ClipHi    float64  `json:"clip_hi"`
	ClipLo    float64  `json:"clip_lo"`
	Aesthetic *float64 `json:"aesthetic,omitempty"`
	Faces     int      `json:"faces"`
	FaceQ     float64  `json:"face_q"`
	Eyes      int      `json:"eyes_closed"`
}

func (a *App) hShot(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	shots, err := a.DB.loadShots([]int64{id})
	if err != nil {
		httpErr(w, err, 500)
		return
	}
	s := shots[id]
	if s == nil {
		writeJSON(w, nil)
		return
	}
	out := ShotJSON{Verdict: s.Verdict, Reason: s.Reason, Sharp: s.Sharp, Mean: s.Mean, ClipHi: s.ClipHi, ClipLo: s.ClipLo,
		Faces: s.Vision.Faces, FaceQ: s.Vision.FaceQ, Eyes: s.Vision.EyesClosed}
	if s.Vision.OK {
		v := s.Vision.Aesthetic
		out.Aesthetic = &v
	}
	// sharpness compared with the other photos from the same day
	var med sql.NullFloat64
	_ = a.DB.db.QueryRow(`SELECT sharp FROM shots JOIN files ON files.id = shots.file_id
		WHERE files.day = (SELECT day FROM files WHERE id = ?) ORDER BY sharp LIMIT 1
		OFFSET (SELECT COUNT(*)/2 FROM shots JOIN files ON files.id = shots.file_id WHERE files.day = (SELECT day FROM files WHERE id = ?))`, id, id).Scan(&med)
	if med.Valid && med.Float64 > 0 {
		out.SharpRel = s.Sharp / med.Float64
	}
	writeJSON(w, out)
}

// POST /api/cull {ids}: check these photos and tag picks and rejects.
func (a *App) hCull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	if len(req.IDs) < 2 {
		httpErr(w, errors.New("select at least two photos"), 400)
		return
	}
	if err := a.StartCull(req.IDs); err != nil {
		httpErr(w, err, 409)
		return
	}
	writeJSON(w, map[string]int{"started": len(req.IDs)})
}
