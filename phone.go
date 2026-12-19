package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// A phone (or camera) plugged in over USB. Librarian only deletes from it
// what is already safely in the library: same name (or the name the import
// gave it on a clash, like IMG_1234_2.HEIC) and exactly the same size, with
// the file present on the drive right now. Everything else stays on the phone.

type phoneSide struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type phoneFile struct {
	Key      string      `json:"key"`
	Name     string      `json:"name"`
	Size     int64       `json:"size"`
	Created  int64       `json:"created"`
	Sidecars []phoneSide `json:"sidecars"`
}

type phoneSnap struct {
	ID          string      `json:"id"`
	State       string      `json:"state"` // opening, locked, listing, ready, error
	Name        string      `json:"name"`
	Kind        string      `json:"kind"` // iPhone, iPad, or empty for cameras
	Apple       bool        `json:"apple"`
	CanDelete   bool        `json:"canDelete"`
	Error       string      `json:"error"`
	Deleting    bool        `json:"deleting"`
	DeleteTotal int         `json:"deleteTotal"`
	Deleted     int         `json:"deleted"`
	Failed      int         `json:"failed"`
	Files       []phoneFile `json:"files"`
}

var phoneCache struct {
	sync.Mutex
	version int64
	devices []phoneSnap
}

// currentDevices lists every phone and camera plugged in right now.
func currentDevices() []phoneSnap {
	var all struct {
		Devices []phoneSnap `json:"devices"`
	}
	if fake := os.Getenv("LIBRARIAN_FAKE_PHONE"); fake != "" { // for testing without a device
		b, _ := os.ReadFile(fake)
		_ = json.Unmarshal(b, &all)
		return all.Devices
	}
	phoneCache.Lock()
	defer phoneCache.Unlock()
	if v := phoneVersion(); v != phoneCache.version {
		if err := json.Unmarshal(phoneSnapshotJSON(), &all); err != nil {
			log.Println("devices:", err)
		}
		phoneCache.devices, phoneCache.version = all.Devices, v
	}
	return phoneCache.devices
}

func deviceByID(id string) (phoneSnap, bool) {
	for _, d := range currentDevices() {
		if d.ID == id {
			return d, true
		}
	}
	return phoneSnap{}, false
}

// DeviceBrief is what the status poll carries: enough for the sidebar.
type DeviceBrief struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	State       string `json:"state"`
	Total       int    `json:"total"`
	Deleting    bool   `json:"deleting"`
	DeleteTotal int    `json:"deleteTotal"`
	Deleted     int    `json:"deleted"`
	Failed      int    `json:"failed"`
}

func deviceBriefs() []DeviceBrief {
	out := []DeviceBrief{}
	for _, d := range currentDevices() {
		out = append(out, DeviceBrief{d.ID, d.Name, d.Kind, d.State, len(d.Files), d.Deleting, d.DeleteTotal, d.Deleted, d.Failed})
	}
	return out
}

// PhoneItem is one file on the phone as the Phone view shows it.
type PhoneItem struct {
	Key     string `json:"key"`
	Name    string `json:"n"`
	Size    int64  `json:"s"`
	Created int64  `json:"c"`
	ID      int64  `json:"id,omitempty"` // the library copy
	Why     string `json:"why,omitempty"`
}

var clashName = regexp.MustCompile(`^(.*)_\d+(\.[^.]*)$`)

// libraryCopy finds a library file with this name (or its clash name) and
// exactly this size that is on the drive and not in Librarian's Trash.
func (a *App) libraryCopy(name string, size int64) (int64, string) {
	rows, err := a.DB.db.Query(`SELECT id, name, path, trashed FROM files WHERE size = ? AND missing = 0`, size)
	if err != nil {
		return 0, "couldn’t check the library"
	}
	defer rows.Close()
	why := "not in the library"
	for rows.Next() {
		var id int64
		var n, p string
		var trashed int
		if rows.Scan(&id, &n, &p, &trashed) != nil {
			continue
		}
		same := strings.EqualFold(n, name)
		if !same {
			if m := clashName.FindStringSubmatch(n); m != nil {
				same = strings.EqualFold(m[1]+m[2], name)
			}
		}
		if !same {
			continue
		}
		if trashed != 0 {
			why = "in Librarian’s Trash"
			continue
		}
		if st, err := os.Stat(a.abs(p)); err != nil || st.Size() != size {
			why = "library copy missing on the drive"
			continue
		}
		return id, ""
	}
	return 0, why
}

