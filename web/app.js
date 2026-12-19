'use strict';

// ============ helpers ============
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
    else if (k === 'html') el.innerHTML = v; // only ever our own icon markup
    else if (k === 'style') el.style.cssText = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat(Infinity)) {
    if (kid === null || kid === undefined || kid === false) continue;
    el.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
  }
  return el;
}
const sleep = ms => new Promise(r => setTimeout(r, ms));
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const ext = name => (name.includes('.') ? name.split('.').pop().toLowerCase() : '');
const plural = (n, w, many) => `${n.toLocaleString()} ${n === 1 ? w : many || w + 's'}`;
function fmtBytes(n) {
  if (!n) return '0 KB';
  const u = ['KB', 'MB', 'GB', 'TB'];
  let i = -1;
  do { n /= 1000; i++; } while (n >= 1000 && i < u.length - 1);
  return `${n.toFixed(n < 10 ? 1 : 0)} ${u[i]}`;
}
function fmtDur(s) {
  s = Math.round(s || 0);
  const hh = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60), ss = s % 60;
  const p = n => String(n).padStart(2, '0');
  return hh ? `${hh}:${p(mm)}:${p(ss)}` : `${mm}:${p(ss)}`;
}
const monthTitle = k => (k === 'undated' ? 'No Date' : `${MONTHS[+k.slice(5, 7) - 1]} ${k.slice(0, 4)}`);
const shortDay = d => `${MONTHS[+d.slice(5, 7) - 1].slice(0, 3)} ${+d.slice(8, 10)}`;
function fmtRange(a, b) {
  if (!a) return '';
  if (a === b) return `${shortDay(a)}, ${a.slice(0, 4)}`;
  if (a.slice(0, 4) === b.slice(0, 4)) return `${shortDay(a)} – ${shortDay(b)}, ${a.slice(0, 4)}`;
  return `${shortDay(a)}, ${a.slice(0, 4)} – ${shortDay(b)}, ${b.slice(0, 4)}`;
}
function fmtTime(tk) {
  const [hh, mm] = tk.slice(11, 16).split(':').map(Number);
  return `${hh % 12 || 12}:${String(mm).padStart(2, '0')} ${hh < 12 ? 'AM' : 'PM'}`;
}
function fmtLong(f) {
  if (!f.d) return 'No date';
  const dt = new Date(+f.d.slice(0, 4), +f.d.slice(5, 7) - 1, +f.d.slice(8, 10));
  const day = `${DAYS[dt.getDay()]}, ${MONTHS[dt.getMonth()]} ${dt.getDate()}, ${dt.getFullYear()}`;
  return f.tk && f.tk.length >= 16 ? `${day} at ${fmtTime(f.tk)}` : day;
}
function fmtShort(f) {
  if (!f.d) return 'No date';
  const s = `${MONTHS[+f.d.slice(5, 7) - 1]} ${+f.d.slice(8, 10)}, ${f.d.slice(0, 4)}`;
  return f.tk && f.tk.length >= 16 ? `${s} · ${fmtTime(f.tk)}` : s;
}

// ============ icons (SF Symbols-like strokes) ============
const ICONS = {
  // Live Photo: still, ring of motion, dotted edge
  live: 'M12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM12 6a6 6 0 1 0 0 12 6 6 0 0 0 0-12zM22.00 12.00h.01M21.24 15.83h.01M19.07 19.07h.01M15.83 21.24h.01M12.00 22.00h.01M8.17 21.24h.01M4.93 19.07h.01M2.76 15.83h.01M2.00 12.00h.01M2.76 8.17h.01M4.93 4.93h.01M8.17 2.76h.01M12.00 2.00h.01M15.83 2.76h.01M19.07 4.93h.01M21.24 8.17h.01',
  // Lucide camera
  camera: 'M14.5 4h-5L7 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-3l-2.5-3zM12 17a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
  // Lucide smartphone
  phone: 'M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM12 18h.01',
  // from Lucide (ISC license): chevrons-up-down
  updown: 'M7 15l5 5 5-5M7 9l5-5 5 5',
  // Lucide calendar, film, x
  calendar: 'M8 2v4M16 2v4M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM3 10h18',
  film: 'M4 3h16a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM7 3v18M17 3v18M3 7.5h4M3 12h18M3 16.5h4M17 7.5h4M17 16.5h4',
  x: 'M18 6L6 18M6 6l12 12',
  // Lucide image
  image: 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM9 7a2 2 0 1 0 0 4 2 2 0 1 0 0-4zM21 15l-3.1-3.1a2 2 0 0 0-2.8 0L6 21',
  all: 'M4 13l2.5-7h11l2.5 7v6H4zM4 13h5l1 2h4l1-2h5',
  star: 'M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9z',
  clock: 'M12 7v5l3 2M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18',
  map: 'M3 6l6-3 6 3 6-3v15l-6 3-6-3-6 3zM9 3v15M15 6v15',
  tag: 'M3 12V4h8l10 10-8 8zM7.5 7.5h.01',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4',
  sidebar: 'M3 5h18v14H3zM9 5v14',
  inspector: 'M3 5h18v14H3zM15 5v14',
  back: 'M15 6l-6 6 6 6',
  fwd: 'M9 6l6 6-6 6',
  sort: 'M4 7h16M7 12h10M10 17h4',
  search: 'M11 4a7 7 0 1 0 0 14a7 7 0 1 0 0-14M20 20l-4-4',
  import: 'M12 4v11M7 10l5 5 5-5M5 20h14',
  info: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M12 11v6M12 7.5h.01',
  // Lucide rotate-cw
  rotate: 'M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8M21 3v5h-5',
  folder: 'M3 6.5h6l2 2h10v10.5H3z',
  folderOpen: 'M3 19V6.5h6l2 2h8v2.5M3 19l3-8h16l-3 8z',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6',
  smart: 'M3 6.5h6l2 2h10v10.5H3zM12 12v4M10 14h4',
  plus: 'M12 5v14M5 12h14',
  swap: 'M4 8h15l-4-4M20 16H5l4 4',
  sliders: 'M4 7h10M18 7h2M4 17h4M12 17h8M14 5v4M8 15v4',
  newlib: 'M4 8h11v11H4zM8 4h12v11M17 17v5M14.5 19.5h5',
  reload: 'M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5',
  // Lucide copy
  // Lucide check
  check: 'M20 6 9 17l-5-5',
  // Lucide sparkles
  sparkles: 'M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0zM20 3v4M22 5h-4M4 17v2M5 18H3',
  similar: 'M10 8h10a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H10a2 2 0 0 1-2-2V10a2 2 0 0 1 2-2zM4 16a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2',
};
function icon(name, size = 18, width = 1.8) {
  const rect = name === 'sidebar' || name === 'inspector';
  const d = rect ? (name === 'sidebar' ? 'M9 5v14' : 'M15 5v14') : ICONS[name];
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${rect ? 1.6 : width}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${rect ? '<rect x="3" y="5" width="18" height="14" rx="3"/>' : ''}<path d="${d}"/></svg>`;
}

// ============ native bridge ============
const bridge = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.native;
const NATIVE = !!bridge;
if (NATIVE) document.documentElement.classList.add('native');
async function nat(msg) { return bridge ? bridge.postMessage(msg) : null; }

// Menu items: {id, label, key, mods, checked, disabled, items} or {sep: true}. Resolves to the chosen id or null.
function popupMenu(items, x, y) {
  if (NATIVE) return nat({ cmd: 'menu', items });
  return htmlMenu(items, x, y);
}
let closeMenu = null;
function htmlMenu(items, x, y) {
  if (closeMenu) closeMenu(null);
  return new Promise(resolve => {
    const menus = [];
    const done = id => { menus.forEach(m => m.remove()); document.removeEventListener('mousedown', outside, true); document.removeEventListener('keydown', esc, true); closeMenu = null; resolve(id); };
    const outside = e => { if (!menus.some(m => m.contains(e.target))) done(null); };
    const esc = e => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); done(null); } };
    closeMenu = done;
    const build = (list, px, py, depth) => {
      while (menus.length > depth) menus.pop().remove();
      const m = h('div', { class: 'menu', role: 'menu' });
      for (const it of list) {
        if (it.sep) { m.append(h('div', { class: 'sep' })); continue; }
        const key = it.items ? '›' : it.key ? `${(it.mods || '').replace('cmd', '⌘').replace('shift', '⇧').replace('alt', '⌥').replace(/\+/g, '')}${it.key.toUpperCase()}` : '';
        const mi = h('div', { class: 'mi' + (it.disabled ? ' disabled' : ''), role: 'menuitem' },
          h('span', { class: 'chk', text: it.checked ? '✓' : '' }), h('span', { class: 'lbl', text: it.label }), key ? h('span', { class: 'key', text: key }) : null);
        mi.addEventListener('mouseenter', () => {
          $$('.mi.open', m).forEach(x => x.classList.remove('open'));
          while (menus.length > depth + 1) menus.pop().remove();
          if (it.items) { mi.classList.add('open'); const r = mi.getBoundingClientRect(); build(it.items, r.right + 2, r.top - 5, depth + 1); }
        });
        mi.addEventListener('click', () => { if (!it.disabled && !it.items) done(it.id); });
        m.append(mi);
      }
      document.body.append(m);
      const r = m.getBoundingClientRect();
      m.style.left = Math.min(px, innerWidth - r.width - 6) + 'px';
      m.style.top = Math.min(py, innerHeight - r.height - 6) + 'px';
      menus.push(m);
    };
    build(items, x, y, 0);
    setTimeout(() => { document.addEventListener('mousedown', outside, true); document.addEventListener('keydown', esc, true); });
  });
}

// ============ server ============
async function api(path, body) {
  const opt = body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const r = await fetch(path, opt);
  if (!r.ok) throw new Error((await r.text()).trim() || r.statusText);
  return (r.headers.get('content-type') || '').includes('json') ? r.json() : r.text();
}
let toastTimer;
function toast(msg, isErr = false) {
  const t = $('#toast');
  t.textContent = msg;
  t.className = isErr ? 'err' : '';
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), isErr ? 6000 : 2400);
}
const guarded = fn => async (...a) => { try { await fn(...a); } catch (e) { toast(e.message, true); } };

// ============ state ============
const S = {
  files: [], byId: new Map(), tags: new Map(), config: {}, jobs: {}, free: 0, tagSel: new Set(), tagAnchor: null, devices: [],
  view: { type: 'all', id: null }, hist: [{ type: 'all', id: null }], hpos: 0,
  kind: '', q: '', asc: localStorage.getItem('asc') === '1',
  sel: new Set(), anchor: null, order: [], groups: [],
  lb: null, lbInfo: localStorage.getItem('lbInfo') !== '0',
  tile: +localStorage.getItem('tile2') || 140,
  imp: null,
};
const tagsOf = f => f.t.map(id => S.tags.get(id)).filter(Boolean);
// Tags someone added by hand (or kept). Tags only the auto-tagger has used are
// left out of tag lists and pickers, but still count for search.
const userTags = () => [...S.tags.values()].filter(t => t.user).sort((a, b) => a.name.localeCompare(b.name));
const allTags = () => [...S.tags.values()].sort((a, b) => a.name.localeCompare(b.name));
const TAG_COLORS = ['#ff9f0a', '#bf5af2', '#30d158', '#64d2ff', '#ff375f', '#ffd60a', '#5e5ce6', '#ac8e68'];
const lastUsed = f => Math.max(f.o || 0, f.c || 0);
// The cache key changes per library and when its cache is emptied, so the browser never shows stale thumbnails.
const thumbURL = f => `/thumb/${f.id}?v=${f.m}&c=${S.config.cache}`;
const dirOf = p => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '');
// ---- camera details used by search (from f.md, see meta.go) ----
function cameraOf(f) {
  const md = f.md || {};
  let make = md.make || '';
  if (make.length > 3 && make === make.toUpperCase()) make = make[0] + make.slice(1).toLowerCase();
  const model = md.model || '';
  if (!make) return model;
  return model.toLowerCase().startsWith(make.toLowerCase()) ? model : [make, model].filter(Boolean).join(' ');
}
function lensOf(f) {
  const md = f.md || {};
  let lens = md.lens && md.model && md.lens.startsWith(md.model) ? md.lens.slice(md.model.length).trim() : md.lens || '';
  lens = lens.replace(/\s*\d+(\.\d+)?\s*mm\s+f\/\d+(\.\d+)?$/i, '').replace(/\s+camera$/i, '');
  return lens.charAt(0).toUpperCase() + lens.slice(1);
}
const fpsOf = f => (f.md && f.md.fps ? Math.round(f.md.fps) : 0);
function resOf(f) {
  if (f.k !== 'video' || !f.w) return '';
  const short = Math.min(f.w, f.h), long = Math.max(f.w, f.h);
  return long >= 3800 ? '4K' : short >= 1080 ? '1080p' : short >= 720 ? '720p' : 'SD';
}
const hasLocation = f => !!f.md && (f.md.lat != null || f.md.alat != null);
// Screen sizes (portrait) of phones, iPads and Macs: a picture exactly this size
// with no camera info is almost certainly a screenshot or screen recording.
const SCREENS = new Set(['640x1136', '750x1334', '1080x1920', '1242x2208', '1125x2436', '828x1792', '1242x2688', '1170x2532', '1284x2778',
  '1080x2340', '1179x2556', '1290x2796', '1206x2622', '1320x2868', '1080x2400', '1440x3200', '1440x3120', '1440x3088', '1536x2048',
  '1620x2160', '1640x2360', '1668x2224', '1668x2388', '2048x2732', '2064x2752', '1488x2266', '1800x2880', '1964x3024', '2234x3456',
  '1600x2560', '1664x2560', '1912x2940', '2224x3420', '1080x1920', '1440x2560', '1200x1920', '886x1920', '888x1920']);
const SHOT_NAME = /^(screenshot|screen shot|screen recording|screenrecording|rpreplay|cleanshot|simulator screen|capture d|bildschirmfoto)/i;
function isScreenshot(f) {
  if (f._ss !== undefined) return f._ss;
  const md = f.md || {};
  let yes = !!md.ss || SHOT_NAME.test(f.n);
  if (!yes && !md.make && !md.model && !md.lens && f.w && f.h) {
    const size = `${Math.min(f.w, f.h)}x${Math.max(f.w, f.h)}`;
    yes = (f.k === 'photo' && ext(f.n) === 'png') || SCREENS.has(size);
  }
  return (f._ss = yes);
}
const HAS = [['location', 'Has a location', hasLocation], ['nolocation', 'No location', f => !hasLocation(f)],
  ['caption', 'Has a caption', f => !!f.no], ['notags', 'No tags', f => !userTagIds(f).length],
  ['screenshot', 'Screenshot or screen recording', isScreenshot], ['notscreenshot', 'Not a screenshot', f => !isScreenshot(f)],
  ['live', 'Live Photo', f => !!f.lv]];
function userTagIds(f) { return f.t.filter(id => S.tags.has(id)); }
function hay(f) {
  if (!f._h) {
    const month = f.d ? MONTHS[+f.d.slice(5, 7) - 1] : '';
    const fps = fpsOf(f);
    f._h = [f.n, f.p, f.d, month && `${month} ${f.d.slice(0, 4)} ${month.slice(0, 3)}`, f.no, ...tagsOf(f).map(t => t.name),
      cameraOf(f), lensOf(f), fps && `${fps}fps ${fps} fps`, resOf(f), f.md && f.md.color,
      isScreenshot(f) && (f.k === 'video' ? 'screen recording screenshot' : 'screenshot'), f.lv && 'live photo'].filter(Boolean).join(' ').toLowerCase();
  }
  return f._h;
}
S.smart = [];
S.tokens = [];
S.open = new Set(JSON.parse(localStorage.getItem('openFolders') || '[""]'));

async function load() {
  const [files, tags, smart, similar] = await Promise.all([api('/api/files'), api('/api/tags'), api('/api/smart'), api('/api/similar').catch(() => [])]);
  // near-duplicates: id -> [group, rank]; rank 0 is the best copy
  // (a Live Photo's clip looks just like its still: it doesn't count as a copy)
  const clip = new Set(files.filter(f => f.lo).map(f => f.id));
  S.similar = new Map();
  similar.map(g => g.filter(id => !clip.has(id))).filter(g => g.length > 1)
    .forEach((g, gi) => g.forEach((id, rank) => S.similar.set(id, [gi, rank])));
  // a Live Photo shows as its still; the clip is kept aside as its motion
  S.clips = new Map(files.filter(f => f.lo).map(f => [f.id, f]));
  S.files = files.filter(f => !f.lo);
  S.byId = new Map(S.files.map(f => [f.id, f]));
  S.tags = new Map(tags.map(t => [t.id, t]));
  S.smart = smart;
  // tag covers: newest photo with that tag
  for (const t of S.tags.values()) { t.cover = null; t.n = 0; t.user = false; }
  for (const f of files) for (const id of f.t) if (!(f.at || []).includes(id)) { const t = S.tags.get(id); if (t) t.user = true; }
  const live = files.filter(f => !f.x).sort((a, b) => (b.d || '').localeCompare(a.d || ''));
  for (const f of live) for (const t of tagsOf(f)) {
    t.n++;
    if (!t.cover || (S.byId.get(t.cover).k !== 'photo' && f.k === 'photo')) t.cover = f.id;
  }
  for (const id of [...S.sel]) if (!S.byId.has(id)) S.sel.delete(id);
  const v = S.view;
  if ((v.type === 'tag' && !S.tags.has(v.id)) || (v.type === 'smart' && !S.smart.some(x => x.id === v.id))) S.view = { type: 'all', id: null };
  renderAll(true);
}
function renderAll(keepScroll) {
  renderNav();
  renderGrid(keepScroll);
  renderToolbar();
  renderInspector();
  const dl = $('#tagList');
  dl.replaceChildren(...userTags().map(t => h('option', { value: t.name })));
}

// ============ views ============
// all · recent · trash · tags (overview) · tag:id · smart:id · folder:path
const VIEWS = {
  all: { title: 'All', icon: 'all', test: f => !f.x },
  // Recents is a history: items you opened or changed by hand. Imports alone don't count.
  recent: { title: 'Recents', icon: 'clock', test: f => !f.x && lastUsed(f) > 0 },
  places: { title: 'Places', icon: 'map', test: f => !f.x && hasLocation(f) },
  // groups of near-duplicates (perceptual hash), best copy first
  similar: { title: 'Similar', icon: 'similar', test: f => !f.x && S.similar?.has(f.id) },
  tags: { title: 'Tags', icon: 'tag', test: () => false },
  trash: { title: 'Trash', icon: 'trash', test: f => !!f.x },
  device: { title: 'Device', icon: 'phone', test: () => false },
};
const smartOf = id => S.smart.find(x => x.id === id);
function viewTitle(v = S.view) {
  if (v.type === 'tag') return S.tags.get(v.id)?.name || '';
  if (v.type === 'smart') return smartOf(v.id)?.name || '';
  if (v.type === 'folder') return v.id ? v.id.split('/').pop() : S.config.name || 'Library';
  if (v.type === 'device') return deviceOf(v.id)?.name || 'Device';
  return VIEWS[v.type].title;
}
function matchSmart(f, r) {
  if (!r) return false;
  if (r.kind && f.k !== r.kind) return false;
  if (r.from && (!f.d || f.d < r.from)) return false;
  if (r.to && (!f.d || f.d > r.to)) return false;
  if (r.untagged && f.t.length) return false;
  if (r.text && !hay(f).includes(r.text.toLowerCase())) return false;
  if (r.tags && r.tags.length) {
    const names = new Set(tagsOf(f).map(t => t.name.toLowerCase()));
    const want = r.tags.map(t => t.toLowerCase());
    if (r.tagMode === 'all' ? !want.every(t => names.has(t)) : !want.some(t => names.has(t))) return false;
  }
  return true;
}
function inView(f, v = S.view) {
  if (v.type === 'trash') return !!f.x;
  if (f.x) return false;
  if (v.type === 'tag') return f.t.includes(v.id);
  if (v.type === 'smart') return matchSmart(f, smartOf(v.id)?.rules);
  if (v.type === 'folder') return !v.id || f.p.startsWith(v.id + '/');
  return VIEWS[v.type].test(f);
}
function matchToken(f, t) {
  const ym = f.d ? f.d.slice(0, t.v.length) : '';
  switch (t.k) {
    case 'tag': return f.t.includes(t.v);
    case 'type': return f.k === t.v;
    case 'in': return ym === t.v;
    case 'before': return !!ym && ym < t.v;
    case 'after': return !!ym && ym > t.v;
    case 'camera': { const c = cameraOf(f); return c === t.v || c.startsWith(t.v + ' '); }
    case 'lens': return lensOf(f) === t.v;
    case 'fps': return fpsOf(f) === +t.v;
    case 'res': return resOf(f) === t.v;
    case 'has': return !!HAS.find(x => x[0] === t.v)?.[2](f);
  }
  return true;
}
function matches(f) {
  if (!inView(f)) return false;
  for (const t of S.tokens) if (!matchToken(f, t)) return false;
  if (S.q) { const hs = hay(f); for (const term of S.q.split(/\s+/)) if (term && !hs.includes(term)) return false; }
  return true;
}
function compare(a, b) {
  if (S.view.type === 'trash') return b.x - a.x;
  if (S.view.type === 'recent') return lastUsed(b) - lastUsed(a);
  if (S.view.type === 'similar') { const x = S.similar.get(a.id), y = S.similar.get(b.id); return x[0] - y[0] || x[1] - y[1]; }
  const r = (a.d || '').localeCompare(b.d || '') || (a.tk || '').localeCompare(b.tk || '') || a.n.localeCompare(b.n);
  return S.asc ? r : -r;
}
const sameView = (a, b) => a.type === b.type && a.id === b.id;
function setView(v, push = true) {
  if (sameView(v, S.view)) return;
  S.view = v;
  if (push) { S.hist = S.hist.slice(0, S.hpos + 1); S.hist.push(v); S.hpos = S.hist.length - 1; }
  S.sel.clear(); S.anchor = null;
  renderNav(); renderGrid(false); renderToolbar(); renderInspector();
}
function go(delta) {
  const p = S.hpos + delta;
  if (p < 0 || p >= S.hist.length) return;
  S.hpos = p;
  setView(S.hist[p], false);
}

// ============ sidebar ============
function folderTree() {
  const root = { name: S.config.name || 'Library', path: '', n: 0, kids: new Map() };
  for (const f of S.files) {
    if (f.x) continue;
    root.n++;
    let node = root;
    for (const part of dirOf(f.p).split('/').filter(Boolean)) {
      if (!node.kids.has(part)) node.kids.set(part, { name: part, path: node.path ? `${node.path}/${part}` : part, n: 0, kids: new Map() });
      node = node.kids.get(part);
      node.n++;
    }
  }
  return root;
}
function renderNav() {
  const nav = $('#nav');
  const on = v => sameView(v, S.view);
  const item = (v, label, count, lead, extra = {}) => {
    const el = h('div', { class: `nav-item${on(v) ? ' on' : ''}`, title: label, style: extra.indent ? `padding-left:${8 + extra.indent * 16}px` : null },
      extra.twisty || null, lead, h('span', { class: 'label', text: label }), h('span', { class: 'count', text: count ? count.toLocaleString() : '' }));
    el.addEventListener('click', () => setView(v));
    return el;
  };
  const ico = name => h('span', { class: 'ico', html: icon(name, 17, 1.7) });
  const count = test => S.files.reduce((n, f) => n + (test(f) ? 1 : 0), 0);
  const kids = [h('button', { class: 'lib-head', title: S.config.library || '', onclick: openSwitcher },
    h('img', { class: 'sw-ico', src: '/icon.png', alt: '' }), h('span', { class: 'nm', text: S.config.name || 'Library' }), h('span', { class: 'chev', html: icon('updown', 14, 2) }))];
  kids.push(item({ type: 'all', id: null }, 'All', count(VIEWS.all.test), ico('all')));
  kids.push(item({ type: 'places', id: null }, 'Places', count(VIEWS.places.test), ico('map')));
  kids.push(item({ type: 'recent', id: null }, 'Recents', count(VIEWS.recent.test), ico('clock')));
  kids.push(item({ type: 'similar', id: null }, 'Similar', count(VIEWS.similar.test), ico('similar')));
  kids.push(item({ type: 'tags', id: null }, 'Tags', userTags().length, ico('tag')));
  const trashEl = item({ type: 'trash', id: null }, 'Trash', count(VIEWS.trash.test), ico('trash'));
  trashEl.addEventListener('contextmenu', guarded(async e => {
    e.preventDefault();
    if ((await popupMenu([{ id: 'empty', label: 'Empty Trash…', disabled: !count(VIEWS.trash.test) }], e.clientX, e.clientY)) === 'empty') emptyTrash();
  }));
  kids.push(trashEl);
  // phones and cameras plugged in over USB
  kids.push(h('div', { class: 'nav-head' }, h('span', { text: 'Devices' })));
  for (const d of S.devices) kids.push(item({ type: 'device', id: d.id }, d.name || 'Device', d.state === 'ready' ? d.total : 0, ico(deviceIcon(d))));
  if (!S.devices.length) kids.push(h('div', { class: 'nav-empty', text: 'Plug in a phone or camera' }));

  // smart folders
  kids.push(h('div', { class: 'nav-head' }, h('span', { text: 'Smart Folders' }),
    h('button', { class: 'nav-add', title: 'New Smart Folder', 'aria-label': 'New Smart Folder', text: '+', onclick: () => editSmart(null) })));
  for (const sf of S.smart) {
    const el = item({ type: 'smart', id: sf.id }, sf.name, count(f => !f.x && matchSmart(f, sf.rules)), ico('smart'));
    el.addEventListener('contextmenu', guarded(async e => {
      e.preventDefault();
      const id = await popupMenu([{ id: 'edit', label: 'Edit Smart Folder…' }, { sep: true }, { id: 'delete', label: 'Delete Smart Folder' }], e.clientX, e.clientY);
      if (id === 'edit') editSmart(sf);
      if (id === 'delete' && confirm(`Delete the smart folder “${sf.name}”? The items in it are not affected.`)) {
        await api('/api/smart/delete', { id: sf.id });
        await load();
      }
    }));
    el.addEventListener('dblclick', () => editSmart(sf));
    kids.push(el);
  }

  // folders
  const tree = folderTree();
  let nFolders = 0;
  (function countF(n) { for (const k of n.kids.values()) { nFolders++; countF(k); } })(tree);
  kids.push(h('div', { class: 'nav-head', text: `Folders (${nFolders.toLocaleString()})` }));
  const walk = (node, depth) => {
    const hasKids = node.kids.size > 0;
    const open = S.open.has(node.path);
    const twisty = h('span', { class: 'twisty' + (open ? ' open' : '') + (hasKids ? '' : ' none'), html: '<svg width="9" height="9" viewBox="0 0 10 10"><path d="M3 1.5L7 5L3 8.5Z" fill="currentColor"/></svg>' });
    twisty.addEventListener('click', e => {
      e.stopPropagation();
      if (open) S.open.delete(node.path); else S.open.add(node.path);
      localStorage.setItem('openFolders', JSON.stringify([...S.open]));
      renderNav();
    });
    const el = item({ type: 'folder', id: node.path }, node.name, node.n, ico(open && hasKids ? 'folderOpen' : 'folder'), { indent: depth, twisty });
    el.classList.add('tree');
    el.addEventListener('contextmenu', guarded(async e => {
      e.preventDefault();
      if ((await popupMenu([{ id: 'reveal', label: S.config.platform === 'windows' ? 'Show in Explorer' : 'Show in Finder' }], e.clientX, e.clientY)) === 'reveal') {
        await api('/api/libraries/reveal', { path: node.path ? `${S.config.library}/${node.path}` : S.config.library });
      }
    }));
    kids.push(el);
    if (open) for (const k of [...node.kids.values()].sort((a, b) => b.name.localeCompare(a.name))) walk(k, depth + 1);
  };
  walk(tree, 0);
  nav.replaceChildren(...kids);
}
const tagMenu = guarded(async (e, t) => {
  e.preventDefault();
  if (!S.tagSel.has(t.id)) { S.tagSel = new Set([t.id]); S.tagAnchor = t.id; syncTagSel(); }
  if (S.tagSel.size > 1) {
    const id = await popupMenu([{ id: 'delete', label: `Delete ${S.tagSel.size} Tags…` }], e.clientX, e.clientY);
    if (id === 'delete') deleteSelectedTags();
    return;
  }
  const id = await popupMenu([{ id: 'rename', label: 'Rename Tag…' }, { sep: true }, { id: 'delete', label: 'Delete Tag…' }], e.clientX, e.clientY);
  if (id === 'rename') {
    const name = prompt(`Rename “${t.name}” to:`, t.name);
    if (!name || name.trim() === t.name) return;
    await api('/api/tags/rename', { id: t.id, name: name.trim() });
    await load();
  } else if (id === 'delete') {
    if (!confirm(`Delete the tag “${t.name}”? Its ${plural(t.n || 0, 'item')} stay in the library.`)) return;
    await api('/api/tags/delete', { id: t.id });
    await load();
  }
});
// ---- selecting tags in the Tags view: click, Cmd/Shift-click, or drag a box ----
// how many items have any of these tags
function taggedWith(ids) { const set = new Set(ids); return S.files.filter(f => !f.x && f.t.some(id => set.has(id))).length; }
function syncTagSel() {
  for (const c of $$('#grid .tag-card')) c.classList.toggle('sel', S.tagSel.has(+c.dataset.tag));
  renderInspector();
}
function clickTag(id, e, tags) {
  if (e.shiftKey && S.tagAnchor !== null) {
    const ids = tags.map(t => t.id), a = ids.indexOf(S.tagAnchor), b = ids.indexOf(id);
    if (a >= 0 && b >= 0) { for (const x of ids.slice(Math.min(a, b), Math.max(a, b) + 1)) S.tagSel.add(x); return syncTagSel(); }
  }
  if (e.metaKey || e.ctrlKey) { if (S.tagSel.has(id)) S.tagSel.delete(id); else S.tagSel.add(id); }
  else S.tagSel = new Set([id]);
  S.tagAnchor = id;
  syncTagSel();
}
const deleteSelectedTags = guarded(async () => {
  const ids = [...S.tagSel];
  if (!ids.length) return;
  const n = taggedWith(ids);
  const what = ids.length === 1 ? `the tag “${S.tags.get(ids[0])?.name}”` : `${ids.length} tags`;
  if (!confirm(`Delete ${what}? The ${plural(n, 'item')} tagged with ${ids.length === 1 ? 'it' : 'them'} stay in the library.`)) return;
  await api('/api/tags/delete', { ids });
  S.tagSel.clear(); S.tagAnchor = null;
  await load();
  toast(`Deleted ${plural(ids.length, 'tag')}`);
});
// drag a selection box over tag cards
function tagMarquee(e) {
  if (S.view.type !== 'tags' || e.button !== 0) return;
  const grid = $('#grid');
  const x0 = e.clientX, y0 = e.clientY + grid.scrollTop, add = e.metaKey || e.ctrlKey || e.shiftKey;
  const start = add ? new Set(S.tagSel) : new Set();
  let box = null;
  S.tagDragged = false;
  const move = ev => {
    const y1 = ev.clientY + grid.scrollTop;
    if (!box) {
      if (Math.abs(ev.clientX - x0) + Math.abs(y1 - y0) < 6) return;
      box = h('div', { class: 'marquee' }); document.body.append(box); S.tagDragged = true;
    }
    const top = Math.min(y0, y1) - grid.scrollTop, bottom = Math.max(y0, y1) - grid.scrollTop;
    const left = Math.min(x0, ev.clientX), right = Math.max(x0, ev.clientX);
    Object.assign(box.style, { left: `${left}px`, top: `${top}px`, width: `${right - left}px`, height: `${bottom - top}px` });
    S.tagSel = new Set(start);
    for (const c of $$('#grid .tag-card')) {
      const r = c.getBoundingClientRect();
      if (r.left < right && r.right > left && r.top < bottom && r.bottom > top) S.tagSel.add(+c.dataset.tag);
    }
    syncTagSel();
    // scroll when dragging past the edge
    const g = grid.getBoundingClientRect();
    if (ev.clientY > g.bottom - 30) grid.scrollTop += 20; else if (ev.clientY < g.top + 30) grid.scrollTop -= 20;
  };
  const up = () => {
    removeEventListener('mousemove', move); removeEventListener('mouseup', up);
    if (box) box.remove();
    else if (!e.target.closest('.tag-card') && !add) { S.tagSel.clear(); syncTagSel(); } // click on empty space
    setTimeout(() => { S.tagDragged = false; }, 0);
  };
  addEventListener('mousemove', move); addEventListener('mouseup', up);
}

const emptyTrash = guarded(async () => {
  const n = S.files.filter(f => f.x).length;
  if (!n) return;
  const where = NATIVE || S.config.platform === 'darwin' ? 'They go to the Trash in Finder, where you can still get them back until you empty it there.' : 'This deletes the files from the drive and can’t be undone.';
  if (!confirm(`Remove ${plural(n, 'item')} from the library? ${where}`)) return;
  const r = await api('/api/trash/empty', {});
  UNDO.length = 0; // those files are gone from the library now
  await load();
  if (r.errors && r.errors.length) toast(`${r.errors.length} couldn’t be removed: ${r.errors[0]}`, true);
  else toast(`Removed ${plural(r.removed, 'item')}`);
});
// ---- undo (Cmd/Ctrl+Z): moving to or out of Trash, and rotating ----
const UNDO = [];
function pushUndo(what, run) { UNDO.push({ what, run }); if (UNDO.length > 50) UNDO.shift(); }
const undo = guarded(async () => {
  const u = UNDO.pop();
  if (!u) return toast('Nothing to undo');
  await u.run();
});
// Undoing a delete: the items come back where they were, selected (and open
// again, if the viewer was showing one of them).
async function untrash(ids, on, lb) {
  await api('/api/trash', { ids, on });
  for (const id of ids) { const f = S.byId.get(id); if (f) f.x = on ? Date.now() / 1000 : 0; }
  const back = ids.filter(id => S.byId.has(id));
  if (lb != null && S.lb != null && back.includes(lb)) S.lb = lb;
  S.sel = new Set(back); S.anchor = back[0] ?? null;
  renderAll(true);
  if (S.lb != null) renderViewer(true);
  else if (back.length) $(`#grid .tile[data-id="${back[0]}"]`)?.scrollIntoView({ block: 'center' });
  toast(on ? `Moved ${plural(ids.length, 'item')} back to Trash` : `Put back ${plural(ids.length, 'item')}`);
}
const setTrash = guarded(async (ids, on) => {
  const lb = S.lb;
  await api('/api/trash', { ids, on });
  pushUndo(on ? 'Move to Trash' : 'Put Back', () => untrash(ids, !on, lb));
  for (const id of ids) { const f = S.byId.get(id); if (f) { f.x = on ? Date.now() / 1000 : 0; f.c = Math.floor(Date.now() / 1000); } }
  // in the grid, the deleted tiles just leave (the rest stays where it is) and
  // the next item becomes the selection, so you can keep going with the keyboard
  const gone = new Set(ids);
  let next = null;
  if (!S.lb) {
    const last = Math.max(...ids.map(id => S.order.indexOf(id)));
    next = S.order.slice(last + 1).find(id => !gone.has(id)) ?? S.order.slice(0, last).reverse().find(id => !gone.has(id)) ?? null;
  }
  for (const id of ids) S.sel.delete(id);
  if (ids.includes(S.anchor)) S.anchor = null;
  if (next != null && !S.sel.size) { S.sel = new Set([next]); S.anchor = next; }
  if (S.lb || !removeTiles(gone)) renderAll(true);
  if (next != null) $(`#grid .tile[data-id="${next}"]`)?.scrollIntoView({ block: 'nearest' });
  toast(on ? `Moved ${plural(ids.length, 'item')} to Trash · ${NATIVE || S.config.platform === 'darwin' ? '⌘' : 'Ctrl+'}Z to undo` : `Put back ${plural(ids.length, 'item')}`);
});

