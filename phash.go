package main

// Near-duplicate detection with a perceptual hash (dHash) of each item's
// thumbnail: shrink to 9x8 grey pixels and record whether each pixel is
// brighter than its right-hand neighbour. Visually similar pictures (burst
// shots, edits, re-encodes, resized copies) get hashes that differ in only a
// few of the 64 bits. Everything runs locally; nothing is sent anywhere.

import (
	"database/sql"
	"image"
	_ "image/jpeg"
	"log"
	"math"
	"math/bits"
	"os"
	"sort"
)

// similarBits is how many of the 64 bits two hashes may differ by and still
// count as near-duplicates.
const similarBits = 6

// flatHash marks a picture too even to compare (a black frame, a blank wall):
// such pictures would otherwise all look alike.
const flatHash = 0

func dhash(path string) (uint64, error) {
	fh, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer fh.Close()
	img, _, err := image.Decode(fh)
	if err != nil {
		return 0, err
	}
	const w, h = 9, 8
	var px [h][w]float64
	b := img.Bounds()
	// average every source pixel into its cell
	var n [h][w]float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		cy := (y - b.Min.Y) * h / b.Dy()
		for x := b.Min.X; x < b.Max.X; x++ {
			cx := (x - b.Min.X) * w / b.Dx()
			r, g, bl, _ := img.At(x, y).RGBA()
			px[cy][cx] += 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)
			n[cy][cx]++
		}
	}
	var sum, sq float64
	for y := range px {
		for x := range px[y] {
			if n[y][x] > 0 {
				px[y][x] /= n[y][x] * 257 // 0-255
			}
			sum += px[y][x]
			sq += px[y][x] * px[y][x]
		}
	}
	mean := sum / (w * h)
	if math.Sqrt(sq/(w*h)-mean*mean) < 6 {
		return flatHash, nil
	}
	var hash uint64
	for y := 0; y < h; y++ {
		for x := 0; x < w-1; x++ {
			hash <<= 1
			if px[y][x] > px[y][x+1] {
				hash |= 1
			}
		}
	}
	if hash == flatHash {
		hash = 1
	}
	return hash, nil
}

// HashThumbs computes the hash of every item that has a thumbnail but no hash
// yet. It runs after thumbnails are built, so it costs only a few seconds.
func (a *App) HashThumbs() {
	ids, err := a.DB.ids(`SELECT id FROM files WHERE phash IS NULL AND missing = 0 AND kind IN ('photo','video')`)
	if err != nil || len(ids) == 0 {
		return
	}
	done := 0
	for _, id := range ids {
		if a.stop.Load() {
			break
		}
		f, err := a.DB.GetFile(id)
		if err != nil {
			continue
		}
		p := a.Media.ThumbPath(f)
		if !fileExists(p) {
			continue
		}
		hash, err := dhash(p)
		if err != nil {
			continue
		}
		if _, err := a.DB.db.Exec(`UPDATE files SET phash = ? WHERE id = ?`, int64(hash), id); err == nil {
			done++
		}
	}
	if done > 0 {
		log.Printf("similar: hashed %d items", done)
	}
}

// SimilarGroups returns groups of near-duplicate items (photos with photos,
// videos with videos), each ordered best first: most pixels, then largest
// file, so "keep the first" keeps the best copy. Items in Trash are left out.
func (a *App) SimilarGroups(maxBits int) ([][]int64, error) { return similarGroups(a.DB.db, maxBits) }

func similarGroups(db *sql.DB, maxBits int) ([][]int64, error) {
	type item struct {
		id, hash, pixels, size int64
		kind, taken            string
	}
	rows, err := db.Query(`SELECT id, phash, width*height, size, kind, taken FROM files
		WHERE phash IS NOT NULL AND phash != ? AND trashed = 0 AND missing = 0 AND kind IN ('photo','video')`, flatHash)
	if err != nil {
		return nil, err
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.hash, &it.pixels, &it.size, &it.kind, &it.taken); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	rows.Close()

	parent := make([]int, len(items))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	for i := range items {
		for j := i + 1; j < len(items); j++ {
			if items[i].kind == items[j].kind && bits.OnesCount64(uint64(items[i].hash^items[j].hash)) <= maxBits {
				if ri, rj := find(i), find(j); ri != rj {
					parent[ri] = rj
				}
			}
		}
	}
	byRoot := map[int][]item{}
	for i := range items {
		r := find(i)
		byRoot[r] = append(byRoot[r], items[i])
	}
	type group struct {
		latest string
		items  []item
	}
	var groups []group
	for _, g := range byRoot {
		if len(g) < 2 {
			continue
		}
		sort.Slice(g, func(i, j int) bool {
			if g[i].pixels != g[j].pixels {
				return g[i].pixels > g[j].pixels
			}
			return g[i].size > g[j].size
		})
		latest := ""
		for _, it := range g {
			if it.taken > latest {
				latest = it.taken
			}
		}
		groups = append(groups, group{latest, g})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].latest > groups[j].latest })
	out := make([][]int64, len(groups))
	for i, g := range groups {
		for _, it := range g.items {
			out[i] = append(out[i], it.id)
		}
	}
	return out, nil
}
