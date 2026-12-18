package main

// A read-only MCP server (Model Context Protocol, stdio transport), so AI
// assistants such as Claude Desktop or Claude Code can search and describe a
// library. It opens the database read-only and has no tools that change
// anything: changes are made in the app.
//
//	Librarian mcp --library /Volumes/MyDrive/library

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const mcpProtocol = "2025-06-18"

type mcpServer struct {
	db      *sql.DB
	library string
}

func runMCP(library string) error {
	dbPath := filepath.Join(library, ".librarian", "library.db")
	if !fileExists(dbPath) {
		return fmt.Errorf("no Librarian library at %s", library)
	}
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro&_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s := &mcpServer{db: db, library: library}
	return s.serve(os.Stdin, os.Stdout)
}

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *mcpServer) serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m rpcMsg
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			_ = enc.Encode(rpcMsg{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(m.ID) == 0 { // a notification: no reply
			continue
		}
		res, err := s.handle(m.Method, m.Params)
		reply := rpcMsg{JSONRPC: "2.0", ID: m.ID, Result: res}
		if err != nil {
			reply = rpcMsg{JSONRPC: "2.0", ID: m.ID, Error: err}
		}
		if e := enc.Encode(reply); e != nil {
			return e
		}
	}
	return sc.Err()
}

func (s *mcpServer) handle(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		v := p.ProtocolVersion
		if v == "" {
			v = mcpProtocol
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "librarian", "version": "1.0"},
			"instructions": "Read-only access to a Librarian photo and video library (" + filepath.Base(s.library) + "). " +
				"Use library_summary first, then search_items and get_item. Nothing here can change the library; " +
				"suggest changes to the user, who makes them in the Librarian app.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		out, err := s.call(p.Name, p.Arguments)
		if err != nil {
			return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}, nil
		}
		b, _ := json.MarshalIndent(out, "", " ")
		return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}}, nil
	}
	return nil, &rpcError{-32601, "method not found: " + method}
}

var readOnly = map[string]any{"readOnlyHint": true, "openWorldHint": false}

var mcpTools = []map[string]any{
	{
		"name":        "library_summary",
		"description": "Overview of the library: item counts by kind and month, date range, cameras, most used tags, how many items have a location or were tagged by Claude.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		"annotations": readOnly,
	},
	{
		"name": "search_items",
		"description": "Find photos and videos. All filters are optional and combine. Returns id, path, date, kind, camera, duration, location and tags " +
			"(tags Claude added automatically are listed under auto_tags). Items in Librarian's Trash are left out unless in_trash is true.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text":         map[string]any{"type": "string", "description": "Matches file name, path, caption or tag names (case-insensitive)."},
				"tags":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Items must have all of these tags."},
				"kind":         map[string]any{"type": "string", "enum": []string{"photo", "video"}},
				"camera":       map[string]any{"type": "string", "description": "Camera make or model, e.g. Sony, iPhone, DJI."},
				"from":         map[string]any{"type": "string", "description": "Earliest day, YYYY-MM-DD."},
				"to":           map[string]any{"type": "string", "description": "Latest day, YYYY-MM-DD."},
				"has_location": map[string]any{"type": "boolean"},
				"untagged":     map[string]any{"type": "boolean", "description": "Only items with no tags at all."},
				"in_trash":     map[string]any{"type": "boolean"},
				"limit":        map[string]any{"type": "integer", "description": "Default 50, at most 500."},
			},
		},
		"annotations": readOnly,
	},
	{
		"name":        "get_item",
		"description": "Everything Librarian knows about one item: size, dates, camera, lens, exposure, frame rate, location, tags, caption, when it was last opened.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"id":   map[string]any{"type": "integer"},
				"path": map[string]any{"type": "string", "description": "Path inside the library, e.g. 2026/2026-07/C1750.MP4"},
			},
		},
		"annotations": readOnly,
	},
	{
		"name": "find_similar",
		"description": "Groups of near-duplicate photos or videos (bursts, edits, resized or re-encoded copies), found by comparing perceptual hashes of thumbnails. " +
			"Each group lists the best copy first (most pixels, then largest file). Items in Trash are left out.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limit": map[string]any{"type": "integer", "description": "Most groups to return, newest first. Default 30."},
			},
		},
		"annotations": readOnly,
	},
	{
		"name":        "list_tags",
		"description": "All tags with how many items have each, and how many of those Claude added automatically.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		"annotations": readOnly,
	},
	{
		"name":        "list_smart_folders",
		"description": "The user's saved smart folders (saved searches) and their rules.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		"annotations": readOnly,
	},
}

