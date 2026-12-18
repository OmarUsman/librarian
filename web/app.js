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
const plural = (n, w) => `${n.toLocaleString()} ${w}${n === 1 ? '' : 's'}`;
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
  all: 'M4 8h12v12H4zM8 4h12v12',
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
  folder: 'M3 7h6l2 2h10v10H3z',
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
  files: [], byId: new Map(), tags: new Map(), config: {}, jobs: {}, free: 0,
  view: { type: 'all', id: null }, hist: [{ type: 'all', id: null }], hpos: 0,
  kind: '', q: '', asc: localStorage.getItem('asc') === '1',
  sel: new Set(), anchor: null, order: [], groups: [],
  lb: null, lbInfo: localStorage.getItem('lbInfo') !== '0',
  tile: +localStorage.getItem('tile2') || 140,
  imp: null,
};
const tagsOf = (f, kind) => f.t.map(id => S.tags.get(id)).filter(t => t && (!kind || t.kind === kind));
const tripOf = f => tagsOf(f, 'trip')[0] || null;
const trips = () => [...S.tags.values()].filter(t => t.kind === 'trip');
const userTags = () => [...S.tags.values()].filter(t => t.kind === 'tag').sort((a, b) => a.name.localeCompare(b.name));
const TAG_COLORS = ['#ff9f0a', '#bf5af2', '#30d158', '#64d2ff', '#ff375f', '#ffd60a', '#5e5ce6', '#ac8e68'];
const RECENT_MS = 30 * 864e5;
function hay(f) {
  if (!f._h) f._h = [f.n, f.p, f.d, f.no, ...tagsOf(f).map(t => t.name)].join(' ').toLowerCase();
  return f._h;
}

