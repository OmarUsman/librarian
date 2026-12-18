'use strict';

// ---------- helpers ----------
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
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
const fmtMonth = k => (k === 'undated' ? 'No date' : `${MONTHS[+k.slice(5, 7) - 1]} ${k.slice(0, 4)}`);
const fmtDay = d => (d ? `${+d.slice(8, 10)} ${MONTHS[+d.slice(5, 7) - 1].slice(0, 3)} ${d.slice(0, 4)}` : 'No date');
const ext = name => (name.includes('.') ? name.split('.').pop().toLowerCase() : '');
function fmtBytes(n) {
  if (n < 1024) return `${n} B`;
  const u = ['KB', 'MB', 'GB', 'TB'];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return `${n.toFixed(n < 10 ? 1 : 0)} ${u[i]}`;
}
function fmtDur(s) {
  s = Math.round(s || 0);
  const hh = Math.floor(s / 3600), mm = Math.floor((s % 3600) / 60), ss = s % 60;
  const p = n => String(n).padStart(2, '0');
  return hh ? `${hh}:${p(mm)}:${p(ss)}` : `${mm}:${p(ss)}`;
}
function fmtWhen(f) {
  if (f.tk && f.tk.length >= 16) return `${fmtDay(f.d)}, ${f.tk.slice(11, 16)}`;
  return fmtDay(f.d);
}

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
  toastTimer = setTimeout(() => (t.hidden = true), isErr ? 6000 : 2500);
}
const guarded = fn => async (...a) => { try { await fn(...a); } catch (e) { toast(e.message, true); } };

// ---------- state ----------
const S = {
  files: [], byId: new Map(), tags: new Map(),
  view: { type: 'all', id: null }, kind: '', q: '', asc: localStorage.getItem('asc') === '1',
  sel: new Set(), anchor: null, order: [],
  lb: null, config: {}, jobs: {},
  size: +localStorage.getItem('tile') || 170,
};

const tagsOf = (f, kind) => f.t.map(id => S.tags.get(id)).filter(t => t && (!kind || t.kind === kind));
const tripOf = f => tagsOf(f, 'trip')[0] || null;
function hay(f) {
  if (!f._h) f._h = [f.n, f.p, f.d, f.no, ...tagsOf(f).map(t => t.name)].join(' ').toLowerCase();
  return f._h;
}

async function load() {
  const [files, tags] = await Promise.all([api('/api/files'), api('/api/tags')]);
  S.files = files;
  S.byId = new Map(files.map(f => [f.id, f]));
  S.tags = new Map(tags.map(t => [t.id, t]));
  for (const id of [...S.sel]) if (!S.byId.has(id)) S.sel.delete(id);
  if (S.view.type === 'trip' || S.view.type === 'tag') {
    if (!S.tags.has(S.view.id)) S.view = { type: 'all', id: null };
  }
  renderNav();
  renderGrid(true);
  renderInspector();
  renderDatalists();
}

// ---------- filtering ----------
function matches(f) {
  if (S.kind && f.k !== S.kind) return false;
  const v = S.view;
  switch (v.type) {
    case 'untagged': if (tagsOf(f, 'tag').length) return false; break;
    case 'notrip': if (tripOf(f)) return false; break;
    case 'rated': if (!f.r) return false; break;
    case 'undated': if (f.d) return false; break;
    case 'trip': case 'tag': if (!f.t.includes(v.id)) return false; break;
    case 'month': if (!f.d.startsWith(v.id)) return false; break;
  }
  if (S.q) {
    const hs = hay(f);
    for (const term of S.q.split(/\s+/)) if (term && !hs.includes(term)) return false;
  }
  return true;
}
function compare(a, b) {
  const r = (a.d || '').localeCompare(b.d || '') || (a.tk || '').localeCompare(b.tk || '') || a.n.localeCompare(b.n);
  return S.asc ? r : -r;
}

// ---------- sidebar ----------
function setView(v) {
  S.view = v;
  S.sel.clear();
  S.anchor = null;
  renderNav();
  renderGrid(false);
  renderInspector();
}