// ---- smart folder editor (a sheet like Import) ----
function editSmart(sf) {
  if (S.imp) return;
  const r = (sf && sf.rules) || {};
  S.smartEdit = { id: sf ? sf.id : 0, name: sf ? sf.name : '', kind: r.kind || '', tags: [...(r.tags || [])], tagMode: r.tagMode || 'any', from: r.from || '', to: r.to || '', text: r.text || '', untagged: !!r.untagged };
  $('#sheetShade').hidden = false;
  $('#sheet').hidden = false;
  renderSmart();
}
function closeSmart() {
  S.smartEdit = null;
  $('#sheet').hidden = true; $('#sheet').replaceChildren();
  $('#sheetShade').hidden = true;
}
function smartRules(E) {
  const r = {};
  if (E.kind) r.kind = E.kind;
  if (E.tags.length) { r.tags = E.tags; r.tagMode = E.tagMode; }
  if (E.from) r.from = E.from;
  if (E.to) r.to = E.to;
  if (E.text.trim()) r.text = E.text.trim();
  if (E.untagged) r.untagged = true;
  return r;
}
function renderSmart() {
  const E = S.smartEdit;
  if (!E) return;
  const count = () => S.files.filter(f => !f.x && matchSmart(f, smartRules(E))).length;
  const live = h('span', { class: 'lbl' });
  const refresh = () => { live.textContent = `${plural(count(), 'item')} match`; };
  const name = h('input', { class: 'field', value: E.name, placeholder: 'Smart Folder', spellcheck: 'false', 'aria-label': 'Name' });
  name.addEventListener('input', () => { E.name = name.value; });
  const sel = (val, opts, on) => { const el = h('select', { class: 'popup' }, opts.map(([v, t]) => h('option', { value: v, text: t }))); el.value = String(val); el.addEventListener('change', () => { on(el.value); refresh(); }); return el; };
  const tokens = h('div', { class: 'tokens' }, E.tags.map((t, i) => h('span', { class: 'chip' }, t, h('button', { 'aria-label': `Remove ${t}`, text: '×', onclick: () => { E.tags.splice(i, 1); renderSmart(); } }))));
  const tagIn = h('input', { class: 'tag-input', list: 'tagList', placeholder: E.tags.length ? '' : 'Any tag', 'aria-label': 'Tags' });
  tagIn.addEventListener('keydown', e => {
    if ((e.key === 'Enter' || e.key === ',') && tagIn.value.trim()) {
      e.preventDefault();
      for (const n of tagIn.value.split(',').map(x => x.trim()).filter(Boolean)) if (!E.tags.includes(n)) E.tags.push(n);
      renderSmart(); $('#sheet .tokens .tag-input')?.focus();
    }
  });
  tokens.append(tagIn);
  const date = (val, on, label) => { const el = h('input', { type: 'date', class: 'field', value: val, 'aria-label': label, style: 'width:auto' }); el.addEventListener('change', () => { on(el.value); refresh(); }); return el; };
  const text = h('input', { class: 'field', value: E.text, placeholder: 'Name, folder or caption contains…', spellcheck: 'false', 'aria-label': 'Text' });
  text.addEventListener('input', () => { E.text = text.value; refresh(); });
  const untagged = h('input', { type: 'checkbox', id: 'sfUntagged' });
  untagged.checked = E.untagged;
  untagged.addEventListener('change', () => { E.untagged = untagged.checked; refresh(); });
  const save = guarded(async () => {
    if (!E.name.trim()) { name.focus(); return toast('Give the smart folder a name.', true); }
    const saved = await api('/api/smart/save', { id: E.id, name: E.name.trim(), rules: smartRules(E) });
    closeSmart();
    await load();
    setView({ type: 'smart', id: saved.id });
  });
  $('#sheet').replaceChildren(
    h('div', {}, h('h2', { text: E.id ? 'Edit Smart Folder' : 'New Smart Folder' }), h('p', { text: 'Shows every item that matches, and keeps itself up to date.' })),
    h('div', { class: 'form' },
      h('label', { text: 'Name' }), name,
      h('label', { text: 'Type' }), h('div', {}, sel(E.kind, [['', 'Photos and Videos'], ['photo', 'Photos'], ['video', 'Videos']], v => { E.kind = v; })),
      h('label', { text: 'Tags' }), h('div', { style: 'display:flex;flex-direction:column;gap:6px' }, tokens,
        E.tags.length > 1 ? h('div', {}, sel(E.tagMode, [['any', 'Has any of these tags'], ['all', 'Has all of these tags']], v => { E.tagMode = v; })) : null),
      h('label', { text: '' }), h('label', { for: 'sfUntagged', style: 'display:flex;gap:8px;align-items:center;color:var(--text)' }, untagged, 'Only items with no tags'),
      h('label', { text: 'Date' }), h('div', { style: 'display:flex;gap:8px;align-items:center' }, date(E.from, v => { E.from = v; }, 'From'), h('span', { class: 'lbl', text: 'to' }), date(E.to, v => { E.to = v; }, 'To')),
      h('label', { text: 'Contains' }), text),
    h('div', { class: 'sheet-buttons', style: 'align-items:center' }, live, h('span', { style: 'flex:1' }),
      h('button', { class: 'btn', text: 'Cancel', onclick: closeSmart }),
      h('button', { class: 'btn primary', text: E.id ? 'Save' : 'Create', onclick: save })));
  refresh();
  if (!E.id && !E.name) setTimeout(() => name.focus(), 0);
}