// matchPhone sorts the phone's files into those safely in the library and the rest.
func (a *App) matchPhone(s phoneSnap) (safe, rest []PhoneItem) {
	for _, f := range s.Files {
		it := PhoneItem{Key: f.Key, Name: f.Name, Size: f.Size, Created: f.Created}
		it.ID, it.Why = a.libraryCopy(f.Name, f.Size)
		if it.ID != 0 {
			// a Live Photo's video, an edited copy...: deleting the photo takes
			// these with it, so each must be in the library too (.AAE files only
			// hold edit settings and never are)
			for _, sc := range f.Sidecars {
				if strings.EqualFold(path.Ext(sc.Name), ".aae") {
					continue
				}
				if id, _ := a.libraryCopy(sc.Name, sc.Size); id == 0 {
					it.ID, it.Why = 0, fmt.Sprintf("goes with %s, which isn’t in the library", sc.Name)
					break
				}
			}
		}
		if it.ID != 0 {
			safe = append(safe, it)
		} else {
			rest = append(rest, it)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Created > rest[j].Created })
	return safe, rest
}

func (a *App) hPhone(w http.ResponseWriter, r *http.Request) {
	s, ok := deviceByID(r.URL.Query().Get("id"))
	if !ok {
		writeJSON(w, map[string]any{"supported": phoneSupported, "state": "gone"})
		return
	}
	out := map[string]any{"supported": phoneSupported, "id": s.ID, "state": s.State, "name": s.Name, "kind": s.Kind, "apple": s.Apple,
		"canDelete": s.CanDelete, "error": s.Error, "deleting": s.Deleting, "deleteTotal": s.DeleteTotal,
		"deleted": s.Deleted, "failed": s.Failed, "total": len(s.Files)}
	if s.State == "ready" {
		safe, rest := a.matchPhone(s)
		var bytes int64
		for _, it := range safe {
			bytes += it.Size
		}
		out["safe"], out["safeBytes"], out["rest"] = len(safe), bytes, rest
	}
	writeJSON(w, out)
}

func (a *App) hPhoneDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    string `json:"id"`
		Count int    `json:"count"` // what the person agreed to delete
	}
	if err := readJSON(r, &req); err != nil {
		httpErr(w, err, 400)
		return
	}
	s, ok := deviceByID(req.ID)
	switch {
	case !ok:
		httpErr(w, fmt.Errorf("that device isn’t plugged in any more"), 409)
		return
	case s.State != "ready":
		httpErr(w, fmt.Errorf("%s isn’t ready", s.Name), 409)
		return
	case s.Deleting:
		httpErr(w, fmt.Errorf("already deleting from %s", s.Name), 409)
		return
	case !s.CanDelete:
		httpErr(w, fmt.Errorf("%s doesn’t allow deleting over the cable", s.Name), 409)
		return
	}
	safe, _ := a.matchPhone(s) // checked again, on the drive, right now
	if len(safe) != req.Count {
		httpErr(w, fmt.Errorf("what’s on %s or in the library changed: %d items now match, not %d. Look again and retry", s.Name, len(safe), req.Count), 409)
		return
	}
	keys := make([]string, len(safe))
	for i, it := range safe {
		keys[i] = it.Key
		log.Printf("device delete: %s (%d bytes) from %s, library copy #%d", it.Key, it.Size, s.Name, it.ID)
	}
	phoneDelete(s.ID, keys)
	writeJSON(w, map[string]int{"started": len(keys)})
}