func (s *mcpServer) call(name string, args map[string]any) (any, error) {
	switch name {
	case "library_summary":
		return s.summary()
	case "search_items":
		return s.search(args)
	case "get_item":
		return s.item(args)
	case "list_tags":
		return s.tags()
	case "find_similar":
		return s.similar(args)
	case "list_smart_folders":
		return s.rows(`SELECT id, name, rules FROM smart_folders ORDER BY name`)
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

// rows returns a query's rows as maps.
func (s *mcpServer) rows(q string, args ...any) ([]map[string]any, error) {
	r, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cols, _ := r.Columns()
	out := []map[string]any{}
	for r.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := r.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, r.Err()
}

func (s *mcpServer) summary() (any, error) {
	out := map[string]any{"library": s.library}
	live := `trashed = 0 AND missing = 0 AND kind IN ('photo','video')`
	byKind, err := s.rows(`SELECT kind, COUNT(*) AS items, ROUND(SUM(size)/1e9, 1) AS gb FROM files WHERE ` + live + ` GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	out["by_kind"] = byKind
	out["by_month"], _ = s.rows(`SELECT substr(day,1,7) AS month, COUNT(*) AS items FROM files WHERE ` + live + ` AND day != '' GROUP BY 1 ORDER BY 1`)
	out["date_range"], _ = s.rows(`SELECT MIN(day) AS first, MAX(day) AS last FROM files WHERE ` + live + ` AND day != ''`)
	out["cameras"], _ = s.rows(`SELECT TRIM(json_extract(meta,'$.make') || ' ' || COALESCE(json_extract(meta,'$.model'),'')) AS camera, COUNT(*) AS items
		FROM files WHERE ` + live + ` AND json_valid(meta) AND json_extract(meta,'$.make') IS NOT NULL GROUP BY 1 ORDER BY 2 DESC`)
	out["top_tags"], _ = s.rows(`SELECT t.name, COUNT(*) AS items FROM tags t JOIN file_tags ft ON ft.tag_id = t.id GROUP BY t.id ORDER BY 2 DESC LIMIT 40`)
	var located, tagged, trash, untagged int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE ` + live + ` AND json_valid(meta) AND (json_extract(meta,'$.lat') IS NOT NULL OR json_extract(meta,'$.alat') IS NOT NULL)`).Scan(&located)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE ` + live + ` AND tagged > 0`).Scan(&tagged)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE ` + live + ` AND id NOT IN (SELECT file_id FROM file_tags)`).Scan(&untagged)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files WHERE trashed > 0 AND missing = 0`).Scan(&trash)
	out["with_location"], out["tagged_by_claude"], out["without_tags"], out["in_trash"] = located, tagged, untagged, trash
	return out, nil
}

func str(args map[string]any, k string) string {
	v, _ := args[k].(string)
	return strings.TrimSpace(v)
}

func boolArg(args map[string]any, k string) (bool, bool) {
	v, ok := args[k].(bool)
	return v, ok
}

func (s *mcpServer) search(args map[string]any) (any, error) {
	where := []string{"f.missing = 0", "f.kind IN ('photo','video')"}
	var qa []any
	if t, _ := boolArg(args, "in_trash"); t {
		where = append(where, "f.trashed > 0")
	} else {
		where = append(where, "f.trashed = 0")
	}
	if k := str(args, "kind"); k != "" {
		where, qa = append(where, "f.kind = ?"), append(qa, k)
	}
	if v := str(args, "from"); v != "" {
		where, qa = append(where, "f.day >= ?"), append(qa, v)
	}
	if v := str(args, "to"); v != "" {
		where, qa = append(where, "f.day <= ?"), append(qa, v)
	}
	if v := str(args, "camera"); v != "" {
		where = append(where, "json_valid(f.meta) AND (json_extract(f.meta,'$.make') || ' ' || COALESCE(json_extract(f.meta,'$.model'),'')) LIKE ?")
		qa = append(qa, "%"+v+"%")
	}
	if v, ok := boolArg(args, "has_location"); ok {
		cond := "(json_valid(f.meta) AND (json_extract(f.meta,'$.lat') IS NOT NULL OR json_extract(f.meta,'$.alat') IS NOT NULL))"
		if !v {
			cond = "NOT " + cond
		}
		where = append(where, cond)
	}
	if v, _ := boolArg(args, "untagged"); v {
		where = append(where, "f.id NOT IN (SELECT file_id FROM file_tags)")
	}
	if tags, ok := args["tags"].([]any); ok {
		for _, t := range tags {
			if name, _ := t.(string); name != "" {
				where = append(where, "f.id IN (SELECT ft.file_id FROM file_tags ft JOIN tags t ON t.id = ft.tag_id WHERE t.name = ? COLLATE NOCASE)")
				qa = append(qa, name)
			}
		}
	}
	if v := str(args, "text"); v != "" {
		where = append(where, "(f.path LIKE ? OR f.note LIKE ? OR f.id IN (SELECT ft.file_id FROM file_tags ft JOIN tags t ON t.id = ft.tag_id WHERE t.name LIKE ?))")
		like := "%" + v + "%"
		qa = append(qa, like, like, like)
	}
	limit := 50
	if v, ok := args["limit"].(float64); ok && v > 0 {
		limit = min(int(v), 500)
	}
	var total int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM files f WHERE `+strings.Join(where, " AND "), qa...).Scan(&total)
	items, err := s.items(`WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(` ORDER BY f.taken DESC LIMIT %d`, limit), qa...)
	if err != nil {
		return nil, err
	}
	return map[string]any{"total": total, "returned": len(items), "items": items}, nil
}

// items loads items with their tags, in a compact form.
func (s *mcpServer) items(tail string, args ...any) ([]map[string]any, error) {
	list, err := s.rows(`SELECT f.id, f.path, f.kind, f.day, f.taken, f.size, f.width, f.height, f.duration, f.note, f.meta, f.trashed FROM files f `+tail, args...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]string, len(list))
	byID := map[int64]map[string]any{}
	for i, it := range list {
		id := it["id"].(int64)
		ids[i] = fmt.Sprint(id)
		byID[id] = it
		it["tags"], it["auto_tags"] = []string{}, []string{}
		var m Meta
		if raw, _ := it["meta"].(string); raw != "" && json.Unmarshal([]byte(raw), &m) == nil {
			if c := strings.TrimSpace(m.Make + " " + m.Model); c != "" {
				it["camera"] = c
			}
			switch {
			case m.Lat != nil && m.Lon != nil:
				it["location"] = []float64{*m.Lat, *m.Lon}
			case m.ALat != nil && m.ALon != nil:
				it["approx_location"] = []float64{*m.ALat, *m.ALon}
			}
			if m.FPS > 0 {
				it["fps"] = m.FPS
			}
		}
		delete(it, "meta")
		if d, _ := it["duration"].(float64); d == 0 {
			delete(it, "duration")
		}
		if n, _ := it["note"].(string); n == "" {
			delete(it, "note")
		}
		if t, _ := it["trashed"].(int64); t == 0 {
			delete(it, "trashed")
		}
	}
	tr, err := s.rows(`SELECT ft.file_id, t.name, ft.auto FROM file_tags ft JOIN tags t ON t.id = ft.tag_id WHERE ft.file_id IN (` + strings.Join(ids, ",") + `) ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	for _, r := range tr {
		it := byID[r["file_id"].(int64)]
		key := "tags"
		if r["auto"].(int64) == 1 {
			key = "auto_tags"
		}
		it[key] = append(it[key].([]string), r["name"].(string))
	}
	return list, nil
}

func (s *mcpServer) item(args map[string]any) (any, error) {
	var tail string
	var qa []any
	if v, ok := args["id"].(float64); ok {
		tail, qa = "WHERE f.id = ?", []any{int64(v)}
	} else if p := str(args, "path"); p != "" {
		tail, qa = "WHERE f.path = ?", []any{filepath.ToSlash(p)}
	} else {
		return nil, errors.New("give id or path")
	}
	list, err := s.items(tail, qa...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("no such item")
	}
	it := list[0]
	// the full details too
	var meta string
	var opened, changed, added int64
	_ = s.db.QueryRow(`SELECT meta, opened, changed, added FROM files WHERE id = ?`, it["id"]).Scan(&meta, &opened, &changed, &added)
	if meta != "" {
		it["details"] = json.RawMessage(meta)
	}
	it["added"], it["last_opened"], it["last_changed"] = added, opened, changed
	it["full_path"] = filepath.Join(s.library, filepath.FromSlash(it["path"].(string)))
	return it, nil
}

func (s *mcpServer) tags() (any, error) {
	list, err := s.rows(`SELECT t.name, COUNT(ft.file_id) AS items, COALESCE(SUM(ft.auto),0) AS added_by_claude
		FROM tags t LEFT JOIN file_tags ft ON ft.tag_id = t.id GROUP BY t.id`)
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["items"].(int64) > list[j]["items"].(int64) })
	return list, nil
}

func (s *mcpServer) similar(args map[string]any) (any, error) {
	groups, err := similarGroups(s.db, similarBits)
	if err != nil {
		return nil, err
	}
	limit := 30
	if v, ok := args["limit"].(float64); ok && v > 0 {
		limit = int(v)
	}
	total := len(groups)
	if len(groups) > limit {
		groups = groups[:limit]
	}
	out := []map[string]any{}
	for _, g := range groups {
		ids := make([]string, len(g))
		for i, id := range g {
			ids[i] = fmt.Sprint(id)
		}
		items, err := s.items(`WHERE f.id IN (` + strings.Join(ids, ",") + `)`)
		if err != nil {
			return nil, err
		}
		byID := map[int64]map[string]any{}
		for _, it := range items {
			byID[it["id"].(int64)] = it
		}
		ordered := make([]map[string]any, 0, len(g))
		for _, id := range g {
			if it := byID[id]; it != nil {
				ordered = append(ordered, it)
			}
		}
		out = append(out, map[string]any{"best": g[0], "items": ordered})
	}
	return map[string]any{"total_groups": total, "groups": out}, nil
}