// ============ GPS tracks ============
// ---- auto-tagging sheet ----
const TAG_MODELS = [
  { id: 'claude-opus-5-5', name: 'Claude Opus 5.5', note: 'Most specific: landmarks, places, signs', per: 0.006 },
  { id: 'claude-haiku-5-5', name: 'Claude Haiku 5.5', note: 'Much cheaper, more generic tags', per: 0.0002 },
  { id: 'qwen3.5:4b', name: 'On this computer (Qwen 3.5)', note: 'Free and private, about a second an item, shorter tags', per: 0, local: true },
];
async function openAutoTag() {
  if (S.imp || S.smartEdit || S.trk) return;
  S.ag = { st: await api('/api/autotag'), busy: false, error: '' };
  $('#sheetShade').hidden = false;
  $('#sheet').hidden = false;
  renderAutoTag();
}
function closeAutoTag() {
  S.ag = null;
  $('#sheet').hidden = true; $('#sheet').replaceChildren();
  $('#sheetShade').hidden = true;
}
function renderAutoTag() {
  const A = S.ag;
  if (!A) return;
  const st = A.st, n = st.untagged;
  const model = TAG_MODELS.find(m => m.id === st.model) || TAG_MODELS[0];
  // small runs use the normal API (full price), big ones half-price batches
  const cost = n * model.per * (n > 25 ? 0.5 : 1);
  const L = st.local || {};
  const mins = s => s < 90 ? 'about a minute' : s < 3600 ? `about ${Math.round(s / 60)} minutes` : `about ${(s / 3600).toFixed(1)} hours`;
  const money = c => c < 0.01 ? 'under 1¢' : c < 1 ? `about ${Math.max(1, Math.round(c * 100))}¢` : `about $${c.toFixed(c < 10 ? 2 : 0)}`;
  const save = guarded(async body => { A.st = await api('/api/autotag', body); renderAutoTag(); });
  const modelSel = h('select', { class: 'popup', 'aria-label': 'Model', disabled: A.busy },
    TAG_MODELS.map(m => h('option', { value: m.id, text: m.name })));
  modelSel.value = model.id;
  modelSel.addEventListener('change', () => save({ model: modelSel.value }));
  const auto = h('input', { type: 'checkbox', id: 'agAuto', checked: st.auto, disabled: A.busy });
  auto.addEventListener('change', () => save({ auto: auto.checked }));

  let summary;
  const pull = guarded(async () => {
    A.busy = true; A.error = ''; renderAutoTag();
    try { A.st = await api('/api/autotag', { pull: true }); } catch (e) { A.error = e.message; }
    A.busy = false; renderAutoTag();
    const tick = setInterval(async () => {
      if (S.ag !== A) return clearInterval(tick);
      A.st = await api('/api/autotag');
      if (!A.st.local?.pulling) clearInterval(tick);
      renderAutoTag();
    }, 1000);
  });
  const ready = model.local ? L.model : st.has_key;
  if (model.local && !L.installed) {
    summary = h('div', { class: 'summary' }, h('div', { class: 'err', text: 'Ollama isn’t installed.' }),
      h('div', { class: 'lbl', text: 'Local tagging runs through Ollama, a free app from ollama.com. Install it, then reopen this.' }));
  } else if (model.local && !L.model) {
    const pj = S.jobs.pull;
    summary = h('div', { class: 'summary' },
      h('div', { class: 'lbl', text: L.pulling ? `Downloading the model${pj?.total ? `: ${(pj.done / 1024).toFixed(1)} of ${(pj.total / 1024).toFixed(1)} GB` : '…'}` : 'The model (about 4 GB) needs to be downloaded once.' }),
      L.pulling ? null : h('div', {}, h('button', { class: 'btn', text: 'Download Model', disabled: A.busy, onclick: pull })),
      A.error ? h('div', { class: 'err', text: A.error }) : null);
  } else if (!model.local && !st.has_key) {
    summary = h('div', { class: 'summary' }, h('div', { class: 'err', text: 'No Anthropic API key found.' }),
      h('div', { class: 'lbl', text: 'Put ANTHROPIC_API_KEY=… in a .env file next to Librarian (or set it in the environment), then reopen this.' }));
  } else {
    summary = h('div', { class: 'summary' },
      h('div', { class: 'nums' },
        h('div', {}, h('div', { class: 'num', text: n.toLocaleString() }), h('div', { class: 'lbl', text: 'not tagged yet' })),
        h('div', {}, h('div', { class: 'num', text: st.tagged.toLocaleString() }), h('div', { class: 'lbl', text: 'tagged' })),
        h('div', {}, h('div', { class: 'num', text: st.pending.toLocaleString() }), h('div', { class: 'lbl', text: 'in progress' }))),
      n ? h('div', { class: 'months', text: model.local ? `${model.note}. Nothing leaves this computer. ${n.toLocaleString()} items take ${mins(n * 1.1)}.` : `${model.note}. Estimated cost: ${money(cost)}${n > 25 ? ' with half-price batches, usually done within an hour' : ''}.` }) : null,
      A.error ? h('div', { class: 'err', text: A.error }) : null);
  }
  const running = S.jobs.autotag?.running || st.pending > 0;
  const cancel = guarded(async () => {
    A.busy = true; renderAutoTag();
    try { A.st = await api('/api/autotag', { cancel: true }); } catch (e) { A.error = e.message; }
    A.busy = false;
    renderAutoTag();
  });
  const start = guarded(async () => {
    A.busy = true; A.error = ''; renderAutoTag();
    try { A.st = await api('/api/autotag', { start: true }); } catch (e) { A.error = e.message; }
    A.busy = false;
    if (!A.error) return closeAutoTag();
    renderAutoTag();
  });
  $('#sheet').replaceChildren(
    h('div', {}, h('h2', { text: 'Auto-Tag' }),
      h('p', { text: model.local
        ? 'A small model on this computer looks at each photo, and at one frame per scene of each video, and adds tags like “street”, “food” or “night”. Tags it adds are marked with ✦: click one to keep it as your own, or × to remove it. Nothing is sent anywhere, and your files aren’t changed.'
        : 'Claude looks at each photo, and at one frame per scene of each video, and adds tags like “street”, “food” or “shanghai”. Tags it adds are marked with ✦: click one to keep it as your own, or × to remove it. Small previews, dates, cameras and locations are sent to Anthropic; your files aren’t changed.' })),
    h('div', { class: 'form' },
      h('label', { text: 'Model' }), h('div', {}, modelSel),
      h('label', {}), h('label', { class: 'check', for: 'agAuto' }, auto, h('span', { text: 'Tag new imports automatically' }))),
    summary,
    h('div', { class: 'sheet-buttons' },
      h('button', { class: 'btn', text: 'Close', onclick: closeAutoTag }),
      running ? h('button', { class: 'btn', text: 'Stop Tagging', disabled: A.busy, onclick: cancel }) : null,
      running ? null : h('button', { class: 'btn primary', text: n ? `Tag ${plural(n, 'Item')}` : 'Everything is tagged', disabled: A.busy || !n || !ready || st.pending > 0, onclick: start })));
}
async function openTracks() {
  if (S.imp || S.smartEdit) return;
  S.trk = { list: await api('/api/tracks'), busy: false, note: '' };
  $('#sheetShade').hidden = false;
  $('#sheet').hidden = false;
  renderTracks();
}
function closeTracks() {
  if (!S.trk || S.trk.busy) return;
  S.trk = null;
  $('#sheet').hidden = true; $('#sheet').replaceChildren();
  $('#sheetShade').hidden = true;
}
const fmtDay = sec => { const d = new Date(sec * 1000); return `${MONTHS[d.getMonth()].slice(0, 3)} ${d.getDate()}, ${d.getFullYear()}`; };
const fmtClock = sec => new Date(sec * 1000).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
async function addTracks(body) {
  const T = S.trk;
  T.busy = true; T.note = 'Reading tracks…'; renderTracks();
  try {
    const r = await api('/api/tracks', body);
    const errs = r.errors || [];
    T.note = (r.added || []).length
      ? `Added ${plural(r.added.length, 'track')}. ${plural(r.fromTracks, 'item')} now ${r.fromTracks === 1 ? 'has a location' : 'have locations'} from tracks.`
      : '';
    if (errs.length) T.note += (T.note ? ' ' : '') + errs.join(' ');
    T.list = await api('/api/tracks');
    await load();
  } finally { T.busy = false; renderTracks(); }
}
function renderTracks() {
  const T = S.trk;
  if (!T) return;
  const choose = guarded(async () => {
    if (NATIVE) {
      const paths = await nat({ cmd: 'pickFiles', extensions: ['gpx'], message: 'Choose GPX files recorded during your trip' });
      if (paths && paths.length) await addTracks({ paths });
    } else {
      const inp = h('input', { type: 'file', accept: '.gpx', multiple: true, hidden: true });
      inp.addEventListener('change', guarded(async () => {
        const files = await Promise.all([...inp.files].map(async f => ({ name: f.name, data: await f.text() })));
        if (files.length) await addTracks({ files });
      }));
      inp.click();
    }
  });
  const remove = t => guarded(async () => {
    T.busy = true; renderTracks();
    try { await api('/api/tracks/delete', { id: t.id }); T.list = await api('/api/tracks'); T.note = `Removed ${t.name}.`; await load(); }
    finally { T.busy = false; renderTracks(); }
  });
  const rows = T.list.length
    ? h('div', { class: 'track-list' }, T.list.map(t => h('div', { class: 'track' },
        h('span', { class: 'sp-ico', html: icon('map', 15, 1.8) }),
        h('div', { class: 'track-text' }, h('div', { class: 'track-name', text: t.name }),
          h('div', { class: 'track-sub', text: `${fmtDay(t.start)}, ${fmtClock(t.start)} – ${fmtDay(t.end) === fmtDay(t.start) ? '' : fmtDay(t.end) + ', '}${fmtClock(t.end)} · ${t.points.toLocaleString()} points` })),
        h('button', { class: 'btn small', text: 'Remove', disabled: T.busy, onclick: remove(t) }))))
    : h('div', { class: 'summary' }, h('span', { class: 'lbl', text: 'No tracks yet.' }));
  $('#sheet').replaceChildren(...[
    h('div', {}, h('h2', { text: 'GPS Tracks' }), h('p', { text: 'Record a GPX track on your phone while you shoot. Photos and videos without GPS get their location from the track at the moment they were taken. Your files aren’t changed.' })),
    rows,
    T.note ? h('div', { class: 'lbl', text: T.note }) : null,
    h('div', { class: 'sheet-buttons' }, h('button', { class: 'btn', text: 'Done', disabled: T.busy, onclick: closeTracks }),
      h('button', { class: 'btn primary', text: 'Import GPX…', disabled: T.busy, onclick: choose }))].filter(Boolean));
}

function renderFoot() {
  const foot = $('#sideFoot');
  const kids = [];
  const j = ['import', 'scan', 'thumbs'].map(k => S.jobs[k]).find(x => x && x.running);
  if (j) {
    const label = { 'Building thumbnails': 'Making thumbnails' }[j.label] || j.label;
    kids.push(h('div', { class: 'row' }, h('span', { text: label }), j.total ? h('span', { text: `${j.done.toLocaleString()} of ${j.total.toLocaleString()}` }) : null));
    kids.push(h('div', { class: 'bar' }, h('div', { style: `width:${j.total ? Math.round((j.done / j.total) * 100) : 5}%` })));
  }
  const cj = S.jobs.cull;
  if (cj && cj.running) kids.push(h('div', { class: 'row' }, h('span', { text: 'Checking shots' }), cj.total ? h('span', { text: `${cj.done.toLocaleString()} of ${cj.total.toLocaleString()}` }) : null));
  const at = S.jobs.autotag;
  if (at && at.running) kids.push(h('div', { class: 'row' }, h('span', { text: at.label || 'Tagging' }), at.total ? h('span', { text: `${at.done.toLocaleString()} of ${at.total.toLocaleString()}` }) : null));
  else if (S.tagging) kids.push(h('div', { class: 'row', title: 'Batches usually finish within an hour. You can quit Librarian meanwhile.' }, h('span', { text: `Claude is tagging ${plural(S.tagging, 'item')}` })));
  if (S.ffmpeg === false) kids.push(h('div', { class: 'warn', text: 'ffmpeg not found: no thumbnails or previews' }));
  if (S.free) kids.push(h('div', { text: `${fmtBytes(S.free)} free on this drive` }));
  foot.replaceChildren(...kids);
  foot.hidden = !kids.length;
}

// ============ toolbar ============
// Take tiles out of the grid without redrawing it, so the scroll position
// stays put. False when a full redraw is needed instead.
function removeTiles(gone) {
  if (!['all', 'recent', 'trash', 'tag', 'smart', 'folder'].includes(S.view.type)) return false;
  const left = S.order.filter(id => !gone.has(id));
  if (!left.length) return false;
  for (const id of gone) {
    const t = $(`#grid .tile[data-id="${id}"]`);
    if (!t) continue;
    const sec = t.closest('section.month');
    t.remove();
    if (!sec) continue;
    const fs = [...$$('.tile', sec)].map(x => S.byId.get(+x.dataset.id)).filter(Boolean);
    if (!fs.length) { sec.remove(); continue; }
    const photos = fs.filter(f => f.k === 'photo').length, videos = fs.length - photos;
    const meta = $('.month-head .meta', sec);
    if (meta) meta.textContent = [photos && plural(photos, 'photo'), videos && plural(videos, 'video')].filter(Boolean).join(' · ');
  }
  S.order = left;
  S.groups = S.groups.filter(k => $(`#grid section.month[data-month="${CSS.escape(k)}"]`));
  syncSel();
  renderNav(); renderToolbar(); renderInspector();
  return true;
}
function renderToolbar() {
  const list = S.order.map(id => S.byId.get(id));
  const days = list.map(f => f.d).filter(Boolean).sort();
  $('#viewTitle').textContent = viewTitle();
  const sub = S.view.type === 'tags' ? plural(userTags().length, 'tag') : S.view.type === 'device' ? (deviceOf(S.view.id) ? 'Plugged in over USB' : 'Not connected') : [fmtRange(days[0], days[days.length - 1]), plural(list.length, 'item')].filter(Boolean).join(' · ');
  $('#viewSub').textContent = S.sel.size > 1 ? `${S.sel.size.toLocaleString()} of ${sub}` : sub;
  $('#btnBack').disabled = S.hpos === 0;
  $('#btnFwd').disabled = S.hpos >= S.hist.length - 1;
  document.title = viewTitle();
  const bytes = list.reduce((n, f) => n + (f ? f.s : 0), 0);
  $('#statusText').textContent = S.view.type === 'tags' ? plural(userTags().length, 'tag') : S.view.type === 'device' ? ''
    : S.sel.size ? `${S.sel.size.toLocaleString()} of ${plural(list.length, 'item')} selected`
    : list.length ? `${plural(list.length, 'item')}, ${fmtBytes(bytes)}` : '';
}

// ============ grid ============
function gridAnchor() {
  const grid = $('#grid');
  const top = grid.getBoundingClientRect().top;
  for (const t of $$('#grid .tile')) {
    const r = t.getBoundingClientRect();
    if (r.bottom > top + 40) return { id: t.dataset.id, offset: r.top - top };
  }
  return null;
}
function renderTagOverview() {
  const grid = $('#grid');
  S.order = []; S.groups = [];
  const q = S.q;
  const tags = userTags().filter(t => !q || t.name.toLowerCase().includes(q));
  const cards = tags.map(t => {
    const cover = t.cover && S.byId.get(t.cover);
    const card = h('div', { class: 'tag-card', title: t.name },
      cover ? h('img', { src: thumbURL(cover), alt: '', loading: 'lazy', draggable: 'false' }) : h('div', { class: 'ph', style: `background:${TAG_COLORS[t.id % TAG_COLORS.length]}33` }),
      h('div', { class: 'tc-txt' }, h('span', { class: 'dot', style: `background:${TAG_COLORS[t.id % TAG_COLORS.length]}` }), h('b', { text: t.name }), h('span', { class: 'n', text: (t.n || 0).toLocaleString() })));
    card.dataset.tag = t.id;
    card.classList.toggle('sel', S.tagSel.has(t.id));
    card.addEventListener('click', e => { if (!S.tagDragged) clickTag(t.id, e, tags); });
    card.addEventListener('dblclick', () => setView({ type: 'tag', id: t.id }));
    card.addEventListener('contextmenu', e => tagMenu(e, t));
    return card;
  });
  // Auto-Tag lives here: a button, and how much is left to tag
  const note = h('span', { class: 'meta auto-note' });
  const autoBtn = h('button', { class: 'btn auto-btn', onclick: () => openAutoTag() }, h('span', { class: 'ico', html: icon('sparkles', 14, 1.8) }), h('span', { text: 'Auto-Tag…' }));
  const head = h('div', { class: 'month-head tags-head' }, h('h2', { text: 'Tags' }), h('span', { class: 'meta', text: plural(tags.length, 'tag') }), note, h('div', { class: 'spacer' }), autoBtn);
  api('/api/autotag').then(st => {
    const at = S.jobs.autotag;
    note.textContent = at?.running ? `· tagging, ${at.done.toLocaleString()} of ${at.total.toLocaleString()} done`
      : st.pending ? `· ${plural(st.pending, 'item')} with Claude`
      : st.untagged ? `· ${st.untagged.toLocaleString()} not tagged yet` : '· everything is tagged';
  }).catch(() => {});
  for (const id of [...S.tagSel]) if (!tags.some(t => t.id === id)) S.tagSel.delete(id);
  grid.replaceChildren(tags.length
    ? h('section', {}, head, h('div', { class: 'tag-grid' }, cards))
    : h('section', {}, head, h('div', { class: 'empty' }, h('h3', { text: q ? 'No Results' : 'No Tags Yet' }), q ? `No tag matches “${$('#search').value}”.` : 'Select items and press T to tag them, or click Auto-Tag to tag everything.')));
  grid.scrollTop = 0;
}
function renderGrid(keepScroll) {
  const places = S.view.type === 'places';
  $('#grid').hidden = places;
  if ($('#globe')) $('#globe').hidden = !places;
  if (places) return renderPlaces();
  if (S.view.type === 'tags') return renderTagOverview();
  if (S.view.type === 'device') return renderPhone(true);
  const grid = $('#grid');
  const anchor = keepScroll ? gridAnchor() : null;
  const list = S.files.filter(matches).sort(compare);
  S.order = list.map(f => f.id);
  const groups = new Map();
  for (const f of list) {
    const k = S.view.type === 'recent' ? recentBucket(lastUsed(f)) : S.view.type === 'similar' ? 'g' + S.similar.get(f.id)[0] : f.d ? f.d.slice(0, 7) : 'undated';
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(f);
  }
  S.groups = [...groups.keys()];
  const frag = document.createDocumentFragment();
  for (const [k, fs] of groups) {
    const photos = fs.filter(f => f.k === 'photo').length, videos = fs.length - photos;
    const meta = [photos && plural(photos, 'photo'), videos && plural(videos, 'video')].filter(Boolean).join(' · ');
    const tiles = h('div', { class: 'tiles' });
    const sim = S.view.type === 'similar';
    fs.forEach((f, i) => {
      const t = tile(f);
      if (sim && i === 0 && S.similar.get(f.id)[1] === 0) t.append(h('span', { class: 'best', text: 'Best', title: 'Most pixels, then largest file' }));
      tiles.append(t);
    });
    const ids = fs.map(f => f.id);
    const head = sim
      ? [h('h2', { text: fs[0].d ? fmtLong(fs[0]) : 'Undated' }), h('span', { class: 'meta', text: `${fs.length} similar ${fs[0].k === 'photo' ? 'photos' : 'videos'}` }),
        h('button', { class: 'sel-month', text: 'Select Extras', title: 'Select all but the best copy, then press Delete to move them to Trash (⌘-click to add to the selection)', onclick: e => selectGroup(ids.slice(1), e) })]
      : [h('h2', { text: S.view.type === 'recent' ? k : monthTitle(k) }), h('span', { class: 'meta', text: meta }),
        h('button', { class: 'sel-month', text: 'Select', title: 'Select everything in this month (⌘-click to add to the selection)', onclick: e => selectGroup(ids, e) })];
    frag.append(h('section', { class: 'month' + (sim ? ' sim' : ''), 'data-month': k }, h('div', { class: 'month-head' }, ...head), tiles));
  }
  grid.replaceChildren();
  if (S.view.type === 'trash' && list.length) {
    grid.append(h('div', { class: 'trash-bar' },
      h('span', { text: NATIVE || S.config.platform === 'darwin' ? 'Emptying Trash moves these files to the Trash in Finder.' : 'Emptying Trash deletes these files from the drive.' }),
      h('button', { class: 'btn', text: 'Empty Trash…', onclick: emptyTrash })));
  }
  if (!list.length) {
    grid.append(S.files.length
      ? h('div', { class: 'empty' }, h('h3', { text: S.q ? 'No Results' : S.view.type === 'trash' ? 'Trash Is Empty' : S.view.type === 'recent' ? 'No Recent Items' : S.view.type === 'similar' ? 'No Near-Duplicates' : 'Nothing Here' }), S.q ? `Nothing matches “${$('#search').value}”.` : S.view.type === 'trash' ? 'Items you move to Trash show here until you empty it.' : S.view.type === 'recent' ? 'Photos and videos you open, tag or caption show here, newest first. Imports don’t count.' : S.view.type === 'similar' ? 'Photos and videos that look almost the same (bursts, edits, copies) show here in groups.' : 'There are no items in this view.')
      : h('div', { class: 'empty' }, h('h3', { text: 'Your Library Is Empty' }), 'Click + at the top of the sidebar to import photos and videos.'));
  }
  grid.append(frag);
  grid.scrollTop = 0;
  const target = anchor && $(`#grid .tile[data-id="${anchor.id}"]`);
  if (target) grid.scrollTop = target.getBoundingClientRect().top - grid.getBoundingClientRect().top - anchor.offset;
}
// ============ Places: a globe of everything with a location ============
const G = { map: null, lib: null, loading: null, markers: new Map(), fitted: false };
const locOf = f => (f.md.lat != null ? [f.md.lon, f.md.lat] : [f.md.alon, f.md.alat]);
async function renderPlaces() {
  const list = S.files.filter(matches).sort(compare);
  S.order = list.map(f => f.id);
  S.groups = [];
  let el = $('#globe');
  if (!el) {
    el = h('div', { id: 'globe' }, h('div', { class: 'globe-map' }), h('div', { class: 'globe-empty', hidden: true }));
    $('#gridWrap').append(el);
  }
  el.hidden = false;
  const empty = el.querySelector('.globe-empty');
  empty.hidden = list.length > 0;
  empty.replaceChildren(h('h3', { text: S.q || S.tokens.length ? 'No Results' : 'No Places Yet' }),
    S.q || S.tokens.length ? 'Nothing with a location matches your search.' : 'Photos and videos with GPS, or a location from a GPS track, show up here.');
  const data = { type: 'FeatureCollection', features: list.map(f => ({ type: 'Feature', geometry: { type: 'Point', coordinates: locOf(f) }, properties: { id: f.id } })) };
  await globeReady(el.querySelector('.globe-map'));
  if (S.view.type !== 'places') return;
  G.map.resize();
  G.map.getSource('photos').setData(data);
  G.list = list;
  if (G.focus) { G.fitted = true; G.map.jumpTo({ center: G.focus, zoom: 15 }); G.focus = null; }
  else if (!G.fitted && list.length) { G.fitted = true; globeHome(false); }
}
// A calm map for Places: dark land, soft water, faint borders, big roads only when
// zoomed in, and just country and city names. Vector tiles from OpenFreeMap (free, no key).
function placesStyle() {
  const label = (id, filter, size, color, extra = {}) => ({
    id, type: 'symbol', source: 'omt', 'source-layer': 'place', filter, ...extra,
    layout: { 'text-field': ['case', ['==', ['get', 'iso_a2'], 'IL'], 'Palestine', ['coalesce', ['get', 'name:en'], ['get', 'name']]], 'text-font': ['Noto Sans Regular'], 'text-size': size, 'text-letter-spacing': 0.04, 'text-max-width': 8, ...(extra.layout || {}) },
    paint: { 'text-color': color, 'text-halo-color': 'rgba(10,11,13,0.85)', 'text-halo-width': 1.2 },
  });
  return {
    version: 8, projection: { type: 'globe' },
    glyphs: 'https://tiles.openfreemap.org/fonts/{fontstack}/{range}.pbf',
    sky: { 'sky-color': '#0b0c10', 'horizon-color': '#1d2433', 'atmosphere-blend': ['interpolate', ['linear'], ['zoom'], 0, 1, 5, 1, 7, 0] },
    sources: { omt: { type: 'vector', url: 'https://tiles.openfreemap.org/planet' } },
    layers: [
      { id: 'land', type: 'background', paint: { 'background-color': '#202125' } },
      { id: 'green', type: 'fill', source: 'omt', 'source-layer': 'landcover', filter: ['in', ['get', 'class'], ['literal', ['wood', 'grass', 'farmland']]], paint: { 'fill-color': '#22262a', 'fill-opacity': 0.8 } },
      { id: 'ice', type: 'fill', source: 'omt', 'source-layer': 'landcover', filter: ['==', ['get', 'class'], 'ice'], paint: { 'fill-color': '#2b2d33' } },
      { id: 'park', type: 'fill', source: 'omt', 'source-layer': 'park', minzoom: 9, paint: { 'fill-color': '#232a27', 'fill-opacity': 0.7 } },
      { id: 'water', type: 'fill', source: 'omt', 'source-layer': 'water', paint: { 'fill-color': '#12161d' } },
      { id: 'borders', type: 'line', source: 'omt', 'source-layer': 'boundary', filter: ['all', ['==', ['get', 'admin_level'], 2], ['!=', ['get', 'maritime'], 1],
        // no lines inside Palestine (the Green Line, Gaza) and no Israeli claim lines
        ['!', ['all', ['any', ['==', ['get', 'adm0_l'], 'ISR'], ['==', ['get', 'adm0_r'], 'ISR']], ['any', ['!', ['has', 'adm0_l']], ['!', ['has', 'adm0_r']]]]],
        ['!=', ['get', 'claimed_by'], 'IL']], paint: { 'line-color': '#4a4d55', 'line-width': ['interpolate', ['linear'], ['zoom'], 1, 0.5, 6, 1.1], 'line-opacity': 0.7 } },
      { id: 'roads', type: 'line', source: 'omt', 'source-layer': 'transportation', minzoom: 7, filter: ['in', ['get', 'class'], ['literal', ['motorway', 'trunk', 'primary']]],
        paint: { 'line-color': '#34363c', 'line-width': ['interpolate', ['exponential', 1.5], ['zoom'], 7, 0.4, 12, 1.6, 16, 5] } },
      { id: 'streets', type: 'line', source: 'omt', 'source-layer': 'transportation', minzoom: 13, filter: ['in', ['get', 'class'], ['literal', ['secondary', 'tertiary', 'minor']]],
        paint: { 'line-color': '#2c2e33', 'line-width': ['interpolate', ['exponential', 1.5], ['zoom'], 13, 0.5, 17, 4] } },
      { id: 'runways', type: 'line', source: 'omt', 'source-layer': 'aeroway', minzoom: 10, filter: ['in', ['get', 'class'], ['literal', ['runway', 'taxiway']]],
        paint: { 'line-color': '#303238', 'line-width': ['interpolate', ['exponential', 1.5], ['zoom'], 10, 1, 15, 12] } },
      label('countries', ['all', ['==', ['get', 'class'], 'country'], ['!=', ['get', 'iso_a2'], 'PS']], ['interpolate', ['linear'], ['zoom'], 1, 10, 5, 14], '#8b8e96', { maxzoom: 7, layout: { 'text-transform': 'uppercase', 'text-letter-spacing': 0.18 } }),
      label('cities', ['==', ['get', 'class'], 'city'], ['interpolate', ['linear'], ['zoom'], 3, 11, 10, 15], '#c9cbd1', { minzoom: 3 }),
      label('towns', ['in', ['get', 'class'], ['literal', ['town', 'suburb']]], 12, '#9a9da5', { minzoom: 10 }),
    ],
  };
}
// Fly out to show everything currently in Places (the Home button, and the first view).
function globeHome(animate = true) {
  const list = G.list || [];
  if (!G.map) return;
  if (!list.length) return G.map.flyTo({ center: [0, 20], zoom: 1.4, duration: animate ? 1200 : 0 });
  const b = list.map(locOf).reduce((b, [x, y]) => [Math.min(b[0], x), Math.min(b[1], y), Math.max(b[2], x), Math.max(b[3], y)], [180, 90, -180, -90]);
  G.map.fitBounds([[b[0], b[1]], [b[2], b[3]]], { padding: 80, maxZoom: 11, duration: animate ? 1400 : 0 });
}
const HOME_SVG = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V20a1 1 0 0 0 1 1h4v-6h4v6h4a1 1 0 0 0 1-1V9.5"/></svg>';
function globeReady(container) {
  if (G.map) return Promise.resolve();
  if (G.loading) return G.loading;
  G.loading = (async () => {
    const ml = await mapLib();
    const map = new ml.Map({
      container, attributionControl: false, renderWorldCopies: false, maxPitch: 0, dragRotate: false,
      center: [0, 20], zoom: 1.4,
      style: placesStyle(),
    });
    map.addControl(new ml.AttributionControl({ compact: true, customAttribution: '© OpenStreetMap contributors · OpenFreeMap' }), 'bottom-left');
    map.addControl({
      onAdd() {
        const btn = h('button', { type: 'button', class: 'globe-home', title: 'Show all places (H)', 'aria-label': 'Show all places', html: HOME_SVG, onclick: () => globeHome() });
        return (this.el = h('div', { class: 'maplibregl-ctrl maplibregl-ctrl-group' }, btn));
      },
      onRemove() { this.el.remove(); },
    }, 'bottom-right');
    map.addControl(new ml.NavigationControl({ showCompass: false }), 'bottom-right');
    await new Promise(r => map.once('load', r));
    map.addSource('photos', { type: 'geojson', data: { type: 'FeatureCollection', features: [] }, cluster: true, clusterRadius: 56, clusterMaxZoom: 17, clusterProperties: { cover: ['max', ['get', 'id']] } });
    // invisible layer so the clustered features get computed and can be queried
    map.addLayer({ id: 'photos-hit', type: 'circle', source: 'photos', paint: { 'circle-radius': 1, 'circle-opacity': 0 } });
    map.on('render', () => { if (map.isSourceLoaded('photos')) syncMarkers(); });
    new ResizeObserver(() => map.resize()).observe(container);
    G.map = map;
  })();
  return G.loading;
}
function syncMarkers() {
  const map = G.map, ml = G.lib, seen = new Set();
  for (const ft of map.querySourceFeatures('photos')) {
    const p = ft.properties;
    const key = p.cluster ? `c${p.cluster_id}` : `p${p.id}`;
    if (seen.has(key)) continue;
    seen.add(key);
    if (G.markers.has(key)) continue;
    const f = S.byId.get(p.cluster ? p.cover : p.id);
    if (!f) continue;
    const el = h('div', { class: 'pm' + (p.cluster ? ' cluster' : ''), title: p.cluster ? `${p.point_count.toLocaleString()} items` : f.n },
      h('img', { src: thumbURL(f), alt: '', draggable: 'false' }),
      p.cluster ? h('span', { class: 'n', text: p.point_count_abbreviated }) : f.k === 'video' ? h('span', { class: 'n v', html: icon('film', 10, 2.2) }) : null);
    el.addEventListener('click', guarded(async e => {
      e.stopPropagation();
      if (!p.cluster) return openViewer(p.id);
      const src = map.getSource('photos');
      const z = await src.getClusterExpansionZoom(p.cluster_id);
      if (z <= 18 && z > map.getZoom() + 0.2) return map.easeTo({ center: ft.geometry.coordinates, zoom: z, duration: 600 });
      const leaves = await src.getClusterLeaves(p.cluster_id, Infinity, 0); // same spot: open them
      const ids = new Set(leaves.map(l => l.properties.id));
      openViewer(S.order.find(id => ids.has(id)) ?? p.cover);
    }));
    G.markers.set(key, new ml.Marker({ element: el, opacityWhenCovered: '0' }).setLngLat(ft.geometry.coordinates).addTo(map));
  }
  for (const [key, m] of G.markers) if (!seen.has(key)) { m.remove(); G.markers.delete(key); }
}