function renderNav() {
  const nav = $('#nav');
  nav.textContent = '';
  const c = { all: 0, untagged: 0, notrip: 0, rated: 0, undated: 0 };
  const months = new Map();
  for (const f of S.files) {
    c.all++;
    if (!tagsOf(f, 'tag').length) c.untagged++;
    if (!tripOf(f)) c.notrip++;
    if (f.r) c.rated++;
    if (!f.d) c.undated++;
    else { const m = f.d.slice(0, 7); months.set(m, (months.get(m) || 0) + 1); }
  }
  const item = (label, count, view, opts = {}) => {
    const on = S.view.type === view.type && S.view.id === view.id;
    const el = h('div', { class: 'nav-item' + (on ? ' on' : ''), onclick: () => setView(view), title: label },
      opts.dot ? h('span', { class: 'dot ' + opts.dot }) : null,
      h('span', { class: 'nav-label', text: label }),
      h('span', { class: 'nav-count', text: count.toLocaleString() }));
    if (opts.actions) el.append(h('span', { class: 'nav-actions' }, opts.actions));
    return el;
  };
  const tagActions = t => [
    h('button', { title: 'Rename', text: 'Rename', onclick: guarded(async e => {
      e.stopPropagation();
      const name = prompt(`Rename ${t.kind} "${t.name}" to:`, t.name);
      if (!name || name.trim() === t.name) return;
      await api('/api/tags/rename', { id: t.id, name: name.trim() });
      await load();
    }) }),
    h('button', { title: 'Delete', text: 'Delete', onclick: guarded(async e => {
      e.stopPropagation();
      if (!confirm(`Delete the ${t.kind} "${t.name}"? Files stay in the library; only the ${t.kind} is removed from them.`)) return;
      await api('/api/tags/delete', { id: t.id });
      await load();
    }) }),
  ];

  nav.append(
    h('div', { class: 'nav-head', text: 'Library' }),
    item('All items', c.all, { type: 'all', id: null }),
    item('Untagged', c.untagged, { type: 'untagged', id: null }),
    item('Not in a trip', c.notrip, { type: 'notrip', id: null }),
    item('Rated', c.rated, { type: 'rated', id: null }),
  );
  if (c.undated) nav.append(item('No date', c.undated, { type: 'undated', id: null }));

  const trips = [...S.tags.values()].filter(t => t.kind === 'trip').sort((a, b) => b.name.localeCompare(a.name));
  nav.append(h('div', { class: 'nav-head', text: 'Trips' }));
  if (!trips.length) nav.append(h('div', { class: 'nav-item help', text: 'Select files and set a trip' }));
  for (const t of trips) nav.append(item(t.name, t.count, { type: 'trip', id: t.id }, { dot: 'trip', actions: tagActions(t) }));

  const tags = [...S.tags.values()].filter(t => t.kind === 'tag').sort((a, b) => a.name.localeCompare(b.name));
  nav.append(h('div', { class: 'nav-head', text: 'Tags' }));
  if (!tags.length) nav.append(h('div', { class: 'nav-item help', text: 'Select files and add tags' }));
  for (const t of tags) nav.append(item(t.name, t.count, { type: 'tag', id: t.id }, { dot: 'tag', actions: tagActions(t) }));

  nav.append(h('div', { class: 'nav-head', text: 'Months' }));
  let year = null;
  for (const m of [...months.keys()].sort().reverse()) {
    if (m.slice(0, 4) !== year) { year = m.slice(0, 4); nav.append(h('div', { class: 'nav-year', text: year })); }
    nav.append(item(MONTHS[+m.slice(5, 7) - 1], months.get(m), { type: 'month', id: m }));
  }
}

function renderDatalists() {
  const fill = (id, kind) => {
    const dl = $(id);
    dl.textContent = '';
    for (const t of S.tags.values()) if (t.kind === kind) dl.append(h('option', { value: t.name }));
  };
  fill('#tripList', 'trip');
  fill('#tagList', 'tag');
}

