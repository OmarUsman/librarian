package main

import (
	"path"
	"strings"
)

// Live Photos are stored as two files with the same name: a still
// (IMG_1234.HEIC) and a short clip (IMG_1234.MOV). Nothing on disk records
// that they belong together, so they are paired by name: same folder, same
// name apart from the extension, the clip under liveMaxDur seconds, and both
// in or both out of Trash. The library shows the still; the clip plays as its
// motion, and anything done to one half is done to both.
const liveMaxDur = 4.5

// LivePairs maps each Live Photo still to its clip.
func (d *DB) LivePairs() (map[int64]int64, error) {
	rows, err := d.db.Query(`SELECT id, path, kind, duration, trashed > 0 FROM files
		WHERE missing = 0 AND kind IN ('photo','video')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type half struct {
		id    int64
		trash bool
	}
	stills, clips := map[string]half{}, map[string]half{}
	for rows.Next() {
		var id int64
		var p, kind string
		var dur float64
		var trash bool
		if err := rows.Scan(&id, &p, &kind, &dur, &trash); err != nil {
			return nil, err
		}
		key := strings.ToLower(strings.TrimSuffix(p, path.Ext(p)))
		switch {
		case kind == "photo":
			stills[key] = half{id, trash}
		case dur > 0 && dur < liveMaxDur:
			clips[key] = half{id, trash}
		}
	}
	out := map[int64]int64{}
	for key, s := range stills {
		if c, ok := clips[key]; ok && c.trash == s.trash {
			out[s.id] = c.id
		}
	}
	return out, rows.Err()
}

// withLive adds the other half of every Live Photo among ids.
func (d *DB) withLive(ids []int64) []int64 {
	pairs, err := d.LivePairs()
	if err != nil || len(pairs) == 0 {
		return ids
	}
	other := make(map[int64]int64, 2*len(pairs))
	for s, c := range pairs {
		other[s], other[c] = c, s
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		seen[id] = true
	}
	out := ids
	for _, id := range ids {
		if o, ok := other[id]; ok && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	return out
}

// liveClips is the set of clips that are the motion of a Live Photo.
func (d *DB) liveClips() map[int64]bool {
	pairs, _ := d.LivePairs()
	out := make(map[int64]bool, len(pairs))
	for _, c := range pairs {
		out[c] = true
	}
	return out
}