function tile(f) {
  const el = h('div', { class: 'tile' + (S.sel.has(f.id) ? ' sel' : ''), 'data-id': f.id, 'data-ext': ext(f.n).toUpperCase(), title: f.n });
  const img = h('img', { loading: 'lazy', decoding: 'async', alt: '', draggable: 'false' });
  img.onerror = () => { el.classList.add('broken'); img.remove(); };
  img.src = thumbURL(f);
  turnImg(img, f, 'cover');
  el.append(img);
  if (f.k === 'video') el.append(h('span', { class: 'dur', text: fmtDur(f.du) }));
  if (f.lv) {
    el.append(h('span', { class: 'live-badge', html: icon('live', 15, 1.8), title: 'Live Photo' }));
    el.addEventListener('mouseenter', () => liveHover(el, f, true));
    el.addEventListener('mouseleave', () => liveHover(el, f, false));
  }
  return el;
}
// ============ rotation ============
// Some files say they're the wrong way up (a phone pointed at the ground when
// recording started). Turning one is remembered in the library and applied
// wherever it's shown; the file itself isn't changed.
function turnImg(img, f, fit) {
  const t = f.ro || 0;
  if (!t) { img.style.transform = ''; return; }
  const go = () => {
    let sc = 1;
    const bw = img.clientWidth, bh = img.clientHeight;
    if (t % 180 && bw && bh) {
      if (fit === 'cover') sc = Math.max(bw / bh, bh / bw);
      else { const r = Math.min(bw / img.naturalWidth, bh / img.naturalHeight), dw = img.naturalWidth * r, dh = img.naturalHeight * r; sc = Math.min(1, bw / dh, bh / dw); }
    }
    img.style.transform = `rotate(${t}deg)${sc !== 1 ? ` scale(${sc.toFixed(3)})` : ''}`;
  };
  if (img.complete && img.naturalWidth) go(); else img.addEventListener('load', go, { once: true });
}
// in the viewer: the picture (or video) turned to fit the space it's in
function turnMedia(el, f) {
  const t = f.ro || 0;
  el.style.transform = t ? `rotate(${t}deg)` : '';
  el.classList.toggle('sideways', t % 180 !== 0);
}
async function turnItems(ids, deg, undoing) {
  if (!ids.length) return;
  await api('/api/files/update', { ids, turn: deg });
  if (!undoing) pushUndo('Rotate', () => turnItems(ids, -deg, true));
  for (const id of ids) {
    const f = S.byId.get(id);
    if (!f) continue;
    f.ro = (((f.ro || 0) + deg) % 360 + 360) % 360;
    const c = f.lv && S.clips.get(f.lv);
    if (c) c.ro = f.ro;
    document.querySelectorAll(`.tile[data-id="${id}"] > img`).forEach(img => turnImg(img, f, 'cover'));
  }
  if (S.lb !== null && ids.includes(S.lb)) {
    const f = S.byId.get(S.lb), box = $('#viewer .v-media');
    if (VP?.native && VP.f.id === f.id) VP.relayout();
    else {
      const el = box && (box.querySelector('.vp video') || box.querySelector(':scope > img'));
      if (el) { turnMedia(el, f); box.querySelector('.vp')?.classList.toggle('sideways', (f.ro || 0) % 180 !== 0); }
    }
    renderViewer(false);
  }
  renderInspector();
}

// ============ Live Photos ============
// The clip plays where the browser can (Mac app: always); elsewhere it streams
// converted, like any other video.
function liveSrc(f) {
  const c = S.clips.get(f.lv);
  if (!c) return '';
  return canPlayNative(c) ? `/media/${c.id}` : `/stream/${c.id}`;
}
// Resting the pointer on a Live Photo plays its motion once, silently.
function liveHover(el, f, on) {
  clearTimeout(el._lt);
  if (!on) { el.querySelector('video.live')?.remove(); el.classList.remove('playing'); return; }
  el._lt = setTimeout(() => {
    if (el.querySelector('video.live')) return;
    const v = h('video', { class: 'live', muted: true, playsinline: true, preload: 'auto' });
    v.muted = true;
    v.onplaying = () => el.classList.add('playing');
    v.onended = v.onerror = () => { el.classList.remove('playing'); v.remove(); };
    v.src = liveSrc(f);
    el.append(v);
    v.play().catch(() => v.remove());
  }, 250);
}
// In the viewer: a LIVE button; pointing at it (or pressing it) plays the
// motion with sound over the still, then it settles back.
function liveButton(f, box) {
  let v = null;
  const stop = () => { if (v) { v.remove(); v = null; } btn.classList.remove('on'); };
  const play = () => {
    if (v) return;
    const img = box.querySelector('img');
    v = h('video', { class: 'live', playsinline: true, preload: 'auto' });
    if (img) v.style.cssText = `left:${img.offsetLeft}px;top:${img.offsetTop}px;width:${img.offsetWidth}px;height:${img.offsetHeight}px;transform:${img.style.transform || 'none'}`;
    v.onended = v.onerror = stop;
    v.src = liveSrc(f);
    box.append(v);
    btn.classList.add('on');
    v.play().catch(() => { v.muted = true; v.play().catch(stop); });
  };
  const btn = h('button', { class: 'live-btn', title: 'Play Live Photo (L)', onclick: e => { e.stopPropagation(); stop(); play(); } },
    h('span', { html: icon('live', 15, 1.8) }), h('span', { text: 'LIVE' }));
  btn.addEventListener('mouseenter', play);
  box._live = () => { stop(); play(); };
  // sits on the picture's corner, wherever the picture ends up
  const img = box.querySelector('img');
  const place = () => { btn.style.left = `${img.offsetLeft + 10}px`; btn.style.top = `${img.offsetTop + 10}px`; };
  if (img) { new ResizeObserver(place).observe(img); img.addEventListener('load', place); }
  return btn;
}

// ============ search with filters (type tag:, type:, in:, before:, after:) ============
const FILTERS = [
  { k: 'tag', icon: 'tag', title: 'Has a tag', hint: 'name' },
  { k: 'type', icon: 'film', title: 'Photos or videos', hint: 'photo or video' },
  { k: 'in', icon: 'calendar', title: 'Taken in a month or year', hint: 'july 2026, 2025' },
  { k: 'before', icon: 'clock', title: 'Taken before', hint: 'month or year' },
  { k: 'after', icon: 'clock', title: 'Taken after', hint: 'month or year' },
  { k: 'camera', icon: 'image', title: 'Camera', hint: 'iphone, sony, dji…', kind: 'Camera' },
  { k: 'lens', icon: 'image', title: 'Lens', hint: 'lens name', kind: 'Lens' },
  { k: 'fps', icon: 'film', title: 'Frame rate', hint: '24, 30, 60…', kind: 'Frame rate' },
  { k: 'res', icon: 'film', title: 'Video resolution', hint: '4k, 1080p', kind: 'Resolution' },
  { k: 'has', icon: 'map', title: 'Has or is missing', hint: 'location, caption, no tags, screenshot', kind: 'Has' },
];
const SP = { open: false, items: [], hi: -1 };
const periodLabel = v => (v.length === 4 ? v : `${MONTHS[+v.slice(5, 7) - 1]} ${v.slice(0, 4)}`);
function tokenLabel(t) {
  if (t.k === 'tag') return S.tags.get(t.v)?.name || '?';
  if (t.k === 'type') return t.v === 'photo' ? 'Photos' : 'Videos';
  if (t.k === 'fps') return `${t.v} fps`;
  if (t.k === 'has') return HAS.find(x => x[0] === t.v)?.[1] || t.v;
  if (['camera', 'lens', 'res'].includes(t.k)) return t.v;
  return periodLabel(t.v);
}
function periods() {
  const months = new Map(), years = new Map();
  for (const f of S.files) {
    if (f.x || !f.d) continue;
    const m = f.d.slice(0, 7), y = f.d.slice(0, 4);
    months.set(m, (months.get(m) || 0) + 1);
    years.set(y, (years.get(y) || 0) + 1);
  }
  const out = [];
  for (const y of [...years.keys()].sort().reverse()) {
    out.push({ v: y, n: years.get(y) });
    for (const m of [...months.keys()].filter(m => m.startsWith(y)).sort().reverse()) out.push({ v: m, n: months.get(m) });
  }
  return out;
}
function valuesFor(k, q) {
  q = q.trim().toLowerCase();
  const has = (...xs) => !q || xs.some(x => String(x).toLowerCase().includes(q));
  if (k === 'tag') return allTags().filter(t => has(t.name)).sort((a, b) => (b.user - a.user) || (b.n || 0) - (a.n || 0)).map(t => ({ tok: { k, v: t.id }, label: t.user ? t.name : `✦ ${t.name}`, name: t.name, meta: (t.n || 0).toLocaleString(), dot: TAG_COLORS[t.id % TAG_COLORS.length] }));
  if (['camera', 'lens', 'fps', 'res'].includes(k)) {
    const of = { camera: cameraOf, lens: lensOf, fps: fpsOf, res: resOf }[k];
    const counts = new Map();
    for (const f of S.files) { if (f.x) continue; const v = of(f); if (v) counts.set(v, (counts.get(v) || 0) + 1); }
    if (k === 'camera') { // names shared by several cameras get an entry too: "Sony", "Apple iPhone"
      const groups = new Map();
      for (const [v, n] of counts) {
        const w = v.split(' ');
        for (let i = 1; i < w.length; i++) {
          const g = w.slice(0, i).join(' '), e = groups.get(g) || { models: [], n: 0 };
          e.models.push(v); e.n += n; groups.set(g, e);
        }
      }
      for (const [g, e] of groups) {
        if (e.models.length < 2 || counts.has(g)) continue;
        const longer = [...groups].some(([g2, e2]) => g2.startsWith(g + ' ') && e2.models.length === e.models.length);
        if (!longer) counts.set(g, e.n);
      }
    }
    return [...counts].map(([v, n]) => ({ tok: { k, v: String(v) }, label: k === 'fps' ? `${v} fps` : String(v), meta: n.toLocaleString(), n }))
      .filter(i => !q || norm(i.label).includes(norm(q)) || i.label.toLowerCase().includes(q))
      .sort((a, b) => (k === 'fps' ? +a.tok.v - +b.tok.v : b.n - a.n));
  }
  if (k === 'has') return HAS.filter(([v, l]) => has(v, l)).map(([v, l, fn]) => ({ tok: { k, v }, label: l, meta: S.files.filter(f => !f.x && fn(f)).length.toLocaleString() }));
  if (k === 'type') return [['photo', 'Photos'], ['video', 'Videos']].filter(([v, l]) => has(v, l)).map(([v, l]) => ({ tok: { k, v }, label: l, meta: S.files.filter(f => !f.x && f.k === v).length.toLocaleString() }));
  const words = q.split(/\s+/).filter(Boolean);
  return periods().filter(p => { const l = `${periodLabel(p.v)} ${p.v}`.toLowerCase(); return words.every(w => l.includes(w)); })
    .map(p => ({ tok: { k, v: p.v }, label: periodLabel(p.v), meta: p.n.toLocaleString(), sub: p.v.length === 7 }));
}
const norm = x => String(x).toLowerCase().replace(/[\s\-_.]+/g, '');
// 3: the text is the value, 2: a word of the value starts with it, 1: it appears in the value
function matchScore(label, q) {
  const l = norm(label), n = norm(q);
  if (l === n) return 3;
  if (l.startsWith(n) || String(label).toLowerCase().split(/[\s\-]+/).some(w => w.startsWith(q))) return 2;
  return l.includes(n) ? 1 : 0;
}
function suggestions() {
  const val = $('#search').value;
  const m = /^\s*(\w+):(.*)$/.exec(val);
  const f = m && FILTERS.find(x => x.k === m[1].toLowerCase());
  if (f) return { head: f.title, items: valuesFor(f.k, m[2]).slice(0, 40), hi: 0 };
  const q = val.trim().toLowerCase();
  if (!q) return { head: 'Filters', items: FILTERS.map(x => ({ filter: x })), hi: -1 };
  // Plain text: find filter values it looks like ("iphone" → camera, "60fps" → frame rate,
  // "4k" → resolution) and put the best first, so Enter turns the text into that filter.
  const values = [];
  if (q.length >= 2) {
    for (const k of ['camera', 'fps', 'res', 'lens', 'has', 'type']) {
      const kind = FILTERS.find(x => x.k === k).kind || (k === 'type' ? 'Type' : k);
      for (const i of valuesFor(k, q)) values.push({ ...i, kind, score: matchScore(i.label, q) + (k === 'lens' ? -1 : 0) });
    }
    for (const i of valuesFor('tag', q)) values.push({ ...i, kind: 'Tag', score: matchScore(i.name, q) });
    if (q.length > 2) for (const i of valuesFor('in', q).slice(0, 3)) values.push({ ...i, kind: 'Taken in', score: matchScore(i.label, q) - 1 });
  }
  values.sort((a, b) => b.score - a.score || (b.n || 0) - (a.n || 0));
  const items = [...FILTERS.filter(x => x.k.startsWith(q)).map(x => ({ filter: x })), ...values.slice(0, 8)];
  // highlight the top value when the text clearly names it, so Enter picks it
  const top = items.findIndex(i => !i.filter);
  const strong = top >= 0 && items[top].score >= 2;
  return { head: items.length ? 'Suggestions' : '', items, hi: strong ? top : -1 };
}
function renderSearchPop() {
  let pop = $('#searchPop');
  const sg = suggestions();
  SP.items = sg.items;
  if (SP.hi >= SP.items.length || SP.hi < sg.hi) SP.hi = sg.hi;
  if (!SP.open || !sg.items.length) { pop?.remove(); $('#search').setAttribute('aria-expanded', 'false'); return; }
  if (!pop) { pop = h('div', { id: 'searchPop', role: 'listbox' }); document.body.append(pop); }
  $('#search').setAttribute('aria-expanded', 'true');
  const rows = sg.items.map((it, i) => {
    let row;
    if (it.filter) {
      row = h('div', { class: 'sp-row filter' }, h('span', { class: 'sp-ico', html: icon(it.filter.icon, 18, 1.8) }),
        h('div', {}, h('div', { class: 'sp-title', text: it.filter.title }), h('div', { class: 'sp-hint' }, h('b', { text: `${it.filter.k}: ` }), it.filter.hint)));
    } else {
      row = h('div', { class: 'sp-row value' + (it.sub ? ' sub' : '') },
        it.dot ? h('span', { class: 'dot', style: `background:${it.dot}` }) : null,
        it.kind ? h('span', { class: 'sp-kind', text: it.kind }) : null,
        h('span', { class: 'sp-label', text: it.label }), it.meta ? h('span', { class: 'sp-meta', text: it.meta }) : null);
    }
    row.setAttribute('role', 'option');
    if (i === SP.hi) row.classList.add('on');
    row.addEventListener('mousedown', e => { e.preventDefault(); pickSuggestion(i); });
    row.addEventListener('mousemove', () => { if (SP.hi !== i) { SP.hi = i; $$('#searchPop .sp-row').forEach((r, j) => r.classList.toggle('on', j === i)); } });
    return row;
  });
  pop.replaceChildren(...(sg.head ? [h('div', { class: 'sp-head', text: sg.head })] : []), ...rows);
  const r = $('#searchBox').getBoundingClientRect();
  const w = Math.max(r.width, 340);
  pop.style.width = `${w}px`;
  pop.style.left = `${Math.min(r.left, innerWidth - w - 8)}px`;
  pop.style.top = `${r.bottom + 6}px`;
  pop.querySelector('.on')?.scrollIntoView({ block: 'nearest' });
}
function pickSuggestion(i) {
  const it = SP.items[i];
  if (!it) return;
  const input = $('#search');
  if (it.filter) { input.value = `${it.filter.k}:`; SP.hi = 0; }
  else {
    addToken(it.tok);
    input.value = '';
    SP.hi = -1;
  }
  input.focus();
  applySearch();
}
function addToken(tok) {
  // one type/in/before/after at a time; tags stack
  const stacks = tok.k === 'tag' || tok.k === 'has'; // tags and has: stack; the rest replace each other
  S.tokens = S.tokens.filter(t => (stacks ? !(t.k === tok.k && t.v === tok.v) : t.k !== tok.k));
  S.tokens.push(tok);
  renderChips();
}
function removeToken(i) {
  S.tokens.splice(i, 1);
  renderChips();
  applySearch();
}
function renderChips() {
  $('#chips').replaceChildren(...S.tokens.map((t, i) => h('span', { class: 'tok', title: `${t.k}: ${tokenLabel(t)}` },
    h('span', { class: 'k', text: `${t.k}:` }), h('span', { class: 'v', text: tokenLabel(t) }),
    h('button', { 'aria-label': `Remove ${t.k} filter`, html: icon('x', 11, 2.4), onmousedown: e => { e.preventDefault(); removeToken(i); } }))));
  $('#search').placeholder = S.tokens.length ? '' : 'Search';
  $('#searchClear').hidden = !S.tokens.length && !$('#search').value;
}
let searchTimer = 0;
function applySearch() {
  const val = $('#search').value;
  const filterTyping = /^\s*\w+:/.test(val) && FILTERS.some(f => val.trim().toLowerCase().startsWith(f.k + ':'));
  S.q = filterTyping ? '' : val.trim().toLowerCase();
  $('#searchClear').hidden = !S.tokens.length && !val;
  renderSearchPop();
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => { renderGrid(false); renderToolbar(); renderInspector(); }, 100);
}
function clearSearch() {
  S.tokens = []; $('#search').value = '';
  renderChips(); applySearch();
}
function wireSearch() {
  const input = $('#search');
  $('#searchClear').innerHTML = icon('x', 12, 2.4);
  $('#searchClear').addEventListener('mousedown', e => { e.preventDefault(); clearSearch(); input.focus(); });
  $('#searchBox').addEventListener('mousedown', e => { if (e.target === e.currentTarget || e.target.closest('#searchIcon')) { e.preventDefault(); input.focus(); } });
  input.addEventListener('focus', () => { SP.open = true; renderSearchPop(); });
  input.addEventListener('blur', () => { SP.open = false; renderSearchPop(); });
  input.addEventListener('input', () => { SP.open = true; applySearch(); });
  input.addEventListener('keydown', e => {
    const n = SP.items.length;
    if (e.key === 'ArrowDown' && SP.open && n) { e.preventDefault(); SP.hi = (SP.hi + 1) % n; renderSearchPop(); }
    else if (e.key === 'ArrowUp' && SP.open && n) { e.preventDefault(); SP.hi = (SP.hi - 1 + n) % n; renderSearchPop(); }
    else if ((e.key === 'Enter' || e.key === 'Tab') && SP.open && SP.hi >= 0) { e.preventDefault(); pickSuggestion(SP.hi); }
    else if (e.key === 'Enter') { SP.open = false; renderSearchPop(); $('#grid').focus(); }
    else if (e.key === 'Backspace' && !input.value && S.tokens.length) { e.preventDefault(); removeToken(S.tokens.length - 1); }
    else if (e.key === 'Escape') {
      e.preventDefault(); e.stopPropagation();
      if (SP.open && SP.items.length) { SP.open = false; renderSearchPop(); }
      else if (input.value || S.tokens.length) clearSearch();
      else input.blur();
    }
  });
  addEventListener('resize', () => { if (SP.open) renderSearchPop(); });
}