// ---------- grid ----------
// The first tile in view and its offset, so a rebuild can put it back in the same place.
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
  const frag = document.createDocumentFragment();
  for (const [k, fs] of groups) {
    const trips = [...new Set(fs.map(f => tripOf(f)?.name).filter(Boolean))];
    const photos = fs.filter(f => f.k === 'photo').length;
    const videos = fs.length - photos;
    const meta = [photos && `${photos} photo${photos === 1 ? '' : 's'}`, videos && `${videos} video${videos === 1 ? '' : 's'}`].filter(Boolean).join(' · ');
    const tiles = h('div', { class: 'tiles' });
    for (const f of fs) tiles.append(tile(f));
    frag.append(h('section', { class: 'month' },
      h('div', { class: 'month-head' },
        h('span', { class: 'month-title', text: fmtMonth(k) }),
        trips.map(t => h('span', { class: 'chip trip', text: t })),
        h('span', { class: 'month-meta', text: meta }),
        h('span', { class: 'spacer' }),
        h('button', { class: 'link', text: 'Select month', onclick: () => { S.sel = new Set(fs.map(f => f.id)); S.anchor = fs[0].id; syncSel(); renderInspector(); } })),
      tiles));
  }
  grid.textContent = '';
  if (!list.length) {
    grid.append(S.files.length
      ? h('div', { class: 'empty' }, h('h3', { text: 'Nothing matches' }), 'Try a different search or filter.')
      : h('div', { class: 'empty' }, h('h3', { text: 'Your library is empty' }), 'Use Import to add photos and videos.'));
  }
  grid.append(frag);
  grid.scrollTop = 0;
  const target = anchor && $(`#grid .tile[data-id="${anchor.id}"]`);
  if (target) {
    const top = grid.getBoundingClientRect().top;
    grid.scrollTop = target.getBoundingClientRect().top - top - anchor.offset;
  }
  renderCount();
}

function tile(f) {
  const el = h('div', { class: 'tile' + (S.sel.has(f.id) ? ' sel' : ''), 'data-id': f.id, 'data-ext': ext(f.n), title: f.n });
  const img = h('img', { loading: 'lazy', decoding: 'async', alt: '', draggable: 'false' });
  img.onerror = () => { el.classList.add('broken'); img.remove(); };
  img.src = `/thumb/${f.id}?v=${f.m}`;
  el.append(img, h('span', { class: 'badge ext', text: ext(f.n) }));
  if (f.k === 'video') el.append(h('span', { class: 'badge dur', text: fmtDur(f.du) }));
  if (f.r) el.append(h('span', { class: 'badge stars', text: '★'.repeat(f.r) }));
  return el;
}

function syncSel() {
  for (const t of $$('#grid .tile')) t.classList.toggle('sel', S.sel.has(+t.dataset.id));
  renderCount();
}

function renderCount() {
  const n = S.order.length;
  const s = S.sel.size;
  $('#count').textContent = `${n.toLocaleString()} item${n === 1 ? '' : 's'}` + (s ? ` · ${s.toLocaleString()} selected` : '');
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
  syncSel();
  renderInspector();
}