async function load() {
  const [files, tags] = await Promise.all([api('/api/files'), api('/api/tags')]);
  S.files = files;
  S.byId = new Map(files.map(f => [f.id, f]));
  S.tags = new Map(tags.map(t => [t.id, t]));
  // per-trip cover and date range
  for (const t of S.tags.values()) { t.first = ''; t.last = ''; t.cover = null; }
  const sorted = files.slice().sort((a, b) => (a.d || '9').localeCompare(b.d || '9'));
  for (const f of sorted) for (const t of tagsOf(f)) {
    if (f.d) { if (!t.first) t.first = f.d; t.last = f.d; }
    if (!t.cover || (S.byId.get(t.cover).k !== 'photo' && f.k === 'photo')) t.cover = f.id;
  }
  for (const id of [...S.sel]) if (!S.byId.has(id)) S.sel.delete(id);
  if ((S.view.type === 'trip' || S.view.type === 'tag') && !S.tags.has(S.view.id)) S.view = { type: 'all', id: null };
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
const VIEWS = {
  all: { title: 'All Items', icon: 'all', test: () => true },
  favorites: { title: 'Favorites', icon: 'star', test: f => f.r > 0 },
  recent: { title: 'Recently Added', icon: 'clock', test: f => f.a * 1000 > Date.now() - RECENT_MS },
  notrip: { title: 'Not in a Trip', icon: 'map', test: f => !tripOf(f) },
  untagged: { title: 'Untagged', icon: 'tag', test: f => !tagsOf(f, 'tag').length },
  undated: { title: 'No Date', icon: 'calendar', test: f => !f.d },
};
function viewTitle(v = S.view) {
  if (v.type === 'trip' || v.type === 'tag') return S.tags.get(v.id)?.name || '';
  return VIEWS[v.type].title;
}
function inView(f, v = S.view) {
  if (v.type === 'trip' || v.type === 'tag') return f.t.includes(v.id);
  return VIEWS[v.type].test(f);
}
function matches(f) {
  if (S.kind && f.k !== S.kind) return false;
  if (!inView(f)) return false;
  if (S.q) { const hs = hay(f); for (const term of S.q.split(/\s+/)) if (term && !hs.includes(term)) return false; }
  return true;
}
function compare(a, b) {
  const r = (a.d || '').localeCompare(b.d || '') || (a.tk || '').localeCompare(b.tk || '') || a.n.localeCompare(b.n);
  return S.asc ? r : -r;
}
function setView(v, push = true) {
  if (v.type === S.view.type && v.id === S.view.id) return;
  S.view = v;
  if (push) { S.hist = S.hist.slice(0, S.hpos + 1); S.hist.push(v); S.hpos = S.hist.length - 1; }
  S.sel.clear(); S.anchor = null;
  renderNav(); renderGrid(false); renderToolbar(); renderInspector();
}
function go(delta) {
  const p = S.hpos + delta;
  if (p < 0 || p >= S.hist.length) return;
  S.hpos = p;
  const v = S.hist[p];
  if (v.id !== null && !S.tags.has(v.id)) return;
  setView(v, false);
}

// ============ sidebar ============
function renderNav() {
  const nav = $('#nav');
  const counts = {};
  for (const k of Object.keys(VIEWS)) counts[k] = 0;
  for (const f of S.files) for (const [k, v] of Object.entries(VIEWS)) if (v.test(f)) counts[k]++;
  const on = v => S.view.type === v.type && S.view.id === v.id;
  const item = (v, label, count, lead, cls = '') => {
    const el = h('div', { class: `nav-item ${cls}${on(v) ? ' on' : ''}`, title: label }, lead, h('span', { class: 'label', text: label }), h('span', { class: 'count', text: count.toLocaleString() }));
    el.addEventListener('click', () => setView(v));
    return el;
  };
  const kids = [h('div', { class: 'nav-head', text: 'Library' })];
  for (const k of ['all', 'favorites', 'recent', 'notrip', 'untagged', 'undated']) {
    if (k === 'undated' && !counts[k]) continue;
    kids.push(item({ type: k, id: null }, VIEWS[k].title, counts[k], h('span', { class: 'ico', html: icon(VIEWS[k].icon, 16) })));
  }
  kids.push(h('div', { class: 'nav-head', text: 'Trips' }));
  const ts = trips().sort((a, b) => (b.first || '').localeCompare(a.first || '') || a.name.localeCompare(b.name));
  if (!ts.length) kids.push(h('div', { class: 'nav-empty', text: 'Select items, then choose Move to Trip.' }));
  for (const t of ts) {
    const cover = t.cover ? h('img', { class: 'cover', src: `/thumb/${t.cover}?v=${S.byId.get(t.cover).m}`, alt: '', loading: 'lazy' }) : h('span', { class: 'cover' });
    const el = item({ type: 'trip', id: t.id }, t.name, t.count, cover, 'trip');
    el.addEventListener('contextmenu', e => tagMenu(e, t));
    kids.push(el);
  }
  kids.push(h('div', { class: 'nav-head', text: 'Tags' }));
  const tg = userTags();
  if (!tg.length) kids.push(h('div', { class: 'nav-empty', text: 'Tags you add show here.' }));
  for (const t of tg) {
    const el = item({ type: 'tag', id: t.id }, t.name, t.count, h('span', { class: 'dot', style: `background:${TAG_COLORS[t.id % TAG_COLORS.length]}` }));
    el.addEventListener('contextmenu', e => tagMenu(e, t));
    kids.push(el);
  }
  nav.replaceChildren(...kids);
}
const tagMenu = guarded(async (e, t) => {
  e.preventDefault();
  const word = t.kind === 'trip' ? 'Trip' : 'Tag';
  const id = await popupMenu([{ id: 'rename', label: `Rename ${word}…` }, { sep: true }, { id: 'delete', label: `Delete ${word}…` }], e.clientX, e.clientY);
  if (id === 'rename') {
    const name = prompt(`Rename “${t.name}” to:`, t.name);
    if (!name || name.trim() === t.name) return;
    await api('/api/tags/rename', { id: t.id, name: name.trim() });
    await load();
  } else if (id === 'delete') {
    if (!confirm(`Delete the ${word.toLowerCase()} “${t.name}”? Its ${plural(t.count, 'item')} stay in the library.`)) return;
    await api('/api/tags/delete', { id: t.id });
    await load();
  }
});
function renderFoot() {
  const foot = $('#sideFoot');
  const kids = [];
  const j = ['import', 'scan', 'thumbs'].map(k => S.jobs[k]).find(x => x && x.running);
  if (j) {
    const label = { 'Building thumbnails': 'Making thumbnails' }[j.label] || j.label;
    kids.push(h('div', { class: 'row' }, h('span', { text: label }), j.total ? h('span', { text: `${j.done.toLocaleString()} of ${j.total.toLocaleString()}` }) : null));
    kids.push(h('div', { class: 'bar' }, h('div', { style: `width:${j.total ? Math.round((j.done / j.total) * 100) : 5}%` })));
  }
  if (S.ffmpeg === false) kids.push(h('div', { class: 'warn', text: 'ffmpeg not found: no thumbnails or previews' }));
  kids.push(h('div', { text: S.free ? `Storage · ${fmtBytes(S.free)} free` : 'Storage' }));
  foot.replaceChildren(...kids);
}

// ============ toolbar ============
function renderToolbar() {
  const list = S.order.map(id => S.byId.get(id));
  const days = list.map(f => f.d).filter(Boolean).sort();
  $('#viewTitle').textContent = viewTitle();
  const sub = [fmtRange(days[0], days[days.length - 1]), plural(list.length, 'item')].filter(Boolean).join(' · ');
  $('#viewSub').textContent = S.sel.size > 1 ? `${S.sel.size.toLocaleString()} of ${sub}` : sub;
  $('#btnBack').disabled = S.hpos === 0;
  $('#btnFwd').disabled = S.hpos >= S.hist.length - 1;
  document.title = viewTitle();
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
function renderGrid(keepScroll) {
  const grid = $('#grid');
  const anchor = keepScroll ? gridAnchor() : null;
  const list = S.files.filter(matches).sort(compare);
  S.order = list.map(f => f.id);
  const groups = new Map();
  for (const f of list) {
    const k = f.d ? f.d.slice(0, 7) : 'undated';
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(f);
  }
  S.groups = [...groups.keys()];
  const frag = document.createDocumentFragment();
  for (const [k, fs] of groups) {
    const photos = fs.filter(f => f.k === 'photo').length, videos = fs.length - photos;
    const meta = [photos && plural(photos, 'photo'), videos && plural(videos, 'video')].filter(Boolean).join(' · ');
    const tiles = h('div', { class: 'tiles' });
    for (const f of fs) tiles.append(tile(f));
    frag.append(h('section', { class: 'month', 'data-month': k },
      h('div', { class: 'month-head' }, h('h2', { text: monthTitle(k) }), h('span', { class: 'meta', text: meta })), tiles));
  }
  grid.replaceChildren();
  if (!list.length) {
    grid.append(S.files.length
      ? h('div', { class: 'empty' }, h('h3', { text: S.q ? 'No Results' : 'Nothing Here' }), S.q ? `Nothing matches “${$('#search').value}”.` : 'There are no items in this view.')
      : h('div', { class: 'empty' }, h('h3', { text: 'Your Library Is Empty' }), 'Choose File › Import to add photos and videos.'));
  }
  grid.append(frag);
  grid.scrollTop = 0;
  const target = anchor && $(`#grid .tile[data-id="${anchor.id}"]`);
  if (target) grid.scrollTop = target.getBoundingClientRect().top - grid.getBoundingClientRect().top - anchor.offset;
  renderScrubber();
}
function tile(f) {
  const el = h('div', { class: 'tile' + (S.sel.has(f.id) ? ' sel' : ''), 'data-id': f.id, 'data-ext': ext(f.n).toUpperCase(), title: f.n });
  const img = h('img', { loading: 'lazy', decoding: 'async', alt: '', draggable: 'false' });
  img.onerror = () => { el.classList.add('broken'); img.remove(); };
  img.src = `/thumb/${f.id}?v=${f.m}`;
  el.append(img);
  if (f.k === 'video') el.append(h('span', { class: 'dur', text: fmtDur(f.du) }));
  if (f.r) el.append(h('span', { class: 'stars', text: '★'.repeat(f.r) }));
  return el;
}
function renderScrubber() {
  const sc = $('#scrubber');
  const keys = S.groups.filter(k => k !== 'undated');
  const max = Math.max(1, Math.floor((sc.clientHeight || 600) / 21));
  const step = Math.max(1, Math.ceil((keys.length + 2) / max));
  const kids = [];
  let year = keys[0] && keys[0].slice(0, 4);
  keys.forEach((k, i) => {
    const y = k.slice(0, 4);
    const label = y !== year ? y : MONTHS[+k.slice(5, 7) - 1].slice(0, 3).toUpperCase();
    const newYear = y !== year;
    year = y;
    if (!newYear && i % step && i !== 0) return;
    kids.push(h('button', { 'data-month': k, text: label, title: monthTitle(k), onclick: () => jumpTo(k) }));
  });
  sc.replaceChildren(...(keys.length > 1 ? kids : []));
  syncScrubber();
}
function jumpTo(k) {
  const sec = $(`#grid .month[data-month="${k}"]`);
  if (sec) $('#grid').scrollTop = sec.offsetTop;
}
function syncScrubber() {
  const grid = $('#grid');
  let cur = null;
  for (const sec of $$('#grid .month')) { if (sec.offsetTop <= grid.scrollTop + 60) cur = sec.dataset.month; else break; }
  cur = cur || S.groups[0];
  let lit = null;
  for (const b of $$('#scrubber button')) { if (b.dataset.month <= cur === !S.asc || b.dataset.month === cur) lit = lit || b; }
  const btns = $$('#scrubber button');
  // light the last button at or before the current month in display order
  let pick = null;
  for (const b of btns) { const idx = S.groups.indexOf(b.dataset.month); if (idx <= S.groups.indexOf(cur)) pick = b; }
  btns.forEach(b => b.classList.toggle('on', b === (pick || btns[0])));
}

// ============ selection ============
function syncSel() {
  for (const t of $$('#grid .tile')) t.classList.toggle('sel', S.sel.has(+t.dataset.id));
  renderToolbar();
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
const setRating = guarded(async (ids, r) => {
  await api('/api/files/update', { ids, rating: r });
  for (const id of ids) { const f = S.byId.get(id); if (f) f.r = r; }
  renderNav(); renderGrid(true); renderInspector();
  if (S.lb !== null) renderViewer();
});
const setTrip = guarded(async (ids, name) => {
  await api('/api/trip', { ids, name });
  await load();
  toast(name ? `Moved ${plural(ids.length, 'item')} to ${name}` : `Removed ${plural(ids.length, 'item')} from trip`);
});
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
function newTripName() {
  const name = prompt('New trip name:', '');
  return name && name.trim();
}
function tripMenuItems(current) {
  const ts = trips().sort((a, b) => (b.first || '').localeCompare(a.first || ''));
  return [...ts.map(t => ({ id: 'trip:' + t.name, label: t.name, checked: current === t.name })),
    ...(ts.length ? [{ sep: true }] : []), { id: 'newtrip', label: 'New Trip…' }];
}
async function applyTripChoice(ids, id) {
  if (!id) return;
  if (id === 'none') return setTrip(ids, '');
  if (id === 'newtrip') { const n = newTripName(); if (n) await setTrip(ids, n); return; }
  if (id.startsWith('trip:')) await setTrip(ids, id.slice(5));
}

// ============ context menu on items ============
const itemMenu = guarded(async (e, id) => {
  e.preventDefault();
  if (!S.sel.has(id)) select([id], id);
  const files = selectedFiles();
  const ids = files.map(f => f.id);
  const ratings = new Set(files.map(f => f.r));
  const cur = ratings.size === 1 ? files[0].r : -1;
  const tripNames = new Set(files.map(f => tripOf(f)?.name || ''));
  const curTrip = tripNames.size === 1 ? [...tripNames][0] : null;
  const many = files.length > 1;
  const choice = await popupMenu([
    { id: 'open', label: 'Open', key: ' ', disabled: many },
    { id: 'reveal', label: NATIVE || S.config.platform === 'darwin' ? 'Show in Finder' : 'Show in Folder' },
    { sep: true },
    { id: 'rate', label: 'Rate', items: [5, 4, 3, 2, 1].map(n => ({ id: 'r' + n, label: '★'.repeat(n), checked: cur === n })).concat([{ sep: true }, { id: 'r0', label: 'No Rating', checked: cur === 0 }]) },
    { id: 'tags', label: 'Add Tags…', key: 't' },
    { id: 'trip', label: 'Move to Trip', items: tripMenuItems(curTrip) },
    ...([...tripNames].some(Boolean) ? [{ id: 'none', label: 'Remove from Trip' }] : []),
    { sep: true },
    { id: 'copy', label: many ? 'Copy Paths' : 'Copy Path', key: 'c', mods: 'cmd+alt' },
  ], e.clientX, e.clientY);
  if (!choice) return;
  if (choice === 'open') openViewer(id);
  else if (choice === 'reveal') reveal(ids[0]);
  else if (/^r\d$/.test(choice)) setRating(ids, +choice[1]);
  else if (choice === 'tags') focusTagInput();
  else if (choice === 'copy') {
    const sep = S.config.platform === 'windows' ? '\\' : '/';
    const text = files.map(f => S.config.library + sep + f.p.split('/').join(sep)).join('\n');
    if (NATIVE) await nat({ cmd: 'copy', text }); else await navigator.clipboard.writeText(text);
    toast(many ? 'Paths copied' : 'Path copied');
  } else await applyTripChoice(ids, choice);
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
    img.src = `/thumb/${one.id}?v=${one.m}`;
    kids.push(img, h('div', {}, h('div', { class: 'insp-name selectable', text: one.n }), h('div', { class: 'insp-sub', text: fmtLong(one) })));
  } else {
    kids.push(h('div', { class: 'insp-mosaic' }, files.slice(0, 9).map(f => h('img', { src: `/thumb/${f.id}?v=${f.m}`, alt: '' }))),
      h('div', {}, h('div', { class: 'insp-name', text: plural(files.length, 'Item') }), h('div', { class: 'insp-sub', text: fmtBytes(files.reduce((n, f) => n + f.s, 0)) })));
  }

  // trip / tags / rating / caption
  const tripNames = [...new Set(files.map(f => tripOf(f)?.name || ''))];
  const tripLabel = tripNames.length > 1 ? 'Multiple' : tripNames[0] || 'None';
  const tripBtn = h('button', { class: 'popup trip-btn', style: 'background-image:none' }, h('span', { text: tripLabel }), h('i', { text: '⌃⌄', 'aria-hidden': 'true' }));
  tripBtn.addEventListener('click', guarded(async e => {
    const cur = tripNames.length === 1 ? tripNames[0] : null;
    const r = tripBtn.getBoundingClientRect();
    const id = await popupMenu([{ id: 'none', label: 'None', checked: cur === '' }, { sep: true }, ...tripMenuItems(cur)], r.left, r.bottom + 4);
    await applyTripChoice(ids, id);
  }));

  const counts = new Map();
  for (const f of files) for (const t of tagsOf(f, 'tag')) counts.set(t.id, (counts.get(t.id) || 0) + 1);
  const chips = h('div', { class: 'chips' });
  for (const [tid, n] of [...counts].sort((a, b) => S.tags.get(a[0]).name.localeCompare(S.tags.get(b[0]).name))) {
    const t = S.tags.get(tid), partial = n < files.length;
    const chip = h('span', { class: 'chip' + (partial ? ' partial' : ''), title: partial ? `On ${n} of ${files.length}. Click to add to all.` : t.name },
      t.name, h('button', { 'aria-label': `Remove ${t.name}`, text: '×', onclick: e => { e.stopPropagation(); removeTag(ids, tid); } }));
    if (partial) chip.addEventListener('click', () => addTags(ids, [t.name]));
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

  const ratings = new Set(files.map(f => f.r));
  const cur = ratings.size === 1 ? files[0].r : 0;
  const stars = h('div', { class: 'stars-ctl', role: 'group', 'aria-label': 'Rating' });
  for (let i = 1; i <= 5; i++) stars.append(h('button', { class: i <= cur ? 'on' : '', text: '★', 'aria-label': `${i} star${i > 1 ? 's' : ''}`, onclick: () => setRating(ids, i === cur ? 0 : i) }));

  const card = h('div', { class: 'card' },
    h('div', { class: 'row' }, h('span', { class: 'k', text: 'Trip' }), tripBtn),
    h('div', { class: 'row col' }, h('span', { class: 'k', text: 'Tags' }), chips),
    h('div', { class: 'row' }, h('span', { class: 'k', text: 'Rating' }), stars));
  if (one) {
    const cap = h('textarea', { class: 'caption', rows: 1, placeholder: 'Add a caption…', 'aria-label': 'Caption' });
    cap.value = one.no || '';
    cap.addEventListener('keydown', e => { if (e.key === 'Escape') cap.blur(); });
    cap.addEventListener('blur', guarded(async () => {
      if (cap.value === (one.no || '')) return;
      await api('/api/files/update', { ids, note: cap.value });
      one.no = cap.value; one._h = null;
    }));
    card.append(h('div', { class: 'row' }, cap));
  }
  kids.push(card);

  if (one) {
    const rows = [['Kind', `${ext(one.n).toUpperCase()} ${one.k === 'video' ? 'video' : 'image'}`]];
    if (one.w) rows.push(['Dimensions', `${one.w} × ${one.h}`]);
    if (one.k === 'video') { rows.push(['Duration', fmtDur(one.du)]); rows.push(['Codec', [one.vc, one.ac].filter(Boolean).join(' · ') || '—']); }
    rows.push(['Size', fmtBytes(one.s)]);
    if (one.a) { const d = new Date(one.a * 1000); rows.push(['Added', `${MONTHS[d.getMonth()].slice(0, 3)} ${d.getDate()}, ${d.getFullYear()}`]); }
    rows.push(['Folder', one.p.split('/').slice(0, -1).join(' › ') || 'library']);
    kids.push(h('div', { class: 'card info' }, rows.map(([k, v]) => h('div', { class: 'row' }, h('span', { class: 'k', text: k }), h('span', { class: 'v selectable', text: v, title: v })))));
    kids.push(h('div', { class: 'insp-actions' },
      h('button', { class: 'btn', text: S.config.platform === 'windows' ? 'Show in Explorer' : 'Show in Finder', onclick: () => reveal(one.id) })));
  }
  box.replaceChildren(...kids);
}
function viewSummary() {
  const list = S.order.map(id => S.byId.get(id));
  const photos = list.filter(f => f.k === 'photo').length;
  const days = list.map(f => f.d).filter(Boolean).sort();
  const sample = list.filter((f, i) => i % Math.max(1, Math.floor(list.length / 9)) === 0).slice(0, 9);
  return h('div', { style: 'display:flex;flex-direction:column;gap:14px' },
    sample.length ? h('div', { class: 'insp-mosaic' }, sample.map(f => h('img', { src: `/thumb/${f.id}?v=${f.m}`, alt: '', loading: 'lazy' }))) : null,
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
  if (!WEB_AUDIO.has(f.ac || '')) return false;
  if (f.vc === 'h264') return /^yuvj?420p$/.test(f.pf);
  if (f.vc === 'hevc') return /^yuv420p(10le)?$/.test(f.pf);
  return ['vp9', 'av1'].includes(f.vc);
}
function openViewer(id) { S.lb = id; $('#viewer').hidden = false; renderViewer(true); }
function closeViewer() {
  if (S.lb !== null) { const id = S.lb; S.lb = null; select([id], id); $(`#grid .tile[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' }); }
  const v = $('#viewer'); v.hidden = true; v.replaceChildren();
}
function stepViewer(d) {
  const i = S.order.indexOf(S.lb) + d;
  if (i < 0 || i >= S.order.length) return;
  S.lb = S.order[i];
  renderViewer(true);
}
function renderViewer(media) {
  const f = S.byId.get(S.lb);
  if (!f) return closeViewer();
  const v = $('#viewer');
  const idx = S.order.indexOf(f.id);
  const top = h('div', { class: 'v-top', 'data-drag': true },
    h('button', { class: 'v-back', onclick: closeViewer, title: 'Back (Esc)' }, h('span', { html: icon('back', 18, 2) }), h('span', { text: viewTitle() })),
    h('div', { class: 'v-title', 'data-drag': true }, h('b', { text: f.n }), h('span', { text: `${fmtShort(f)} · ${(idx + 1).toLocaleString()} of ${S.order.length.toLocaleString()}` })),
    h('span', { class: 'v-stars', html: '★'.repeat(f.r) + `<i>${'★'.repeat(5 - f.r)}</i>` }),
    h('button', { class: 'icon-btn' + (S.lbInfo ? ' on' : ''), 'aria-label': 'Info', title: 'Info (I)', html: icon('info'), onclick: () => { S.lbInfo = !S.lbInfo; localStorage.setItem('lbInfo', S.lbInfo ? '1' : '0'); renderViewer(false); } }),
    h('button', { class: 'icon-btn', 'aria-label': 'Show in Finder', title: 'Show in Finder', html: icon('folder'), onclick: () => reveal(f.id) }));
  let stage = $('.v-stage', v);
  if (media || !stage) {
    const box = h('div', { class: 'v-media' });
    if (f.k === 'video') box.append(...videoPlayer(f));
    else {
      const img = h('img', { alt: f.n });
      img.src = `/thumb/${f.id}?v=${f.m}`;
      const full = new Image();
      full.onload = () => { if (S.lb === f.id) img.src = full.src; };
      full.src = ['jpg', 'jpeg', 'png', 'gif', 'webp'].includes(ext(f.n)) ? `/media/${f.id}` : `/preview/${f.id}?v=${f.m}`;
      box.append(img);
    }
    stage = h('div', { class: 'v-stage' },
      h('button', { class: 'v-nav', 'aria-label': 'Previous', html: icon('back', 18, 2), disabled: idx <= 0, onclick: () => stepViewer(-1) }),
      box,
      h('button', { class: 'v-nav', 'aria-label': 'Next', html: icon('fwd', 18, 2), disabled: idx >= S.order.length - 1, onclick: () => stepViewer(1) }));
  }
  $('.v-info', stage)?.remove();
  if (S.lbInfo) {
    const rows = [['Trip', tripOf(f)?.name || 'None'], ['Tags', tagsOf(f, 'tag').map(t => t.name).join(', ') || 'None']];
    if (f.w) rows.push(['Dimensions', `${f.w} × ${f.h}`]);
    if (f.k === 'video') rows.push(['Duration', fmtDur(f.du)]);
    rows.push(['Size', fmtBytes(f.s)]);
    if (f.no) rows.push(['Caption', f.no]);
    stage.append(h('div', { class: 'v-info' }, h('b', { text: 'Info' }), rows.map(([k, val]) => h('div', { class: 'row' }, h('span', { text: k }), h('span', { text: val, title: val })))));
  }
  const strip = h('div', { class: 'v-strip' });
  for (let i = Math.max(0, idx - 8); i <= Math.min(S.order.length - 1, idx + 8); i++) {
    const g = S.byId.get(S.order[i]);
    strip.append(h('img', { src: `/thumb/${g.id}?v=${g.m}`, alt: '', class: i === idx ? 'on' : '', onclick: () => { S.lb = g.id; renderViewer(true); } }));
  }
  v.replaceChildren(top, stage, strip);
}
function videoPlayer(f) {
  const vid = h('video', { controls: true, autoplay: true, playsinline: true, preload: 'auto', poster: `/thumb/${f.id}?v=${f.m}` });
  const msg = h('div', { class: 'v-msg', hidden: true });
  let fell = false;
  const fallback = () => { if (fell) return; fell = true; preparePreview(f, vid, msg); };
  if (canPlayNative(f)) {
    vid.addEventListener('error', fallback, { once: true });
    vid.addEventListener('loadedmetadata', () => { if (!vid.videoWidth) fallback(); }, { once: true });
    vid.src = `/media/${f.id}`;
  } else fallback();
  return [vid, msg];
}
async function preparePreview(f, vid, msg) {
  vid.removeAttribute('src'); vid.load();
  msg.hidden = false;
  msg.textContent = 'Preparing a preview…';
  while (S.lb === f.id) {
    let st;
    try { st = await api(`/api/video-preview/${f.id}`, {}); } catch (e) { msg.textContent = `Preview failed: ${e.message}`; return; }
    if (S.lb !== f.id) return;
    if (st.ready) { msg.hidden = true; vid.src = `/preview/${f.id}?v=${f.m}`; vid.play().catch(() => {}); return; }
    if (st.error) { msg.textContent = `Preview failed: ${st.error}`; return; }
    msg.textContent = `Preparing a preview… ${Math.round((st.pct || 0) * 100)}%`;
    await sleep(800);
  }
}

// ============ import sheet ============
function openImport() {
  if (S.imp) return;
  const local = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const curTrip = S.view.type === 'trip' ? S.tags.get(S.view.id)?.name || '' : '';
  S.imp = { source: S.config.ingest || '', tz: local, trip: curTrip, tags: [], check: null, checking: false, running: false, done: null, token: 0 };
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

  let from;
  if (NATIVE) {
    from = h('div', { class: 'from-row' },
      h('span', { class: 'path', title: I.source }, h('span', { html: icon('folder', 14, 2), style: 'color:var(--accent);display:flex' }), h('span', { text: I.source || 'No folder chosen' })),
      h('button', { class: 'btn', text: 'Choose…', disabled: I.running, onclick: guarded(async () => {
        const p = await nat({ cmd: 'pickFolder', start: I.source });
        if (p) { I.source = p; renderSheet(); runCheck(); }
      }) }));
  } else {
    const inp = h('input', { class: 'field', value: I.source, spellcheck: 'false', 'aria-label': 'Folder to import from' });
    inp.addEventListener('change', () => { I.source = inp.value.trim(); runCheck(); });
    from = inp;
  }

  const tripSel = h('select', { class: 'popup', disabled: I.running, 'aria-label': 'Trip' },
    h('option', { value: '', text: 'None' }),
    trips().sort((a, b) => (b.first || '').localeCompare(a.first || '')).map(t => h('option', { value: t.name, text: t.name })),
    I.trip && !trips().some(t => t.name === I.trip) ? h('option', { value: I.trip, text: I.trip }) : null,
    h('option', { value: '\u0000new', text: 'New Trip…' }));
  tripSel.value = I.trip;
  tripSel.addEventListener('change', () => {
    if (tripSel.value === '\u0000new') { const n = newTripName(); if (n) I.trip = n; renderSheet(); return; }
    I.trip = tripSel.value;
  });

  const zones = Intl.supportedValuesOf ? Intl.supportedValuesOf('timeZone') : [local, 'UTC'];
  const tzSel = h('select', { class: 'popup', disabled: I.running, 'aria-label': 'Time zone' },
    h('option', { value: local, text: `${local.replace(/_/g, ' ')} (this Mac)` }),
    zones.filter(z => z !== local).map(z => h('option', { value: z, text: z.replace(/_/g, ' ') })));
  tzSel.value = I.tz;
  tzSel.addEventListener('change', () => { I.tz = tzSel.value; runCheck(); });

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
      h('label', { text: 'Trip' }), h('div', {}, tripSel),
      h('label', { text: 'Time zone' }), h('div', {}, tzSel, h('div', { class: 'hint', text: 'Used only for videos with no time of their own.' })),
      h('label', { text: 'Tags' }), tokens),
    summary,
    h('div', { class: 'sheet-buttons' }, buttons));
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
    const r = await importJob({ source: I.source, tz: I.tz, trip: '', tags: [], dry_run: true });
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
    I.done = await importJob({ source: I.source, tz: I.tz, trip: I.trip, tags: I.tags, dry_run: false });
    await load();
  } catch (e) { I.error = e.message; }
  I.running = false;
  renderSheet();
};

// ============ status ============
async function pollStatus() {
  for (;;) {
    try {
      const st = await api('/api/status');
      const wasScanning = S.jobs.scan?.running;
      S.jobs = st.jobs; S.free = st.free; S.ffmpeg = st.ffmpeg;
      renderFoot();
      if (wasScanning && !st.jobs.scan?.running) await load();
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
  $('#zoom').value = S.tile;
}
const COMMANDS = {
  import: openImport,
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
  if (!NATIVE && mod) {
    const k = e.key.toLowerCase();
    if (k === 'i' && e.shiftKey) { e.preventDefault(); return COMMANDS.import(); }
    if (k === 'i') { e.preventDefault(); return COMMANDS.inspector(); }
    if (k === 'f') { e.preventDefault(); return COMMANDS.find(); }
    if (k === '=' || k === '+') { e.preventDefault(); return COMMANDS.zoomIn(); }
    if (k === '-') { e.preventDefault(); return COMMANDS.zoomOut(); }
  }
  if (S.imp) { if (e.key === 'Escape' && !typing) { e.preventDefault(); closeImport(); } return; }
  if (S.lb !== null) {
    if (typing) return;
    if (e.key === 'Escape' || (e.key === ' ' && e.target.tagName !== 'VIDEO')) { e.preventDefault(); closeViewer(); }
    else if (e.key === 'ArrowRight') { e.preventDefault(); stepViewer(1); }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); stepViewer(-1); }
    else if (!mod && /^[0-5]$/.test(e.key)) setRating([S.lb], +e.key);
    else if (!mod && e.key.toLowerCase() === 'i') { S.lbInfo = !S.lbInfo; renderViewer(false); }
    return;
  }
  if (typing) { if (e.key === 'Escape') e.target.blur(); return; }
  if (e.key === '/') { e.preventDefault(); COMMANDS.find(); }
  else if (e.key === 'Escape') { if (S.q) { $('#search').value = ''; S.q = ''; renderGrid(false); renderToolbar(); } else select([]); }
  else if (mod && e.key.toLowerCase() === 'a') { e.preventDefault(); select(S.order); }
  else if (mod && e.key === '[') { e.preventDefault(); go(-1); }
  else if (mod && e.key === ']') { e.preventDefault(); go(1); }
  else if ((e.key === ' ' || e.key === 'Enter') && S.anchor !== null) { e.preventDefault(); openViewer(S.anchor); }
  else if (e.key.startsWith('Arrow')) { e.preventDefault(); moveSel(e.key, e.shiftKey); }
  else if (!mod && /^[0-5]$/.test(e.key) && S.sel.size) setRating([...S.sel], +e.key);
  else if (!mod && e.key.toLowerCase() === 't' && S.sel.size) { e.preventDefault(); focusTagInput(); }
}

function wire() {
  $('#btnSidebar').innerHTML = icon('sidebar');
  $('#btnSidebar').addEventListener('click', () => toggleSidebar(false));
  $('#btnBack').innerHTML = icon('back', 18, 2);
  $('#btnFwd').innerHTML = icon('fwd', 18, 2);
  $('#btnBack').addEventListener('click', () => go(-1));
  $('#btnFwd').addEventListener('click', () => go(1));
  $('#btnSort').innerHTML = icon('sort');
  $('#searchIcon').innerHTML = icon('search', 14, 2);
  $('#btnImport').innerHTML = icon('import');
  $('#btnImport').addEventListener('click', openImport);
  $('#btnInspector').innerHTML = icon('inspector');
  $('#btnInspector').addEventListener('click', () => toggleInspector());
  $('#btnSort').addEventListener('click', guarded(async () => {
    const r = $('#btnSort').getBoundingClientRect();
    const id = await popupMenu([{ id: 'new', label: 'Newest First', checked: !S.asc }, { id: 'old', label: 'Oldest First', checked: S.asc }], r.left, r.bottom + 4);
    if (!id) return;
    S.asc = id === 'old';
    localStorage.setItem('asc', S.asc ? '1' : '0');
    renderGrid(false);
  }));
  $('#kindSeg').addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b) return;
    S.kind = b.dataset.kind;
    $$('#kindSeg button').forEach(x => x.classList.toggle('on', x === b));
    renderGrid(false); renderToolbar(); renderInspector();
  });
  let qt;
  $('#search').addEventListener('input', e => {
    clearTimeout(qt);
    qt = setTimeout(() => { S.q = e.target.value.trim().toLowerCase(); renderGrid(false); renderToolbar(); renderInspector(); }, 120);
  });
  $('#zoom').addEventListener('input', e => setZoom(+e.target.value));

  const grid = $('#grid');
  grid.addEventListener('mousedown', e => {
    if (e.button !== 0) return;
    const t = e.target.closest('.tile');
    if (t) clickSelect(+t.dataset.id, e);
    else if (!e.target.closest('.month-head')) select([]);
  });
  grid.addEventListener('dblclick', e => { const t = e.target.closest('.tile'); if (t) openViewer(+t.dataset.id); });
  grid.addEventListener('contextmenu', e => { const t = e.target.closest('.tile'); if (t) itemMenu(e, +t.dataset.id); });
  let raf = 0;
  grid.addEventListener('scroll', () => { if (!raf) raf = requestAnimationFrame(() => { raf = 0; syncScrubber(); }); });
  new ResizeObserver(() => renderScrubber()).observe($('#scrubber'));

  document.addEventListener('keydown', onKey);
  // No browser context menu outside text fields.
  document.addEventListener('contextmenu', e => { if (!e.defaultPrevented && !e.target.matches('input, textarea')) e.preventDefault(); });
  // Drag the window from toolbars, like a title bar.
  const draggable = e => e.target.closest('[data-drag]') && !e.target.closest('button, input, select, textarea, a, label, .seg, video');
  document.addEventListener('mousedown', e => { if (NATIVE && e.button === 0 && e.detail === 1 && draggable(e)) nat({ cmd: 'drag' }); });
  document.addEventListener('dblclick', e => { if (NATIVE && draggable(e)) nat({ cmd: 'zoom' }); });
  $('#sheetShade').addEventListener('mousedown', closeImport);
}

(async function main() {
  setZoom(S.tile);
  if (localStorage.getItem('inspector') === '0') toggleInspector(false);
  if (localStorage.getItem('sidebar') === '0') toggleSidebar(false);
  wire();
  try {
    S.config = await api('/api/config');
    await load();
  } catch (e) {
    $('#grid').replaceChildren(h('div', { class: 'empty' }, h('h3', { text: 'Couldn’t Load the Library' }), e.message));
  }
  pollStatus();
})();