// ============ selection ============
function syncSel() {
  for (const t of $$('#grid .tile')) t.classList.toggle('sel', S.sel.has(+t.dataset.id));
  for (const sec of $$('#grid section.month')) {
    const b = sec.querySelector('.sel-month');
    if (!b) continue;
    const sim = sec.classList.contains('sim');
    const ts = [...sec.querySelectorAll('.tile')].slice(sim ? 1 : 0);
    const all = ts.length > 0 && ts.every(t => S.sel.has(+t.dataset.id));
    b.textContent = all ? 'Deselect' : sim ? 'Select Extras' : 'Select';
    b.classList.toggle('on', all);
  }
  renderToolbar();
}
// The month header's Select button: select the month, or add it with ⌘/Shift; Deselect when all are in.
function selectGroup(ids, e) {
  const shown = new Set(S.order);
  ids = ids.filter(id => shown.has(id)); // some may have left since (Trash)
  const all = ids.every(id => S.sel.has(id));
  if (all) { for (const id of ids) S.sel.delete(id); syncSel(); renderInspector(); return; }
  if (e.metaKey || e.ctrlKey || e.shiftKey) { for (const id of ids) S.sel.add(id); S.anchor = ids[0]; syncSel(); renderInspector(); return; }
  select(ids, ids[0]);
}
function select(ids, anchor) {
  S.sel = new Set(ids);
  if (anchor !== undefined) S.anchor = anchor;
  syncSel(); renderInspector();
}
function clickSelect(id, e) {
  if (e.shiftKey && S.anchor !== null) {
    const a = S.order.indexOf(S.anchor), b = S.order.indexOf(id);
    if (a >= 0 && b >= 0) {
      if (!(e.metaKey || e.ctrlKey)) S.sel.clear();
      for (let i = Math.min(a, b); i <= Math.max(a, b); i++) S.sel.add(S.order[i]);
    }
  } else if (e.metaKey || e.ctrlKey) {
    if (S.sel.has(id)) S.sel.delete(id); else S.sel.add(id);
    S.anchor = id;
  } else {
    S.sel = new Set([id]);
    S.anchor = id;
  }
  syncSel(); renderInspector();
}
function moveSel(key, extend) {
  if (!S.order.length) return;
  let i = S.anchor === null ? -1 : S.order.indexOf(S.anchor);
  const at = S.anchor !== null && $(`#grid .tile[data-id="${S.anchor}"]`);
  const tiles = (at && at.parentElement) || $('#grid .tiles');
  const first = tiles && tiles.firstElementChild;
  const cols = first ? Math.max(1, Math.round((tiles.clientWidth + 3) / (first.offsetWidth + 3))) : 1;
  const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -cols, ArrowDown: cols }[key];
  i = i < 0 ? 0 : Math.max(0, Math.min(S.order.length - 1, i + step));
  const id = S.order[i];
  if (extend) S.sel.add(id); else S.sel = new Set([id]);
  S.anchor = id;
  syncSel(); renderInspector();
  $(`#grid .tile[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' });
}
const selectedFiles = () => [...S.sel].map(id => S.byId.get(id)).filter(Boolean);

// ============ edits ============
const addTags = guarded(async (ids, names) => {
  if (!names.length) return;
  await api('/api/tags/apply', { ids, add: names });
  await load();
});
const removeTag = guarded(async (ids, tid) => {
  await api('/api/tags/apply', { ids, remove: [tid] });
  await load();
});
const reveal = guarded(async id => { await api('/api/reveal', { id }); });
// ============ context menu on items ============
const itemMenu = guarded(async (e, id) => {
  e.preventDefault();
  if (!S.sel.has(id)) select([id], id);
  const files = selectedFiles();
  const ids = files.map(f => f.id);
  const many = files.length > 1;
  if (S.view.type === 'trash') {
    const c = await popupMenu([{ id: 'back', label: 'Put Back' }, { sep: true }, { id: 'empty', label: 'Empty Trash…' }], e.clientX, e.clientY);
    if (c === 'back') setTrash(ids, false);
    if (c === 'empty') emptyTrash();
    return;
  }
  const choice = await popupMenu([
    { id: 'open', label: 'Open', key: ' ', disabled: many },
    { id: 'reveal', label: NATIVE || S.config.platform === 'darwin' ? 'Show in Finder' : 'Show in Folder' },
    { sep: true },
    { id: 'tags', label: 'Add Tags…', key: 't' },
    { id: 'retag', label: files.some(f => f.at?.length) ? 'Re-Tag Automatically' : 'Tag Automatically' },
    { id: 'cull', label: 'Find Best Shots', disabled: files.filter(f => f.k === 'photo').length < 2 },
    { sep: true },
    { id: 'copy', label: many ? 'Copy Paths' : 'Copy Path', key: 'c', mods: 'cmd+alt' },
    { sep: true },
    { id: 'rotr', label: 'Rotate Right', key: 'r' },
    { id: 'rotl', label: 'Rotate Left', key: 'r', mods: 'shift' },
    { sep: true },
    { id: 'trash', label: 'Move to Trash', key: '⌫', mods: 'cmd' },
  ], e.clientX, e.clientY);
  if (!choice) return;
  if (choice === 'open') openViewer(id);
  else if (choice === 'reveal') reveal(ids[0]);
  else if (choice === 'tags') focusTagInput();
  else if (choice === 'cull') {
    await api('/api/cull', { ids: files.filter(f => f.k === 'photo').map(f => f.id) });
    toast(`Checking ${plural(files.filter(f => f.k === 'photo').length, 'photo')}…`);
  } else if (choice === 'retag') {
    await api('/api/autotag', { start: true, ids });
    toast(many ? `Claude is tagging ${plural(ids.length, 'item')}` : 'Claude is tagging this item');
  }
  else if (choice === 'copy') {
    const sep = S.config.platform === 'windows' ? '\\' : '/';
    const text = files.map(f => S.config.library + sep + f.p.split('/').join(sep)).join('\n');
    if (NATIVE) await nat({ cmd: 'copy', text }); else await navigator.clipboard.writeText(text);
    toast(many ? 'Paths copied' : 'Path copied');
  } else if (choice === 'trash') setTrash(ids, true);
  else if (choice === 'rotr') turnItems(ids, 90);
  else if (choice === 'rotl') turnItems(ids, -90);
});
function focusTagInput() {
  if ($('#app').classList.contains('no-inspector')) toggleInspector(true);
  setTimeout(() => $('#tagInput')?.focus(), 0);
}

// ============ inspector ============
function renderInspector() {
  const box = $('#inspector');
  const files = selectedFiles();
  const kids = [h('div', { class: 'insp-top', 'data-drag': true })];
  if (!files.length) { box.replaceChildren(...kids, viewSummary()); return; }
  const ids = files.map(f => f.id);
  const one = files.length === 1 ? files[0] : null;

  if (one) {
    const img = h('img', { class: 'insp-preview', alt: '', title: 'Open (Space)', ondblclick: () => openViewer(one.id) });
    img.src = thumbURL(one);
    turnImg(img, one, 'contain');
    kids.push(img, h('div', {}, h('div', { class: 'insp-name selectable', text: one.n }), h('div', { class: 'insp-sub', text: fmtLong(one) })));
  } else {
    kids.push(h('div', { class: 'insp-mosaic' }, files.slice(0, 9).map(f => h('img', { src: thumbURL(f), alt: '' }))),
      h('div', {}, h('div', { class: 'insp-name', text: plural(files.length, 'Item') }), h('div', { class: 'insp-sub', text: fmtBytes(files.reduce((n, f) => n + f.s, 0)) })));
  }

  // tags / caption
  const counts = new Map();
  for (const f of files) for (const t of tagsOf(f)) counts.set(t.id, (counts.get(t.id) || 0) + 1);
  const chips = h('div', { class: 'chips' });
  for (const [tid, n] of [...counts].sort((a, b) => S.tags.get(a[0]).name.localeCompare(S.tags.get(b[0]).name))) {
    const t = S.tags.get(tid), partial = n < files.length;
    const auto = files.every(f => !f.t.includes(tid) || (f.at || []).includes(tid));
    const chip = h('span', { class: 'chip' + (partial ? ' partial' : '') + (auto ? ' auto' : ''), title: partial ? `On ${n} of ${files.length}. Click to add to all.` : auto ? `${t.name} (added by Claude; click to keep it as your own)` : t.name },
      t.name, h('button', { 'aria-label': `Remove ${t.name}`, text: '×', onclick: e => { e.stopPropagation(); removeTag(ids, tid); } }));
    if (partial || auto) chip.addEventListener('click', () => addTags(ids, [t.name]));
    chips.append(chip);
  }
  const tagInput = h('input', { id: 'tagInput', class: 'tag-input', list: 'tagList', autocomplete: 'off', spellcheck: 'false', placeholder: 'Add tag…' });
  tagInput.addEventListener('keydown', e => {
    if (e.key === 'Enter' || (e.key === ',' && tagInput.value.trim())) {
      e.preventDefault();
      const names = tagInput.value.split(',').map(s => s.trim()).filter(Boolean);
      addTags(ids, names).then(() => $('#tagInput')?.focus());
    } else if (e.key === 'Escape') tagInput.blur();
  });
  chips.append(tagInput);

  const card = h('div', { class: 'card' },
    h('div', { class: 'row col' }, h('span', { class: 'k', text: 'Tags' }), chips));
  if (one) {
    const cap = h('textarea', { class: 'caption', rows: 1, placeholder: 'Add a caption…', 'aria-label': 'Caption' });
    cap.value = one.no || '';
    cap.addEventListener('keydown', e => { if (e.key === 'Escape') cap.blur(); });
    cap.addEventListener('blur', guarded(async () => {
      if (cap.value === (one.no || '')) return;
      await api('/api/files/update', { ids, note: cap.value });
      one.no = cap.value; one._h = null; one.c = Math.floor(Date.now() / 1000);
    }));
    card.append(h('div', { class: 'row' }, cap));
  }
  kids.push(card);

  if (one) {
    const md = one.md || {};
    const infoCard = (title, rows, extra) => {
      rows = rows.filter(r => r && r[1]);
      if (!rows.length && !extra) return null;
      return h('div', { class: 'card info' }, title ? h('div', { class: 'card-title', text: title }) : null,
        rows.map(([k, v]) => h('div', { class: 'row' }, h('span', { class: 'k', text: k }), h('span', { class: 'v selectable', text: v, title: v }))), extra || null);
    };
    // camera
    const make = md.make && md.make.length > 3 && md.make === md.make.toUpperCase() ? md.make[0] + md.make.slice(1).toLowerCase() : md.make;
    const camera = [make, md.model].filter(Boolean).reduce((acc, x) => (acc && x.toLowerCase().startsWith(acc.toLowerCase()) ? x : [acc, x].filter(Boolean).join(' ')), '');
    // "iPhone 17 back dual wide camera 5.96mm f/1.6" → "Back dual wide" (aperture and focal length have their own rows)
    let lens = md.lens && md.model && md.lens.startsWith(md.model) ? md.lens.slice(md.model.length).trim() : md.lens || '';
    lens = lens.replace(/\s*\d+(\.\d+)?\s*mm\s+f\/\d+(\.\d+)?$/i, '').replace(/\s+camera$/i, '');
    lens = lens.charAt(0).toUpperCase() + lens.slice(1);
    const exposure = [md.f && `ƒ/${md.f}`, md.exp && `${md.exp} s`, md.iso && `ISO ${md.iso}`].filter(Boolean).join('  ·  ');
    const focal = md.mm35 ? `${md.mm35} mm${md.mm && Math.round(md.mm) !== md.mm35 ? ` (${md.mm} mm actual)` : ''}` : md.mm ? `${md.mm} mm` : '';
    kids.push(infoCard('Camera', [['Camera', camera], ['Lens', lens], ['Exposure', exposure], ['Focal length', focal], ['Software', md.sw]]));
    // shot check (Find Best Shots), loaded on demand
    if (one.k === 'photo') {
      const box = h('div', { class: 'shot-box' });
      kids.push(box);
      api('/api/shot/' + one.id).then(q => {
        if (!q || !box.isConnected) return;
        const focus = q.sharp_rel >= 0.6 ? 'Sharp' : q.sharp_rel >= 0.25 ? 'A little soft' : 'Out of focus or blurred';
        const light = q.clip_hi > 0.3 ? 'Blown out' : q.mean < 40 && q.clip_lo > 0.3 ? 'Too dark' : q.clip_hi > 0.08 ? 'Some bright areas clipped' : 'Good';
        const look = q.aesthetic == null ? '' : q.aesthetic >= 0.55 ? 'Strong' : q.aesthetic >= 0.4 ? 'Average' : 'Weak';
        const verdict = q.verdict === 'pick' ? 'Pick' : q.verdict === 'reject' ? 'Reject' : 'Keep';
        const rows = [['Verdict', q.reason ? `${verdict}: ${q.reason}` : verdict], ['Focus', focus], ['Exposure', light], ['Overall look', look],
          ['Eyes', q.eyes_closed ? 'Closed' : '']].filter(r => r[1]);
        box.replaceWith(h('div', { class: 'card info' }, h('div', { class: 'card-title', text: 'Shot' }),
          rows.map(([k, v]) => h('div', { class: 'row' + (k === 'Verdict' ? ' verdict ' + (q.verdict || 'keep') : '') }, h('span', { class: 'k', text: k }), h('span', { class: 'v', text: v, title: v })))));
      }).catch(() => {});
    }
    // location
    const approx = md.lat == null && md.alat != null;
    if (md.lat != null || approx) {
      const coord = fmtCoord(approx ? md.alat : md.lat, approx ? md.alon : md.lon, approx && md.asrc !== 'track' ? 3 : 4);
      kids.push(infoCard('Location', approx
        ? [['Coordinates', md.asrc === 'track' ? coord : `≈ ${coord}`], ['Source', md.asrc === 'track' ? `GPS track ${md.afrom}` : `${md.afrom}, ${fmtGap(md.agap)}`]]
        : [['Coordinates', coord], ['Altitude', md.alt != null ? `${Math.round(md.alt)} m` : '']],
        h('div', { class: 'row map-row' }, mapView(approx ? md.alat : md.lat, approx ? md.alon : md.lon, () => showInPlaces(one)))));
    }
    // file
    const video = one.k === 'video' ? [codecName(one.vc), md.bits && `${md.bits}-bit`, md.color].filter(Boolean).join(' · ') : '';
    const audio = one.k === 'video' ? [codecName(one.ac), md.audio].filter(Boolean).join(' · ') : '';
    const rows = [
      ['Kind', `${ext(one.n).toUpperCase()} ${one.k === 'video' ? 'video' : one.lv ? 'Live Photo' : 'image'}`],
      ['Motion', one.lv ? `${S.clips.get(one.lv)?.n} · ${fmtDur(S.clips.get(one.lv)?.du)}` : ''],
      ['Dimensions', one.w ? `${one.w} × ${one.h}` : ''],
      ['Duration', one.k === 'video' ? fmtDur(one.du) : ''],
      ['Frame rate', md.fps ? `${md.fps} fps` : ''],
      ['Video', video],
      ['Audio', audio],
      ['Bitrate', md.br ? `${md.br >= 1e6 ? Math.round(md.br / 1e6) + ' Mbps' : Math.round(md.br / 1e3) + ' kbps'}` : ''],
      ['Size', fmtBytes(one.s)],
    ];
    if (one.a) { const d = new Date(one.a * 1000); rows.push(['Added', `${MONTHS[d.getMonth()].slice(0, 3)} ${d.getDate()}, ${d.getFullYear()}`]); }
    rows.push(['Folder', one.p.split('/').slice(0, -1).join(' › ') || 'library']);
    kids.push(infoCard('File', rows));
    kids.push(h('div', { class: 'insp-actions' },
      h('button', { class: 'btn', text: S.config.platform === 'windows' ? 'Show in Explorer' : 'Show in Finder', onclick: () => reveal(one.id) })));
  }
  box.replaceChildren(...kids);
}
const fmtCoord = (lat, lon, d = 4) => `${Math.abs(lat).toFixed(d)}° ${lat >= 0 ? 'N' : 'S'}, ${Math.abs(lon).toFixed(d)}° ${lon >= 0 ? 'E' : 'W'}`;
// The small map in the info panel: one MapLibre map in the same style as Places,
// moved into each Location card and re-centred, so only one map ever exists.
const MINI = { map: null, el: null, pin: null, loading: null, onclick: null };
function mapView(lat, lon, onclick) {
  if (!MINI.el) {
    MINI.el = h('div', { class: 'map', role: 'button', title: 'Show in Places' }, h('div', { class: 'map-gl' }), h('span', { class: 'map-pin' }), h('span', { class: 'map-credit', text: '© OpenStreetMap' }));
    MINI.el.addEventListener('click', () => MINI.onclick && MINI.onclick());
  }
  MINI.onclick = onclick;
  MINI.center = [lon, lat];
  miniReady().then(() => { MINI.map.resize(); MINI.map.jumpTo({ center: MINI.center, zoom: 12 }); }).catch(() => {});
  return MINI.el;
}
function miniReady() {
  if (MINI.map) return Promise.resolve();
  if (MINI.loading) return MINI.loading;
  MINI.loading = (async () => {
    const ml = await mapLib();
    const style = placesStyle();
    style.projection = { type: 'mercator' };
    MINI.map = new ml.Map({ container: MINI.el.querySelector('.map-gl'), style, center: MINI.center, zoom: 12, interactive: false, attributionControl: false, fadeDuration: 0 });
  })();
  return MINI.loading;
}
// Open Places zoomed in on this item.
function showInPlaces(f) {
  G.focus = locOf(f);
  if (S.view.type === 'places' && G.map) { G.map.flyTo({ center: G.focus, zoom: 15, duration: 1200 }); G.focus = null; return; }
  setView({ type: 'places', id: null });
}
async function mapLib() {
  if (!G.lib) {
    G.lib = await import('/vendor/maplibre/maplibre-gl.mjs');
    if (!document.querySelector('link[href$="maplibre-gl.css"]')) document.head.append(h('link', { rel: 'stylesheet', href: '/vendor/maplibre/maplibre-gl.css' }));
  }
  return G.lib;
}
const fmtGap = sec => (sec < 60 ? 'same minute' : `${Math.round(sec / 60)} min apart`);
const CODECS = { hevc: 'HEVC', h264: 'H.264', av1: 'AV1', vp9: 'VP9', prores: 'ProRes', aac: 'AAC', mp3: 'MP3', opus: 'Opus', ac3: 'Dolby Digital', eac3: 'Dolby Digital+', alac: 'Apple Lossless', flac: 'FLAC' };
const codecName = c => (!c ? '' : c.startsWith('pcm_') ? 'PCM' : CODECS[c] || c.toUpperCase());
function viewSummary() {
  if (S.view.type === 'tags' && S.tagSel.size) return h('div', { style: 'display:flex;flex-direction:column;gap:6px' },
    h('div', { class: 'insp-name', text: S.tagSel.size === 1 ? S.tags.get([...S.tagSel][0])?.name || '' : `${S.tagSel.size} tags selected` }),
    h('div', { class: 'insp-sub', text: `${plural(taggedWith([...S.tagSel]), 'item')} tagged. Double-click to open, Delete to remove${S.tagSel.size > 1 ? ' them' : ' it'}.` }),
    h('div', {}, h('button', { class: 'btn', text: S.tagSel.size > 1 ? `Delete ${S.tagSel.size} Tags…` : 'Delete Tag…', onclick: () => deleteSelectedTags() })));
  if (S.view.type === 'device') {
    const D = deviceOf(S.view.id), P = S.phoneInfo?.id === S.view.id ? S.phoneInfo : {}, row = (k, v) => h('div', { class: 'row' }, h('span', { class: 'k', text: k }), h('span', { class: 'v', text: v }));
    return h('div', { style: 'display:flex;flex-direction:column;gap:12px' },
      h('div', {}, h('div', { class: 'insp-name', text: D?.name || 'Device' }), h('div', { class: 'insp-sub', text: D ? 'Connected' : 'Not connected' })),
      P.state === 'ready' ? h('div', { class: 'card info' },
        row('On device', P.total.toLocaleString()), row('In library', P.safe.toLocaleString()),
        row('Not in library', (P.rest || []).length.toLocaleString()), row('Can free', fmtBytes(P.safeBytes))) : null);
  }
  if (S.view.type === 'tags') return h('div', { style: 'display:flex;flex-direction:column;gap:6px' }, h('div', { class: 'insp-name', text: 'Tags' }), h('div', { class: 'insp-sub', text: `${plural(userTags().length, 'tag')}. Right-click a tag to rename or delete it. Tags added by Auto-Tag (✦) aren’t listed here, but search finds them.` }));
  const list = S.order.map(id => S.byId.get(id));
  const photos = list.filter(f => f.k === 'photo').length;
  const days = list.map(f => f.d).filter(Boolean).sort();
  const sample = list.filter((f, i) => i % Math.max(1, Math.floor(list.length / 9)) === 0).slice(0, 9);
  return h('div', { style: 'display:flex;flex-direction:column;gap:14px' },
    sample.length ? h('div', { class: 'insp-mosaic' }, sample.map(f => h('img', { src: thumbURL(f), alt: '', loading: 'lazy' }))) : null,
    h('div', {}, h('div', { class: 'insp-name', text: viewTitle() }), h('div', { class: 'insp-sub', text: fmtRange(days[0], days[days.length - 1]) || 'No dates' })),
    h('div', { class: 'card info' },
      h('div', { class: 'row' }, h('span', { class: 'k', text: 'Photos' }), h('span', { class: 'v', text: photos.toLocaleString() })),
      h('div', { class: 'row' }, h('span', { class: 'k', text: 'Videos' }), h('span', { class: 'v', text: (list.length - photos).toLocaleString() })),
      h('div', { class: 'row' }, h('span', { class: 'k', text: 'Size' }), h('span', { class: 'v', text: fmtBytes(list.reduce((n, f) => n + f.s, 0)) }))),
    h('div', { class: 'insp-sub', text: 'Select an item to see its details.' }));
}
function toggleInspector(force) {
  const app = $('#app');
  const show = force ?? app.classList.contains('no-inspector');
  app.classList.toggle('no-inspector', !show);
  localStorage.setItem('inspector', show ? '1' : '0');
  $('#btnInspector').classList.toggle('on', show);
  $('#btnInspector').setAttribute('aria-label', show ? 'Hide info' : 'Show info');
}
function toggleSidebar(force) {
  const app = $('#app');
  const show = force ?? app.classList.contains('no-sidebar');
  app.classList.toggle('no-sidebar', !show);
  localStorage.setItem('sidebar', show ? '1' : '0');
  if (!show && !$('#btnSidebarTb')) {
    const b = h('button', { class: 'icon-btn', id: 'btnSidebarTb', 'aria-label': 'Show sidebar', html: icon('sidebar'), onclick: () => toggleSidebar(true) });
    $('#toolbar').prepend(b);
  } else if (show) $('#btnSidebarTb')?.remove();
}

// ============ viewer ============
const WEB_AUDIO = new Set(['', 'aac', 'mp3', 'opus']);
function canPlayNative(f) {
  // the Mac app's WebKit plays through AVFoundation, which handles PCM sound
  // (Sony, Panasonic...) the way QuickTime does: no need to convert anything
  if (!WEB_AUDIO.has(f.ac || '') && !(NATIVE && /^pcm_/.test(f.ac || ''))) return false;
  if (f.vc === 'h264') return /^yuvj?420p$/.test(f.pf);
  if (f.vc === 'hevc') return /^yuv420p(10le)?$/.test(f.pf);
  return ['vp9', 'av1'].includes(f.vc);
}
// With several items selected, the viewer walks only those (a second pass over
// picks); otherwise everything in the view. X marks/unmarks the open item.
function openViewer(id) {
  S.lbList = S.sel.size > 1 && S.sel.has(id) ? S.order.filter(x => S.sel.has(x)) : null;
  S.lbMarked = !!S.lbList;
  if (!S.lbList && S.sel.size) { S.sel = new Set(); syncSel(); } // start with nothing marked
  S.lb = id; $('#viewer').hidden = false; renderViewer(true);
}
function lbList() {
  if (!S.lbList) return S.order;
  const live = new Set(S.order);
  return S.lbList.filter(x => live.has(x));
}
function toggleMark() {
  if (S.lb === null) return;
  if (S.sel.has(S.lb)) S.sel.delete(S.lb); else S.sel.add(S.lb);
  S.lbMarked = true;
  syncSel(); renderViewer(false);
}
// Group Recents like a browser history.
function recentBucket(sec) {
  const d = new Date(sec * 1000), now = new Date();
  const day = x => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((day(now) - day(d)) / 864e5);
  if (days <= 0) return 'Today';
  if (days === 1) return 'Yesterday';
  if (days < 7) return 'Earlier This Week';
  if (days < 30) return 'Earlier This Month';
  return `${MONTHS[d.getMonth()]} ${d.getFullYear()}`;
}
function markOpened(id) {
  const f = S.byId.get(id);
  if (!f) return;
  f.o = Math.floor(Date.now() / 1000);
  api('/api/opened', { id }).catch(() => {});
  renderNav();
}
function closeViewer() {
  if (S.lb !== null) {
    const id = S.lb; S.lb = null;
    // keep marks made in the viewer; otherwise select what was open
    if (S.lbMarked && S.sel.size) { S.anchor = id; syncSel(); renderInspector(); } else select([id], id);
    $(`#grid .tile[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' });
  }
  S.lbList = null; S.lbMarked = false;
  VP?.close?.();
  const v = $('#viewer'); v.hidden = true; v.replaceChildren();
}
// Delete in the viewer: trash (or, in Trash, put back) the open item and show the next one
async function trashOpen() {
  const list = lbList(), id = S.lb, i = list.indexOf(id);
  const next = list[i + 1] ?? list[i - 1] ?? null;
  await setTrash([id], S.view.type !== 'trash');
  if (S.lb !== id) return;
  if (next !== null && lbList().includes(next)) { S.lb = next; renderViewer(true); } else closeViewer();
}
function stepViewer(d) {
  const list = lbList(), i = list.indexOf(S.lb) + d;
  if (i < 0 || i >= list.length) return;
  S.lb = list[i];
  renderViewer(true);
}
function renderViewer(media) {
  if (media) markOpened(S.lb);
  const f = S.byId.get(S.lb);
  if (!f) return closeViewer();
  const v = $('#viewer');
  const list = lbList();
  const idx = list.indexOf(f.id);
  const marked = S.sel.has(f.id);
  const markBtn = h('button', { class: 'v-mark' + (marked ? ' on' : ''), title: marked ? 'Unselect (X)' : 'Select (X)', onclick: toggleMark },
    h('span', { class: 'box', html: marked ? icon('check', 13, 3) : '' }),
    h('span', { text: S.sel.size ? `${S.sel.size.toLocaleString()} selected` : 'Select' }));
  const top = h('div', { class: 'v-top', 'data-drag': true },
    h('button', { class: 'v-back', onclick: closeViewer, title: 'Back (Esc)' }, h('span', { html: icon('back', 18, 2) }), h('span', { text: viewTitle() })),
    h('div', { class: 'v-title', 'data-drag': true }, h('b', { text: f.n }), h('span', { text: `${fmtShort(f)} · ${(idx + 1).toLocaleString()} of ${list.length.toLocaleString()}${S.lbList ? ' selected' : ''}` })),
    markBtn,
    h('button', { class: 'icon-btn', 'aria-label': 'Rotate', title: 'Rotate (R)', html: icon('rotate'), onclick: () => turnItems([f.id], 90) }),
    h('button', { class: 'icon-btn' + (S.lbInfo ? ' on' : ''), 'aria-label': 'Info', title: 'Info (I)', html: icon('info'), onclick: () => { S.lbInfo = !S.lbInfo; localStorage.setItem('lbInfo', S.lbInfo ? '1' : '0'); renderViewer(false); } }),
    h('button', { class: 'icon-btn', 'aria-label': 'Show in Finder', title: 'Show in Finder', html: icon('folder'), onclick: () => reveal(f.id) }));
  let stage = $('.v-stage', v);
  if (media || !stage) {
    VP?.close?.();
    const box = h('div', { class: 'v-media' });
    // its size, for turning a picture sideways to fit (see .sideways)
    new ResizeObserver(() => { box.style.setProperty('--bw', `${box.clientWidth}px`); box.style.setProperty('--bh', `${box.clientHeight}px`); }).observe(box);
    if (f.k === 'video') box.append(...videoPlayer(f));
    else {
      const img = h('img', { alt: f.n });
      turnMedia(img, f);
      img.src = thumbURL(f);
      const full = new Image();
      full.onload = () => { if (S.lb === f.id) img.src = full.src; };
      full.src = ['jpg', 'jpeg', 'png', 'gif', 'webp'].includes(ext(f.n)) ? `/media/${f.id}?c=${S.config.cache}` : `/preview/${f.id}?v=${f.m}&c=${S.config.cache}`;
      box.append(img);
      if (f.lv) box.append(liveButton(f, box));
    }
    stage = h('div', { class: 'v-stage' },
      h('button', { class: 'v-nav', 'aria-label': 'Previous', html: icon('back', 18, 2), disabled: idx <= 0, onclick: () => stepViewer(-1) }),
      box,
      h('button', { class: 'v-nav', 'aria-label': 'Next', html: icon('fwd', 18, 2), disabled: idx >= list.length - 1, onclick: () => stepViewer(1) }));
    // a click on the dark space around the picture closes the viewer (both the
    // press and the release, so ending a scrub or text selection out there doesn't)
    const bare = t => t === stage || t.classList.contains('v-media');
    let downBare = false;
    stage.addEventListener('mousedown', e => { downBare = e.button === 0 && bare(e.target); });
    stage.addEventListener('click', e => { if (downBare && bare(e.target)) closeViewer(); downBare = false; });
  }
  $('.v-info', stage)?.remove();
  if (S.lbInfo) {
    const rows = [['Tags', tagsOf(f).map(t => t.name).join(', ') || 'None']];
    const md = f.md || {};
    if (md.make || md.model) rows.push(['Camera', [md.make, md.model].filter(Boolean).join(' ').replace(/^(\w+) \1 /i, '$1 ')]);
    if (md.f || md.exp || md.iso) rows.push(['Exposure', [md.f && `ƒ/${md.f}`, md.exp && `${md.exp} s`, md.iso && `ISO ${md.iso}`].filter(Boolean).join(' · ')]);
    if (md.lat != null) rows.push(['Location', fmtCoord(md.lat, md.lon)]);
    else if (md.alat != null) rows.push(['Location', `≈ ${fmtCoord(md.alat, md.alon)}`]);
    if (f.w) rows.push(['Dimensions', `${f.w} × ${f.h}`]);
    if (f.k === 'video') rows.push(['Duration', fmtDur(f.du)]);
    if (f.lv) rows.push(['Live Photo', `${fmtDur(S.clips.get(f.lv)?.du)} of motion`]);
    if (md.fps) rows.push(['Frame rate', `${md.fps} fps`]);
    rows.push(['Size', fmtBytes(f.s)]);
    if (f.no) rows.push(['Caption', f.no]);
    stage.append(h('div', { class: 'v-info' }, h('b', { text: 'Info' }), rows.map(([k, val]) => h('div', { class: 'row' }, h('span', { text: k }), h('span', { text: val, title: val })))));
  }
  const strip = h('div', { class: 'v-strip' });
  for (let i = Math.max(0, idx - 8); i <= Math.min(list.length - 1, idx + 8); i++) {
    const g = S.byId.get(list[i]);
    const si = h('img', { src: thumbURL(g), alt: '', class: [i === idx ? 'on' : '', S.sel.has(g.id) ? 'marked' : ''].join(' ').trim(), onclick: () => { S.lb = g.id; renderViewer(true); } });
    turnImg(si, g, 'cover');
    strip.append(si);
  }
  v.replaceChildren(top, stage, strip);
}
// ============ video player ============
const PI = {
  play: '<svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4.5v15a1 1 0 0 0 1.5.86l12.5-7.5a1 1 0 0 0 0-1.72L8.5 3.64A1 1 0 0 0 7 4.5z"/></svg>',
  pause: '<svg width="22" height="22" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="4" width="4" height="16" rx="1.2"/><rect x="14" y="4" width="4" height="16" rx="1.2"/></svg>',
  big: '<svg width="34" height="34" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5.2v13.6a1 1 0 0 0 1.52.85l10.9-6.8a1 1 0 0 0 0-1.7L9.52 4.35A1 1 0 0 0 8 5.2z"/></svg>',
  vol: '<svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11 5 6 9H2v6h4l5 4z" fill="currentColor"/><path d="M15.5 8.5a5 5 0 0 1 0 7M19 5a10 10 0 0 1 0 14"/></svg>',
  mute: '<svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M11 5 6 9H2v6h4l5 4z" fill="currentColor"/><path d="m22 9-6 6M16 9l6 6"/></svg>',
  full: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3H5a2 2 0 0 0-2 2v3M21 8V5a2 2 0 0 0-2-2h-3M16 21h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/></svg>',
  // circular arrows with the seconds inside
  back10: '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3.5 12a8.5 8.5 0 1 0 2.5-6M6 2.5V6h3.5"/><text x="12" y="15.3" text-anchor="middle" font-size="7.5" font-weight="700" fill="currentColor" stroke="none" font-family="-apple-system,system-ui,sans-serif">10</text></svg>',
  fwd10: '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.5 12a8.5 8.5 0 1 1-2.5-6M18 2.5V6h-3.5"/><text x="12" y="15.3" text-anchor="middle" font-size="7.5" font-weight="700" fill="currentColor" stroke="none" font-family="-apple-system,system-ui,sans-serif">10</text></svg>',
};
const SPEEDS = [1, 1.5, 2, 0.5];
const fmtT = t => { t = Math.max(0, Math.floor(t || 0)); const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60), s = String(t % 60).padStart(2, '0'); return h ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`; };
let VP = null; // the open player, for keyboard shortcuts
// Picture the browser can decode, with sound it can't (Sony PCM): stream it with
// only the audio converted (see stream.go), so it starts at once.
const canStream = f => (f.vc === 'h264' && /^yuvj?420p$/.test(f.pf)) || (f.vc === 'hevc' && /^yuv420p(10le)?$/.test(f.pf));
// ============ native video (Mac app) ============
// In the Mac app a video plays in the Mac's own player (AVPlayer, as in
// QuickTime), drawn under the page: the web view's <video> stutters on 4K
// 60 fps HEVC. The page leaves that spot see-through, keeps its controls on
// top, and tells the app where the picture goes (video_darwin.m). NativeVideo
// looks enough like a <video> element for the player below to drive either.
let NVcur = null;
window.__nv = (st, token) => { if (NVcur && NVcur.token === token) NVcur._state(st); };
class NativeVideo extends EventTarget {
  constructor(f) {
    super();
    this.f = f; this.token = Math.random();
    // stands where the picture is: takes the clicks, shows the thumbnail until the first frame
    this.el = h('div', { class: 'vp-surface' });
    if (!((f.ro || 0) % 180)) { this.el.style.backgroundImage = `url("${thumbURL(f)}")`; if (f.ro) this.el.style.transform = `rotate(${f.ro}deg)`; }
    this.paused = true; this.ended = false; this.duration = NaN; this.currentSrc = '';
    this.videoWidth = 0; this.videoHeight = 0;
    this._t = 0; this._buf = 0; this._volume = 1; this._muted = false; this._rate = 1; this._held = 0;
    this.buffered = { length: 1, end: () => this._buf };
  }
  open() {
    NVcur = this; this.currentSrc = 'native';
    document.documentElement.classList.add('nv');
    return nat({ cmd: 'videoOpen', path: `${S.config.library}/${this.f.p}`, token: this.token, volume: this._volume, muted: this._muted, rate: this._rate, autoplay: true, bg: '#0b0b0c' })
      .then(ok => { if (!ok) this._fail('Couldn’t open the file'); }, e => this._fail(e.message || String(e)));
  }
  close() {
    if (NVcur !== this) return;
    NVcur = null;
    document.documentElement.classList.remove('nv');
    nat({ cmd: 'videoClose' });
  }
  place(r, turn) { if (NVcur === this) nat({ cmd: 'videoRect', x: r.left, y: r.top, w: r.width, h: r.height, turn }); }
  _ctl(op, v) { if (NVcur === this) nat({ cmd: 'videoCtl', op, v }); }
  _emit(type) { this.dispatchEvent(new Event(type)); }
  _fail(m) { if (this._err) return; this._err = m; this.error = { message: m }; this._emit('error'); }
  _state(s) {
    if (s.error) return this._fail(s.error);
    const now = performance.now();
    if (s.ready && !this._ready) {
      this._ready = true; this.duration = s.dur || this.f.du; this.videoWidth = s.w; this.videoHeight = s.h;
      this._emit('loadedmetadata'); this._emit('loadeddata'); this._emit('canplay');
    }
    if (s.shown && !this._shown) { this._shown = true; this.el.style.backgroundImage = ''; this.el.style.transform = ''; }
    if (s.w && (s.w !== this.videoWidth || s.h !== this.videoHeight)) { this.videoWidth = s.w; this.videoHeight = s.h; this._emit('resize'); }
    if (s.dur && s.dur !== this.duration) this.duration = s.dur;
    // right after a seek the player still reports the old time for a moment
    if (this._seekAt && (Math.abs(s.t - this._t) < 0.3 || now - this._seekAt > 1500)) this._seekAt = 0;
    if (!this._seekAt && s.t !== this._t) { this._t = s.t; this._emit('timeupdate'); }
    if (s.buf !== this._buf) { this._buf = s.buf; this._emit('progress'); }
    if (now - this._held > 400) {
      const paused = !(s.rate > 0);
      if (paused !== this.paused) { this.paused = paused; this._emit(paused ? 'pause' : 'play'); }
    }
    if (s.waiting && !this._wait) this._emit('waiting');
    if (!s.waiting && this._wait && !this.paused) this._emit('playing');
    this._wait = s.waiting;
    if (s.ended && !this.ended) { this.ended = true; this._emit('ended'); } else if (!s.ended) this.ended = false;
  }
  get currentTime() { return this._t; }
  set currentTime(t) { this._t = t; this._seekAt = performance.now(); this._ctl('seek', t); this._emit('timeupdate'); }
  play() { this._held = performance.now(); this._ctl('play'); if (this.paused) { this.paused = false; this._emit('play'); } return Promise.resolve(); }
  pause() { this._held = performance.now(); this._ctl('pause'); if (!this.paused) { this.paused = true; this._emit('pause'); } }
  get volume() { return this._volume; }
  set volume(v) { this._volume = v; this._ctl('volume', v); this._emit('volumechange'); }
  get muted() { return this._muted; }
  set muted(v) { this._muted = !!v; this._ctl('muted', !!v); this._emit('volumechange'); }
  get playbackRate() { return this._rate; }
  set playbackRate(r) { this._rate = r; this._ctl('rate', r); }
}
S.noNative = new Set(); // videos the Mac's player couldn't open: these use the web player
function videoPlayer(f) {
  const native = NATIVE && !S.noNative.has(f.id);
  const vid = native ? new NativeVideo(f) : h('video', { playsinline: true, autoplay: true, preload: 'auto', poster: thumbURL(f) });
  const surface = native ? vid.el : vid;
  const msg = h('div', { class: 'v-msg', hidden: true });
  const P = { f, vid, offset: 0, stream: false, dur: f.du || 0 };
  const saved = JSON.parse(localStorage.getItem('player') || '{}');
  vid.volume = saved.volume ?? 1; vid.muted = !!saved.muted;

  const played = h('div', { class: 'vp-played' }), buf = h('div', { class: 'vp-buf' }), knob = h('div', { class: 'vp-knob' });
  const track = h('div', { class: 'vp-track', role: 'slider', 'aria-label': 'Seek' }, h('div', { class: 'vp-rail' }, buf, played), knob);
  const hover = h('div', { class: 'vp-hover', hidden: true });
  const time = h('span', { class: 'vp-time', text: '0:00' });
  const left = h('span', { class: 'vp-time left', text: `-${fmtT(P.dur)}` });
  const playBtn = h('button', { class: 'vp-btn play', 'aria-label': 'Play', html: PI.play });
  const backBtn = h('button', { class: 'vp-btn', 'aria-label': 'Back 10 seconds', title: 'Back 10 s (J)', html: PI.back10 });
  const fwdBtn = h('button', { class: 'vp-btn', 'aria-label': 'Forward 10 seconds', title: 'Forward 10 s (L)', html: PI.fwd10 });
  const muteBtn = h('button', { class: 'vp-btn', 'aria-label': 'Mute', html: vid.muted ? PI.mute : PI.vol });
  const volume = h('input', { type: 'range', class: 'vp-vol', min: 0, max: 1, step: 0.02, value: vid.muted ? 0 : vid.volume, 'aria-label': 'Volume' });
  const speedBtn = h('button', { class: 'vp-btn vp-speed', 'aria-label': 'Playback speed', title: 'Playback speed', text: '1×' });
  const fullBtn = h('button', { class: 'vp-btn', 'aria-label': 'Full screen', title: 'Full screen (F)', html: PI.full });
  const big = h('button', { class: 'vp-big', 'aria-label': 'Play', html: PI.big, hidden: true });
  const spinner = h('div', { class: 'vp-spin', hidden: true });
  const bar = h('div', { class: 'vp-bar' },
    playBtn, backBtn, fwdBtn,
    h('div', { class: 'vp-seek' }, time, h('div', { class: 'vp-row' }, track, hover), left),
    speedBtn, h('div', { class: 'vp-volbox' }, muteBtn, volume), fullBtn);
  const el = h('div', { class: 'vp' + (native ? ' native' : '') }, surface, spinner, big, bar, msg);
  P.el = el; P.native = native;
  if (!native) { turnMedia(vid, f); el.classList.toggle('sideways', (f.ro || 0) % 180 !== 0); }

  const now = () => P.offset + (vid.currentTime || 0);
  const total = () => (isFinite(vid.duration) && !P.stream && vid.duration > 0 ? vid.duration : P.dur);
  const paint = () => {
    const d = total(), t = now();
    const pct = d ? Math.min(100, (t / d) * 100) : 0;
    played.style.width = `${pct}%`; knob.style.left = `${pct}%`;
    time.textContent = fmtT(t); left.textContent = `-${fmtT(Math.max(0, d - t))}`;
    let b = 0;
    if (vid.buffered.length) b = P.offset + vid.buffered.end(vid.buffered.length - 1);
    buf.style.width = `${d ? Math.min(100, (b / d) * 100) : 0}%`;
  };
  const state = () => {
    const paused = vid.paused;
    playBtn.innerHTML = paused ? PI.play : PI.pause; playBtn.setAttribute('aria-label', paused ? 'Play' : 'Pause');
    big.hidden = !paused || !vid.currentSrc;
    el.classList.toggle('paused', paused);
  };
  P.toggle = () => { if (!vid.currentSrc) return; vid.paused ? vid.play().catch(() => {}) : vid.pause(); };
  P.seek = t => {
    const d = total();
    t = Math.max(0, Math.min(d ? d - 0.1 : t, t));
    if (P.stream) { P.offset = t; vid.src = `/stream/${f.id}?t=${t.toFixed(2)}&c=${S.config.cache}`; vid.play().catch(() => {}); }
    else vid.currentTime = t;
    paint();
  };
  P.nudge = d => P.seek(now() + d);
  P.mute = () => { vid.muted = !vid.muted; if (!vid.muted && vid.volume === 0) vid.volume = 0.5; };
  P.full = native ? () => nat({ cmd: 'fullscreen' }) : () => (document.fullscreenElement ? document.exitFullscreen() : el.requestFullscreen?.()).catch?.(() => {});

  // scrubbing
  const at = e => { const r = track.getBoundingClientRect(); return Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * total(); };
  track.addEventListener('pointerdown', e => {
    track.setPointerCapture(e.pointerId); el.classList.add('scrub');
    const wasPlaying = !vid.paused;
    if (!P.stream) vid.pause();
    const move = ev => { const t = at(ev); if (!P.stream) { vid.currentTime = t; paint(); } else { const pct = total() ? (t / total()) * 100 : 0; played.style.width = `${pct}%`; knob.style.left = `${pct}%`; time.textContent = fmtT(t); left.textContent = `-${fmtT(Math.max(0, total() - t))}`; } };
    move(e);
    track.onpointermove = move;
    track.onpointerup = ev => {
      track.onpointermove = track.onpointerup = null; el.classList.remove('scrub');
      if (P.stream) P.seek(at(ev)); else if (wasPlaying) vid.play().catch(() => {});
    };
  });
  track.addEventListener('mousemove', e => { const r = track.getBoundingClientRect(); hover.hidden = false; hover.textContent = fmtT(at(e)); hover.style.left = `${e.clientX - r.left}px`; });
  track.addEventListener('mouseleave', () => { hover.hidden = true; });

  playBtn.onclick = P.toggle; big.onclick = P.toggle;
  surface.addEventListener('click', P.toggle);
  surface.addEventListener('dblclick', P.full);
  muteBtn.onclick = P.mute; fullBtn.onclick = P.full;
  backBtn.onclick = () => P.nudge(-10); fwdBtn.onclick = () => P.nudge(10);
  speedBtn.onclick = () => { const r = SPEEDS[(SPEEDS.indexOf(vid.playbackRate) + 1) % SPEEDS.length] || 1; vid.playbackRate = r; speedBtn.textContent = `${r}×`; speedBtn.classList.toggle('on', r !== 1); };
  vid.addEventListener('loadedmetadata', () => { const r = parseFloat(speedBtn.textContent) || 1; if (vid.playbackRate !== r) vid.playbackRate = r; });
  volume.addEventListener('input', () => { vid.volume = +volume.value; vid.muted = vid.volume === 0; });
  vid.addEventListener('volumechange', () => {
    muteBtn.innerHTML = vid.muted || vid.volume === 0 ? PI.mute : PI.vol;
    volume.value = vid.muted ? 0 : vid.volume;
    volume.style.setProperty('--fill', `${(vid.muted ? 0 : vid.volume) * 100}%`);
    localStorage.setItem('player', JSON.stringify({ volume: vid.volume, muted: vid.muted }));
  });
  volume.style.setProperty('--fill', `${(vid.muted ? 0 : vid.volume) * 100}%`);
  for (const ev of ['play', 'pause', 'ended', 'loadeddata']) vid.addEventListener(ev, state);
  vid.addEventListener('timeupdate', paint);
  vid.addEventListener('progress', paint);
  vid.addEventListener('loadedmetadata', paint);
  vid.addEventListener('waiting', () => { spinner.hidden = false; });
  for (const ev of ['playing', 'pause', 'canplay']) vid.addEventListener(ev, () => { spinner.hidden = true; });
  vid.addEventListener('ended', () => { el.classList.remove('idle'); });

  // hide the controls while playing and the mouse is still
  let idle = 0;
  const wake = () => { el.classList.remove('idle'); clearTimeout(idle); idle = setTimeout(() => { if (!vid.paused && !el.classList.contains('scrub')) el.classList.add('idle'); }, 2200); };
  el.addEventListener('mousemove', wake); el.addEventListener('mouseleave', () => { if (!vid.paused) el.classList.add('idle'); });
  vid.addEventListener('play', wake);

  if (native) {
    // size the see-through spot to the picture, and keep the app's picture on it
    let ro = null;
    P.relayout = () => {
      const box = el.parentElement;
      if (!box || !el.isConnected) return;
      let dw = vid.videoWidth || f.w || 16, dh = vid.videoHeight || f.h || 9;
      const t = f.ro || 0;
      if (t % 180) [dw, dh] = [dh, dw];
      const sc = Math.min(box.clientWidth / dw, box.clientHeight / dh, 1);
      el.style.width = `${Math.round(dw * sc)}px`; el.style.height = `${Math.round(dh * sc)}px`;
      vid.place(el.getBoundingClientRect(), t);
    };
    P.close = () => { ro?.disconnect(); vid.close(); };
    vid.addEventListener('resize', P.relayout);
    vid.addEventListener('loadedmetadata', P.relayout);
    // it couldn't open it: play it in the page instead
    vid.addEventListener('error', () => { if (S.lb !== f.id) return; S.noNative.add(f.id); P.close(); renderViewer(true); });
    requestAnimationFrame(() => { if (!el.parentElement) return; ro = new ResizeObserver(P.relayout); ro.observe(el.parentElement); P.relayout(); });
    vid.open();
    spinner.hidden = false;
    VP = P;
    state(); paint();
    return [el];
  }
  // pick how to play it
  let fell = false;
  const fallback = () => {
    if (fell) return;
    // couldn't play the file itself: stream it with the sound converted, if possible
    if (!P.stream && !P.triedStream && canStream(f)) {
      P.triedStream = P.stream = true;
      vid.addEventListener('error', () => { P.stream = false; P.offset = 0; fallback(); }, { once: true });
      vid.src = `/stream/${f.id}?c=${S.config.cache}`;
      return tryPlay();
    }
    fell = true; preparePreview(f, vid, msg);
  };
  const tryPlay = () => vid.play().catch(() => state());
  if (canPlayNative(f)) {
    vid.addEventListener('error', fallback, { once: true });
    vid.addEventListener('loadedmetadata', () => { if (!vid.videoWidth) fallback(); }, { once: true });
    vid.src = `/media/${f.id}?c=${S.config.cache}`;
    tryPlay();
  } else if (canStream(f)) {
    P.stream = true;
    vid.addEventListener('error', () => { P.stream = false; P.offset = 0; fallback(); }, { once: true });
    vid.src = `/stream/${f.id}?c=${S.config.cache}`;
    tryPlay();
  } else fallback();
  spinner.hidden = false;
  VP = P;
  state(); paint();
  return [el];
}
async function preparePreview(f, vid, msg) {
  vid.removeAttribute('src'); vid.load();
  msg.hidden = false;
  msg.textContent = 'Preparing a preview…';
  while (S.lb === f.id) {
    let st;
    try { st = await api(`/api/video-preview/${f.id}`, {}); } catch (e) { msg.textContent = `Preview failed: ${e.message}`; return; }
    if (S.lb !== f.id) return;
    if (st.ready) { msg.hidden = true; vid.src = `/preview/${f.id}?v=${f.m}&c=${S.config.cache}`; vid.play().catch(() => vid.dispatchEvent(new Event('pause'))); return; }
    if (st.error) { msg.textContent = `Preview failed: ${st.error}`; return; }
    msg.textContent = `Preparing a preview… ${Math.round((st.pct || 0) * 100)}%`;
    await sleep(800);
  }
}

// ============ import sheet ============
function openImport() {
  if (S.imp) return;
  const curTag = S.view.type === 'tag' ? S.tags.get(S.view.id)?.name : '';
  S.imp = { source: S.config.ingest || '', tags: curTag ? [curTag] : [], check: null, checking: false, running: false, done: null, token: 0 };
  $('#sheetShade').hidden = false;
  $('#sheet').hidden = false;
  renderSheet();
  runCheck();
}
function closeImport() {
  if (S.imp && S.imp.running) return;
  S.imp = null;
  $('#sheet').hidden = true; $('#sheet').replaceChildren();
  $('#sheetShade').hidden = true;
}
function renderSheet() {
  const I = S.imp;
  if (!I) return;
  const sheet = $('#sheet');
  const local = Intl.DateTimeFormat().resolvedOptions().timeZone;

  const choose = guarded(async () => {
    const p = await pickFolder(I.source, 'Choose a folder to import from');
    if (p) { I.source = p; renderSheet(); runCheck(); }
  });
  const from = h('div', { class: 'from-row' },
    h('button', { class: 'path', title: I.source, disabled: I.running, onclick: choose },
      h('span', { html: icon('folder', 14, 2), style: 'color:var(--accent);display:flex' }), h('span', { text: I.source || 'No folder chosen' })),
    h('button', { class: 'btn', text: 'Choose…', disabled: I.running, onclick: choose }));

  const home = local.split('/').pop().replace(/_/g, ' ');

  const tokens = h('div', { class: 'tokens' }, I.tags.map((t, i) => h('span', { class: 'chip' }, t, h('button', { 'aria-label': `Remove ${t}`, text: '×', onclick: () => { I.tags.splice(i, 1); renderSheet(); } }))));
  const tagIn = h('input', { class: 'tag-input', list: 'tagList', placeholder: I.tags.length ? '' : 'Add tag', 'aria-label': 'Tags', disabled: I.running });
  tagIn.addEventListener('keydown', e => {
    if ((e.key === 'Enter' || e.key === ',') && tagIn.value.trim()) {
      e.preventDefault();
      for (const n of tagIn.value.split(',').map(s => s.trim()).filter(Boolean)) if (!I.tags.includes(n)) I.tags.push(n);
      renderSheet(); $('#sheet .tokens .tag-input')?.focus();
    }
  });
  tokens.append(tagIn);

  const r = I.done || I.check;
  let summary;
  if (I.running) {
    const j = S.jobs.import || {};
    summary = h('div', { class: 'summary' }, h('div', { text: j.total ? `Copying ${j.done.toLocaleString()} of ${j.total.toLocaleString()}…` : 'Starting…' }),
      h('div', { class: 'bar' }, h('div', { style: `width:${j.total ? Math.round((j.done / j.total) * 100) : 3}%` })));
  } else if (I.error) {
    summary = h('div', { class: 'summary' }, h('div', { class: 'err', text: I.error }));
  } else if (I.checking && !r) {
    summary = h('div', { class: 'summary' }, h('div', { class: 'lbl', text: 'Looking for new files…' }));
  } else if (r) {
    const months = Object.entries(r.months || {}).sort().map(([m, n]) => `${m === 'unsorted' ? 'No date' : monthTitle(m)}: ${n.toLocaleString()}`).join(' · ');
    summary = h('div', { class: 'summary' },
      I.done ? h('div', { style: 'font-weight:600', text: r.new ? `Imported ${plural(r.new, 'item')}` : 'Nothing new to import' }) : null,
      h('div', { class: 'nums' },
        h('div', {}, h('div', { class: 'num', text: r.new.toLocaleString() }), h('div', { class: 'lbl', text: `new · ${fmtBytes(r.new_bytes)}` })),
        h('div', {}, h('div', { class: 'num', text: r.duplicates.toLocaleString() }), h('div', { class: 'lbl', text: 'already in library' })),
        h('div', {}, h('div', { class: 'num', text: r.undated.toLocaleString() }), h('div', { class: 'lbl', text: 'no date' }))),
      months ? h('div', { class: 'months', text: months }) : null,
      zoneLine(r.methods, home),
      r.failed ? h('div', { class: 'err', text: `${plural(r.failed, 'file')} failed to copy` }) : null,
      (r.errors || []).slice(0, 4).map(e => h('div', { class: 'err', text: e })));
  } else summary = h('div', { class: 'summary' }, h('div', { class: 'lbl', text: 'Choose a folder to import from.' }));

  const n = I.check && !I.done ? I.check.new : 0;
  const buttons = I.done
    ? [h('button', { class: 'btn primary', text: 'Done', onclick: closeImport })]
    : [h('button', { class: 'btn', text: 'Cancel', disabled: I.running, onclick: closeImport }),
      h('button', { class: 'btn primary', text: n ? `Import ${plural(n, 'Item')}` : 'Import', disabled: I.running || I.checking || !n, onclick: runImport })];

  sheet.replaceChildren(
    h('div', {}, h('h2', { text: 'Import Photos and Videos' }), h('p', { text: 'Copies new files into the library by date. Duplicates are skipped and nothing is re-encoded.' })),
    h('div', { class: 'form' },
      h('label', { text: 'From' }), from,
      h('label', { text: 'Time zone' }), h('div', { class: 'tz-auto' }, h('div', { text: 'Automatic' }),
        h('div', { class: 'hint', text: `Camera clips are put in the zone of your iPhone shots from the same trip, else the camera’s own, else ${home}.` })),
      h('label', { text: 'Tags' }), tokens),
    summary,
    h('div', { class: 'sheet-buttons' }, buttons));
}
// "Time zones: 120 from iPhone shots · 3 from the camera · 2 Toronto"
function zoneLine(methods, home) {
  const n = { iphone: 0, camera: 0, home: 0 };
  for (const [k, v] of Object.entries(methods || {})) { const how = k.split(' · ')[1]; if (how in n) n[how] += v; }
  const parts = [n.iphone && `${n.iphone.toLocaleString()} from iPhone shots`, n.camera && `${n.camera.toLocaleString()} from the camera`, n.home && `${n.home.toLocaleString()} ${home}`].filter(Boolean);
  return parts.length ? h('div', { class: 'months', text: `Time zones: ${parts.join(' · ')}` }) : null;
}
async function importJob(body) {
  // Wait for an earlier check to finish: the server runs one import job at a time.
  for (;;) {
    const st = await api('/api/status');
    S.jobs = st.jobs;
    if (!st.jobs.import?.running) break;
    await sleep(400);
  }
  const before = S.jobs.import?.finished || 0;
  await api('/api/import', body);
  for (;;) {
    await sleep(500);
    const st = await api('/api/status');
    S.jobs = st.jobs;
    const j = st.jobs.import;
    if (S.imp && S.imp.running) renderSheet();
    if (j && !j.running && j.finished > before) { if (j.error) throw new Error(j.error); return j.result; }
  }
}
async function runCheck() {
  const I = S.imp;
  if (!I || !I.source) { renderSheet(); return; }
  const token = ++I.token;
  I.checking = true; I.check = null; I.error = null;
  renderSheet();
  try {
    const r = await importJob({ source: I.source, tags: [], dry_run: true });
    if (S.imp === I && I.token === token) I.check = r;
  } catch (e) {
    if (S.imp === I && I.token === token) I.error = e.message;
  }
  if (S.imp === I && I.token === token) { I.checking = false; renderSheet(); }
}
const runImport = async () => {
  const I = S.imp;
  if (!I) return;
  I.running = true; renderSheet();
  try {
    I.done = await importJob({ source: I.source, tags: I.tags, dry_run: false });
    await load();
  } catch (e) { I.error = e.message; }
  I.running = false;
  renderSheet();
};


// ============ libraries (welcome screen) ============
const W = { libs: { current: null, recent: [] }, mode: 'home', canClose: false, error: '', name: 'Library', parent: '', openPath: '', busy: false };
const welcomeOpen = () => !$('#welcome').hidden;
async function showWelcome(canClose = false) {
  if (S.imp && S.imp.running) return toast('Wait for the import to finish first.', true);
  closeImport();
  if (S.lb !== null) closeViewer();
  Object.assign(W, { mode: 'home', canClose, error: '', busy: false });
  try { W.libs = await api('/api/libraries'); } catch (e) { W.error = e.message; }
  if (!W.parent) W.parent = S.config.library ? S.config.library.replace(/[\\/][^\\/]*$/, '') : '';
  $('#welcome').hidden = false;
  nat({ cmd: 'windowMode', mode: 'welcome' });
  renderWelcome();
}
function hideWelcome() { $('#welcome').hidden = true; $('#welcome').replaceChildren(); }
const welcomeDo = fn => async (...a) => {
  if (W.busy) return;
  W.busy = true; W.error = ''; renderWelcome();
  try { await fn(...a); } catch (e) { W.error = e.message; }
  W.busy = false;
  if (welcomeOpen()) renderWelcome();
};
const openLib = welcomeDo(async path => { await api('/api/libraries/open', { path }); await enterLibrary(); });
const createLib = welcomeDo(async () => { await api('/api/libraries/create', { parent: W.parent, name: W.name }); await enterLibrary(); });
const forgetLib = welcomeDo(async path => { await api('/api/libraries/forget', { path }); W.libs = await api('/api/libraries'); });
// The system folder dialog: the Mac window's own, or one the server shows for the browser.
async function pickFolder(start, prompt) {
  if (NATIVE) return nat({ cmd: 'pickFolder', start });
  return (await api('/api/pick-folder', { start: start || '', prompt: prompt || 'Choose a folder' })).path || '';
}
async function chooseFolder(start, then) {
  const p = await pickFolder(start);
  if (p) then(p);
}
async function enterLibrary() {
  closeSwitcher();
  hideWelcome();
  nat({ cmd: 'windowMode', mode: 'library' });
  Object.assign(S, { files: [], byId: new Map(), tags: new Map(), view: { type: 'all', id: null }, hist: [{ type: 'all', id: null }], hpos: 0, q: '', tokens: [], sel: new Set(), anchor: null, lb: null, imp: null, jobs: {} });
  $('#search').value = '';
  renderChips();
  S.config = await api('/api/config');
  await load();
  renderFoot();
}
function renderWelcome() {
  const box = $('#welcome');
  const recent = W.libs.recent || [];
  const cur = W.libs.current && W.libs.current.path;
  box.classList.toggle('no-side', !recent.length);
  const kids = [];
  if (recent.length) {
    kids.push(h('div', { class: 'w-side' },
      h('div', { class: 'side-top', 'data-drag': true }),
      h('div', { class: 'nav-head', style: 'padding:0 18px 6px', text: 'Recent Libraries' }),
      h('div', { class: 'w-list' }, recent.map(l => {
        const row = h('div', { class: 'w-lib' + (l.exists ? '' : ' missing') + (cur === l.path ? ' on' : ''), title: l.exists ? l.path : `${l.path}\nNot found. The drive may be unplugged.` },
          h('span', { class: 'ico', style: 'color:var(--accent);display:flex', html: icon('folder', 18, 1.8) }),
          h('div', { class: 'txt' }, h('b', { text: l.name }), l.exists ? h('span', {}, h('bdi', { text: l.path })) : h('span', { style: 'direction:ltr', text: 'Not found · ' + l.path })),
          cur === l.path ? null : h('button', { class: 'x', title: 'Remove from list', 'aria-label': `Remove ${l.name} from list`, text: '×', onclick: e => { e.stopPropagation(); forgetLib(l.path); } }));
        if (l.exists) row.addEventListener('click', () => (cur === l.path ? hideWelcome() : openLib(l.path)));
        return row;
      }))));
  }
  const top = h('div', { class: 'w-top', 'data-drag': true },
    W.canClose && W.libs.current ? h('button', { class: 'btn', text: 'Cancel', onclick: hideWelcome }) : null);
  const err = W.error ? h('div', { class: 'w-err', role: 'alert', text: W.error }) : null;
  let body;
  if (W.mode === 'create') {
    const name = h('input', { class: 'field', value: W.name, spellcheck: 'false', 'aria-label': 'Library name' });
    const sep = S.config.platform === 'windows' ? '\\' : '/';
    const target = () => (W.parent ? `Creates ${W.parent.replace(/[\\/]+$/, '')}${sep}${W.name.trim() || 'Library'}` : '');
    const sync = () => {
      const b = $('#wCreate'); if (b) b.disabled = W.busy || !W.parent || !W.name.trim();
      const hint = $('#wTarget'); if (hint) hint.textContent = target();
    };
    name.addEventListener('input', () => { W.name = name.value; sync(); });
    name.addEventListener('keydown', e => { if (e.key === 'Enter') createLib(); });
    const where = NATIVE
      ? h('div', { class: 'from-row' },
          h('span', { class: 'path', title: W.parent }, h('span', { html: icon('folder', 14, 2), style: 'color:var(--accent);display:flex' }), h('span', { text: W.parent || 'Choose a location' })),
          h('button', { class: 'btn', text: 'Choose…', onclick: () => chooseFolder(W.parent, p => { W.parent = p; renderWelcome(); }) }))
      : (() => { const i = h('input', { class: 'field', value: W.parent, placeholder: S.config.platform === 'windows' ? 'D:\\' : '/Volumes/Drive', spellcheck: 'false', 'aria-label': 'Location' }); i.addEventListener('input', () => { W.parent = i.value.trim(); sync(); }); i.addEventListener('keydown', e => { if (e.key === 'Enter') createLib(); }); return i; })();
    body = h('div', { class: 'w-body' }, err, h('div', { class: 'w-form' },
      h('h2', { text: 'Create New Library' }),
      h('div', { class: 'form' },
        h('label', { text: 'Name' }), name,
        h('label', { text: 'Location' }), h('div', {}, where, h('div', { class: 'hint', id: 'wTarget', text: target() }))),
      h('div', { class: 'sheet-buttons' },
        h('button', { class: 'btn', text: 'Back', onclick: () => { W.mode = 'home'; W.error = ''; renderWelcome(); } }),
        h('button', { class: 'btn primary', id: 'wCreate', text: 'Create', disabled: W.busy || !W.parent || !W.name.trim(), onclick: createLib }))));
    if (!document.activeElement || !document.activeElement.closest('#welcome')) setTimeout(() => name.focus(), 0);
  } else if (W.mode === 'open') { // browser only: no native folder picker
    const inp = h('input', { class: 'field', value: W.openPath, placeholder: S.config.platform === 'windows' ? 'D:\\library' : '/Volumes/Drive/library', spellcheck: 'false', 'aria-label': 'Folder' });
    inp.addEventListener('input', () => { W.openPath = inp.value.trim(); });
    inp.addEventListener('keydown', e => { if (e.key === 'Enter' && W.openPath) openLib(W.openPath); });
    body = h('div', { class: 'w-body' }, err, h('div', { class: 'w-form' },
      h('h2', { text: 'Open Folder as Library' }),
      h('div', { class: 'form' }, h('label', { text: 'Folder' }), h('div', {}, inp, h('div', { class: 'hint', text: 'Paste the full path of the folder.' }))),
      h('div', { class: 'sheet-buttons' },
        h('button', { class: 'btn', text: 'Back', onclick: () => { W.mode = 'home'; W.error = ''; renderWelcome(); } }),
        h('button', { class: 'btn primary', text: 'Open', disabled: W.busy, onclick: () => W.openPath && openLib(W.openPath) }))));
    setTimeout(() => inp.focus(), 0);
  } else {
    body = h('div', { class: 'w-body' },
      h('img', { class: 'w-icon', src: '/icon.png', alt: '' }),
      h('h1', { text: 'Librarian' }),
      h('p', { class: 'lede', text: W.libs.current ? `Open another library, or make a new one.` : 'Your photos and videos, sorted by month. Choose where your library lives.' }),
      err,
      h('div', { class: 'w-card' },
        h('div', { class: 'w-row' },
          h('div', { class: 'txt' }, h('b', { text: 'Create new library' }), h('span', { text: 'Make an empty library folder in a place you choose.' })),
          h('button', { class: 'btn primary', text: 'Create', onclick: () => { W.mode = 'create'; W.error = ''; renderWelcome(); } })),
        h('div', { class: 'w-row' },
          h('div', { class: 'txt' }, h('b', { text: 'Open folder as library' }), h('span', { text: 'Use a folder you already have. Librarian keeps its data in a hidden .librarian folder inside it.' })),
          h('button', { class: 'btn', text: 'Open', disabled: W.busy, onclick: () => chooseFolder(W.parent, openLib) }))));
  }
  box.replaceChildren(...kids, h('div', { class: 'w-main' }, top, body));
}
// ---- library switcher (popover from the sidebar's library name) ----
function closeSwitcher() { $('#switcher')?.remove(); document.removeEventListener('mousedown', switcherOutside, true); }
function switcherOutside(e) { if (!e.target.closest('#switcher, .lib-head')) closeSwitcher(); }
const parentOf = p => p.replace(/[\\/][^\\/]*[\\/]?$/, '') || p;
async function openSwitcher() {
  if ($('#switcher')) return closeSwitcher();
  let libs;
  try { libs = await api('/api/libraries'); } catch (e) { return toast(e.message, true); }
  const cur = libs.current && libs.current.path;
  const pop = h('div', { id: 'switcher', role: 'dialog', 'aria-label': 'Libraries' });
  const q = h('input', { type: 'text', placeholder: 'Search…', spellcheck: 'false', autocomplete: 'off', 'aria-label': 'Search libraries' });
  const list = h('div', { class: 'sw-list' });
  const renderList = () => {
    const term = q.value.trim().toLowerCase();
    const rows = libs.recent.filter(l => !term || l.path.toLowerCase().includes(term));
    list.replaceChildren(...(rows.length ? rows.map(l => {
      const row = h('div', { class: 'sw-lib' + (l.exists ? '' : ' missing'), title: l.exists ? l.path : `${l.path}\nNot found. The drive may be unplugged.` },
        h('img', { class: 'sw-ico', src: '/icon.png', alt: '' }),
        h('span', { class: 'nm', text: l.name }),
        h('span', { class: 'pth' }, h('bdi', { text: l.exists ? parentOf(l.path) : 'Not found' })),
        l.path === cur ? h('span', { class: 'chk', html: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>' }) : h('span', { class: 'chk' }),
        h('button', { class: 'more', 'aria-label': `More for ${l.name}`, text: '···', onclick: guarded(async e => {
          e.stopPropagation();
          const r = e.currentTarget.getBoundingClientRect();
          const id = await popupMenu([
            { id: 'reveal', label: S.config.platform === 'windows' ? 'Show in Explorer' : 'Show in Finder', disabled: !l.exists },
            { sep: true },
            { id: 'forget', label: 'Remove from List', disabled: l.path === cur },
          ], r.left, r.bottom + 4);
          if (id === 'reveal') await api('/api/libraries/reveal', { path: l.path });
          if (id === 'forget') { await api('/api/libraries/forget', { path: l.path }); libs = await api('/api/libraries'); renderList(); }
        }) }));
      if (l.exists) row.addEventListener('click', () => (l.path === cur ? closeSwitcher() : switchTo(l.path)));
      return row;
    }) : [h('div', { class: 'sw-none', text: 'No libraries match.' })]));
  };
  q.addEventListener('input', renderList);
  q.addEventListener('keydown', e => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeSwitcher(); }
    if (e.key === 'Enter') { const first = libs.recent.find(l => l.exists && l.path.toLowerCase().includes(q.value.trim().toLowerCase())); if (first && first.path !== cur) switchTo(first.path); }
  });
  const action = (ico, label, fn) => h('button', { class: 'sw-act', onclick: () => { closeSwitcher(); fn(); } }, h('span', { html: icon(ico, 18, 1.7) }), label);
  pop.append(
    h('div', { class: 'sw-search' }, h('span', { html: icon('search', 17, 2) }), q, h('button', { class: 'x', 'aria-label': 'Close', onclick: closeSwitcher, html: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>' })),
    list,
    h('div', { class: 'sw-actions' },
      action('newlib', 'Create Library…', createLibraryFlow),
      action('folder', 'Switch Library…', switchLibraryFlow),
      action('reload', 'Empty Cache and Reload', emptyCache)));
  document.body.append(pop);
  const r = $('.lib-head').getBoundingClientRect();
  pop.style.left = `${r.left}px`;
  pop.style.top = `${r.bottom + 6}px`;
  renderList();
  setTimeout(() => { q.focus(); document.addEventListener('mousedown', switcherOutside, true); });
}
const switchTo = guarded(async path => {
  if (S.imp && S.imp.running) return toast('Wait for the import to finish first.', true);
  closeSwitcher();
  await api('/api/libraries/open', { path });
  await enterLibrary();
});
const createLibraryFlow = guarded(async () => {
  const name = (prompt('Name for the new library:', 'Library') || '').trim();
  if (!name) return;
  let parent;
  parent = await pickFolder(S.config.library ? parentOf(S.config.library) : '', 'Choose where to create the library');
  if (!parent) return;
  await api('/api/libraries/create', { parent, name });
  await enterLibrary();
});
const switchLibraryFlow = guarded(async () => {
  let path;
  path = await pickFolder(S.config.library ? parentOf(S.config.library) : '', 'Choose a folder to open as a library');
  if (path) await switchTo(path);
});
const emptyCache = guarded(async () => {
  if (!confirm('Empty the cache and reload? Thumbnails and previews are deleted and made again. Your photos, videos and tags are not touched.')) return;
  const r = await api('/api/cache/clear', {});
  S.config.cache = r.cache;
  renderAll(true);
  toast('Cache emptied. Making thumbnails again…');
});

// ============ phone ============
// A phone plugged in over USB shows in the sidebar. Its page lists what's
// already safely in the library (same name and exact size, on the drive) and
// deletes those from the phone; everything else stays there.
const deviceOf = id => S.devices.find(d => d.id === id);
const deviceIcon = d => (d.kind === 'iPhone' || d.kind === 'iPad' ? 'phone' : 'camera');
function noteDevices(list) {
  const was = S.devices;
  S.devices = list;
  const key = ds => ds.map(d => `${d.id}|${d.name}|${d.state}|${d.total}`).join(',');
  if (key(was) !== key(list)) renderNav();
  for (const old of was) {
    const now = list.find(d => d.id === old.id);
    if (old.deleting && !now?.deleting) {
      const ok = (now || old).deleted, bad = (now || old).failed;
      toast(bad ? `Deleted ${plural(ok, 'item')} from ${old.name}. ${plural(bad, 'item')} couldn’t be deleted.` : `Deleted ${plural(ok, 'item')} from ${old.name}.`, !!bad);
    }
  }
  if (S.view.type === 'device' && (key(was) !== key(list) || list.some(d => d.deleting) || was.some(d => d.deleting))) renderPhone(false);
}
let phoneShown = '';
async function renderPhone(fresh) {
  const grid = $('#grid');
  S.order = []; S.groups = [];
  let P;
  const id = S.view.id;
  try { P = await api(`/api/phone?id=${encodeURIComponent(id)}`); } catch { return; }
  if (S.view.type !== 'device' || S.view.id !== id) return;
  S.phoneInfo = P;
  renderInspector();
  const sig = JSON.stringify(P);
  if (!fresh && sig === phoneShown) return;
  phoneShown = sig;
  const name = P.name || 'Phone';
  const head = h('div', { class: 'month-head' }, h('h2', { text: name }), h('span', { class: 'meta', text: P.state === 'ready' ? plural(P.total, 'photo and video', 'photos and videos') : '' }));
  const page = (...kids) => grid.replaceChildren(h('section', { class: 'phone-page' }, head, ...kids));
  const msg = (title, text) => page(h('div', { class: 'empty' }, h('h3', { text: title }), text));
  if (!P.supported) return msg('Not Available Here', 'Devices work in the Mac app for now.');
  if (P.state === 'gone') return msg('Not Connected', 'Plug it back in with a cable to see it here.');
  if (P.state === 'opening') return msg('Connecting…', `Connecting to ${name}.`);
  if (P.state === 'locked') return msg('Unlock Your iPhone', 'Unlock it, and if it asks, tap Trust and enter your passcode.');
  if (P.state === 'listing') return msg('Reading the Phone…', `Getting the list of photos and videos on ${name}. This can take a minute with a lot of them.`);
  if (P.state === 'error') return msg('Couldn’t Read the Phone', P.error || 'Unplug it and plug it back in.');

  const rest = P.rest || [];
  const stat = (n, label, cls = '') => h('div', { class: `ph-stat ${cls}` }, h('b', { text: n.toLocaleString() }), h('span', { text: label }));
  const stats = h('div', { class: 'ph-stats' },
    stat(P.safe, 'already in your library', 'ok'), stat(rest.length, 'not in your library', rest.length ? 'warn' : ''), stat(P.total, `on ${name}`));
  let action;
  if (P.deleting) {
    const done = P.deleted + P.failed, pct = P.deleteTotal ? Math.round(done / P.deleteTotal * 100) : 0;
    action = h('div', { class: 'ph-progress' }, h('div', { class: 'bar' }, h('div', { style: `width:${pct}%` })),
      h('span', { text: `Deleting ${done.toLocaleString()} of ${P.deleteTotal.toLocaleString()} from ${name}…` }));
  } else if (!P.canDelete) {
    action = h('p', { class: 'ph-note warn', text: `${name} doesn’t allow deleting over the cable. ${P.apple ? 'On an iPhone that usually means iCloud Photos is on (Settings → your name → iCloud → Photos). You can still delete on the phone itself.' : 'You can still delete on the camera itself.'}` });
  } else {
    action = h('div', { class: 'ph-action' },
      h('button', { class: 'btn danger', disabled: !P.safe, onclick: () => deleteFromPhone(P), text: P.safe ? `Delete ${plural(P.safe, 'Item')} from ${name}…` : 'Nothing to Delete' }),
      h('span', { class: 'meta', text: P.safe ? `frees about ${fmtBytes(P.safeBytes)} on the ${P.apple ? 'phone' : 'camera'}` : '' }));
  }
  const how = h('p', { class: 'ph-note', text: `Only items with the same name and exact size as a file in your library, found on the drive just now, are deleted. Everything else stays on the ${P.apple ? 'phone' : 'camera'}.${P.apple ? ' Live Photos and edited copies count only when every part of them is in the library.' : ''}` });
  const list = rest.length ? h('div', { class: 'ph-rest' },
    h('h3', { text: `Not in your library (${rest.length.toLocaleString()})` }),
    h('p', { class: 'ph-note', text: `These stay on the ${P.apple ? 'phone' : 'camera'}. Import them first if you want them deleted too.` }),
    h('div', { class: 'ph-table' }, rest.slice(0, 500).map(it => h('div', { class: 'row' },
      h('span', { class: 'n', text: it.n }), h('span', { text: it.c ? new Date(it.c * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : '' }),
      h('span', { text: fmtBytes(it.s) }), h('span', { class: 'why', text: it.why || '' })))),
    rest.length > 500 ? h('p', { class: 'ph-note', text: `and ${(rest.length - 500).toLocaleString()} more` }) : null) : null;
  page(stats, action, how, list);
}
const deleteFromPhone = guarded(async P => {
  const name = P.name || 'the device', where = P.apple ? 'phone' : 'camera';
  if (!confirm(`Delete ${plural(P.safe, 'photo or video', 'photos and videos')} from ${name}?\n\nEach one is in your library (same name and size, checked on the drive). The ${plural(rest_(P), 'item')} not in your library stay on the ${where}.\n\nThis can’t be undone from here${P.apple ? ', and they may not go to Recently Deleted on the phone' : ''}.`)) return;
  await api('/api/phone/delete', { id: P.id, count: P.safe });
  toast(`Deleting ${plural(P.safe, 'item')} from ${name}…`);
  renderPhone(true);
});
const rest_ = P => (P.rest || []).length;

// ============ status ============
async function pollStatus() {
  for (;;) {
    if (!S.config.library || welcomeOpen() && !W.libs.current) { await sleep(1500); continue; }
    try {
      const st = await api('/api/status');
      const wasScanning = S.jobs.scan?.running, wasPreparing = S.jobs.autotag?.running, wasTagging = S.tagging || 0, wasCulling = S.jobs.cull?.running;
      S.jobs = st.jobs; S.free = st.free; S.ffmpeg = st.ffmpeg; S.tagging = st.tagging || 0;
      noteDevices(st.devices || []);
      renderFoot();
      // new auto tags arrive when a batch ends or a small run finishes
      if ((wasScanning && !st.jobs.scan?.running) || S.tagging < wasTagging || (wasPreparing && !st.jobs.autotag?.running)) await load();
      if (wasCulling && !st.jobs.cull?.running) {
        await load();
        const res = st.jobs.cull?.result;
        if (st.jobs.cull?.error) toast(st.jobs.cull.error);
        else if (res) toast(`${plural(res.picks, 'pick')}, ${plural(res.rejects, 'reject')}. See Picks and Rejects in Smart Folders.`);
      }
    } catch {
      $('#sideFoot').replaceChildren(h('div', { class: 'warn', text: 'Lost connection to Librarian.' }));
    }
    await sleep(1500);
  }
}

// ============ commands & keys ============
function setZoom(px) {
  S.tile = Math.max(90, Math.min(320, px));
  localStorage.setItem('tile2', S.tile);
  document.documentElement.style.setProperty('--tile', `${S.tile}px`);
  const z = $('#zoom');
  z.value = S.tile;
  z.style.setProperty('--fill', `${((S.tile - 90) / (320 - 90)) * 100}%`);
}
const COMMANDS = {
  import: () => { if (!welcomeOpen()) openImport(); },
  libraries: () => { if (!welcomeOpen()) openSwitcher(); },
  rescan: guarded(async () => { await api('/api/scan', {}); toast('Looking for new files…'); }),
  find: () => { if (S.lb === null) { $('#search').focus(); $('#search').select(); } },
  sidebar: () => toggleSidebar(),
  inspector: () => toggleInspector(),
  zoomIn: () => setZoom(S.tile + 30),
  zoomOut: () => setZoom(S.tile - 30),
};
window.librarian = { command: name => COMMANDS[name] && COMMANDS[name]() };

function onKey(e) {
  const typing = e.target.matches('input, textarea, select');
  const mod = e.metaKey || e.ctrlKey;
  if (mod && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'z' && !typing && !e.target.isContentEditable && !welcomeOpen() && !$('#sheet:not([hidden])')) { e.preventDefault(); return undo(); }
  if (!NATIVE && mod) {
    const k = e.key.toLowerCase();
    if (k === 'i' && e.shiftKey) { e.preventDefault(); return COMMANDS.import(); }
    if (k === 'i') { e.preventDefault(); return COMMANDS.inspector(); }
    if (k === 'f') { e.preventDefault(); return COMMANDS.find(); }
    if (k === '=' || k === '+') { e.preventDefault(); return COMMANDS.zoomIn(); }
    if (k === '-') { e.preventDefault(); return COMMANDS.zoomOut(); }
  }
  if ($('#switcher') && e.key === 'Escape') { e.preventDefault(); return closeSwitcher(); }
  if (welcomeOpen()) {
    if (e.key === 'Escape' && W.canClose && W.libs.current) { e.preventDefault(); hideWelcome(); }
    return;
  }
  if (!NATIVE && mod && e.key.toLowerCase() === 'o') { e.preventDefault(); return COMMANDS.libraries(); }
  if (S.imp) { if (e.key === 'Escape' && !typing) { e.preventDefault(); closeImport(); } return; }
  if (S.ag) { if (e.key === 'Escape') { e.preventDefault(); closeAutoTag(); } return; }
  if (S.smartEdit) { if (e.key === 'Escape') { e.preventDefault(); closeSmart(); } return; }
  if (S.lb !== null) {
    if (typing) return;
    const vp = VP && VP.f.id === S.lb && VP.el.isConnected ? VP : null;
    if (vp && !mod && [' ', 'k', 'j', 'l', 'm', 'f'].includes(e.key.toLowerCase())) {
      e.preventDefault();
      const k = e.key.toLowerCase();
      if (k === ' ' || k === 'k') vp.toggle(); else if (k === 'j') vp.nudge(-10); else if (k === 'l') vp.nudge(10); else if (k === 'm') vp.mute(); else vp.full();
      return;
    }
    if (vp && e.shiftKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) { e.preventDefault(); vp.nudge(e.key === 'ArrowLeft' ? -5 : 5); return; }
    if (e.key === 'Escape' && document.fullscreenElement) return;
    if (e.key === 'Escape' || e.key === ' ') { e.preventDefault(); closeViewer(); }
    else if (e.key === 'ArrowRight') { e.preventDefault(); stepViewer(1); }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); stepViewer(-1); }
    else if (!mod && e.key.toLowerCase() === 'i') { S.lbInfo = !S.lbInfo; renderViewer(false); }
    else if (e.key === 'Backspace' || e.key === 'Delete') { e.preventDefault(); trashOpen(); }
    else if (!mod && e.key.toLowerCase() === 'x') { e.preventDefault(); toggleMark(); }
    else if (!mod && e.key.toLowerCase() === 'r') { e.preventDefault(); turnItems([S.lb], e.shiftKey ? -90 : 90); }
    else if (!mod && e.key.toLowerCase() === 'l') { const b = $('#viewer .v-media'); if (b?._live) { e.preventDefault(); b._live(); } }
    return;
  }
  if (typing) { if (e.key === 'Escape') e.target.blur(); return; }
  if (S.view.type === 'tags') {
    if ((e.key === 'Backspace' || e.key === 'Delete') && S.tagSel.size) { e.preventDefault(); return deleteSelectedTags(); }
    if (mod && e.key.toLowerCase() === 'a') { e.preventDefault(); S.tagSel = new Set([...$$('#grid .tag-card')].map(c => +c.dataset.tag)); return syncTagSel(); }
    if (e.key === 'Escape' && S.tagSel.size && !S.q) { S.tagSel.clear(); return syncTagSel(); }
    if (e.key === 'Enter' && S.tagSel.size === 1) { e.preventDefault(); return setView({ type: 'tag', id: [...S.tagSel][0] }); }
  }
  if (e.key === '/') { e.preventDefault(); COMMANDS.find(); }
  else if (e.key === 'Escape') { if (S.q) { $('#search').value = ''; S.q = ''; renderGrid(false); renderToolbar(); } else select([]); }
  else if (mod && e.key.toLowerCase() === 'a') { e.preventDefault(); select(S.order); }
  else if ((e.key === 'Backspace' || e.key === 'Delete') && S.sel.size) { e.preventDefault(); setTrash([...S.sel], S.view.type !== 'trash'); }
  else if (mod && e.key === '[') { e.preventDefault(); go(-1); }
  else if (mod && e.key === ']') { e.preventDefault(); go(1); }
  else if ((e.key === ' ' || e.key === 'Enter') && S.anchor !== null) { e.preventDefault(); openViewer(S.sel.size > 1 ? S.order.find(x => S.sel.has(x)) : S.anchor); }
  else if (e.key.startsWith('Arrow')) { e.preventDefault(); moveSel(e.key, e.shiftKey); }
  else if (!mod && e.key.toLowerCase() === 't' && S.sel.size) { e.preventDefault(); focusTagInput(); }
  else if (!mod && e.key.toLowerCase() === 'r' && S.sel.size && S.view.type !== 'trash') { e.preventDefault(); turnItems([...S.sel], e.shiftKey ? -90 : 90); }
  else if (!mod && e.key.toLowerCase() === 'h' && S.view.type === 'places') { e.preventDefault(); globeHome(); }
}

function wire() {
  $('#btnSidebar').innerHTML = icon('sidebar');
  $('#btnSidebar').addEventListener('click', () => toggleSidebar(false));
  $('#btnBack').innerHTML = icon('back', 18, 2);
  $('#btnFwd').innerHTML = icon('fwd', 18, 2);
  $('#btnBack').addEventListener('click', () => go(-1));
  $('#btnFwd').addEventListener('click', () => go(1));
  $('#searchIcon').innerHTML = icon('search', 14, 2);
  $('#btnInspector').innerHTML = icon('inspector');
  $('#btnInspector').addEventListener('click', () => toggleInspector());
  $('#btnAdd').innerHTML = icon('plus', 19, 1.7);
  $('#btnAdd').addEventListener('click', async e => {
    const r = e.currentTarget.getBoundingClientRect();
    const id = await popupMenu([{ id: 'media', label: 'Import Photos & Videos…' }, { id: 'tracks', label: 'GPS Tracks…' }], r.left, r.bottom + 4);
    if (id === 'media') openImport();
    else if (id === 'tracks') openTracks();
  });
  $('#btnView').innerHTML = icon('sort');
  $('#btnView').title = 'Sort';
  $('#zoomSmall').innerHTML = icon('image', 12, 2);
  $('#zoomLarge').innerHTML = icon('image', 17, 1.7);
  $('#zoom').addEventListener('input', e => setZoom(+e.target.value));
  $('#btnView').addEventListener('click', guarded(async () => {
    const r = $('#btnView').getBoundingClientRect();
    const id = await popupMenu([
      { id: 'new', label: 'Newest First', checked: !S.asc }, { id: 'old', label: 'Oldest First', checked: S.asc },
    ], r.right - 160, r.bottom + 4);
    if (!id) return;
    S.asc = id === 'old';
    localStorage.setItem('asc', S.asc ? '1' : '0');
    renderGrid(false);
  }));
  wireSearch();

  const grid = $('#grid');
  grid.addEventListener('mousedown', e => {
    if (e.button !== 0) return;
    if (S.view.type === 'tags') {
      if (e.target.closest('button, .month-head')) return;
      e.preventDefault(); // no text selection while dragging a box
      return tagMarquee(e);
    }
    const t = e.target.closest('.tile');
    if (t) clickSelect(+t.dataset.id, e);
    else if (!e.target.closest('.month-head')) select([]);
  });
  grid.addEventListener('dblclick', e => { const t = e.target.closest('.tile'); if (t) openViewer(+t.dataset.id); });
  grid.addEventListener('contextmenu', e => { const t = e.target.closest('.tile'); if (t) itemMenu(e, +t.dataset.id); });

  document.addEventListener('keydown', onKey);
  // No browser context menu outside text fields.
  document.addEventListener('contextmenu', e => { if (!e.defaultPrevented && !e.target.matches('input, textarea')) e.preventDefault(); });
  // Drag the window from toolbars, like a title bar.
  const draggable = e => e.target.closest('[data-drag]') && !e.target.closest('button, input, select, textarea, a, label, .seg, video');
  document.addEventListener('mousedown', e => { if (NATIVE && e.button === 0 && e.detail === 1 && draggable(e)) nat({ cmd: 'drag' }); });
  document.addEventListener('dblclick', e => { if (NATIVE && draggable(e)) nat({ cmd: 'zoom' }); });
  $('#sheetShade').addEventListener('mousedown', () => (S.imp ? closeImport() : closeSmart()));
}

(async function main() {
  setZoom(S.tile);
  if (NATIVE) nat({ cmd: 'videoClose' }).catch(() => {}); // a video left playing before a reload
  if (localStorage.getItem('inspector') === '0') toggleInspector(false);
  if (localStorage.getItem('sidebar') === '0') toggleSidebar(false);
  wire();
  try {
    S.config = await api('/api/config');
    if (!S.config.library) await showWelcome(false);
    else await load();
  } catch (e) {
    $('#grid').replaceChildren(h('div', { class: 'empty' }, h('h3', { text: 'Couldn’t Load the Library' }), e.message));
  }
  pollStatus();
})();