function moveSel(key, extend) {
  if (!S.order.length) return;
  let i = S.anchor === null ? -1 : S.order.indexOf(S.anchor);
  const anchorTile = S.anchor !== null && $(`#grid .tile[data-id="${S.anchor}"]`);
  const tiles = (anchorTile && anchorTile.parentElement) || $('#grid .tiles');
  const first = tiles && tiles.firstElementChild;
  const gap = 6;
  const cols = first ? Math.max(1, Math.floor((tiles.clientWidth + gap) / (first.offsetWidth + gap))) : 1;
  const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -cols, ArrowDown: cols }[key];
  i = i < 0 ? 0 : Math.max(0, Math.min(S.order.length - 1, i + step));
  const id = S.order[i];
  if (extend) S.sel.add(id); else S.sel = new Set([id]);
  S.anchor = id;
  syncSel();
  renderInspector();
  $(`#grid .tile[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' });
}

// ---------- inspector ----------
const selectedFiles = () => [...S.sel].map(id => S.byId.get(id)).filter(Boolean);

function renderInspector() {
  const box = $('#inspector');
  box.textContent = '';
  const files = selectedFiles();
  if (!files.length) { box.append(libraryInfo()); return; }
  const ids = files.map(f => f.id);
  const one = files.length === 1 ? files[0] : null;

  if (one) {
    const img = h('img', { class: 'insp-preview', alt: '', onclick: () => openLB(one.id), title: 'Open (Space)' });
    img.src = `/thumb/${one.id}?v=${one.m}`;
    box.append(img,
      h('div', { class: 'insp-name', text: one.n }),
      h('div', { class: 'insp-sub', text: fmtWhen(one) }));
  } else {
    const bytes = files.reduce((n, f) => n + f.s, 0);
    box.append(
      h('div', { class: 'insp-mosaic' }, files.slice(0, 9).map(f => h('img', { src: `/thumb/${f.id}?v=${f.m}`, alt: '' }))),
      h('div', { class: 'insp-name', text: `${files.length.toLocaleString()} selected` }),
      h('div', { class: 'insp-sub', text: fmtBytes(bytes) }));
  }

  // Trip
  const trips = [...new Set(files.map(f => tripOf(f)?.name || ''))];
  const tripInput = h('input', {
    list: 'tripList', autocomplete: 'off', spellcheck: 'false',
    placeholder: trips.length > 1 ? 'Multiple trips' : 'Not in a trip',
    value: trips.length === 1 ? trips[0] : '',
  });
  const saveTrip = guarded(async () => {
    const name = tripInput.value.trim();
    if (trips.length === 1 && name === trips[0]) return;
    await api('/api/trip', { ids, name });
    await load();
    toast(name ? `Moved to trip ${name}` : 'Removed from trip');
  });
  tripInput.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); tripInput.blur(); } });
  tripInput.addEventListener('change', saveTrip);
  box.append(h('div', { class: 'insp-section' },
    h('div', { class: 'insp-label' }, 'Trip', h('span', { class: 'spacer' }),
      trips.some(Boolean) ? h('button', { class: 'link', text: 'Clear', onclick: () => { tripInput.value = ''; saveTrip(); } }) : null),
    tripInput));

  // Tags
  const counts = new Map();
  for (const f of files) for (const t of tagsOf(f, 'tag')) counts.set(t.id, (counts.get(t.id) || 0) + 1);
  const chips = h('div', { class: 'chips' });
  for (const [tid, n] of [...counts].sort((a, b) => S.tags.get(a[0]).name.localeCompare(S.tags.get(b[0]).name))) {
    const t = S.tags.get(tid);
    const partial = n < files.length;
    chips.append(h('span', { class: 'chip' + (partial ? ' partial' : ''), title: partial ? `On ${n} of ${files.length}. Click to add to all.` : t.name,
      onclick: partial ? guarded(async () => { await api('/api/tags/apply', { ids, add: [t.name] }); await load(); }) : null },
      partial ? `${t.name} ${n}/${files.length}` : t.name,
      h('button', { title: 'Remove', text: '×', onclick: guarded(async e => { e.stopPropagation(); await api('/api/tags/apply', { ids, remove: [tid] }); await load(); }) })));
  }
  const tagInput = h('input', { id: 'tagInput', list: 'tagList', autocomplete: 'off', spellcheck: 'false', placeholder: 'Add tags (Enter or comma)   T' });
  const addTags = guarded(async () => {
    const names = tagInput.value.split(',').map(s => s.trim()).filter(Boolean);
    if (!names.length) return;
    await api('/api/tags/apply', { ids, add: names });
    await load();
    $('#tagInput')?.focus();
  });
  tagInput.addEventListener('keydown', e => {
    if (e.key === 'Enter' || (e.key === ',' && tagInput.value.trim())) { e.preventDefault(); addTags(); }
  });
  box.append(h('div', { class: 'insp-section' }, h('div', { class: 'insp-label', text: 'Tags' }), chips, tagInput));

  // Rating
  const ratings = new Set(files.map(f => f.r));
  const cur = ratings.size === 1 ? files[0].r : 0;
  const stars = h('div', { class: 'stars' });
  for (let i = 1; i <= 5; i++) {
    stars.append(h('button', { class: i <= cur ? 'on' : '', text: '★', title: `${i} star${i > 1 ? 's' : ''} (${i})`,
      onclick: () => setRating(ids, i === cur ? 0 : i) }));
  }
  box.append(h('div', { class: 'insp-section' }, h('div', { class: 'insp-label', text: 'Rating' }), stars));

  if (one) {
    const note = h('textarea', { placeholder: 'Add a note…' });
    note.value = one.no || '';
    note.addEventListener('blur', guarded(async () => {
      if (note.value === (one.no || '')) return;
      await api('/api/files/update', { ids, note: note.value });
      one.no = note.value;
      one._h = null;
    }));
    box.append(h('div', { class: 'insp-section' }, h('div', { class: 'insp-label', text: 'Note' }), note));

    const rows = [['Date', fmtWhen(one)], ['Size', fmtBytes(one.s)]];
    if (one.w) rows.push(['Pixels', `${one.w} × ${one.h}`]);
    if (one.k === 'video') {
      rows.push(['Length', fmtDur(one.du)]);
      rows.push(['Codec', [one.vc, one.pf, one.ac].filter(Boolean).join(' · ')]);
    }
    rows.push(['Path', `library/${one.p}`]);
    box.append(h('div', { class: 'insp-section' }, h('div', { class: 'insp-label', text: 'Info' }),
      h('dl', { class: 'meta' }, rows.map(([k, v]) => [h('dt', { text: k }), h('dd', { text: v })]))));
    box.append(h('div', { class: 'insp-actions' },
      h('button', { text: 'Open', onclick: () => openLB(one.id) }),
      h('button', { text: revealLabel(), onclick: () => reveal(one.id) })));
  }
}

function libraryInfo() {
  const photos = S.files.filter(f => f.k === 'photo').length;
  const videos = S.files.length - photos;
  const bytes = S.files.reduce((n, f) => n + f.s, 0);
  return h('div', {},
    h('div', { class: 'insp-label', text: 'Library' }),
    h('div', { class: 'stat-big', text: S.files.length.toLocaleString() }),
    h('div', { class: 'insp-sub', text: `${photos.toLocaleString()} photos · ${videos.toLocaleString()} videos · ${fmtBytes(bytes)}` }),
    h('div', { class: 'insp-section' },
      h('div', { class: 'insp-label', text: 'Shortcuts' }),
      h('ul', { class: 'help' },
        h('li', {}, 'Click, ', h('kbd', { text: 'Shift' }), ' or ', h('kbd', { text: navigator.platform.includes('Mac') ? '⌘' : 'Ctrl' }), '-click to select'),
        h('li', {}, h('kbd', { text: 'Space' }), ' open · ', h('kbd', { text: '←' }), h('kbd', { text: '→' }), ' move'),
        h('li', {}, h('kbd', { text: '1' }), '–', h('kbd', { text: '5' }), ' rate · ', h('kbd', { text: '0' }), ' clear rating'),
        h('li', {}, h('kbd', { text: 'T' }), ' add tags · ', h('kbd', { text: '/' }), ' search'),
        h('li', {}, h('kbd', { text: navigator.platform.includes('Mac') ? '⌘A' : 'Ctrl+A' }), ' select all · ', h('kbd', { text: 'Esc' }), ' clear'))));
}

const revealLabel = () => (S.config.platform === 'windows' ? 'Show in Explorer' : S.config.platform === 'darwin' ? 'Show in Finder' : 'Show file');
const reveal = guarded(async id => { await api('/api/reveal', { id }); });

const setRating = guarded(async (ids, r) => {
  await api('/api/files/update', { ids, rating: r });
  for (const id of ids) { const f = S.byId.get(id); if (f) f.r = r; }
  renderNav();
  renderGrid(true);
  renderInspector();
  if (S.lb !== null) renderLBStars();
});

// ---------- lightbox ----------
const WEB_AUDIO = new Set(['', 'aac', 'mp3', 'opus']);
function canPlayNative(f) {
  if (!WEB_AUDIO.has(f.ac || '')) return false;
  if (f.vc === 'h264') return /^yuvj?420p$/.test(f.pf);
  if (f.vc === 'hevc') return /^yuv420p(10le)?$/.test(f.pf);
  return ['vp9', 'av1'].includes(f.vc);
}

function openLB(id) {
  S.lb = id;
  $('#lightbox').hidden = false;
  renderLB();
}
function closeLB() {
  S.lb = null;
  const lb = $('#lightbox');
  lb.hidden = true;
  $('.lb-stage', lb).textContent = '';
}
function stepLB(d) {
  const i = S.order.indexOf(S.lb) + d;
  if (i < 0 || i >= S.order.length) return;
  S.lb = S.order[i];
  S.sel = new Set([S.lb]);
  S.anchor = S.lb;
  syncSel();
  renderInspector();
  renderLB();
}
function renderLBStars() {
  const f = S.byId.get(S.lb);
  $('#lightbox .lb-stars').textContent = f && f.r ? '★'.repeat(f.r) : '';
}
function renderLB() {
  const f = S.byId.get(S.lb);
  if (!f) return closeLB();
  const stage = $('#lightbox .lb-stage');
  stage.textContent = '';
  const trip = tripOf(f);
  $('#lightbox .lb-info').textContent = [f.n, fmtWhen(f), trip && trip.name, `${S.order.indexOf(f.id) + 1} / ${S.order.length}`].filter(Boolean).join('  ·  ');
  renderLBStars();
  if (f.k === 'video') { stage.append(videoPlayer(f)); return; }
  const img = h('img', { alt: f.n });
  img.src = `/thumb/${f.id}?v=${f.m}`; // instant placeholder
  const full = new Image();
  full.onload = () => { if (S.lb === f.id) img.src = full.src; };
  full.src = ['jpg', 'jpeg', 'png', 'gif', 'webp'].includes(ext(f.n)) ? `/media/${f.id}` : `/preview/${f.id}?v=${f.m}`;
  stage.append(img);
}

function videoPlayer(f) {
  const v = h('video', { controls: true, autoplay: true, playsinline: true, preload: 'auto', poster: `/thumb/${f.id}?v=${f.m}` });
  const msg = h('div', { class: 'lb-msg' });
  msg.hidden = true;
  const wrap = h('div', { class: 'lb-video' }, v, msg);
  let fell = false;
  const fallback = () => { if (fell) return; fell = true; preparePreview(f, v, msg); };
  if (canPlayNative(f)) {
    v.addEventListener('error', fallback, { once: true });
    v.addEventListener('loadedmetadata', () => { if (!v.videoWidth) fallback(); }, { once: true });
    v.src = `/media/${f.id}`;
  } else {
    fallback();
  }
  return wrap;
}

async function preparePreview(f, v, msg) {
  v.removeAttribute('src');
  v.load();
  msg.hidden = false;
  msg.textContent = 'Preparing a playable preview…';
  while (S.lb === f.id) {
    let st;
    try { st = await api(`/api/video-preview/${f.id}`, {}); } catch (e) { msg.textContent = `Preview failed: ${e.message}`; return; }
    if (S.lb !== f.id) return;
    if (st.ready) {
      msg.hidden = true;
      v.src = `/preview/${f.id}?v=${f.m}`;
      v.play().catch(() => {});
      return;
    }
    if (st.error) { msg.textContent = `Preview failed: ${st.error}`; return; }
    msg.textContent = `Converting for playback… ${Math.round((st.pct || 0) * 100)}%  (only the first time)`;
    await sleep(1000);
  }
}

$('#lightbox').addEventListener('click', e => {
  const act = e.target.closest('[data-act]')?.dataset.act;
  if (act === 'close') closeLB();
  else if (act === 'prev') stepLB(-1);
  else if (act === 'next') stepLB(1);
  else if (act === 'reveal' && S.lb !== null) reveal(S.lb);
  else if (e.target.classList.contains('lb-stage')) closeLB();
});

// ---------- import ----------
function openImport() {
  const form = $('#importForm');
  if (!form.source.value) form.source.value = S.config.ingest || '';
  const sel = form.tz;
  if (!sel.options.length) {
    const local = Intl.DateTimeFormat().resolvedOptions().timeZone;
    const zones = Intl.supportedValuesOf ? Intl.supportedValuesOf('timeZone') : [local, 'UTC'];
    sel.append(h('option', { value: local, text: `${local} (this computer)` }));
    for (const z of zones) if (z !== local) sel.append(h('option', { value: z, text: z.replace(/_/g, ' ') }));
  }
  $('#importResult').textContent = '';
  $('#importDlg').showModal();
}

async function runImport(dry) {
  const form = $('#importForm');
  const body = {
    source: form.source.value.trim(),
    tz: form.tz.value,
    trip: form.trip.value.trim(),
    tags: form.tags.value.split(',').map(s => s.trim()).filter(Boolean),
    dry_run: dry,
  };
  const out = $('#importResult');
  if (!body.source) { out.textContent = 'Enter the folder to import from.'; return; }
  const buttons = [$('#btnCheck'), $('#btnDoImport')];
  buttons.forEach(b => (b.disabled = true));
  const bar = h('progress', { max: 1, value: 0 });
  out.replaceChildren(h('div', { text: dry ? 'Checking…' : 'Importing…' }), bar);
  try {
    const before = S.jobs.import?.finished || 0;
    await api('/api/import', body);
    for (;;) {
      await sleep(600);
      const st = await api('/api/status');
      S.jobs = st.jobs;
      const j = st.jobs.import;
      if (!j) continue;
      if (j.total) { bar.max = j.total; bar.value = j.done; }
      if (!j.running && j.finished > before) { showImportResult(j); break; }
    }
    if (!dry) await load();
  } catch (e) {
    out.replaceChildren(h('div', { class: 'err', text: e.message }));
  } finally {
    buttons.forEach(b => (b.disabled = false));
  }
}

function showImportResult(j) {
  const out = $('#importResult');
  const r = j.result;
  if (j.error || !r) { out.replaceChildren(h('div', { class: 'err', text: j.error || 'Import failed' })); return; }
  const verb = r.dry_run ? 'Would import' : 'Imported';
  const months = Object.entries(r.months || {}).sort().map(([m, n]) => `${m === 'unsorted' ? 'No date' : fmtMonth(m)}: ${n}`).join(' · ');
  out.replaceChildren(
    h('div', { class: 'big', text: `${verb} ${r.new.toLocaleString()} file${r.new === 1 ? '' : 's'} (${fmtBytes(r.new_bytes)})` }),
    h('div', { text: `${r.duplicates.toLocaleString()} already in the library, skipped` + (r.undated ? ` · ${r.undated} without a date go to unsorted/` : '') + (r.failed ? ` · ${r.failed} failed` : '') }),
    months ? h('div', { class: 'muted', text: months }) : null,
    (r.errors || []).map(e => h('div', { class: 'err', text: e })),
    r.dry_run && r.new ? h('div', { class: 'muted', text: 'Nothing has been copied yet. Press Import to copy these files.' }) : null);
}

// ---------- status ----------
async function pollStatus() {
  for (;;) {
    try {
      const st = await api('/api/status');
      const prev = S.jobs;
      S.jobs = st.jobs;
      const parts = [];
      for (const key of ['scan', 'import', 'thumbs']) {
        const j = st.jobs[key];
        if (j && j.running) parts.push(j.total ? `${j.label} ${j.done.toLocaleString()} / ${j.total.toLocaleString()}` : `${j.label}…`);
      }
      const jobs = $('#jobs');
      jobs.textContent = parts.join('   ');
      if (!st.ffmpeg) jobs.append(h('span', { class: 'warn', text: 'ffmpeg not found: thumbnails and previews are off' }));
      if (prev.scan?.running && !st.jobs.scan?.running) await load();
    } catch {
      $('#jobs').textContent = 'Lost connection to Librarian. Is its window still open?';
    }
    await sleep(1500);
  }
}

// ---------- wiring ----------
function applySize() {
  document.documentElement.style.setProperty('--tile', `${S.size}px`);
  $('#size').value = S.size;
}

function wire() {
  const grid = $('#grid');
  grid.addEventListener('click', e => {
    const t = e.target.closest('.tile');
    if (t) clickSelect(+t.dataset.id, e);
    else if (e.target === grid || e.target.classList.contains('tiles')) { S.sel.clear(); syncSel(); renderInspector(); }
  });
  grid.addEventListener('dblclick', e => { const t = e.target.closest('.tile'); if (t) openLB(+t.dataset.id); });

  let qTimer;
  $('#search').addEventListener('input', e => {
    clearTimeout(qTimer);
    qTimer = setTimeout(() => { S.q = e.target.value.trim().toLowerCase(); renderGrid(false); }, 120);
  });
  $('#kindSeg').addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b) return;
    S.kind = b.dataset.kind;
    $$('#kindSeg button').forEach(x => x.classList.toggle('on', x === b));
    renderGrid(false);
  });
  const sortBtn = $('#sortBtn');
  const sortLabel = () => (sortBtn.textContent = S.asc ? 'Oldest first' : 'Newest first');
  sortLabel();
  sortBtn.addEventListener('click', () => { S.asc = !S.asc; localStorage.setItem('asc', S.asc ? '1' : '0'); sortLabel(); renderGrid(false); });
  $('#size').addEventListener('input', e => { S.size = +e.target.value; localStorage.setItem('tile', S.size); applySize(); });
  $('#btnRescan').addEventListener('click', guarded(async () => { await api('/api/scan', {}); toast('Rescanning the library…'); }));
  $('#btnImport').addEventListener('click', openImport);
  $('#btnCheck').addEventListener('click', () => runImport(true));
  $('#btnDoImport').addEventListener('click', () => runImport(false));

  document.addEventListener('keydown', e => {
    const typing = e.target.matches('input, textarea, select');
    const mod = e.metaKey || e.ctrlKey;
    if (!$('#lightbox').hidden) {
      if (e.key === 'Escape' || (e.key === ' ' && e.target.tagName !== 'VIDEO' && !typing)) { e.preventDefault(); closeLB(); }
      else if (e.key === 'ArrowRight' && !typing) { e.preventDefault(); stepLB(1); }
      else if (e.key === 'ArrowLeft' && !typing) { e.preventDefault(); stepLB(-1); }
      else if (!typing && !mod && /^[0-5]$/.test(e.key)) setRating([S.lb], +e.key);
      return;
    }
    if ($('#importDlg').open) return;
    if (typing) { if (e.key === 'Escape') e.target.blur(); return; }
    if (e.key === '/') { e.preventDefault(); $('#search').focus(); }
    else if (e.key === 'Escape') { S.sel.clear(); syncSel(); renderInspector(); }
    else if (mod && e.key.toLowerCase() === 'a') { e.preventDefault(); S.sel = new Set(S.order); syncSel(); renderInspector(); }
    else if ((e.key === ' ' || e.key === 'Enter') && S.anchor !== null) { e.preventDefault(); openLB(S.anchor); }
    else if (e.key.startsWith('Arrow')) { e.preventDefault(); moveSel(e.key, e.shiftKey); }
    else if (!mod && /^[0-5]$/.test(e.key) && S.sel.size) setRating([...S.sel], +e.key);
    else if (!mod && e.key.toLowerCase() === 't' && S.sel.size) { e.preventDefault(); $('#tagInput')?.focus(); }
  });
}

(async function main() {
  applySize();
  wire();
  try {
    S.config = await api('/api/config');
    await load();
  } catch (e) {
    $('#grid').replaceChildren(h('div', { class: 'empty' }, h('h3', { text: 'Could not load the library' }), e.message));
  }
  pollStatus();
})();
