'use strict';
// Nebula Reach browser client. No build step, no dependencies.

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const fmt = (n) => Math.round(n).toLocaleString();

// ---------- persistence of player tokens ----------
const Tokens = {
  all() { try { return JSON.parse(localStorage.getItem('nr_tokens') || '{}'); } catch { return {}; } },
  get(id) { return this.all()[id]; },
  set(id, v) { const a = this.all(); a[id] = v; localStorage.setItem('nr_tokens', JSON.stringify(a)); },
  remove(id) { const a = this.all(); delete a[id]; localStorage.setItem('nr_tokens', JSON.stringify(a)); },
};

async function api(method, path, body, gameId) {
  const headers = { 'Content-Type': 'application/json' };
  const t = gameId && Tokens.get(gameId);
  if (t) headers['X-Player-Token'] = t.token;
  const res = await fetch('/api' + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  let data = null;
  try { data = await res.json(); } catch { /* empty */ }
  if (!res.ok) throw new Error((data && data.error) || res.statusText);
  return data;
}

let toastTimer;
function toast(msg, err) {
  const t = $('#toast');
  t.textContent = msg;
  t.className = 'show' + (err ? ' err' : '');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.className = ''), 3000);
}

let catalog = null;
async function loadCatalog() {
  if (!catalog) catalog = await api('GET', '/catalog');
  return catalog;
}
const compById = (id) => catalog.components.find((c) => c.id === id);
const hullById = (id) => catalog.hulls.find((h) => h.id === id);
const archOptions = () => catalog.archetypes.map((a) => `<option value="${a.id}">${esc(a.name)} — ${esc(a.trait)}</option>`).join('');
const raceById = (id) => catalog.archetypes.find((a) => a.id === id);
const raceName = (id) => (raceById(id) ? raceById(id).name : id);
// Detailed race card shown when choosing a race.
function raceCard(id) {
  const a = raceById(id);
  if (!a) return '';
  const u = compById(a.uniqueTech);
  const env = catalog.envNames.map((n, i) => `<tr><td>${n}</td><td>${a.ideal[i]} ± ${a.tolerances[i]}</td>
    <td style="width:45%"><div class="env-bar" style="margin:0"><div class="range" style="left:${Math.max(0, a.ideal[i] - a.tolerances[i])}%;width:${Math.min(100, a.ideal[i] + a.tolerances[i]) - Math.max(0, a.ideal[i] - a.tolerances[i])}%"></div></div></td></tr>`).join('');
  return `<div class="race-card"><p>${esc(a.description)}</p>
    <table class="kv"><tr><td>Trait</td><td>${esc(a.trait)}</td><td></td></tr><tr><td>Growth</td><td>${+(a.growth * 100).toFixed(1)}% / turn</td><td></td></tr>${env}</table>
    ${u ? `<p><b class="unique">★ ${esc(u.name)}</b> <span class="muted">— unique ${esc(u.kind)} ${compSummary(u)}. Starts with the <i>${esc(a.sigName)}</i> design.</span></p>` : ''}</div>`;
}
const costStr = (c) => `${c.resources}R ${c.minerals.map((m, i) => `${m}${catalog.minerals[i][0]}`).join(' ')}`;

// ---------- routing ----------
window.addEventListener('hashchange', route);
window.addEventListener('load', route);

let G = null; // current game controller

async function route() {
  await loadCatalog();
  if (G) { G.destroy(); G = null; }
  const m = location.hash.match(/^#\/game\/([a-f0-9]+)/);
  if (m) {
    G = new GameUI(m[1]);
    G.init();
  } else {
    renderLobby();
  }
}

// ---------- lobby ----------
async function renderLobby() {
  const app = $('#app');
  app.innerHTML = $('#tpl-lobby').innerHTML;
  const form = $('#create-form');
  const archSel = $('.arch-select', form);
  archSel.innerHTML = archOptions();
  const showDesc = () => ($('.arch-desc', form).innerHTML = raceCard(archSel.value));
  archSel.onchange = showDesc;
  showDesc();
  renderAIStyles(form);
  form.onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(form);
    const body = Object.fromEntries(fd);
    ['maxPlayers', 'numAI', 'turnHours'].forEach((k) => (body[k] = parseInt(body[k], 10) || 0));
    body.aiStyles = $$('#ai-styles .ai-slot select', form).map((s) => s.value);
    try {
      const r = await api('POST', '/games', body);
      Tokens.set(r.gameId, { token: r.token, playerId: r.playerId });
      location.hash = `#/game/${r.gameId}`;
    } catch (err) { toast(err.message, true); }
  };

  let games = [];
  try { games = await api('GET', '/games'); } catch (err) { toast(err.message, true); }
  const mine = Tokens.all();
  // Forget games that no longer exist on the server.
  if (games.length) {
    const live = new Set(games.map((g) => g.id));
    for (const id of Object.keys(mine)) if (!live.has(id)) Tokens.remove(id);
  }
  const myList = games.filter((g) => mine[g.id]);
  const isHostOf = (g) => mine[g.id] && mine[g.id].playerId === g.hostId;
  $('#my-games').innerHTML = myList.length ? myList.map((g) => `
    <div class="item" data-id="${g.id}"><div class="grow"><b>${esc(g.name)}</b><br><span class="muted">${g.status === 'lobby' ? 'Waiting to start' : g.status === 'finished' ? 'Finished' : 'Turn ' + g.turn} · ${g.size} · ${g.humans} human${g.humans === 1 ? '' : 's'}, ${g.numAI} AI${isHostOf(g) ? ' · you host' : ''}</span></div>
    <a href="#/game/${g.id}"><button class="primary">Open</button></a>
    ${isHostOf(g) ? `<button class="danger del-game" title="Delete this game for every player">Delete</button>`
      : `<button class="forget-game" title="Take this game off your list on this browser">Leave</button>`}</div>`).join('')
    : '<p class="muted">You are not in any games yet.</p>';
  $$('#my-games .del-game').forEach((b) => (b.onclick = async () => {
    const id = b.closest('.item').dataset.id, g = myList.find((x) => x.id === id);
    if (!confirm(`Delete "${g.name}" for every player? This cannot be undone.`)) return;
    try { await api('DELETE', `/games/${id}`, undefined, id); Tokens.remove(id); toast("Game deleted"); renderLobby(); }
    catch (e) { toast(e.message, true); }
  }));
  $$('#my-games .forget-game').forEach((b) => (b.onclick = () => {
    const id = b.closest('.item').dataset.id, g = myList.find((x) => x.id === id);
    if (!confirm(`Take "${g.name}" off your list? The game carries on for the other players, and this browser loses access to your empire.`)) return;
    Tokens.remove(id); toast("Taken off your list"); renderLobby();
  }));
  const open = games.filter((g) => !mine[g.id] && g.status === 'lobby' && g.humans < g.maxPlayers);
  $('#open-games').innerHTML = open.length ? open.map((g) => `
    <div class="item" data-id="${g.id}"><div class="grow"><b>${esc(g.name)}</b><br><span class="muted">Host ${esc(g.host)} · ${g.size} · ${g.humans}/${g.maxPlayers} humans, ${g.numAI} AI</span></div>
    <button class="join">Join</button></div>`).join('')
    : '<p class="muted">No open games. Create one!</p>';
  $$('#open-games .join').forEach((b) => (b.onclick = () => showJoinForm(b.closest('.item'), b.closest('.item').dataset.id)));
}

// ---------- AI style pickers on the create form ----------
const styleById = (id) => catalog.aiStyles.find((s) => s.id === id);
const aiChoiceName = (v) => (v === 'random' ? 'Random' : v ? styleById(v).name : 'Race default');
const aiChoiceDesc = (v) => v === 'random' ? 'A style picked at random when the game starts. You find out which in the Scores tab.'
  : v ? `${styleById(v).description} (${raceName(styleById(v).race)}'s own style.)`
  : "Each AI plays its race's own style.";
const aiStyleOptions = (sel) => [['', 'Race default'], ['random', 'Random'], ...catalog.aiStyles.map((s) => [s.id, s.name])]
  .map(([v, n]) => `<option value="${v}" ${v === sel ? 'selected' : ''}>${esc(n)}</option>`).join('');

function renderAIStyles(form) {
  const box = $('#ai-styles', form);
  const numAI = $('input[name=numAI]', form);
  const kept = [];
  const draw = () => {
    $$('.ai-slot select', box).forEach((s, i) => (kept[i] = s.value));
    const n = Math.max(0, Math.min(7, parseInt(numAI.value, 10) || 0));
    if (!n) { box.innerHTML = ''; return; }
    box.innerHTML = `<div class="ai-styles-head"><span>AI styles</span>
        <label class="inline">Set all <select class="ai-all">${aiStyleOptions(null)}</select></label></div>
      <div class="ai-slots">${Array.from({ length: n }, (_, i) => `<label class="ai-slot">AI ${i + 1}
        <select title="${esc(aiChoiceDesc(kept[i] || ''))}">${aiStyleOptions(kept[i] || '')}</select></label>`).join('')}</div>
      <div class="muted ai-style-desc" style="font-size:12px"></div>`;
    const desc = $('.ai-style-desc', box);
    const allSel = $('.ai-all', box);
    allSel.selectedIndex = -1;
    const show = (v) => (desc.textContent = `${aiChoiceName(v)}: ${aiChoiceDesc(v)}`);
    show(kept[0] || '');
    $$('.ai-slot select', box).forEach((s) => (s.onchange = () => { s.title = aiChoiceDesc(s.value); show(s.value); allSel.selectedIndex = -1; }));
    allSel.onchange = () => {
      $$('.ai-slot select', box).forEach((s) => { s.value = allSel.value; s.title = aiChoiceDesc(s.value); });
      show(allSel.value);
    };
  };
  numAI.addEventListener('input', draw);
  draw();
}

function showJoinForm(container, gameId) {
  container.innerHTML = `<form class="form" style="width:100%">
    <label>Your empire name <input name="playerName" required maxlength="32"></label>
    <label>Race <select name="archetype">${archOptions()}</select></label>
    <div class="arch-desc"></div>
    <button class="primary">Join game</button></form>`;
  const sel = $('select[name=archetype]', container);
  const show = () => ($('.arch-desc', container).innerHTML = raceCard(sel.value));
  sel.onchange = show;
  show();
  $('form', container).onsubmit = async (e) => {
    e.preventDefault();
    const body = Object.fromEntries(new FormData(e.target));
    try {
      const r = await api('POST', `/games/${gameId}/join`, body);
      Tokens.set(r.gameId, { token: r.token, playerId: r.playerId });
      location.hash = `#/game/${r.gameId}`;
    } catch (err) { toast(err.message, true); }
  };
}

// ---------- game ----------
class GameUI {
  constructor(id) {
    this.id = id;
    this.view = null;
    this.sel = null; // {type:'planet'|'fleet', id}
    this.tab = 'select';
    this.cam = null;
    this.wpMode = false;
    this.designDraft = null;
  }

  destroy() { clearInterval(this.poll); window.removeEventListener('resize', this.onResize); window.removeEventListener('keydown', this.onKey); }

  async init() {
    await this.refresh(true);
    this.poll = setInterval(() => this.checkForUpdates(), 8000);
  }

  get me() { return this.view && this.view.me; }
  planet(id) { return this.view.planets[id]; }
  fleet(id) { return this.view.fleets.find((f) => f.id === id); }
  player(id) { return this.view.players[id]; }
  design(id) { return this.me.designs.find((d) => d.id === id); }
  call(method, path, body) { return api(method, `/games/${this.id}${path}`, body, this.id); }

  async refresh(full) {
    const prevTurn = this.view && this.view.turn;
    const prevStatus = this.view && this.view.status;
    try {
      this.view = await this.call('GET', '');
    } catch (err) {
      $('#app').innerHTML = `<div class="waiting"><h2>${esc(err.message)}</h2><a href="#/">Back to lobby</a></div>`;
      return;
    }
    if (prevTurn !== undefined && prevTurn !== null && this.view.turn !== prevTurn) {
      toast(`Turn ${this.view.turn} has begun`);
      full = true;
    }
    if (prevStatus !== this.view.status) full = true;
    if (full) this.renderAll(); else this.renderPartial();
  }

  async checkForUpdates() {
    try {
      const v = await this.call('GET', '');
      if (v.turn !== this.view.turn || v.status !== this.view.status) {
        await this.refresh(true);
      } else {
        this.view.players = v.players;
        if (this.view.status !== 'lobby') this.renderTopbar(); else this.renderAll();
      }
    } catch { /* offline; try later */ }
  }

  // Run an order, then reload state and re-render the side panel and map.
  async act(method, path, body, okMsg) {
    try {
      const r = await this.call(method, path, body);
      if (okMsg) toast(okMsg);
      await this.refresh(false);
      return r;
    } catch (err) {
      toast(err.message, true);
      return null;
    }
  }

  renderAll() {
    const v = this.view;
    const tok = Tokens.get(this.id);
    if (v.status === 'lobby' || !tok || !v.me) return this.renderWaitingRoom();
    if (!$('#map')) {
      $('#app').innerHTML = $('#tpl-game').innerHTML;
      this.setupMap();
      $$('.tabs button').forEach((b) => (b.onclick = () => { this.tab = b.dataset.tab; this.wpMode = false; this.renderPanel(); this.draw(); }));
      $('#btn-submit').onclick = () => this.act('POST', '/submit', { submitted: !this.me.submitted });
      $('#btn-generate').onclick = () => { if (confirm('Generate the next turn now, even if not everyone has submitted?')) this.act('POST', '/generate', {}); };
    }
    if (!this.cam) this.fit();
    if (!this.sel) {
      const hw = v.planets.find((p) => p.owner === this.me.id && p.homeworld) || v.planets.find((p) => p.owner === this.me.id);
      if (hw) { this.sel = { type: 'planet', id: hw.id }; this.centerOn(hw.x, hw.y); }
    }
    if (this.sel && this.sel.type === 'fleet' && !this.fleet(this.sel.id)) this.sel = null;
    this.renderPartial();
  }

  renderPartial() {
    if (!$('#map')) return this.renderAll();
    this.renderTopbar();
    this.renderPanel();
    this.draw();
  }

  renderWaitingRoom() {
    const v = this.view;
    const tok = Tokens.get(this.id);
    const meP = tok && v.players.find((p) => p.id === tok.playerId);
    const isHost = meP && meP.isHost;
    let html = `<div class="lobby"><header class="hero"><h1>${esc(v.name)}</h1>`;
    if (v.status === 'lobby') {
      html += `<p>Waiting for players. Share this link: <br><code>${esc(location.href)}</code></p></header>
      <div class="card"><h2>Players (${v.players.length} joined, ${v.settings.maxPlayers} human seats, ${v.settings.numAI} AI to be added)</h2>
      ${v.settings.numAI ? `<p class="muted" style="font-size:13px">AI styles: ${Array.from({ length: v.settings.numAI }, (_, i) => esc(aiChoiceName((v.settings.aiStyles || [])[i] || ''))).join(', ')}</p>` : ''}
      <div class="list">${v.players.map((p) => `<div class="item"><span class="dot" style="background:${p.color};width:12px;height:12px;border-radius:50%"></span>
      <div class="grow">${esc(p.name)} ${p.isHost ? '<span class="muted">(host)</span>' : ''}</div><span class="muted">${esc(raceName(p.archetype))}</span></div>`).join('')}</div>`;
      if (isHost) html += `<p><button id="btn-start" class="primary">Start game</button> <button id="btn-del" class="danger">Delete game</button></p>`;
      else if (meP) html += `<p class="muted">Waiting for the host to start the game…</p>`;
      else if (v.players.filter((p) => !p.isAI).length < v.settings.maxPlayers) html += `<div id="join-here"></div>`;
      html += `</div>`;
    } else {
      html += `<p>You are not a player in this game.</p></header>`;
    }
    html += `<p style="text-align:center"><a href="#/">Back to lobby</a></p></div>`;
    $('#app').innerHTML = html;
    if ($('#btn-start')) $('#btn-start').onclick = () => this.act('POST', '/start', {});
    if ($('#btn-del')) $('#btn-del').onclick = async () => {
      if (!confirm('Delete this game?')) return;
      try { await this.call('DELETE', ''); Tokens.remove(this.id); location.hash = '#/'; } catch (e) { toast(e.message, true); }
    };
    if ($('#join-here')) {
      showJoinForm($('#join-here'), this.id);
      // After joining from here, the hash doesn't change, so reload.
      $('#join-here form').addEventListener('submit', () => setTimeout(() => this.refresh(true), 500));
    }
  }

  renderTopbar() {
    const v = this.view, me = this.me;
    $('#tb-name').textContent = v.name;
    $('#tb-turn').textContent = v.status === 'finished' ? 'Game over' : `Turn ${v.turn}`;
    const t = me.totals;
    let dl = '';
    if (v.turnDeadline) {
      const mins = Math.max(0, Math.round((new Date(v.turnDeadline) - Date.now()) / 60000));
      dl = ` · next turn in ${mins >= 60 ? Math.floor(mins / 60) + 'h ' : ''}${mins % 60}m`;
    }
    $('#tb-stats').textContent = `${t.planets} planets · ${fmt(t.pop)} pop · ${fmt(t.resources)} resources/turn · ${t.ships} ships${dl}`;
    $('#tb-players').innerHTML = v.players.map((p) => `<span class="pl" title="${esc(p.name)}${p.isAI ? ` (AI ${esc(p.aiStyle || '')})` : ''}${p.eliminated ? ' — eliminated' : ''}">
      <span class="dot" style="background:${p.color};opacity:${p.eliminated ? 0.3 : 1}"></span>${p.isAI ? '🤖' : p.submitted ? '✓' : '…'}</span>`).join('');
    const btn = $('#btn-submit');
    btn.textContent = me.submitted ? 'Waiting… (undo)' : 'Submit turn';
    btn.className = me.submitted ? '' : 'primary';
    btn.disabled = v.status !== 'active' || me.eliminated;
    const meP = v.players[me.id];
    $('#btn-generate').classList.toggle('hidden', !(meP.isHost && v.status === 'active'));
    const n = (me.messages || []).length;
    $('#msg-count').textContent = n || '';
    const nb = (v.battles || []).length;
    const bb = $('#tb-battles');
    bb.classList.toggle('hidden', nb === 0);
    bb.textContent = `⚔ ${nb} battle${nb === 1 ? '' : 's'}`;
    bb.onclick = () => { if (nb === 1) this.replay(0); else { this.tab = 'messages'; this.renderPanel(); } };
  }

  // ---------- map ----------
  setupMap() {
    const c = $('#map');
    this.canvas = c;
    this.ctx = c.getContext('2d');
    this.onResize = () => this.draw();
    window.addEventListener('resize', this.onResize);
    this.onKey = (e) => { if (e.key === 'Escape' && this.wpMode) { this.wpMode = false; this.renderPanel(); this.draw(); } };
    window.addEventListener('keydown', this.onKey);
    let drag = null;
    c.addEventListener('mousedown', (e) => { drag = { x: e.clientX, y: e.clientY, cx: this.cam.x, cy: this.cam.y, moved: false }; });
    window.addEventListener('mousemove', (e) => {
      if (!drag) return;
      const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      if (Math.abs(dx) + Math.abs(dy) > 4) drag.moved = true;
      if (drag.moved) { this.cam.x = drag.cx - dx / this.cam.s; this.cam.y = drag.cy - dy / this.cam.s; this.draw(); }
    });
    window.addEventListener('mouseup', (e) => {
      if (drag && !drag.moved && e.target === c) this.onMapClick(e);
      drag = null;
    });
    c.addEventListener('wheel', (e) => {
      e.preventDefault();
      const r = c.getBoundingClientRect();
      const [wx, wy] = this.toWorld(e.clientX - r.left, e.clientY - r.top);
      const f = Math.exp(-e.deltaY * 0.0015);
      this.cam.s = Math.min(12, Math.max(0.2, this.cam.s * f));
      const [wx2, wy2] = this.toWorld(e.clientX - r.left, e.clientY - r.top);
      this.cam.x += wx - wx2; this.cam.y += wy - wy2;
      this.draw();
    }, { passive: false });
    // Touch: single-finger pan, tap to click.
    let touch = null;
    c.addEventListener('touchstart', (e) => { const t = e.touches[0]; touch = { x: t.clientX, y: t.clientY, cx: this.cam.x, cy: this.cam.y, moved: false }; }, { passive: true });
    c.addEventListener('touchmove', (e) => {
      if (!touch) return;
      const t = e.touches[0];
      const dx = t.clientX - touch.x, dy = t.clientY - touch.y;
      if (Math.abs(dx) + Math.abs(dy) > 6) touch.moved = true;
      this.cam.x = touch.cx - dx / this.cam.s; this.cam.y = touch.cy - dy / this.cam.s; this.draw();
    }, { passive: true });
    c.addEventListener('touchend', (e) => {
      if (touch && !touch.moved) this.onMapClick({ clientX: touch.x, clientY: touch.y, shiftKey: false });
      touch = null;
    });
    $$('.map-tools input').forEach((i) => (i.onchange = () => this.draw()));
    $('[data-tool=fit]').onclick = () => { this.fit(); this.draw(); };
  }

  fit() {
    const c = this.canvas || $('#map');
    const w = c ? c.clientWidth || 800 : 800, h = c ? c.clientHeight || 600 : 600;
    this.cam = { x: this.view.width / 2, y: this.view.height / 2, s: Math.min(w / (this.view.width + 40), h / (this.view.height + 40)) };
  }
  centerOn(x, y) { if (this.cam) { this.cam.x = x; this.cam.y = y; } }
  toScreen(x, y) { const c = this.canvas; return [(x - this.cam.x) * this.cam.s + c.clientWidth / 2, (y - this.cam.y) * this.cam.s + c.clientHeight / 2]; }
  toWorld(sx, sy) { const c = this.canvas; return [(sx - c.clientWidth / 2) / this.cam.s + this.cam.x, (sy - c.clientHeight / 2) / this.cam.s + this.cam.y]; }

  // Screen offset for fleets so they don't sit on top of their planet.
  fleetPos(f) {
    const g = this.groupOf(f);
    return g ? this.groupPos(g) : this.basePos(f);
  }

  basePos(f) {
    const [sx, sy] = this.toScreen(f.x, f.y);
    if (f.planetId >= 0) return [sx + 9, sy - 9];
    return [sx, sy];
  }

  groupPos(g) {
    const [x, y] = this.basePos(g.fleets[0]);
    const [ax, ay] = g.adj || [0, 0];
    return [x + g.slot * 13 + ax, y + ay];
  }

  // layoutMarkers nudges fleet markers that would sit on a planet name to
  // the nearest spot clear of names and other markers. The shift is kept in
  // g.adj so clicks and the selection ring follow the drawn marker.
  layoutMarkers(groups, names) {
    const hits = (r, list, skip) => list.reduce((n, o, i) => (i !== skip && r[0] < o[2] && r[2] > o[0] && r[1] < o[3] && r[3] > o[1] ? n + 1 : n), 0);
    const box = (x, y) => [x - 10, y - 10, x + 10, y + 10];
    groups.forEach((g) => (g.adj = [0, 0]));
    const marks = groups.map((g) => box(...this.groupPos(g)));
    const dirs = [[0, -1], [1, 0], [-1, 0], [1, -1], [-1, -1], [1, 1], [-1, 1], [0, 1]];
    groups.forEach((g, i) => {
      if (!hits(marks[i], names)) return;
      const [x, y] = this.groupPos(g);
      let best = null, bestScore = Infinity;
      for (const d of [6, 10, 14, 18, 24, 30]) {
        for (const [dx, dy] of dirs) {
          const r = box(x + dx * d, y + dy * d);
          const score = hits(r, names) * 100 + hits(r, marks, i) * 10 + d / 100;
          if (score < bestScore) { bestScore = score; best = [dx * d, dy * d, r]; }
        }
        if (bestScore < 1) break;
      }
      g.adj = [best[0], best[1]];
      marks[i] = best[2];
    });
  }

  // drawBadges places fleet-count badges so they touch neither each other
  // nor other markers: each tries spots round its marker, nearest first, and
  // takes the first clear one (or the least crowded). A badge moved away from
  // its marker gets a thin leader line back to it.
  drawBadges(ctx, badges, boxes) {
    ctx.font = 'bold 9px sans-serif';
    const H = 11, gap = 2;
    const overlap = (r) => boxes.reduce((n, o) => {
      const w = Math.min(r[2], o[2]) - Math.max(r[0], o[0]) + gap, h = Math.min(r[3], o[3]) - Math.max(r[1], o[1]) + gap;
      return w > 0 && h > 0 ? n + w * h : n;
    }, 0);
    const dirs = [[1, 1], [1, -1], [-1, 1], [-1, -1], [1, 0], [-1, 0], [0, 1], [0, -1]];
    badges.sort((a, b) => b.n - a.n);
    for (const bd of badges) {
      const W = ctx.measureText(bd.label).width + 5;
      let best = null, bestScore = Infinity;
      for (const ring of [0, 1, 2, 3]) {
        for (const [dx, dy] of dirs) {
          const cx = bd.x + dx * (4 + W / 2 + ring * 9), cy = bd.y + dy * (3 + H / 2 + ring * 8);
          const r = [cx - W / 2, cy - H / 2, cx + W / 2, cy + H / 2];
          const score = overlap(r) * 100 + ring;
          if (score < bestScore) { bestScore = score; best = r; }
          if (score === ring) break;
        }
        if (bestScore < 100) break;
      }
      boxes.push(best);
      const [x0, y0, x1, y1] = best;
      const cx = (x0 + x1) / 2, cy = (y0 + y1) / 2;
      if (Math.hypot(cx - bd.x, cy - bd.y) > 16) {
        ctx.strokeStyle = bd.col; ctx.globalAlpha = 0.6;
        ctx.beginPath(); ctx.moveTo(bd.x, bd.y); ctx.lineTo(cx, cy); ctx.stroke(); ctx.globalAlpha = 1;
      }
      ctx.fillStyle = 'rgba(8,12,24,.9)'; ctx.strokeStyle = bd.col;
      ctx.beginPath(); ctx.rect(x0, y0, x1 - x0, y1 - y0); ctx.fill(); ctx.stroke();
      ctx.fillStyle = '#fff'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
      ctx.fillText(bd.label, cx, cy + 0.5);
    }
  }

  // fleetGroups bundles fleets of one empire at one spot. Own groups come
  // first at each spot, then the others in player order.
  fleetGroups() {
    const v = this.view;
    if (this._groupsView === v) return this._groups;
    const bySpot = new Map();
    for (const f of v.fleets) {
      const spot = `${f.x.toFixed(1)},${f.y.toFixed(1)}`;
      if (!bySpot.has(spot)) bySpot.set(spot, new Map());
      const owners = bySpot.get(spot);
      if (!owners.has(f.owner)) owners.set(f.owner, { key: `${spot}/${f.owner}`, owner: f.owner, own: f.own, fleets: [] });
      owners.get(f.owner).fleets.push(f);
    }
    const groups = [];
    this._fleetGroup = new Map();
    for (const owners of bySpot.values()) {
      const list = [...owners.values()].sort((a, b) => (b.own ? 1 : 0) - (a.own ? 1 : 0) || a.owner - b.owner);
      list.forEach((g, i) => {
        g.slot = i;
        g.ships = g.fleets.reduce((n, f) => n + f.ships, 0);
        groups.push(g);
        g.fleets.forEach((f) => this._fleetGroup.set(f.id, g));
      });
    }
    this._groups = groups;
    this._groupsView = v;
    return groups;
  }

  groupOf(f) { this.fleetGroups(); return this._fleetGroup.get(f.id); }

  // groupMove is the shared last-turn movement of a group in transit, or
  // null if it is in orbit, holding still, or its fleets move differently.
  groupMove(g) {
    const ms = g.fleets.map((f) => (f.planetId < 0 && f.move ? f.move : null));
    if (ms.some((m) => !m)) return null;
    const [a] = ms;
    if (ms.some((m) => Math.abs(m[0] - a[0]) > 0.5 || Math.abs(m[1] - a[1]) > 0.5)) return null;
    return a;
  }

  // heading describes how a foreign fleet moved last turn: compass
  // direction, rough warp, and the first world in its path at that pace.
  heading(f) {
    if (!f.move) return f.planetId >= 0 ? 'In orbit' : 'Holding position';
    const [dx, dy] = f.move, d = Math.hypot(dx, dy);
    const dirs = ['east', 'southeast', 'south', 'southwest', 'west', 'northwest', 'north', 'northeast'];
    const compass = (x, y) => dirs[(Math.round(Math.atan2(y, x) / (Math.PI / 4)) + 8) % 8];
    const warp = Math.max(1, Math.round(Math.sqrt(d)));
    if (f.planetId >= 0) return `Arrived last turn from the ${compass(-dx, -dy)}`;
    const ux = dx / d, uy = dy / d;
    let best = null, bestAlong = Infinity;
    for (const p of this.view.planets) {
      const vx = p.x - f.x, vy = p.y - f.y;
      const along = vx * ux + vy * uy;
      if (along <= 0.5) continue;
      const lateral = Math.abs(vx * uy - vy * ux);
      if (lateral <= Math.max(6, along * 0.12) && along < bestAlong) { best = p; bestAlong = along; }
    }
    const turns = best ? Math.max(1, Math.ceil(bestAlong / d)) : 0;
    const toward = best ? ` · toward <a href="#" data-planet="${best.id}">${esc(best.name)}</a> (${turns} turn${turns > 1 ? 's' : ''} at this speed)` : '';
    return `Heading ${compass(dx, dy)} at about warp ${warp}${toward}`;
  }
  groupByKey(key) { return this.fleetGroups().find((g) => g.key === key); }

  hitTest(sx, sy) {
    let best = null, bd = 14;
    for (const p of this.view.planets) {
      const [x, y] = this.toScreen(p.x, p.y);
      const d = Math.hypot(x - sx, y - sy);
      if (d < bd) { bd = d; best = { type: 'planet', id: p.id }; }
    }
    let bf = null, bfd = 9;
    for (const g of this.fleetGroups()) {
      const [x, y] = this.groupPos(g);
      const d = Math.hypot(x - sx, y - sy);
      if (d < bfd) { bfd = d; bf = g.fleets.length === 1 ? { type: 'fleet', id: g.fleets[0].id } : { type: 'group', key: g.key }; }
    }
    // Prefer a fleet marker when clicked precisely.
    if (bf && (!best || bfd < 6)) return bf;
    return best;
  }

  onMapClick(e) {
    const r = this.canvas.getBoundingClientRect();
    const sx = e.clientX - r.left, sy = e.clientY - r.top;
    const hit = this.hitTest(sx, sy);
    const selFleet = this.sel && this.sel.type === 'fleet' && this.fleet(this.sel.id);
    if (selFleet && selFleet.own && (this.wpMode || e.shiftKey)) {
      let wp;
      const fs = selFleet.stats;
      const target = this.foreignTarget(hit) || this.ownTarget(hit, selFleet);
      if (target) {
        wp = { x: target.x, y: target.y, planetId: -1, warp: fs.idealWarp, task: '', fleetId: target.id };
      } else if (hit && hit.type === 'planet') {
        const p = this.planet(hit.id);
        wp = { x: p.x, y: p.y, planetId: p.id, warp: fs.idealWarp, task: '' };
      } else {
        const [wx, wy] = this.toWorld(sx, sy);
        wp = { x: Math.round(wx * 10) / 10, y: Math.round(wy * 10) / 10, planetId: -1, warp: fs.idealWarp, task: '' };
      }
      const wps = [...(selFleet.waypoints || []), wp];
      this.act('PUT', `/fleets/${selFleet.id}/waypoints`, { waypoints: wps });
      return;
    }
    this.wpMode = false;
    this.sel = hit;
    this.tab = 'select';
    this.renderPanel();
    this.draw();
  }

  draw() {
    const c = this.canvas;
    if (!c || !this.view || !this.cam) return;
    const dpr = window.devicePixelRatio || 1;
    const W = c.clientWidth, H = c.clientHeight;
    if (c.width !== W * dpr || c.height !== H * dpr) { c.width = W * dpr; c.height = H * dpr; }
    const ctx = this.ctx;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    const v = this.view, me = this.me, s = this.cam.s;
    const showScan = $('#opt-scan').checked, showHab = $('#opt-hab').checked, showNames = $('#opt-names').checked;

    // Galaxy border.
    const [bx, by] = this.toScreen(0, 0);
    ctx.strokeStyle = 'rgba(80,100,160,.25)';
    ctx.setLineDash([4, 6]);
    ctx.strokeRect(bx, by, v.width * s, v.height * s);
    ctx.setLineDash([]);

    if (showScan) {
      ctx.fillStyle = 'rgba(95,212,196,.06)';
      ctx.strokeStyle = 'rgba(95,212,196,.18)';
      const circles = [];
      v.planets.forEach((p) => { if (p.owner === me.id) circles.push([p.x, p.y, p.scanRange]); });
      v.fleets.forEach((f) => { if (f.own) circles.push([f.x, f.y, f.stats.scan]); });
      (v.stations || []).forEach((st) => { if (st.own) circles.push([st.x, st.y, st.scan]); });
      // Detection: contacts only (owner, rough size, heading).
      ctx.save(); ctx.setLineDash([4, 6]); ctx.strokeStyle = 'rgba(95,212,196,.12)';
      for (const [x, y, r] of circles) {
        const [sx, sy] = this.toScreen(x, y);
        ctx.beginPath(); ctx.arc(sx, sy, r * DETECT_MULT * s, 0, Math.PI * 2); ctx.stroke();
      }
      ctx.restore();
      for (const [x, y, r] of circles) {
        const [sx, sy] = this.toScreen(x, y);
        ctx.beginPath(); ctx.arc(sx, sy, r * s, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
      }
    }

    // Waypoint paths of own fleets.
    for (const f of v.fleets) {
      if (!f.own || !f.waypoints || !f.waypoints.length) continue;
      const selected = this.sel && this.sel.type === 'fleet' && this.sel.id === f.id;
      const chasing = !!f.waypoints[0].fleetId;
      ctx.strokeStyle = chasing ? (selected ? 'rgba(240,96,96,.95)' : 'rgba(240,96,96,.5)') : selected ? 'rgba(233,162,59,.9)' : 'rgba(95,212,196,.35)';
      ctx.lineWidth = selected ? 1.5 : 1;
      ctx.setLineDash([5, 4]);
      ctx.beginPath();
      let [px, py] = this.toScreen(f.x, f.y);
      ctx.moveTo(px, py);
      for (const w of f.waypoints) { [px, py] = this.toScreen(w.x, w.y); ctx.lineTo(px, py); }
      if (f.repeat && f.waypoints.length > 1) { const [qx, qy] = this.toScreen(f.waypoints[0].x, f.waypoints[0].y); ctx.lineTo(qx, qy); }
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.lineWidth = 1;
    }

    // Planets. Their discs and names are kept clear of fleet badges.
    const boxes = [];
    const names = [];
    const nameBox = (name, x, y) => { const w = ctx.measureText(name).width / 2; const r = [x - w, y - 7, x + w, y + 4]; boxes.push(r); names.push(r); };
    for (const p of v.planets) {
      const [x, y] = this.toScreen(p.x, p.y);
      if (x < -50 || y < -50 || x > W + 50 || y > H + 50) continue;
      if (p.asteroid) {
        ctx.fillStyle = p.known ? '#b59a72' : '#5a5247';
        for (const [dx, dy, rr] of ASTEROID_ROCKS) { ctx.beginPath(); ctx.arc(x + dx, y + dy, rr, 0, Math.PI * 2); ctx.fill(); }
        boxes.push([x - 6, y - 6, x + 6, y + 6]);
        if (v.fleets.some((f) => f.own && f.mining && f.mineSite === p.id)) {
          ctx.strokeStyle = '#e0b85a'; ctx.setLineDash([2, 3]); ctx.beginPath(); ctx.arc(x, y, 9, 0, Math.PI * 2); ctx.stroke(); ctx.setLineDash([]);
        }
        if (showNames && s > 0.7) {
          ctx.fillStyle = '#8a7f6c'; ctx.font = 'italic 10px system-ui'; ctx.textAlign = 'center';
          ctx.fillText(p.name, x, y + 15);
          nameBox(p.name, x, y + 15);
        }
        continue;
      }
      let col = '#3a4566', r = 3;
      if (p.known) {
        if (p.owner >= 0) { col = v.players[p.owner].color; r = 4 + Math.min(4, Math.sqrt(p.pop / 50000)); }
        else if (showHab) col = p.hab >= 50 ? '#6fcf7b' : p.hab > 0 ? '#d9c24a' : '#8a4a52';
        else col = '#c8d0e8';
      }
      ctx.fillStyle = col;
      ctx.beginPath(); ctx.arc(x, y, r, 0, Math.PI * 2); ctx.fill();
      boxes.push([x - r - 2, y - r - 2, x + r + 2, y + r + 2]);
      if (p.owner === me.id) {
        ctx.strokeStyle = col; ctx.beginPath(); ctx.arc(x, y, r + 3, 0, Math.PI * 2); ctx.stroke();
      }
      if (p.homeworld) { ctx.strokeStyle = '#fff'; ctx.beginPath(); ctx.arc(x, y, r + 6, 0, Math.PI * 2); ctx.stroke(); }
      if (showNames && s > 0.7) {
        ctx.fillStyle = p.owner >= 0 && p.known ? col : '#8d9abb';
        ctx.font = '11px system-ui';
        ctx.textAlign = 'center';
        ctx.fillText(p.name, x, y + r + 13);
        nameBox(p.name, x, y + r + 13);
      }
    }

    // Stations: a square for mining, a diamond for an orbital dock.
    for (const st of v.stations || []) {
      const [x, y] = this.toScreen(st.x, st.y);
      if (x < -50 || y < -50 || x > W + 50 || y > H + 50) continue;
      const col = v.players[st.owner].color;
      ctx.strokeStyle = col; ctx.globalAlpha = 0.6;
      ctx.beginPath(); ctx.arc(x, y, 11, 0, Math.PI * 2); ctx.stroke();
      ctx.globalAlpha = 1;
      ctx.fillStyle = col; ctx.strokeStyle = '#000';
      if (st.mining || !st.dock) { ctx.fillRect(x + 6, y - 11, 6, 6); ctx.strokeRect(x + 6, y - 11, 6, 6); }
      if (st.dock) {
        // Orbital dock: a diamond on the other side.
        ctx.beginPath(); ctx.moveTo(x - 9, y - 14); ctx.lineTo(x - 5, y - 10); ctx.lineTo(x - 9, y - 6); ctx.lineTo(x - 13, y - 10); ctx.closePath();
        ctx.fill(); ctx.stroke();
      }
    }

    // Fleets: one marker per empire per spot, with a count when several
    // fleets share it.
    const badges = [];
    this.layoutMarkers(this.fleetGroups(), names);
    for (const g of this.fleetGroups()) {
      const f = g.fleets[0];
      const [x, y] = this.groupPos(g);
      const col = v.players[f.owner].color;
      if (g.adj[0] || g.adj[1]) {
        // Moved off a planet name: a thin line and dot mark the true spot.
        const tx = x - g.adj[0], ty = y - g.adj[1];
        ctx.strokeStyle = col; ctx.fillStyle = col; ctx.globalAlpha = 0.7;
        ctx.beginPath(); ctx.moveTo(tx, ty); ctx.lineTo(x, y); ctx.stroke();
        ctx.beginPath(); ctx.arc(tx, ty, 1.5, 0, Math.PI * 2); ctx.fill(); ctx.globalAlpha = 1;
      }
      ctx.fillStyle = col;
      ctx.strokeStyle = '#000';
      ctx.beginPath();
      let ang = -Math.PI / 2;
      if (g.fleets.length === 1 && f.own && f.waypoints && f.waypoints.length) {
        const w = f.waypoints[0];
        if (Math.hypot(w.x - f.x, w.y - f.y) > 0.01) ang = Math.atan2(w.y - f.y, w.x - f.x);
      }
      const mv = !g.own && this.groupMove(g);
      if (mv) {
        // Foreign fleets in transit point the way they moved last turn, with
        // a dashed line as far as they go in a turn.
        ang = Math.atan2(mv[1], mv[0]);
        const len = Math.hypot(mv[0], mv[1]) * this.cam.s;
        ctx.save(); ctx.strokeStyle = col; ctx.globalAlpha = 0.7; ctx.setLineDash([3, 3]);
        ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(x + Math.cos(ang) * len, y + Math.sin(ang) * len); ctx.stroke();
        ctx.restore();
        ctx.fillStyle = col; ctx.strokeStyle = '#000';
        ctx.beginPath();
      }
      const sz = 6;
      ctx.moveTo(x + Math.cos(ang) * sz, y + Math.sin(ang) * sz);
      ctx.lineTo(x + Math.cos(ang + 2.5) * sz, y + Math.sin(ang + 2.5) * sz);
      ctx.lineTo(x + Math.cos(ang - 2.5) * sz, y + Math.sin(ang - 2.5) * sz);
      ctx.closePath();
      const contact = g.fleets.every((x) => x.contact);
      if (contact) { ctx.save(); ctx.strokeStyle = col; ctx.lineWidth = 1.5; ctx.stroke(); ctx.restore(); } else { ctx.fill(); ctx.stroke(); }
      if (!f.own) {
        ctx.save(); ctx.strokeStyle = '#e35d6a';
        if (contact) { ctx.setLineDash([2, 3]); ctx.globalAlpha = 0.8; }
        ctx.beginPath(); ctx.arc(x, y, 8, 0, Math.PI * 2); ctx.stroke(); ctx.restore();
      }
      if (g.fleets.length > 1) badges.push({ x, y, col, label: String(g.fleets.length), n: g.fleets.length });
      boxes.push([x - 7, y - 7, x + 7, y + 7]);
    }
    this.drawBadges(ctx, badges, boxes);

    // Selection.
    if (this.sel) {
      let x, y;
      if (this.sel.type === 'planet') { const p = this.planet(this.sel.id); [x, y] = this.toScreen(p.x, p.y); }
      else if (this.sel.type === 'group') { const g = this.groupByKey(this.sel.key); if (g) [x, y] = this.groupPos(g); }
      else { const f = this.fleet(this.sel.id); if (f) [x, y] = this.fleetPos(f); }
      if (x !== undefined) {
        ctx.strokeStyle = '#e9a23b'; ctx.lineWidth = 2;
        ctx.beginPath(); ctx.arc(x, y, 13, 0, Math.PI * 2); ctx.stroke(); ctx.lineWidth = 1;
      }
    }
    $('#map-hint').textContent = this.wpMode ? 'Click planets or space to add waypoints, or an enemy fleet to intercept it. Esc to finish.' :
      (this.sel && this.sel.type === 'fleet' && this.fleet(this.sel.id)?.own ? 'Shift+click to add a waypoint, or Shift+click an enemy fleet to intercept it.' : '');
  }

  // ---------- side panel ----------
  renderPanel() {
    $$('.tabs button').forEach((b) => b.classList.toggle('active', b.dataset.tab === this.tab));
    const el = $('#panel');
    const fn = { select: this.panelSelect, empire: this.panelEmpire, fleets: this.panelFleets, research: this.panelResearch, designs: this.panelDesigns, messages: this.panelMessages, scores: this.panelScores }[this.tab];
    const scroll = el.scrollTop;
    fn.call(this, el);
    el.scrollTop = scroll;
  }

  panelSelect(el) {
    if (this.view.status === 'finished') {
      const w = this.view.winner >= 0 ? this.view.players[this.view.winner] : null;
      el.innerHTML = `<h3>Game over</h3><p>${w ? esc(w.name) + ' won the game.' : 'No empire survived.'}</p>`;
      return;
    }
    if (!this.sel) { el.innerHTML = '<p class="muted">Click a planet or fleet on the map.</p>'; return; }
    if (this.sel.type === 'planet') this.panelPlanet(el, this.planet(this.sel.id));
    else if (this.sel.type === 'group') this.panelGroup(el);
    else {
      const f = this.fleet(this.sel.id);
      if (!f) { el.innerHTML = '<p class="muted">Fleet no longer visible.</p>'; return; }
      this.panelFleet(el, f);
    }
  }

  // panelGroup lists the fleets of one empire sharing a spot.
  panelGroup(el) {
    const g = this.groupByKey(this.sel.key);
    if (!g) { el.innerHTML = '<p class="muted">Those fleets have moved on.</p>'; return; }
    if (g.fleets.length === 1) { this.sel = { type: 'fleet', id: g.fleets[0].id }; return this.panelSelect(el); }
    const v = this.view;
    const owner = v.players[g.owner];
    const f0 = g.fleets[0];
    const where = f0.planetId >= 0 ? `at <a href="#" data-planet="${f0.planetId}">${esc(this.planet(f0.planetId).name)}</a>` : `in deep space (${f0.x.toFixed(0)}, ${f0.y.toFixed(0)})`;
    const armed = g.fleets.filter((f) => f.stats ? f.stats.damage > 0 : true).length;
    let h = `<h3><span class="dot" style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${owner.color}"></span>
      ${g.own ? 'Our fleets' : `${esc(owner.name)} fleets`} ${where}</h3>
      <p class="muted">${g.fleets.length} fleets, ${g.fleets.some((f) => f.contact) ? 'at least ' : ''}${fmt(g.ships)} ships${g.own ? ` (${armed} armed)` : ''}. Click one to select it.</p>
      <table class="grid"><tr><th>Fleet</th><th>Ships</th>${g.own ? '<th>Orders</th>' : '<th>Movement</th>'}</tr>
      ${g.fleets.map((f) => `<tr class="clickable" data-pick="${f.id}"><td>${esc(f.name)}${f.contact ? ` <span class="muted">(${f.scannedTurn ? `tracked, scanned turn ${f.scannedTurn}` : 'contact'})</span>` : ''}</td><td>${f.contact ? f.shipsApprox : f.ships}</td>${g.own ? `<td class="muted" style="font-size:12px">${f.waypoints && f.waypoints.length ? (f.waypoints[0].fleetId ? this.wpName(f.waypoints[0]) : `→ ${esc(f.waypoints[f.waypoints.length - 1].planetId >= 0 ? this.planet(f.waypoints[f.waypoints.length - 1].planetId).name : 'deep space')}${f.repeat ? ' ↻' : ''}`) : 'holding'}</td>` : `<td class="muted" style="font-size:12px">${this.heading(f)}</td>`}</tr>`).join('')}</table>`;
    const lead = g.fleets.reduce((x, y) => (y.ships > x.ships ? y : x));
    if (g.own) h += `<p><button id="g-merge" class="primary">Merge all ${g.fleets.length} into ${esc(lead.name)}</button></p>`;
    el.innerHTML = h;
    this.bindPlanetLinks(el);
    $$('[data-pick]', el).forEach((r) => (r.onclick = () => { this.sel = { type: 'fleet', id: +r.dataset.pick }; this.renderPanel(); this.draw(); }));
    if ($('#g-merge', el)) $('#g-merge', el).onclick = async () => {
      try {
        for (const f of g.fleets) if (f !== lead) await this.call('POST', `/fleets/${lead.id}/merge`, { fromId: f.id });
        toast(`Merged into ${lead.name}`);
      } catch (err) { toast(err.message, true); }
      this.sel = { type: 'fleet', id: lead.id };
      await this.refresh(false);
    };
  }

  envBars(p) {
    const me = this.me;
    return catalog.envNames.map((n, i) => {
      const lo = Math.max(0, me.race.ideal[i] - me.tolerance[i]), hi = Math.min(100, me.race.ideal[i] + me.tolerance[i]);
      return `<div class="muted" style="font-size:12px">${n}: ${p.env[i]}</div>
        <div class="env-bar"><div class="range" style="left:${lo}%;width:${hi - lo}%"></div><div class="mark" style="left:calc(${p.env[i]}% - 1px)"></div></div>`;
    }).join('');
  }

  panelPlanet(el, p) {
    const v = this.view, me = this.me;
    const own = p.owner === me.id;
    const owner = p.owner >= 0 ? v.players[p.owner] : null;
    let h = `<h3>${esc(p.name)} ${p.homeworld ? '<span class="pill">Homeworld</span>' : ''}</h3>`;
    h += `<div class="muted">(${p.x.toFixed(0)}, ${p.y.toFixed(0)}) · ${owner ? `<span style="color:${owner.color}">${esc(owner.name)}</span>` : p.known ? 'Uninhabited' : 'Unexplored'}
      ${p.known && !own ? ` · data from turn ${p.seenTurn}` : ''}</div>`;
    if (!p.known) {
      h += `<p class="muted">${p.asteroid ? 'An asteroid field. Scout it to learn its mineral content.' : 'Send a scout to learn about this world.'}</p>`;
    } else {
      if (p.asteroid) {
        h += `<p class="muted">An asteroid field: it can't be colonized, but mining ships can harvest it. Asteroids are rich, but they wear out quickly.</p>`;
      } else {
        const habCls = p.hab >= 50 ? 'good' : p.hab > 0 ? 'warn' : 'bad';
        h += `<h4>Environment <span class="${habCls}" style="float:right">${p.hab}% habitable</span></h4>${this.envBars(p)}`;
        if (p.owner < 0) h += `<p class="muted" style="font-size:12px">Unclaimed: mining ships can harvest its minerals.</p>`;
      }
      h += `<h4>Minerals</h4><table class="grid"><tr><th></th><th>Concentration</th><th>Surface</th>${own ? '<th>Mined/turn</th>' : ''}</tr>
        ${catalog.minerals.map((m, i) => `<tr><td>${m}</td><td>${p.conc[i]}</td><td>${fmt(p.surface[i])} kT</td>${own ? `<td>${p.mineRate[i]}</td>` : ''}</tr>`).join('')}</table>`;
      if (p.homeworld) h += `<p class="muted" style="font-size:12px">Homeworld core deposits: mining never drives concentration below ${HOMEWORLD_MIN_CONC}.</p>`;
      if (p.owner >= 0) {
        h += `<h4>Colony</h4><table class="kv">
          <tr><td>Population</td><td>${fmt(p.pop)}${own ? ` / ${fmt(p.maxPop)}` : ''}</td></tr>
          ${own ? `<tr><td>Resources</td><td>${p.resources} / turn</td></tr>` : ''}
          <tr><td>Mines</td><td>${p.mines}${own ? ` (cap ${p.instCap}, ${Math.min(p.mines, Math.floor(p.pop / 1000))} worked)` : ''}</td></tr>
          <tr><td>Factories</td><td>${p.factories}${own ? ` (cap ${p.instCap}, ${Math.min(p.factories, Math.floor(p.pop / 1000))} worked)` : ''}</td></tr>
          <tr><td>Defenses</td><td>${p.defenses}</td></tr>
          ${own ? `<tr><td>Scanner range</td><td>${p.scanRange} ly <span class="muted">· detects fleets to ${p.scanRange * DETECT_MULT} ly</span></td></tr>` : ''}</table>`;
      }
    }
    const station = (v.stations || []).find((st) => st.planetId === p.id);
    if (station) {
      const so = v.players[station.owner];
      const kind = station.hull || (station.dock ? 'Orbital dock' : 'Mining station');
      const ss = station.stats;
      h += `<h4>🛰 ${esc(kind)}</h4><table class="kv">
        <tr><td>Station</td><td>${esc(station.name)} <span style="color:${so.color}">(${esc(so.name)})</span>${station.own && station.design ? `<div class="muted" style="font-size:12px">Design: ${esc(station.design.name)} — ${station.design.slots.filter(Boolean).map((id) => esc((compById(id) || { name: id }).name)).join(', ') || 'no parts'}</div>` : ''}</td></tr>
        ${ss ? `<tr><td>Combat</td><td>${ss.damage ? `${ss.damage} damage, range ${ss.range}` : '<span class="muted">Unarmed</span>'} · ${ss.shield} shields${ss.regen ? ` (+${ss.regen}/round)` : ''}
          <div class="muted" style="font-size:12px">Fights in every battle here, never moves${ss.damage ? ', and holds the orbit against enemy colony and station ships' : ''}. Crews repair ${Math.max(10, ss.repair || 0)}% of its armor each turn no armed enemy is in orbit.</div></td></tr>
          ${ss.repair ? `<tr><td>Repair bay</td><td><span class="good">🔧 Our ships here repair ${ss.repair}% of their armor a turn</span></td></tr>` : ''}
          <tr><td>Upkeep</td><td>${station.upkeep} resource${station.upkeep === 1 ? '' : 's'} a turn from research</td></tr>` : station.own ? '' : `<tr><td>Weapons</td><td>${station.armed ? '<span class="bad">Armed</span>' : 'Unarmed'}</td></tr>`}
        <tr><td>Armor</td><td>${station.armor} / ${station.maxArmor}<div class="bar"><div style="width:${100 * station.armor / Math.max(1, station.maxArmor)}%"></div></div></td></tr>`;
      if (station.own && !station.dock) {
        h += `<tr><td>Fuel</td><td>${station.refuel ? `<span class="good">⛽ Refuels our fleets here: ${station.refuel}% of their tanks a turn</span>` : '<span class="bad">⛽ Not refuelling: an armed enemy fleet is here, or another empire holds this world</span>'}<div class="muted" style="font-size:12px">A dock fills tanks completely.</div></td></tr>`;
      }
      if (station.own && station.dock) {
        h += `<tr><td>Dock</td><td>${station.working ? '<span class="good">⚓ Working: refuels our fleets here and builds ships</span>' : '<span class="bad">Shut down: an armed enemy fleet is here, or another empire holds this world</span>'}
          <div class="muted" style="font-size:12px">Builds with up to ${station.dockRate} resources a turn taken from our research budget, and minerals from ${own ? "this world's surface" : 'its storage (unload minerals here to fill it)'}.</div></td></tr>`;
      }
      if (station.own && (station.mining || !station.dock)) {
        const active = station.yield.some((x) => x > 0);
        h += `<tr><td>Output</td><td>${active ? `+${station.yield.map((m, i) => `${m} ${catalog.minerals[i]}`).join(', ')} per turn` : !station.mining ? '<span class="muted">No mining parts</span>' : `<span class="bad">Idle: ${esc(station.idle || 'nothing to mine')}</span>`}
          <div class="muted" style="font-size:12px">${station.mining} kT per mineral per turn at 100% · scanner ${station.scan} ly${station.mining ? '' : ' · fit Drill Rigs or mining parts with a refit to start mining'}</div></td></tr>
          ${own ? '<tr><td>Delivery</td><td>Straight onto the planet\'s surface</td></tr>'
            : `<tr><td>Storage</td><td>${station.stock.map((m, i) => `${m} ${catalog.minerals[i]}`).join(', ')} — ${station.stock.reduce((a, b) => a + b, 0)}/${station.cap} kT
              <div class="muted" style="font-size:12px">Send a fleet with a cargo hold here with the Mine task to collect.</div></td></tr>`}`;
      } else if (station.own) {
        h += `${own ? '' : `<tr><td>Storage</td><td>${station.stock.map((m, i) => `${m} ${catalog.minerals[i]}`).join(', ')} — ${station.stock.reduce((a, b) => a + b, 0)}/${station.cap} kT</td></tr>`}
          <tr><td>Scanner</td><td>${station.scan} ly</td></tr>`;
      }
      h += `</table>`;
      if (station.own) {
        h += `<h4>Refits</h4>`;
        if (station.upgrade) h += `<p class="good">🔧 ${esc(station.upgrade.name)}: ${station.upgrade.turnsLeft} turn${station.upgrade.turnsLeft === 1 ? '' : 's'} left</p>`;
        const opts = station.options || [];
        h += opts.length ? `<table class="grid">${opts.map((o) => `<tr><td><b>${esc(o.name)}</b><div class="muted" style="font-size:12px">${esc(o.effect)} · ${o.turns} turns</div></td>
            <td style="font-size:12px">${o.cost.map((m, i) => `${m} ${catalog.minerals[i][0]}`).join(' ')}</td>
            <td>${o.ok ? `<button class="small primary" data-upgrade="${o.kind}">Refit</button>` : `<span class="muted" style="font-size:12px">${esc(o.reason)}</span>`}</td></tr>`).join('')}</table>
            <p class="muted" style="font-size:12px">Rebuilds the station to another of our station designs: we pay for the new parts (and a new hull, less half the old one), in minerals ${esc(station.paysFrom)}.</p>`
          : '<p class="muted" style="font-size:12px">Save another station design in the Designs tab to refit this station to it.</p>';
      }
    }
    if (station && station.own && station.dock) h += `<h4>Dock queue</h4><div id="dock-queue"></div>`;
    if (own) h += `<h4>Production queue</h4><div id="queue"></div>`;
    const here = v.fleets.filter((f) => f.planetId === p.id);
    if (here.length) {
      h += `<h4>Fleets in orbit</h4><table class="grid">${here.map((f) => `<tr class="clickable" data-fleet="${f.id}"><td><span style="color:${v.players[f.owner].color}">▲</span> ${esc(f.name)}</td><td>${f.ships} ship${f.ships === 1 ? '' : 's'}</td>
        <td>${this.orbitActions(f, p, station)}</td></tr>`).join('')}</table>`;
    }
    el.innerHTML = h;
    $$('[data-fleet]', el).forEach((r) => (r.onclick = () => { this.sel = { type: 'fleet', id: +r.dataset.fleet }; this.renderPanel(); this.draw(); }));
    $$('[data-mine]', el).forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      this.act('PUT', `/fleets/${b.dataset.mine}/waypoints`, { waypoints: [{ x: p.x, y: p.y, planetId: p.id, warp: 1, task: 'mine' }] }, 'Mining will begin this turn');
    }));
    $$('[data-upgrade]', el).forEach((b) => (b.onclick = () => this.act('POST', `/stations/${station.id}/upgrade`, { kind: b.dataset.upgrade }, 'Refit started')));
    $$('[data-station]', el).forEach((b) => (b.onclick = (e) => {
      e.stopPropagation();
      this.act('PUT', `/fleets/${b.dataset.station}/waypoints`, { waypoints: [{ x: p.x, y: p.y, planetId: p.id, warp: 1, task: 'station' }] }, 'The station will be built this turn');
    }));
    if (station && station.own && station.dock) this.renderQueue($('#dock-queue', el), p, station);
    if (own) this.renderQueue($('#queue', el), p);
  }

  // Buttons for one of our fleets orbiting a planet.
  orbitActions(f, p, station) {
    if (!f.own || !f.stats) return '';
    const st = f.stats, me = this.me.id;
    const out = [];
    if (f.mining && f.mineSite === p.id) out.push('<span class="good">⛏ mining</span>');
    else {
      const canMine = p.owner < 0 && (st.mining > 0 || (station && station.own && st.cargoCap > 0));
      if (canMine) out.push(`<button class="small" data-mine="${f.id}">⛏ ${st.mining > 0 ? 'Mine here' : 'Collect'}</button>`);
    }
    if (st.packed && !station && (p.owner < 0 || p.owner === me)) out.push(`<button class="small" data-station="${f.id}">🛰 Deploy station</button>`);
    else if (st.station && !st.packed && !station && (p.owner < 0 || p.owner === me)) out.push(`<button class="small" data-station="${f.id}">🛰 Build station</button>`);
    if (st.dock && !st.packed && (!station || (station.own && !station.dock)) && (p.owner < 0 || p.owner === me)) out.push(`<button class="small" data-station="${f.id}">⚓ ${station ? 'Add dock' : 'Build dock'}</button>`);
    return out.join(' ');
  }

  itemLabel(it) {
    switch (it.kind) {
      case 'auto_mines': return `Auto: mines (up to ${it.count}/turn)`;
      case 'auto_factories': return `Auto: factories (up to ${it.count}/turn)`;
      case 'auto_defenses': return `Auto: defenses (up to ${it.count}/turn)`;
      case 'mine': return 'Mine';
      case 'factory': return 'Factory';
      case 'defense': return 'Defense';
      case 'terraform': return 'Terraform (1 step)';
      case 'ship': { const d = this.design(it.designId); return d ? `Ship: ${d.name}` : 'Ship (deleted design)'; }
    }
    return it.kind;
  }

  itemCost(it) {
    if (it.kind === 'ship') { const d = this.design(it.designId); return d ? d.stats.cost : null; }
    const k = { auto_mines: 'mine', auto_factories: 'factory', auto_defenses: 'defense' }[it.kind] || it.kind;
    return catalog.installs[k];
  }

  // renderQueue edits a planet's production queue, or with dock, the ship
  // queue of an orbital dock there.
  renderQueue(el, p, dock) {
    const q = ((dock ? dock.queue : p.queue) || []).map((it) => ({ ...it }));
    const path = dock ? `/stations/${dock.id}/queue` : `/planets/${p.id}/queue`;
    const save = () => this.act('PUT', path, { items: q.map(({ kind, designId, count }) => ({ kind, designId, count })) });
    const options = dock ? this.me.designs.map((d) => `<option value="ship:${d.id}">Ship: ${esc(d.name)} — ${costStr(d.stats.cost)}</option>`).join('') : [['auto_factories', 'Auto: factories'], ['auto_mines', 'Auto: mines'], ['auto_defenses', 'Auto: defenses'],
      ['factory', 'Factory'], ['mine', 'Mine'], ['defense', 'Defense'], ['terraform', 'Terraform']]
      .map(([k, n]) => `<option value="${k}">${n} — ${costStr(catalog.installs[{ auto_mines: 'mine', auto_factories: 'factory', auto_defenses: 'defense' }[k] || k])}</option>`).join('')
      + this.me.designs.map((d) => `<option value="ship:${d.id}">Ship: ${esc(d.name)} — ${costStr(d.stats.cost)}</option>`).join('');
    el.innerHTML = (q.length ? q.map((it, i) => {
      const c = this.itemCost(it);
      const prog = c && it.resPaid ? ` <span class="muted">(${Math.round(100 * it.resPaid / Math.max(1, c.resources))}% paid)</span>` : '';
      return `<div class="queue-item" data-i="${i}"><span class="grow">${esc(this.itemLabel(it))}${prog}</span>
        <input type="number" min="1" max="999" value="${it.count}" data-act="count">
        <button class="small" data-act="up" title="Move up">↑</button><button class="small" data-act="down" title="Move down">↓</button>
        <button class="small danger" data-act="del" title="Remove">✕</button></div>`;
    }).join('') : `<p class="muted">${dock ? 'No ships queued at this dock.' : 'Queue is empty — unspent resources go to research.'}</p>`)
      + `<div class="row" style="margin-top:8px"><select id="q-add" style="flex:1">${options}</select><input id="q-n" type="number" min="1" max="999" value="1"><button id="q-btn">Add</button></div>
      <p class="muted" style="font-size:12px">${dock ? 'Docks build ships only. New ships start here with full tanks.' : 'Auto items build as many as are useful each turn without blocking the queue. Leftover resources go to research.'}</p>`;
    $$('.queue-item', el).forEach((row) => {
      const i = +row.dataset.i;
      $('[data-act=count]', row).onchange = (e) => { q[i].count = Math.max(1, parseInt(e.target.value, 10) || 1); save(); };
      $('[data-act=up]', row).onclick = () => { if (i > 0) { [q[i - 1], q[i]] = [q[i], q[i - 1]]; save(); } };
      $('[data-act=down]', row).onclick = () => { if (i < q.length - 1) { [q[i + 1], q[i]] = [q[i], q[i + 1]]; save(); } };
      $('[data-act=del]', row).onclick = () => { q.splice(i, 1); save(); };
    });
    $('#q-btn', el).onclick = () => {
      const val = $('#q-add', el).value;
      const n = Math.max(1, parseInt($('#q-n', el).value, 10) || 1);
      if (val.startsWith('ship:')) q.push({ kind: 'ship', designId: +val.slice(5), count: n });
      else q.push({ kind: val, count: n });
      save();
    };
  }

  // foreignTarget returns the foreign fleet a map hit points at (the largest
  // one of a group), or null.
  foreignTarget(hit) {
    if (!hit) return null;
    let fl = [];
    if (hit.type === 'fleet') fl = [this.fleet(hit.id)];
    else if (hit.type === 'group') fl = (this.fleetGroups().find((g) => g.key === hit.key) || { fleets: [] }).fleets;
    fl = fl.filter((f) => f && !f.own).sort((a, b) => b.ships - a.ships);
    return fl[0] || null;
  }

  // ownTarget returns another fleet of ours that a map hit points at, so a
  // waypoint there meets it (a tanker, say) instead of stopping nearby.
  ownTarget(hit, self) {
    if (!hit) return null;
    let fl = [];
    if (hit.type === 'fleet') fl = [this.fleet(hit.id)];
    else if (hit.type === 'group') fl = (this.fleetGroups().find((g) => g.key === hit.key) || { fleets: [] }).fleets;
    fl = fl.filter((f) => f && f.own && f.id !== self.id).sort((a, b) => b.ships - a.ships);
    return fl[0] || null;
  }

  // tankerHtml offers our tankers elsewhere to fly out and refuel fleet f.
  tankerHtml(f) {
    const st = f.stats;
    if (st.ramscoop || st.tanker) return '';
    const tankers = this.view.fleets.filter((o) => o.own && o.id !== f.id && o.stats && o.stats.tanker && Math.hypot(o.x - f.x, o.y - f.y) >= 0.01)
      .map((o) => ({ o, d: Math.hypot(o.x - f.x, o.y - f.y) })).sort((a, b) => a.d - b.d);
    if (!tankers.length) return '';
    const coming = tankers.filter(({ o }) => o.waypoints && o.waypoints.length && o.waypoints[0].fleetId === f.id);
    const turns = (o, d) => Math.max(1, Math.ceil(d / (o.stats.idealWarp * o.stats.idealWarp)));
    return `<h4>Send a tanker</h4>${coming.length ? `<p style="font-size:12px" class="good">⛽ On the way: ${coming.map(({ o, d }) => `${esc(o.name)} (~${turns(o, d)} turn${turns(o, d) > 1 ? 's' : ''})`).join(', ')}</p>` : ''}
      <div class="row"><select id="tk-fleet">${tankers.map(({ o, d }) => `<option value="${o.id}">${esc(o.name)} (${fmt(o.fuel)} mg, ${d.toFixed(0)} ly, ~${turns(o, d)} turn${turns(o, d) > 1 ? 's' : ''})</option>`).join('')}</select>
      <button id="tk-go" class="small">⛽ Send</button></div>
      <p class="muted" style="font-size:12px">Replaces the tanker's orders. It flies to this fleet, following it if it moves, and tops it up when they meet, keeping enough fuel to get home. Tip: with the tanker selected, Shift+click this fleet on the map.</p>`;
  }

  // interceptHtml offers our armed fleets to chase a foreign fleet.
  interceptHtml(f) {
    const mine = this.view.fleets.filter((o) => o.own && o.stats && o.stats.damage > 0)
      .map((o) => ({ o, d: Math.hypot(o.x - f.x, o.y - f.y) })).sort((a, b) => a.d - b.d);
    if (!mine.length) return '';
    const chasing = mine.filter(({ o }) => o.waypoints && o.waypoints.length && o.waypoints[0].fleetId === f.id);
    return `<h4>Intercept</h4>${chasing.length ? `<p style="font-size:12px">🎯 Chased by ${chasing.map(({ o }) => esc(o.name)).join(', ')}</p>` : ''}
      <div class="row"><select id="ic-fleet">${mine.map(({ o, d }) => `<option value="${o.id}">${esc(o.name)} (${o.ships} ship${o.ships === 1 ? '' : 's'}, ${d.toFixed(0)} ly, ~${Math.max(1, Math.ceil(d / (o.stats.idealWarp * o.stats.idealWarp)))} turn${Math.ceil(d / (o.stats.idealWarp * o.stats.idealWarp)) > 1 ? 's' : ''})</option>`).join('')}</select>
      <button id="ic-go" class="primary small">🎯 Intercept</button></div>
      <p class="muted" style="font-size:12px">Replaces that fleet's orders. It tracks this fleet each turn, steering for where it is heading, and fights it when it catches up. If the target leaves detection range, the chaser heads for its last known position. Tip: with one of your fleets selected, Shift+click an enemy fleet.</p>`;
  }

  bindIntercept(el, f) {
    const go = $('#ic-go', el);
    if (!go) return;
    go.onclick = () => {
      const o = this.fleet(+$('#ic-fleet', el).value);
      if (!o) return;
      this.act('PUT', `/fleets/${o.id}/waypoints`, { waypoints: [{ x: f.x, y: f.y, planetId: -1, warp: o.stats.idealWarp, task: '', fleetId: f.id }] }, `${o.name} will intercept ${f.name}`);
    };
  }

  wpName(w) {
    if (w.fleetId) {
      const t = this.fleet(w.fleetId);
      return `🎯 ${t ? esc(t.name) : `fleet #${w.fleetId} <span class="muted">(out of contact)</span>`}`;
    }
    return w.planetId >= 0 ? esc(this.planet(w.planetId).name) : `Space (${w.x.toFixed(0)}, ${w.y.toFixed(0)})`;
  }

  panelFleet(el, f) {
    const v = this.view;
    const owner = v.players[f.owner];
    let h = `<h3><span style="color:${owner.color}">▲</span> ${esc(f.name)}</h3>`;
    const loc = f.planetId >= 0 ? `orbiting <a href="#" data-planet="${f.planetId}">${esc(this.planet(f.planetId).name)}</a>` : `in deep space (${f.x.toFixed(0)}, ${f.y.toFixed(0)})`;
    h += `<div class="muted">${loc}</div>`;
    if (f.contact) {
      h += `<p>${this.heading(f)}</p>
        <table class="kv"><tr><td>Owner</td><td><span style="color:${owner.color}">${esc(owner.name)}</span></td></tr>
        <tr><td>Size</td><td>${f.shipsApprox} ship${f.shipsApprox === '1' ? '' : 's'}</td></tr>
        ${f.scannedTurn ? '' : '<tr><td>Ships</td><td class="muted">Unknown</td></tr>'}</table>
        ${f.scannedTurn ? `<h4>Ships <span class="muted" style="font-size:12px;text-transform:none;letter-spacing:0">as last scanned, turn ${f.scannedTurn}</span></h4>
        <table class="grid">${(f.stacks || []).map((s) => `<tr><td>${esc(s.name)}</td><td>× ${s.count}</td></tr>`).join('')}</table>
        <p class="muted" style="font-size:12px">Mass ${fmt(f.mass)} kT then.${f.resized ? ' <span class="bad">Its size has changed since: ships have joined or left.</span>' : ''}</p>
        <p class="muted" style="font-size:12px">📡 Tracked since we last scanned it: now beyond scanner range but still detected, so its heading and rough size stay current. Its ships are remembered for as long as it stays detected.</p>`
        : '<p class="muted" style="font-size:12px">📡 A contact: detected beyond scanner range, so only its owner, rough size and heading are known. Bring a scanner within range to identify its ships. Once scanned, its ships are remembered for as long as it stays detected.</p>'}`;
      h += this.interceptHtml(f);
      el.innerHTML = h;
      this.bindPlanetLinks(el);
      this.bindIntercept(el, f);
      return;
    }
    if (!f.own) {
      h += `<p>${this.heading(f)}</p>`;
      h += `<h4>Ships</h4><table class="grid">${f.stacks.map((s) => `<tr><td>${esc(s.name)}</td><td>× ${s.count}</td></tr>`).join('')}</table>
        <p class="muted">Owner: <span style="color:${owner.color}">${esc(owner.name)}</span> · Mass ${fmt(f.mass)} kT</p>
        <p class="muted" style="font-size:12px">Heading and speed come from its movement last turn; its orders are unknown.</p>`;
      h += this.interceptHtml(f);
      el.innerHTML = h;
      this.bindPlanetLinks(el);
      this.bindIntercept(el, f);
      return;
    }
    const st = f.stats;
    const wps = f.waypoints || [];
    h += `<div class="row" style="margin-top:6px"><button class="small" id="f-rename">Rename</button></div>`;
    h += `<h4>Ships</h4><table class="grid">${f.stacks.map((s) => `<tr><td>${esc(s.name)} <span class="muted">(${esc(s.hull)})</span>${s.damage ? `<div style="font-size:12px" class="bad" title="Battle damage: wear on every ship, plus more on the lead ship">🔧 ${fmt(s.damage)} of ${fmt(s.shipArmor * s.count)} armor damaged${s.wear ? ` · every ship −${s.wear}` : ''}</div>` : ''}</td><td>× ${s.count}</td>
      <td>${f.ships > 1 && !f.refit ? `<button class="small" data-split="${s.designId}" data-max="${s.count}">Split</button>` : ''}</td></tr>`).join('')}</table>`;
    h += `<table class="kv">
      <tr><td>Speed</td><td>warp ${st.idealWarp} efficient, ${st.maxWarp} max</td></tr>
      <tr><td>Fuel</td><td>${st.ramscoop ? '<span class="good">Ramscoop: burns no fuel</span>' : `${fmt(f.fuel)} / ${fmt(st.fuelCap)} mg<div class="bar"><div style="width:${100 * f.fuel / Math.max(1, st.fuelCap)}%"></div></div>
        <span class="muted" style="font-size:12px">${fuelRateStr(st, st.idealWarp)} at warp ${st.idealWarp} · range ${fuelRangeStr(f.fuel, st.fuelUse[st.idealWarp])}</span>`}
        ${st.tanker ? '<div class="muted" style="font-size:12px">⛽ Tanker: each turn it tops up your other fleets here, keeping enough fuel to get home.</div>' : ''}</td></tr>
      <tr><td>Cargo</td><td>${f.cargo.colonists} kT colonists (${fmt(f.cargo.colonists * 100)}), ${f.cargo.minerals.map((m, i) => `${m} ${catalog.minerals[i]}`).join(', ')} — ${f.cargo.colonists + f.cargo.minerals.reduce((a, b) => a + b, 0)}/${st.cargoCap} kT</td></tr>
      ${st.damaged ? `<tr><td>Repairs</td><td>${f.repair ? `<span class="good">🔧 Repairing ${f.repair}% of a ship's armor a turn</span>` : '<span class="bad">🔧 Damaged</span>'} · ${fmt(st.damaged)} armor to fix
        <div class="muted" style="font-size:12px">Ships repair ${SHIPYARD_REPAIR}% of their armor a turn at our worlds and working docks, faster at a station with a repair bay, and not at all in deep space or with an armed enemy in orbit.</div></td></tr>` : ''}
      <tr><td>Combat</td><td>${st.damage} damage${st.range ? `, range ${st.range}` : ''} · ${fmt(st.armor)} armor · ${st.shield} shields · battle speed ${st.speed}</td></tr>
      <tr><td>Scanner</td><td>${st.scan} ly <span class="muted">· detects fleets to ${st.scan * DETECT_MULT} ly</span>${st.canColonize ? ' · can colonize' : ''}</td></tr>
      ${st.stealth ? `<tr><td>Stealth</td><td>👻 ${st.stealth}% <div class="muted" style="font-size:12px">Enemy scanners reach only ${100 - st.stealth}% as far against this fleet, less ${STEALTH_PER_ELECTRONICS} points for each of the viewer's Electronics levels. A fleet is as stealthy as its least stealthy ship.</div></td></tr>` : ''}
      ${st.blight ? `<tr><td>Bio-weapons</td><td><span class="bad">☣ Blight ${st.blight} a turn</span><div class="muted" style="font-size:12px">Park over an enemy colony: each turn its environment moves ${st.blight} point${st.blight === 1 ? '' : 's'} away from its owner's ideal (half while it has planetary defenses). The owner can terraform it back.</div></td></tr>` : ''}
      ${st.dock && !st.packed ? '<tr><td>Dock kit</td><td><span class="good">⚓ Can deploy an orbital dock</span><div class="muted" style="font-size:12px">Give a waypoint at an asteroid, unclaimed world or our own planet the Build station task, or add it to our mining station there. The dock refuels our fleets and builds ships. One ship is used up.</div></td></tr>' : ''}
      ${st.packed ? `<tr><td>Packed station</td><td><span class="good">🛰 Can deploy a station</span><div class="muted" style="font-size:12px">Towed at warp ${TOW_WARP}, burning no fuel. It can't fire or raise shields until deployed: escort it. Give a waypoint at an asteroid, unclaimed world or our own planet the Build station task. One station per planet.</div></td></tr>` : ''}
      ${st.station && !st.packed ? '<tr><td>Station kit</td><td><span class="good">🛰 Can deploy a mining station</span><div class="muted" style="font-size:12px">Give a waypoint at an asteroid, unclaimed world or our own planet the Build station task. One ship is used up.</div></td></tr>' : ''}
      ${st.mining ? `<tr><td>Mining</td><td>${st.mining} kT per mineral per turn at 100% concentration
        ${f.mining ? (() => {
          const atSite = f.planetId === f.mineSite && (!wps.length || f.repeat);
          return `<div class="good" style="font-size:12px">⛏ ${atSite ? 'Mining' : 'Hauling a load from'} ${esc(this.planet(f.mineSite).name)}${atSite ? `: +${f.mineYield.map((m, i) => `${m} ${catalog.minerals[i]}`).join(', ')} per turn${f.repeat ? ', then on with the route' : ''}` : ''}</div>`;
        })() : '<div class="muted" style="font-size:12px">Give a waypoint the Mine task to start a mining run.</div>'}</td></tr>` : ''}</table>`;

    // Waypoints.
    h += `<h4>Orders</h4>`;
    let px = f.x, py = f.y, total = 0, fuel = f.fuel;
    h += wps.length ? wps.map((w, i) => {
      const d = Math.hypot(w.x - px, w.y - py); px = w.x; py = w.y;
      total += Math.ceil(d / (w.warp * w.warp) || 0);
      const name = this.wpName(w);
      // Fuel needed for this leg. A fleet ends a turn at every waypoint, so it
      // fills up at our planets and docks, and tops up at our other stations.
      let fuelStr = '';
      if (!st.ramscoop) {
        const need = (st.fuelUse[Math.min(w.warp, st.maxWarp)] || 0) * d;
        fuel -= need;
        fuelStr = fuel < -0.01 ? ` · <span class="bad" title="Not enough fuel: the fleet will slow down, down to warp 1 when empty">⛽ ${fmt(Math.ceil(need))} — short ${fmt(Math.ceil(-fuel))}</span>`
          : ` · ⛽ ${fmt(Math.ceil(need))}`;
        const wpPlanet = w.planetId >= 0 ? this.planet(w.planetId) : null;
        const wpStation = wpPlanet && (v.stations || []).find((x) => x.own && x.planetId === wpPlanet.id);
        fuel = Math.max(fuel, 0);
        if (wpPlanet && wpPlanet.owner === this.me.id) fuel = st.fuelCap;
        else if (wpStation && wpStation.refuel) {
          fuel = Math.min(st.fuelCap, fuel + st.fuelCap * wpStation.refuel / 100);
          if (wpStation.refuel < 100) fuelStr += ` <span class="good" title="${esc(wpStation.name)} tops up ${wpStation.refuel}% of the tank each turn the fleet ends there">+${wpStation.refuel}% refuel</span>`;
        }
      }
      return `<div class="wp" data-i="${i}"><span class="grow">${i + 1}. ${name} <span class="muted">${d.toFixed(0)} ly · ~${total} turn${total === 1 ? '' : 's'}${fuelStr}</span></span>
        <select data-act="warp">${Array.from({ length: st.maxWarp }, (_, k) => k + 1).map((k) => `<option ${k === w.warp ? 'selected' : ''} value="${k}">W${k}${k === st.idealWarp ? '*' : ''}</option>`).join('')}</select>
        ${w.fleetId ? '<span class="muted" style="font-size:12px">intercept</span>' : `<select data-act="task"><option value="">No task</option><option value="colonize" ${w.task === 'colonize' ? 'selected' : ''}>Colonize</option><option value="unload" ${w.task === 'unload' ? 'selected' : ''}>Unload / invade</option>${st.cargoCap || w.task === 'load' || w.task === 'loadcol' ? ['All minerals', ...catalog.minerals].map((m, k) => `<option value="load:${k}" ${w.task === 'load' && (w.mineral || 0) === k ? 'selected' : ''}>Load ${k ? m : 'all minerals'}</option>`).join('') + `<option value="loadcol" ${w.task === 'loadcol' ? 'selected' : ''}>Load colonists</option>` : ''}${st.mining || st.cargoCap || w.task === 'mine' ? `<option value="mine" ${w.task === 'mine' ? 'selected' : ''}>Mine / collect</option>` : ''}${st.station || st.dock || w.task === 'station' ? `<option value="station" ${w.task === 'station' ? 'selected' : ''}>Build station${st.dock ? ' / dock' : ''}</option>` : ''}</select>`}
        <button class="small danger" data-act="del">✕</button></div>`;
    }).join('') + (f.repeat && wps.length ? `<p class="muted" style="font-size:12px">↻ then back to 1. ${esc(wps[0].planetId >= 0 ? this.planet(wps[0].planetId).name : 'the first waypoint')}, and around again.</p>` : '')
      : '<p class="muted">No orders: fleet holds position.</p>';
    h += `<label class="row" style="gap:6px;margin:6px 0" title="When the fleet finishes its last waypoint it starts again from the first">
        <input type="checkbox" id="wp-repeat" ${f.repeat ? 'checked' : ''}> ↻ Repeat orders</label>`;
    if (st.mining) {
      h += `<p class="muted" style="font-size:12px">Mining route: add a waypoint at the asteroid with <b>Mine / collect</b>, then one at your world with <b>Unload</b>, and tick Repeat. The fleet mines until its hold is full, delivers the load and goes back.</p>`;
    } else if (st.cargoCap) {
      h += `<p class="muted" style="font-size:12px">Supply route: <b>Load minerals</b> (or colonists) at one of your worlds or stations, <b>Unload</b> at another, and tick Repeat. Colonist loads always leave at least 5,000 people behind.</p>`;
    }
    h += `<div class="row"><button id="wp-mode" class="${this.wpMode ? 'primary' : ''}">${this.wpMode ? 'Done adding' : 'Add waypoints'}</button>
      ${wps.length ? '<button id="wp-clear">Clear</button>' : ''}</div>
      <p class="muted" style="font-size:12px">Speed is warp² ly per turn. ${st.ramscoop ? 'Ramscoop fleets never need fuel.' : 'Above the efficient warp (*), fuel use climbs steeply. Fleets refuel fully at your planets and docks, and a quarter of the tank a turn at your other stations; an empty fleet drifts at warp 1.'}</p>`;

    // Cargo transfer at own planet.
    const pl = f.planetId >= 0 ? this.planet(f.planetId) : null;
    if (pl && pl.owner === this.me.id && st.cargoCap > 0) {
      h += `<h4>Transfer with ${esc(pl.name)}</h4>
        <div class="row" style="font-size:12px"><label>Colonists (kT) <input id="t-col" type="number" value="0"></label>
        ${catalog.minerals.map((m, i) => `<label>${m} <input id="t-m${i}" type="number" value="0"></label>`).join('')}</div>
        <div class="row" style="margin-top:6px"><button id="t-load">Load</button><button id="t-unload">Unload</button>
        <button id="t-fillcol">Fill with colonists</button><button id="t-all">Unload all</button></div>`;
    }
    // Refits at an orbital dock.
    const mins = (m) => m.map((x, i) => `${fmt(x)} ${catalog.minerals[i]}`).join(', ');
    const dname = (id) => (this.design(id) || { name: '?' }).name;
    if (f.refit) {
      h += `<h4>Refit</h4><p class="good" style="font-size:12px">🔧 Refitting ${f.refit.count} ${esc(dname(f.refit.from))} to ${esc(dname(f.refit.to))}: ${f.refit.turnsLeft} turn${f.refit.turnsLeft === 1 ? '' : 's'} left. The fleet holds position until it's done; work pauses while an armed enemy is in orbit.</p>
        <div class="row"><button id="f-refit-cancel">Cancel refit (refund ${mins(f.refit.cost)})</button></div>`;
    } else if (f.refitOptions) {
      h += `<h4>Refit</h4><p class="muted" style="font-size:12px">Swap a stack's parts for another of our designs on the same hull. You pay minerals for the new parts only, at once, and the fleet holds position for ${f.refitOptions[0].turns} turns. To refit only some ships, split them off first.</p>
        <table class="grid">${f.refitOptions.map((o, k) => `<tr><td>${o.count} ${esc(dname(o.from))} → <b>${esc(o.name)}</b><div class="muted" style="font-size:11px">${o.cost.some((x) => x) ? mins(o.cost) : 'no new parts to pay for'}${o.ok ? '' : ` · <span class="bad">${esc(o.reason)}</span>`}</div></td>
          <td><button class="small" data-refit="${k}" ${o.ok ? '' : 'disabled'}>Refit</button></td></tr>`).join('')}</table>`;
    } else if (f.refitNote && !f.refitNote.startsWith('ships can only') && f.planetId >= 0) {
      h += `<p class="muted" style="font-size:12px">Refit: ${esc(f.refitNote)}.</p>`;
    }
    // Scrapping.
    if (f.scrap) {
      h += `<h4>Scrap</h4><p class="muted" style="font-size:12px">Break up ${f.ships === 1 ? 'this ship' : `all ${f.ships} ships`} for ${f.scrapPct}% of the mineral cost${st.damaged ? ', less battle damage' : ''}: ${f.scrap.map((m, i) => `${fmt(m)} ${catalog.minerals[i]}`).join(', ')}${f.scrapPct < 75 ? ' (75% at a station of ours with a dock or repair bay)' : ''}. Cargo is unloaded. To scrap only some ships, split them off first.</p>
        <div class="row"><button id="f-scrap" class="danger">Scrap fleet</button></div>`;
    } else if (f.scrapNote && f.planetId >= 0) {
      h += `<p class="muted" style="font-size:12px">Scrap: ${esc(f.scrapNote)}.</p>`;
    }
    h += this.tankerHtml(f);
    // Merge.
    const others = v.fleets.filter((o) => o.own && o.id !== f.id && Math.hypot(o.x - f.x, o.y - f.y) < 0.01);
    if (others.length) {
      // Tankers can pump fuel into (or out to) other fleets here.
      const fuelBtn = (o) => {
        const os = o.stats;
        if (st.tanker && !os.ramscoop && o.fuel < os.fuelCap - 0.5 && f.fuel >= 0.5) {
          return `<button class="small" data-givefuel="${o.id}" title="Pump fuel from ${esc(f.name)} into ${esc(o.name)}">⛽ Refuel (${fmt(Math.ceil(Math.min(os.fuelCap - o.fuel, f.fuel)))})</button> `;
        }
        if (os.tanker && !st.ramscoop && f.fuel < st.fuelCap - 0.5 && o.fuel >= 0.5) {
          return `<button class="small" data-takefuel="${o.id}" title="Take fuel from ${esc(o.name)}">⛽ Take fuel (${fmt(Math.ceil(Math.min(st.fuelCap - f.fuel, o.fuel)))})</button> `;
        }
        return '';
      };
      h += `<h4>Other fleets here</h4><table class="grid">${others.map((o) => `<tr><td>${esc(o.name)} (${o.ships})${o.stats.tanker ? ' <span class="muted">tanker</span>' : ''}
        <div class="muted" style="font-size:11px">${o.stats.ramscoop ? 'ramscoop' : `fuel ${fmt(o.fuel)} / ${fmt(o.stats.fuelCap)}`}</div></td>
        <td>${fuelBtn(o)}<button class="small" data-merge="${o.id}">Merge into this</button> <button class="small" data-select="${o.id}">Select</button></td></tr>`).join('')}</table>`;
    }
    el.innerHTML = h;
    this.bindPlanetLinks(el);

    const saveWps = (list) => this.act('PUT', `/fleets/${f.id}/waypoints`, { waypoints: list });
    $$('.wp', el).forEach((row) => {
      const i = +row.dataset.i;
      $('[data-act=warp]', row).onchange = (e) => { const l = wps.map((w) => ({ ...w })); l[i].warp = +e.target.value; saveWps(l); };
      if ($('[data-act=task]', row)) $('[data-act=task]', row).onchange = (e) => {
        const l = wps.map((w) => ({ ...w }));
        const [task, mineral] = e.target.value.split(':'); // "load:2" = load only the 2nd mineral
        l[i].task = task; l[i].mineral = +(mineral || 0);
        saveWps(l);
      };
      $('[data-act=del]', row).onclick = () => { const l = wps.filter((_, k) => k !== i); saveWps(l); };
    });
    $('#wp-mode', el).onclick = () => { this.wpMode = !this.wpMode; this.renderPanel(); this.draw(); };
    if ($('#wp-clear', el)) $('#wp-clear', el).onclick = () => saveWps([]);
    $('#wp-repeat', el).onchange = (e) => this.act('PUT', `/fleets/${f.id}/repeat`, { repeat: e.target.checked }, e.target.checked ? 'Orders will repeat' : 'Orders will not repeat');
    $('#f-rename', el).onclick = () => {
      const n = prompt('Fleet name', f.name);
      if (n) this.act('PUT', `/fleets/${f.id}/name`, { name: n });
    };
    $$('[data-split]', el).forEach((b) => (b.onclick = async () => {
      const n = parseInt(prompt(`How many ships to split off? (1-${b.dataset.max})`, '1'), 10);
      if (!n) return;
      const r = await this.act('POST', `/fleets/${f.id}/split`, { designId: +b.dataset.split, count: n });
      if (r) { this.sel = { type: 'fleet', id: r.fleetId }; this.renderPanel(); this.draw(); }
    }));
    $$('[data-givefuel]', el).forEach((b) => (b.onclick = () => this.act('POST', `/fleets/${f.id}/refuel`, { target: +b.dataset.givefuel }, 'Fuel transferred')));
    if ($('#tk-go', el)) $('#tk-go', el).onclick = () => {
      const o = this.fleet(+$('#tk-fleet', el).value);
      if (!o) return;
      this.act('PUT', `/fleets/${o.id}/waypoints`, { waypoints: [{ x: f.x, y: f.y, planetId: -1, warp: o.stats.idealWarp, task: '', fleetId: f.id }] }, `${o.name} is on its way to ${f.name}`);
    };
    $$('[data-takefuel]', el).forEach((b) => (b.onclick = () => this.act('POST', `/fleets/${b.dataset.takefuel}/refuel`, { target: f.id }, 'Fuel transferred')));
    $$('[data-refit]', el).forEach((b) => (b.onclick = () => {
      const o = f.refitOptions[+b.dataset.refit];
      this.act('POST', `/fleets/${f.id}/refit`, { from: o.from, to: o.to }, `Refitting to ${o.name}`);
    }));
    if ($('#f-refit-cancel', el)) $('#f-refit-cancel', el).onclick = () => this.act('DELETE', `/fleets/${f.id}/refit`, undefined, 'Refit cancelled');
    if ($('#f-scrap', el)) $('#f-scrap', el).onclick = async () => {
      if (!confirm(`Scrap ${f.name}? This can't be undone.`)) return;
      const pid = f.planetId;
      if (await this.act('POST', `/fleets/${f.id}/scrap`, {}, 'Fleet scrapped')) {
        this.sel = { type: 'planet', id: pid }; this.renderPanel(); this.draw();
      }
    };
    $$('[data-merge]', el).forEach((b) => (b.onclick = () => this.act('POST', `/fleets/${f.id}/merge`, { fromId: +b.dataset.merge })));
    $$('[data-select]', el).forEach((b) => (b.onclick = () => { this.sel = { type: 'fleet', id: +b.dataset.select }; this.renderPanel(); this.draw(); }));
    if ($('#t-load', el)) {
      const read = (sign) => ({ colonists: sign * (parseInt($('#t-col', el).value, 10) || 0), minerals: [0, 1, 2].map((i) => sign * (parseInt($(`#t-m${i}`, el).value, 10) || 0)) });
      $('#t-load', el).onclick = () => this.act('POST', `/fleets/${f.id}/transfer`, read(1));
      $('#t-unload', el).onclick = () => this.act('POST', `/fleets/${f.id}/transfer`, read(-1));
      $('#t-fillcol', el).onclick = () => {
        const space = st.cargoCap - f.cargo.colonists - f.cargo.minerals.reduce((a, b) => a + b, 0);
        const avail = Math.floor((pl.pop - 100) / 100);
        const n = Math.max(0, Math.min(space, avail));
        this.act('POST', `/fleets/${f.id}/transfer`, { colonists: n, minerals: [0, 0, 0] });
      };
      $('#t-all', el).onclick = () => this.act('POST', `/fleets/${f.id}/transfer`, { colonists: -f.cargo.colonists, minerals: f.cargo.minerals.map((m) => -m) });
    }
  }

  bindPlanetLinks(el) {
    $$('[data-planet]', el).forEach((a) => (a.onclick = (e) => {
      e.preventDefault();
      this.sel = { type: 'planet', id: +a.dataset.planet };
      this.tab = 'select';
      const p = this.planet(this.sel.id);
      this.centerOn(p.x, p.y);
      this.renderPanel(); this.draw();
    }));
  }

  panelEmpire(el) {
    const v = this.view, me = this.me;
    const mine = v.planets.filter((p) => p.owner === me.id);
    const fleets = v.fleets.filter((f) => f.own);
    const t = me.totals;
    const a = raceById(me.raceId);
    const u = a && compById(a.uniqueTech);
    let h = `<h3>${esc(me.name)}</h3><div class="muted">${a ? `<b>${esc(a.name)}</b> (${esc(a.trait)}) — ${esc(a.description)}` : ''}</div>
      ${u ? `<div style="margin-top:4px"><b class="unique">★ ${esc(u.name)}</b> <span class="muted">unique ${esc(u.kind)} ${compSummary(u)}</span></div>` : ''}
      <table class="kv" style="margin-top:8px"><tr><td>Population</td><td>${fmt(t.pop)}</td></tr><tr><td>Resources</td><td>${fmt(t.resources)}/turn (${fmt(t.research)} to research${t.upkeep ? `, less ${t.upkeep} station upkeep` : ''})</td></tr>
      <tr><td>Minerals on planets</td><td>${t.minerals.map((m, i) => `${fmt(m)} ${catalog.minerals[i]}`).join(', ')}</td></tr>
      <tr><td>Growth rate</td><td>${(me.growth * 100).toFixed(1).replace(/\.0$/, '')}% / turn${me.growth > me.race.growth + 1e-9 ? ` <span class="muted">(race ${+(me.race.growth * 100).toFixed(1)}% + genetics)</span>` : ''}</td></tr>
      ${catalog.envNames.map((n, i) => `<tr><td>Ideal ${n.toLowerCase()}</td><td>${me.race.ideal[i]} ± ${me.tolerance[i]}</td></tr>`).join('')}</table>`;
    h += `<h4>Planets (${mine.length})</h4><table class="grid"><tr><th>Name</th><th>Pop</th><th>Res</th><th>Hab</th></tr>
      ${mine.sort((x, y) => y.pop - x.pop).map((p) => `<tr class="clickable" data-planet="${p.id}"><td>${esc(p.name)}</td><td>${fmt(p.pop)}</td><td>${p.resources}</td><td>${p.hab}%</td></tr>`).join('')}</table>`;
    const stations = (this.view.stations || []).filter((st) => st.own);
    if (stations.length) {
      h += `<h4>Stations (${stations.length})</h4><table class="grid"><tr><th>Station</th><th>Output/turn</th><th>Stored</th><th>Armor</th><th>Design</th></tr>
        ${stations.map((st) => `<tr class="clickable" data-planet="${st.planetId}"><td>${st.dock ? '⚓ ' : ''}${esc(st.name)}${st.dock && st.queue && st.queue.length ? ` <span class="muted">(building)</span>` : ''}</td><td>${st.yield.reduce((a, b) => a + b, 0)} kT</td>
          <td>${this.planet(st.planetId).owner === this.me.id ? '—' : `${st.stock.reduce((a, b) => a + b, 0)}/${st.cap}`}</td><td>${st.armor}/${st.maxArmor}</td><td>${esc(st.design ? st.design.name : '')}${st.stats && st.stats.damage ? ' ⚔' : ''}${st.upgrade ? ' 🔧' : ''}</td></tr>`).join('')}</table>
        ${t.upkeep ? `<p class="muted" style="font-size:12px">Station upkeep: ${t.upkeep} resource${t.upkeep === 1 ? '' : 's'} a turn, taken from research.</p>` : ''}`;
    }
    const ships = fleets.reduce((n, f) => n + f.ships, 0);
    const war = fleets.filter((f) => f.stats && f.stats.damage > 0).length;
    h += `<h4>Fleets (${fleets.length})</h4><p>${fmt(ships)} ship${ships === 1 ? '' : 's'} in ${fleets.length} fleet${fleets.length === 1 ? '' : 's'}, ${war} of them armed.
      <button class="small" id="e-fleets">Manage fleets →</button></p>`;
    el.innerHTML = h;
    this.bindPlanetLinks(el);
    $('#e-fleets', el).onclick = () => { this.tab = 'fleets'; this.renderPanel(); };
  }

  // fleetRole sorts a fleet into one broad job, from what its ships can do.
  fleetRole(f) {
    const st = f.stats || {};
    if (st.damage > 0) return 'war';
    if (st.canColonize) return 'colony';
    if (st.mining > 0) return 'mining';
    if (st.station || st.dock) return 'station';
    if (st.tanker) return 'tanker';
    if (st.cargoCap > 0) return 'cargo';
    return 'scout';
  }

  // fleetOrders describes what an own fleet is doing, and when it gets there.
  fleetOrders(f) {
    const wps = f.waypoints || [];
    if (wps.length && wps[0].fleetId) return { key: 'chase', text: this.wpName(wps[0]) };
    if (f.mining) return { key: 'mining', text: `⛏ Mining${this.planet(f.mineSite || 0) ? ` at ${esc(this.planet(f.mineSite || 0).name)}` : ''}` };
    if (!wps.length) return { key: 'idle', text: '<span class="muted">Holding</span>' };
    let px = f.x, py = f.y, turns = 0;
    for (const w of wps) { turns += Math.ceil(Math.hypot(w.x - px, w.y - py) / Math.max(1, w.warp * w.warp)); px = w.x; py = w.y; }
    const last = wps[wps.length - 1];
    const dest = last.planetId >= 0 ? esc(this.planet(last.planetId).name) : 'deep space';
    return { key: 'moving', text: `→ ${dest}${f.repeat ? ' ↻' : ` <span class="muted">${turns ? `${turns} turn${turns === 1 ? '' : 's'}` : 'here'}</span>`}` };
  }

  get fleetUI() {
    if (!this._fleetUI) this._fleetUI = { q: '', role: 'all', status: 'all', design: 0, sort: 'name', picked: new Set() };
    return this._fleetUI;
  }

  // panelFleets lists every fleet we own, with filters, sorting and orders
  // for several fleets at once, plus a count of our ships by design.
  panelFleets(el) {
    const v = this.view, ui = this.fleetUI;
    const all = v.fleets.filter((f) => f.own);
    const ids = new Set(all.map((f) => f.id));
    for (const id of [...ui.picked]) if (!ids.has(id)) ui.picked.delete(id);
    const ROLES = { war: '⚔ Warships', colony: '🌱 Colony', mining: '⛏ Mining', station: '🛰 Stations', tanker: '⛽ Tankers', cargo: '📦 Cargo', scout: '🔭 Scouts & other' };
    const icon = (r) => ROLES[r].split(' ')[0];
    const fuelPct = (f) => (f.stats.ramscoop || !f.stats.fuelCap ? 1 : Math.min(1, f.fuel / f.stats.fuelCap));
    const count = (pred) => all.filter(pred).length;
    const roleCount = {};
    for (const f of all) roleCount[this.fleetRole(f)] = (roleCount[this.fleetRole(f)] || 0) + 1;
    const q = ui.q.trim().toLowerCase();
    const where = (f) => (f.planetId >= 0 ? this.planet(f.planetId).name : `Space (${f.x.toFixed(0)}, ${f.y.toFixed(0)})`);
    let list = all.filter((f) => (ui.role === 'all' || this.fleetRole(f) === ui.role)
      && (ui.status === 'all' || (ui.status === 'lowfuel' ? fuelPct(f) < 0.25 : ui.status === 'damaged' ? f.stats.damaged > 0 : this.fleetOrders(f).key === ui.status))
      && (!ui.design || f.stacks.some((s) => s.designId === ui.design))
      && (!q || f.name.toLowerCase().includes(q) || where(f).toLowerCase().includes(q) || f.stacks.some((s) => s.name.toLowerCase().includes(q))));
    const sorters = {
      name: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }),
      ships: (a, b) => b.ships - a.ships,
      power: (a, b) => (b.stats.damage - a.stats.damage) || (b.ships - a.ships),
      where: (a, b) => where(a).localeCompare(where(b)),
      fuel: (a, b) => fuelPct(a) - fuelPct(b),
      orders: (a, b) => this.fleetOrders(a).key.localeCompare(this.fleetOrders(b).key),
    };
    list.sort(sorters[ui.sort] || sorters.name);
    const ships = all.reduce((n, f) => n + f.ships, 0);
    const sortTh = (key, label) => `<th class="clickable" data-sort="${key}">${label}${ui.sort === key ? ' ▾' : ''}</th>`;
    let h = `<h3>Fleets</h3><div class="muted">${fmt(ships)} ships in ${all.length} fleets · ${count((f) => this.fleetOrders(f).key === 'idle')} holding · ${count((f) => fuelPct(f) < 0.25)} low on fuel</div>
      <div class="row" style="margin-top:8px;gap:6px;flex-wrap:wrap">
        <input id="fl-q" type="search" placeholder="Search name, place or design" value="${esc(ui.q)}" style="flex:1;min-width:140px">
        <select id="fl-role"><option value="all">All roles (${all.length})</option>${Object.keys(ROLES).filter((r) => roleCount[r]).map((r) => `<option value="${r}" ${ui.role === r ? 'selected' : ''}>${ROLES[r]} (${roleCount[r]})</option>`).join('')}</select>
        <select id="fl-status">${[['all', 'Any orders'], ['idle', 'Holding'], ['moving', 'Moving'], ['chase', 'Intercepting'], ['mining', 'Mining'], ['lowfuel', 'Low fuel'], ['damaged', 'Damaged']].map(([k, l]) => `<option value="${k}" ${ui.status === k ? 'selected' : ''}>${l}</option>`).join('')}</select>
      </div>`;
    if (ui.design) {
      const d = this.me.designs.find((x) => x.id === ui.design);
      h += `<p style="font-size:12px">Showing fleets with <b>${esc(d ? d.name : 'design')}</b> <button class="small" id="fl-nodesign">✕</button></p>`;
    }
    h += `<table class="grid fleet-list"><tr><th><input type="checkbox" id="fl-all" ${list.length && list.every((f) => ui.picked.has(f.id)) ? 'checked' : ''}></th>
      ${sortTh('name', 'Fleet')}${sortTh('ships', 'Ships')}${sortTh('where', 'Location')}${sortTh('orders', 'Orders')}${sortTh('fuel', 'Fuel')}</tr>
      ${list.map((f) => {
        const fp = fuelPct(f);
        const fuel = f.stats.ramscoop ? '<span class="muted" title="Ramscoop: needs no fuel">∞</span>' : `<span class="${fp < 0.25 ? 'bad' : fp < 0.5 ? 'warn' : 'muted'}">${Math.round(fp * 100)}%</span>`;
        // The ship mix, unless the name already says it (e.g. "Picket #12" of Pickets).
        const mix = f.stacks.length === 1 && f.name.startsWith(f.stacks[0].name) ? '' : f.stacks.map((s) => `${s.count} × ${s.name}`).join(', ');
        return `<tr data-fl="${f.id}" class="clickable${this.sel && this.sel.type === 'fleet' && this.sel.id === f.id ? ' sel' : ''}"><td><input type="checkbox" data-pick="${f.id}" ${ui.picked.has(f.id) ? 'checked' : ''}></td>
          <td><span title="${ROLES[this.fleetRole(f)]}">${icon(this.fleetRole(f))}</span> ${esc(f.name)}${f.stats.stealth ? ` <span title="Stealth ${f.stats.stealth}%">👻</span>` : ''}${f.refit ? ` <span title="Refitting: ${f.refit.turnsLeft} turn${f.refit.turnsLeft === 1 ? '' : 's'} left">🛠</span>` : ''}${f.stats.damaged ? ` <span title="${fmt(f.stats.damaged)} armor of battle damage${f.repair ? `, repairing ${f.repair}% a turn` : ''}">🔧</span>` : ''}${mix ? `<div class="muted" style="font-size:11px">${esc(mix)}</div>` : ''}</td>
          <td>${f.ships}${f.stats.damage > 0 ? `<div class="muted" style="font-size:11px" title="Damage per round">⚔ ${fmt(f.stats.damage)}</div>` : ''}</td>
          <td style="font-size:12px">${f.planetId >= 0 ? `<a href="#" data-planet="${f.planetId}">${esc(this.planet(f.planetId).name)}</a>` : `<span class="muted">${where(f)}</span>`}</td>
          <td style="font-size:12px">${this.fleetOrders(f).text}</td><td style="font-size:12px">${fuel}</td></tr>`;
      }).join('') || `<tr><td colspan="6" class="muted">No fleets match.</td></tr>`}</table>`;
    // Orders for the picked fleets.
    const picked = all.filter((f) => ui.picked.has(f.id));
    if (picked.length) {
      const sameSpot = picked.every((f) => Math.hypot(f.x - picked[0].x, f.y - picked[0].y) < 0.01);
      const known = v.planets.filter((pl) => pl.name).sort((a, b) => (b.owner === this.me.id) - (a.owner === this.me.id) || a.name.localeCompare(b.name));
      h += `<div class="project" style="margin-top:8px"><b>${picked.length} fleet${picked.length === 1 ? '' : 's'} selected</b>
        <div class="row" style="margin-top:6px;gap:6px;flex-wrap:wrap">
          <select id="fl-dest">${known.map((pl) => `<option value="${pl.id}">${pl.owner === this.me.id ? '● ' : ''}${esc(pl.name)}</option>`).join('')}</select>
          <button class="small primary" id="fl-send">Send there</button>
          <button class="small" id="fl-stop">Clear orders</button>
          ${picked.length > 1 ? `<button class="small" id="fl-merge" ${sameSpot ? '' : 'disabled title="Only fleets at the same place can merge"'}>Merge</button>` : ''}
          <button class="small" id="fl-none">Unselect</button></div>
        <p class="muted" style="font-size:11px;margin:4px 0 0">Send replaces each fleet's orders with a trip at its efficient warp. ● marks our worlds.</p></div>`;
    }
    // Ships by design.
    const byDesign = new Map();
    for (const f of all) for (const s of f.stacks) {
      const e = byDesign.get(s.designId) || { name: s.name, hull: s.hull, ships: 0, fleets: 0 };
      e.ships += s.count; e.fleets++;
      byDesign.set(s.designId, e);
    }
    h += `<h4>Ships by design</h4><table class="grid"><tr><th>Design</th><th>Ships</th><th>Fleets</th></tr>
      ${[...byDesign].sort((a, b) => b[1].ships - a[1].ships).map(([id, e]) => `<tr class="clickable" data-design="${id}"><td>${esc(e.name)} <span class="muted">(${esc(e.hull)})</span></td><td>${e.ships}</td><td>${e.fleets}</td></tr>`).join('')}</table>
      <p class="muted" style="font-size:11px">Click a design to list the fleets that carry it.</p>`;
    el.innerHTML = h;
    this.bindPlanetLinks(el);

    const rerender = () => { const y = el.scrollTop; this.panelFleets(el); el.scrollTop = y; };
    const qi = $('#fl-q', el);
    qi.oninput = () => {
      ui.q = qi.value;
      const at = qi.selectionStart;
      rerender();
      const n = $('#fl-q', el); n.focus(); n.setSelectionRange(at, at);
    };
    $('#fl-role', el).onchange = (e) => { ui.role = e.target.value; rerender(); };
    $('#fl-status', el).onchange = (e) => { ui.status = e.target.value; rerender(); };
    if ($('#fl-nodesign', el)) $('#fl-nodesign', el).onclick = () => { ui.design = 0; rerender(); };
    $$('[data-sort]', el).forEach((th) => (th.onclick = () => { ui.sort = th.dataset.sort; rerender(); }));
    $('#fl-all', el).onchange = (e) => { for (const f of list) e.target.checked ? ui.picked.add(f.id) : ui.picked.delete(f.id); rerender(); };
    $$('[data-pick]', el).forEach((cb) => {
      cb.onclick = (e) => e.stopPropagation();
      cb.onchange = () => { cb.checked ? ui.picked.add(+cb.dataset.pick) : ui.picked.delete(+cb.dataset.pick); rerender(); };
    });
    $$('tr[data-fl]', el).forEach((r) => (r.onclick = (e) => {
      if (e.target.closest('a')) return;
      const f = this.fleet(+r.dataset.fl);
      this.sel = { type: 'fleet', id: f.id }; this.tab = 'select'; this.centerOn(f.x, f.y); this.renderPanel(); this.draw();
    }));
    $$('[data-design]', el).forEach((r) => (r.onclick = () => { ui.design = +r.dataset.design; ui.role = 'all'; ui.status = 'all'; rerender(); el.scrollTop = 0; }));
    const bulk = async (fn, msg) => {
      try {
        for (const f of picked) await fn(f);
        toast(msg);
      } catch (err) { toast(err.message, true); }
      await this.refresh(false);
    };
    if ($('#fl-send', el)) $('#fl-send', el).onclick = () => {
      const pl = this.planet(+$('#fl-dest', el).value);
      bulk((f) => this.call('PUT', `/fleets/${f.id}/waypoints`, { waypoints: [{ x: pl.x, y: pl.y, planetId: pl.id, warp: f.stats.idealWarp, task: '' }] }),
        `${picked.length} fleet${picked.length === 1 ? '' : 's'} heading for ${pl.name}`);
    };
    if ($('#fl-stop', el)) $('#fl-stop', el).onclick = () => bulk((f) => this.call('PUT', `/fleets/${f.id}/waypoints`, { waypoints: [] }), 'Orders cleared');
    if ($('#fl-merge', el)) $('#fl-merge', el).onclick = () => {
      const lead = picked.reduce((x, y) => (y.ships > x.ships ? y : x));
      bulk((f) => (f === lead ? null : this.call('POST', `/fleets/${lead.id}/merge`, { fromId: f.id })), `Merged into ${lead.name}`).then(() => ui.picked.clear());
    };
    if ($('#fl-none', el)) $('#fl-none', el).onclick = () => { ui.picked.clear(); rerender(); };
  }

  panelResearch(el) {
    const me = this.me;
    const proj = me.project ? compById(me.project) : null;
    let h = `<h3>Research</h3>
      <div class="row"><label>Spend <input id="r-pct" type="range" min="0" max="100" step="5" value="${me.researchPct}"> <b id="r-pct-v">${me.researchPct}%</b> of resources on research</label></div>
      <p class="muted" style="font-size:12px">About ${fmt(me.totals.research)} points per turn${me.race.sciMult !== 1 ? ` (×${me.race.sciMult} race bonus)` : ''}, plus unspent production.
      ${proj ? 'Points go to the current project first, then to the selected field.' : 'Points go to the selected field.'}</p>`;
    if (proj) {
      h += `<div class="project"><b>Project: ${esc(proj.name)}</b> <span class="muted">${fmt(me.projectDone)}/${fmt(proj.unlockCost)}</span>
        <div class="bar"><div style="width:${100 * me.projectDone / proj.unlockCost}%"></div></div>
        <button class="small" id="r-cancel">Stop project</button></div>`;
    }
    h += this.readyList();
    h += `<h4>Fields</h4><table class="grid"><tr><th></th><th>Field</th><th>Level</th><th>Progress</th></tr>`;
    catalog.fields.forEach((name, i) => {
      const unlocks = [...catalog.components.filter((c) => c.req.field === i && c.req.level === me.tech[i] + 1 && (!c.race || c.race === me.raceId))
        .map((c) => c.parents ? c.name + ' (option)' : c.name),
        ...catalog.hulls.filter((x) => x.req.field === i && x.req.level === me.tech[i] + 1).map((x) => x.name + ' hull')];
      h += `<tr><td><input type="radio" name="field" value="${i}" ${me.researching === i ? 'checked' : ''}></td><td>${name}
        ${unlocks.length ? `<div class="muted" style="font-size:11px">Next: ${esc(unlocks.join(', '))}</div>` : ''}</td><td>${me.tech[i]}</td>
        <td style="width:35%"><div class="bar"><div style="width:${100 * me.progress[i] / me.nextCost[i]}%"></div></div><span class="muted" style="font-size:11px">${fmt(me.progress[i])}/${fmt(me.nextCost[i])}</span></td></tr>`;
    });
    h += `</table><p class="muted" style="font-size:12px">Field levels open up new parts. Parts below a fork (┬) must then be developed as a research project, so choose your path.</p>`;
    h += `<h4 id="tech-tree">Technology tree</h4>${this.techTree()}`;
    el.innerHTML = h;
    this.wireTree(el);
    const save = (project) => this.act('PUT', '/research', { field: +$('input[name=field]:checked', el).value, pct: +$('#r-pct', el).value, project: project === undefined ? me.project : project });
    $('#r-pct', el).oninput = (e) => ($('#r-pct-v', el).textContent = e.target.value + '%');
    $('#r-pct', el).onchange = () => save();
    $$('input[name=field]', el).forEach((r) => (r.onchange = () => save()));
    $$('[data-research]', el).forEach((b) => (b.onclick = () => save(b.dataset.research)));
    if ($('#r-cancel', el)) $('#r-cancel', el).onclick = () => save('');
  }

  // UI state of the tech tree, kept across renders and sessions.
  get treeUI() {
    if (!this._treeUI) {
      let saved = {};
      try { saved = JSON.parse(localStorage.getItem('nr_tree') || '{}'); } catch { /* ignore */ }
      this._treeUI = { open: saved.open || {}, hideDone: saved.hideDone !== false, q: '' };
    }
    return this._treeUI;
  }

  saveTreeUI() {
    const t = this.treeUI;
    localStorage.setItem('nr_tree', JSON.stringify({ open: t.open, hideDone: t.hideDone }));
  }

  // Tech tree groups: [title, component kinds].
  static get TREE_GROUPS() {
    return [['Weapons', ['weapon']], ['Armor', ['armor']], ['Shields', ['shield']], ['Engines', ['engine']],
      ['Electronics', ['scanner', 'computer', 'cloak']], ['Biotech', ['colony', 'genetics', 'blight']], ['Utility', ['cargo', 'fuel', 'mining', 'station']]];
  }

  // readyList shows every technology that can be researched right now.
  readyList() {
    const me = this.me;
    const groupOf = (c) => (GameUI.TREE_GROUPS.find(([, kinds]) => kinds.includes(c.kind)) || ['Other'])[0];
    const ready = me.researchable.map(compById).filter((c) => c && c.id !== me.project)
      .sort((a, b) => a.unlockCost - b.unlockCost);
    const perTurn = Math.max(1, me.totals.research);
    const turns = (cost) => Math.max(1, Math.ceil(cost / perTurn));
    if (!ready.length) {
      return `<h4>Ready to research</h4><p class="muted" style="font-size:12px">${me.project ? 'Nothing else is open right now.' : 'Nothing is open right now: raise a field level to open new parts.'}</p>`;
    }
    return `<h4>Ready to research <span class="badge">${ready.length}</span></h4>
      ${me.project ? '<p class="muted" style="font-size:12px">Starting one of these replaces the current project (its progress is kept).</p>' : ''}
      <table class="grid ready-list">${ready.map((c) => `<tr>
        <td><b>${c.race ? '★ ' : ''}${esc(c.name)}</b> <span class="muted" style="font-size:11px">${groupOf(c)}</span>
          <div class="muted" style="font-size:11px">${compSummary(c)}${c.parents ? ` · from ${c.parents.filter((x) => me.available.includes(x)).map((x) => esc(compById(x).name)).join(', ')}` : ''}</div></td>
        <td class="muted" style="font-size:11px;white-space:nowrap" title="At about ${fmt(perTurn)} research points per turn">~${turns(c.unlockCost)} turn${turns(c.unlockCost) === 1 ? '' : 's'}</td>
        <td><button class="small primary" data-research="${c.id}">Research · ${fmt(c.unlockCost)}</button></td>
        <td><button class="small" data-locate="${c.id}" title="Show in the tree">⌕</button></td></tr>`).join('')}</table>`;
  }

  techTree() {
    const me = this.me;
    const ui = this.treeUI;
    const avail = new Set(me.available), open = new Set(me.researchable);
    const mine = catalog.components.filter((c) => !c.race || c.race === me.raceId);
    const kidsOf = (c) => mine.filter((k) => k.parents && k.parents[0] === c.id);
    // Counts of the subtree under (and including) c.
    const memo = {};
    const stats = (c) => {
      if (memo[c.id]) return memo[c.id];
      const st = { total: 1, known: avail.has(c.id) ? 1 : 0, ready: open.has(c.id) || me.project === c.id ? 1 : 0 };
      for (const k of kidsOf(c)) {
        const ks = stats(k);
        st.total += ks.total; st.known += ks.known; st.ready += ks.ready;
      }
      return (memo[c.id] = st);
    };
    const statusOf = (c) => {
      if (avail.has(c.id)) return '<span class="good">✓</span>';
      if (me.project === c.id) return `<span class="warn">◎ ${Math.round(100 * me.projectDone / c.unlockCost)}%</span>`;
      if (open.has(c.id)) return `<button class="small primary" data-research="${c.id}">Research · ${fmt(c.unlockCost)}</button>`;
      if (me.tech[c.req.field] < c.req.level) return `<span class="muted">🔒 ${catalog.fields[c.req.field]} ${c.req.level}</span>`;
      return `<span class="muted">🔒 needs ${c.parents.map((x) => esc(compById(x).name)).join(' or ')}</span>`;
    };
    const node = (c) => {
      const kids = kidsOf(c);
      const st = stats(c);
      const also = c.parents && c.parents.length > 1 ? `<span class="muted"> (also via ${c.parents.slice(1).map((x) => esc(compById(x).name)).join(', ')})</span>` : '';
      const fork = kids.length > 1 ? ' ┬' : '';
      const cls = [avail.has(c.id) ? 'known' : '', open.has(c.id) ? 'ready' : '', me.project === c.id ? 'current' : ''].join(' ');
      const line = `<div class="tnode"><span class="grow">${c.race ? '★ ' : ''}${esc(c.name)}${fork} <span class="muted">${compSummary(c)}</span>${also}</span>${statusOf(c)}</div>`;
      if (!kids.length) return `<li class="${cls}" data-name="${esc(c.name.toLowerCase())}" data-id="${c.id}">${line}</li>`;
      const sub = `<ul>${kids.map(node).join('')}</ul>`;
      // A branch researched to the end folds into one line.
      if (ui.hideDone && st.known === st.total) {
        return `<li class="${cls} done" data-name="${esc(c.name.toLowerCase())}" data-id="${c.id}"><details class="fold"><summary><div class="tnode"><span class="grow">${esc(c.name)}
          <span class="muted">and ${st.total - 1} more, all researched</span></span><span class="good">✓</span></div></summary>${sub}</details></li>`;
      }
      return `<li class="${cls}" data-name="${esc(c.name.toLowerCase())}" data-id="${c.id}">${line}${sub}</li>`;
    };
    const toolbar = `<div class="tree-tools row">
        <input id="tree-q" type="search" placeholder="Find a part…" value="${esc(ui.q)}">
        <label class="row" style="gap:4px;font-size:12px" title="Fold branches you have researched to the end into one line"><input type="checkbox" id="tree-hide" ${ui.hideDone ? 'checked' : ''}> Fold finished branches</label>
        <button class="small" id="tree-expand">Expand all</button><button class="small" id="tree-collapse">Collapse all</button></div>`;
    return toolbar + GameUI.TREE_GROUPS.map(([title, kinds]) => {
      const roots = mine.filter((c) => kinds.includes(c.kind) && !c.parents);
      const tot = roots.reduce((a, r) => { const st = stats(r); return { total: a.total + st.total, known: a.known + st.known, ready: a.ready + st.ready }; }, { total: 0, known: 0, ready: 0 });
      // Sections start open while they have something to research.
      const isOpen = ui.open[title] !== undefined ? ui.open[title] : tot.ready > 0;
      return `<details class="tree-group" data-group="${title}" ${isOpen ? 'open' : ''}>
        <summary class="tree-title">${title} <span class="muted">${tot.known}/${tot.total} researched</span>
          ${tot.ready ? `<span class="badge">${tot.ready} ready</span>` : tot.known === tot.total ? '<span class="good">✓ complete</span>' : ''}</summary>
        <ul class="tree">${roots.map(node).join('')}</ul></details>`;
    }).join('');
  }

  // wireTree hooks up the tree's search, folding and section toggles.
  wireTree(el) {
    const ui = this.treeUI;
    const q = $('#tree-q', el);
    const applySearch = () => {
      const term = ui.q.trim().toLowerCase();
      $$('.tree-group', el).forEach((g) => {
        let any = false;
        // Walk the tree bottom-up: an item shows if it or a descendant matches.
        const visit = (li) => {
          let show = !term || li.dataset.name.includes(term);
          for (const child of $$(':scope > ul > li, :scope > details > ul > li', li)) if (visit(child)) show = true;
          li.style.display = show ? '' : 'none';
          if (term && show) { const f = $(':scope > details.fold', li); if (f) f.open = true; }
          li.classList.toggle('match', !!term && li.dataset.name.includes(term));
          return show;
        };
        for (const li of $$(':scope > ul.tree > li', g)) if (visit(li)) any = true;
        g.style.display = any ? '' : 'none';
        if (term && any) g.open = true;
      });
    };
    q.oninput = () => { ui.q = q.value; applySearch(); };
    if (ui.q) applySearch();
    if (this._treeFocus) { q.focus(); q.setSelectionRange(q.value.length, q.value.length); }
    q.onfocus = () => (this._treeFocus = true);
    q.onblur = () => (this._treeFocus = false);
    $('#tree-hide', el).onchange = (e) => { ui.hideDone = e.target.checked; this.saveTreeUI(); this.renderPanel(); };
    const setAll = (open) => {
      $$('.tree-group', el).forEach((g) => { g.open = open; ui.open[g.dataset.group] = open; });
      if (open) $$('details.fold', el).forEach((f) => (f.open = true));
      this.saveTreeUI();
    };
    $('#tree-expand', el).onclick = () => setAll(true);
    $('#tree-collapse', el).onclick = () => setAll(false);
    $$('.tree-group', el).forEach((g) => g.addEventListener('toggle', () => { ui.open[g.dataset.group] = g.open; this.saveTreeUI(); }));
    // ⌕ in the ready list jumps to the part in the tree.
    $$('[data-locate]', el).forEach((b) => (b.onclick = () => {
      const li = $(`.tree li[data-id="${b.dataset.locate}"]`, el);
      if (!li) return;
      for (let p = li.parentElement; p && p !== el; p = p.parentElement) if (p.tagName === 'DETAILS') p.open = true;
      li.scrollIntoView({ block: 'center', behavior: 'smooth' });
      li.classList.add('flash');
      setTimeout(() => li.classList.remove('flash'), 1500);
    }));
  }

  panelDesigns(el) {
    const me = this.me;
    const has = (req) => me.tech[req.field] >= req.level;
    if (!this.designDraft) this.designDraft = this.newDraft('corvette');
    const d = this.designDraft;
    const hull = hullById(d.hull);
    const usable = this.usableParts(d.hull);
    const showAll = this.showAllDesigns;
    const designs = showAll ? me.designs : me.designs.slice(-8);
    let h = `<h3>Ship designs <span class="muted" style="font-size:12px;font-weight:400">${me.designs.length}</span></h3>
      <table class="grid designs-list"><tr><th>Name</th><th>Stats</th><th></th></tr>
      ${designs.map((x) => `<tr><td><b>${esc(x.name)}</b><div class="muted" style="font-size:11px">${esc(hullById(x.hull).name)}</div></td>
      <td class="muted" style="font-size:12px">W${x.stats.idealWarp}/${x.stats.maxWarp} · ${x.stats.damage} dmg${x.stats.range ? ' @' + x.stats.range : ''} · spd ${x.stats.speed} · ${x.stats.armor}+${x.stats.shield} hp${x.stats.engines ? (x.stats.ramscoop ? ' · ramscoop' : ` · ${x.stats.fuelRange} ly range`) : ''}${x.stats.tanker ? ` · tanker ${x.stats.fuel} mg` : ''}${x.stats.mining ? ` · ⛏ ${x.stats.mining}` : ''}${x.stats.blight ? ` · ☣ blight ${x.stats.blight}` : ''}${x.stats.packed ? ` · 🛰 station, upkeep ${x.stats.upkeep}` : x.stats.station ? ' · 🛰 station kit' : ''}${x.stats.dock ? (x.stats.packed ? ' · ⚓ dock' : ' · ⚓ dock kit') : ''}${x.stats.cargo ? ' · ' + x.stats.cargo + ' kT' : ''}${x.stats.canColonize ? ' · colony' : ''}<br>${costStr(x.stats.cost)}</td>
      <td style="white-space:nowrap">${this.canUpgrade(x) ? `<button class="small primary" data-upgrade-design="${x.id}" title="Copy into the designer with the best parts you now have">Upgrade</button> ` : ''}<button class="small" data-copy="${x.id}" title="Copy into designer">Copy</button> <button class="small danger" data-del="${x.id}" title="Delete design">✕</button></td></tr>`).join('')}</table>
      ${me.designs.length > 8 ? `<button class="small" id="d-all">${showAll ? 'Show recent only' : `Show all ${me.designs.length} designs`}</button>` : ''}`;

    // Designer.
    const counts = {};
    hull.slots.forEach((c) => (counts[c] = (counts[c] || 0) + 1));
    const slotSummary = (x) => Object.entries(x.slots.reduce((a, c) => ((a[c] = (a[c] || 0) + 1), a), {})).map(([c, n]) => `${n} ${c}`).join(', ');
    h += `<h4 id="designer">Designer</h4><div class="form designer">
      <div class="row"><label style="flex:2">Hull <select id="d-hull">${[['Ships', false], ['Stations', true]].map(([label, st]) => `<optgroup label="${label}">${catalog.hulls.filter((x) => !!x.station === st).map((x) => `<option value="${x.id}" ${x.id === d.hull ? 'selected' : ''} ${has(x.req) ? '' : 'disabled'}>${esc(x.name)} — ${slotSummary(x)}${has(x.req) ? '' : ` (needs ${catalog.fields[x.req.field]} ${x.req.level})`}</option>`).join('')}</optgroup>`).join('')}</select></label>
        <label style="flex:1">Name <input id="d-name" maxlength="40" value="${esc(d.name)}" placeholder="${esc(this.autoName(d.hull))}"></label></div>
      <div class="muted" style="font-size:12px">${hull.station ? `🛰 ${esc(hull.name)}: a station with ${hull.armor} armor and no engines. Built packed at a planet, towed at warp ${TOW_WARP} (no fuel, can't fight), then deployed with the Build station task at a planet or asteroid field: one station per planet. Upkeep ${hull.upkeep} resource${hull.upkeep === 1 ? '' : 's'} a turn from research once deployed. Station-only parts: Orbital Batteries, Fortress Plating, Shield Projectors, Deep Space Arrays, Drill Rigs, Ore Silos and Dock Modules.`
        : `${esc(hull.name)}: ${hull.armor} armor, ${hull.fuel} fuel${hull.cargo ? `, ${hull.cargo} kT cargo` : ''}, ${hull.mass} kT.`} Switching hulls keeps the parts you have chosen where they fit.</div>
      <div class="row presets"><span class="muted" style="font-size:12px">Quick fill:</span>
        <button class="small" data-preset="warship" title="Best engine and weapons; armor and shields alternating in general slots">Warship</button>
        <button class="small" data-preset="gunship" title="Weapons in every slot that takes them">Gunship</button>
        <button class="small" data-preset="armored" title="Best engine and weapons; armor in every general slot">Armored</button>
        <button class="small" data-preset="freighter" title="Best engine; cargo pods in every slot that takes them">Freighter</button>
        <button class="small" data-preset="clear" title="Empty every slot except engines">Clear</button></div>
      ${SLOT_ORDER.filter((cat) => counts[cat]).map((cat) => {
        const idx = hull.slots.map((c, i) => (c === cat ? i : -1)).filter((i) => i >= 0);
        const opts = this.partOptions(cat, usable);
        const same = idx.every((i) => d.slots[i] === d.slots[idx[0]]) ? d.slots[idx[0]] : null;
        return `<div class="slot-group"><div class="slot-head"><span class="cat">${SLOT_NAMES[cat]} ×${idx.length}</span>
            ${idx.length > 1 ? `<label class="inline">Set all <select data-setall="${cat}">${this.partSelect(opts, same, true, idx)}</select></label>` : ''}</div>
          <div class="slot-grid">${idx.map((i) => `<select data-slot="${i}" title="${SLOT_NAMES[cat]} slot ${i + 1}">${this.partSelect(opts, d.slots[i], false, [i])}</select>`).join('')}</div></div>`;
      }).join('')}
      <div id="d-stats" class="design-stats muted"></div>
      <div class="row"><button id="d-save" class="primary">Save design</button><button id="d-reset" class="small">Start over</button></div></div>`;
    el.innerHTML = h;

    $('#d-name', el).oninput = (e) => (d.name = e.target.value);
    $('#d-hull', el).onchange = (e) => { this.switchHull(e.target.value); this.renderPanel(); };
    $$('[data-slot]', el).forEach((sel) => (sel.onchange = () => { d.slots[+sel.dataset.slot] = sel.value; this.renderPanel(); }));
    $$('[data-setall]', el).forEach((sel) => (sel.onchange = () => {
      if (sel.value === '__mixed') return;
      hull.slots.forEach((c, i) => { if (c === sel.dataset.setall) d.slots[i] = sel.value; });
      this.renderPanel();
    }));
    $$('[data-preset]', el).forEach((b) => (b.onclick = () => { this.applyPreset(b.dataset.preset); this.renderPanel(); }));
    $('#d-reset', el).onclick = () => { this.designDraft = this.newDraft(d.hull); this.renderPanel(); };
    if ($('#d-all', el)) $('#d-all', el).onclick = () => { this.showAllDesigns = !showAll; this.renderPanel(); };
    $('#d-save', el).onclick = async () => {
      const name = d.name.trim() || this.autoName(d.hull);
      if (await this.act('POST', '/designs', { name, hull: d.hull, slots: d.slots }, `Design "${name}" saved`)) {
        this.designDraft = this.newDraft(d.hull); this.renderPanel();
      }
    };
    $$('[data-del]', el).forEach((b) => (b.onclick = () => { if (confirm('Delete this design?')) this.act('DELETE', `/designs/${b.dataset.del}`); }));
    const load = (x, slots, name) => {
      this.designDraft = { name, hull: x.hull, slots };
      this.renderPanel();
      $('#designer', el).scrollIntoView({ block: 'start', behavior: 'smooth' });
    };
    $$('[data-copy]', el).forEach((b) => (b.onclick = () => { const x = this.design(+b.dataset.copy); load(x, [...x.slots], x.name + ' II'); }));
    $$('[data-upgrade-design]', el).forEach((b) => (b.onclick = () => {
      const x = this.design(+b.dataset.upgradeDesign);
      load(x, x.slots.map((id) => this.bestLike(id, x.hull) || id), nextMark(x.name));
      toast('Upgraded parts loaded into the designer: check and save');
    }));
    this.previewDesign();
  }

  // ---- designer helpers ----
  usableParts(hullId) {
    const avail = new Set(this.me.available);
    const hull = hullId && hullById(hullId);
    return catalog.components.filter((c) => avail.has(c.id) && (!hull || partFits(hull, c)));
  }

  newDraft(hullId) {
    const hull = hullById(hullId);
    const parts = this.usableParts(hullId);
    const eng = this.bestOf(parts.filter((c) => c.kind === 'engine' && !c.ramscoop)) || this.bestOf(parts.filter((c) => c.kind === 'engine'));
    return { name: '', hull: hullId, slots: hull.slots.map((c) => (c === 'engine' && eng ? eng.id : '')) };
  }

  // autoName suggests "<Hull> Mk N" for the next design on a hull.
  autoName(hullId) {
    const base = hullById(hullId).name;
    const taken = new Set(this.me.designs.map((x) => x.name.toLowerCase()));
    for (let n = 1; ; n++) if (!taken.has(`${base} mk ${n}`.toLowerCase())) return `${base} Mk ${n}`;
  }

  bestOf(list) { return list.slice().sort((a, b) => partScore(b) - partScore(a))[0]; }

  // bestLike returns the best usable part that does the same job as id: same
  // kind, and for weapons the same class, for engines the same fuel type.
  bestLike(id, hullId) {
    const c = compById(id);
    if (!c) return null;
    const same = this.usableParts(hullId).filter((x) => x.kind === c.kind &&
      (c.kind !== 'weapon' || x.class === c.class) && (c.kind !== 'engine' || !!x.ramscoop === !!c.ramscoop) &&
      (c.kind !== 'fuel' || !!x.refuel === !!c.refuel));
    const best = this.bestOf(same);
    return best && partScore(best) > partScore(c) ? best.id : null;
  }

  canUpgrade(x) { return x.slots.some((id) => id && this.bestLike(id, x.hull)); }

  // partOptions lists the parts a slot category accepts, grouped by kind and
  // best first.
  partOptions(cat, usable) {
    const kinds = {};
    for (const c of usable) if (slotAccepts(cat, c.kind)) (kinds[c.kind] = kinds[c.kind] || []).push(c);
    return KIND_ORDER.filter((k) => kinds[k]).map((k) => [k, kinds[k].sort((a, b) => partScore(b) - partScore(a))]);
  }

  // partSelect builds a slot dropdown. slots are the slot indexes it fills,
  // used to show each part's effect on battle speed.
  partSelect(groups, selected, setAll, slots) {
    const d = this.designDraft;
    const hull = hullById(d.hull);
    // Parts other than engines slow the ship by their mass spread over the
    // engines; engines are shown with the battle speed the ship would have.
    const engines = Math.max(1, d.slots.filter((id) => id && compById(id).kind === 'engine').length ||
      hull.slots.filter((c) => c === 'engine').length);
    const effect = (c) => {
      if (hull.station) return c.stationOnly ? 'station only' : '';
      if (c.kind === 'engine') {
        const trial = [...d.slots];
        slots.forEach((i) => (trial[i] = c.id));
        const sp = shipSpeed(hull, trial);
        return sp ? `battle speed ${sp.final}` : '';
      }
      const pen = c.mass / engines / 250;
      return pen >= 0.005 ? `−${pen.toFixed(2)} battle speed` : 'no speed cost';
    };
    const opt = (c) => `<option value="${c.id}" ${selected === c.id ? 'selected' : ''}>${c.race ? '★ ' : ''}${c.stationOnly ? '🛰 ' : ''}${esc(c.name)} ${partStats(c)}${hull.station ? '' : ` · ${c.mass} kT`}${effect(c) ? ` · ${effect(c)}` : ''}</option>`;
    const body = groups.length === 1 ? groups[0][1].map(opt).join('')
      : groups.map(([k, list]) => `<optgroup label="${KIND_NAMES[k] || k}">${list.map(opt).join('')}</optgroup>`).join('');
    return (setAll && selected === null ? '<option value="__mixed" selected>— mixed —</option>' : '') +
      `<option value="" ${selected === '' ? 'selected' : ''}>— empty —</option>${body}`;
  }

  // switchHull moves the chosen parts onto a new hull, slot type by slot type.
  switchHull(hullId) {
    const d = this.designDraft;
    const old = hullById(d.hull);
    const pools = {};
    old.slots.forEach((c, i) => { if (d.slots[i]) (pools[c] = pools[c] || []).push(d.slots[i]); });
    const fresh = this.newDraft(hullId);
    const hull = hullById(hullId);
    d.slots = hull.slots.map((c, i) => {
      const pool = pools[c] || [];
      if (pool.length) return pool.length > 1 ? pool.shift() : pool[0];
      return fresh.slots[i];
    });
    d.hull = hullId;
  }

  applyPreset(kind) {
    const d = this.designDraft;
    const hull = hullById(d.hull);
    const parts = this.usableParts(d.hull);
    const best = (k, pred = () => true) => this.bestOf(parts.filter((c) => c.kind === k && pred(c)));
    const engine = best('engine', (c) => !c.ramscoop) || best('engine');
    const weapon = best('weapon'), armor = best('armor'), shield = best('shield'), pod = best('cargo');
    let gen = 0;
    d.slots = hull.slots.map((cat, i) => {
      if (cat === 'engine') return engine ? engine.id : '';
      const keep = kind === 'clear' ? '' : d.slots[i];
      switch (kind) {
        case 'clear': return '';
        case 'freighter': return (cat === 'cargo' || cat === 'colony' || cat === 'general') && pod ? pod.id : keep;
        case 'gunship': if ((cat === 'weapon' || cat === 'general') && weapon) return weapon.id; break;
        default:
          if (cat === 'weapon' && weapon) return weapon.id;
          if (cat === 'general') {
            const useShield = kind === 'warship' && shield && gen % 2 === 1;
            gen++;
            const pick = useShield ? shield : armor;
            if (pick) return pick.id;
          }
      }
      if ((cat === 'cargo' || cat === 'colony') && pod) return pod.id;
      return keep;
    });
  }

  previewDesign() {
    clearTimeout(this._previewTimer);
    this._previewTimer = setTimeout(() => this.doPreviewDesign(), 120);
  }

  async doPreviewDesign() {
    const d = this.designDraft;
    try {
      const r = await this.call('POST', '/designs/preview', { name: d.name || 'x', hull: d.hull, slots: d.slots });
      const s = r.stats;
      const el = $('#d-stats');
      if (!el) return;
      const hull = hullById(d.hull);
      const partsMass = s.mass - hull.mass;
      const sp = shipSpeed(hull, d.slots);
      const speedWhy = sp ? ` <span title="Battle speed = 0.5 + efficient warp ÷ 4 + thruster bonus − mass ÷ engines ÷ 250, rounded to 0.25 (0.75 to 5)">(${(0.5 + sp.warp / 4).toFixed(2)} from warp ${sp.warp}${sp.bonus ? ` + ${sp.bonus.toFixed(2)} thrusters` : ''} − ${sp.penalty.toFixed(2)} for ${s.mass} kT on ${sp.engines} engine${sp.engines === 1 ? '' : 's'})</span>` : '';
      el.innerHTML = `Warp ${s.idealWarp || '-'} efficient / ${s.maxWarp || '-'} max · Mass ${s.mass} kT (hull ${hull.mass} + parts ${partsMass})<br>
        ${s.packed ? `<span class="good">Station: tows at warp ${TOW_WARP} burning no fuel, unarmed until deployed</span>` : !s.engines ? 'No engines' : s.ramscoop ? '<span class="good">Ramscoop: burns no fuel, unlimited range</span>' : `Fuel ${s.fuel} mg · burns ${s.fuelPerLY} mg/ly at warp ${s.idealWarp} (${s.fuelEff}% engine burn) · range ${s.fuelRange} ly`}${s.tanker ? ` · <span class="good">Tanker: can refuel other fleets (${s.fuel} mg)</span>` : ''}<br>
        Damage ${s.damage}${s.range ? ` (range ${s.minRange === s.range ? s.range : s.minRange + '–' + s.range})` : ''} · ${s.packed ? 'Static in battle' : `Battle speed <b>${s.speed}</b>${speedWhy}`} · Armor ${s.armor} · Shields ${s.shield}${s.regen ? ` (+${s.regen}/round)` : ''}${s.targeting ? ` · Targeting +${s.targeting}%` : ''}${s.stealth || (raceById(this.me.raceId) || {}).stealth ? ` · <span class="good">👻 Stealth ${Math.min(MAX_STEALTH, s.stealth + ((raceById(this.me.raceId) || {}).stealth || 0))}%</span>` : ''} · Cargo ${s.cargo} kT${s.blight ? ` · <span class="bad">Bio-weapons: blight ${s.blight}/turn</span>` : ''}${s.mining ? ` · <span class="good">Mining ${s.mining} kT/mineral/turn</span>` : ''}${s.dock ? ' · <span class="good">Deploys an orbital dock that refuels fleets and builds ships</span>' : ''}${s.repair ? ` · <span class="good">Repair bay: ${s.repair}%/turn</span>` : ''}${s.packed ? ` · <span class="good">Deployed: ${s.mining ? `mines ${s.mining * 2} kT/mineral/turn, ` : ''}${300 + s.cargo * 2} kT storage, upkeep ${s.upkeep}/turn</span>` : s.station ? ` · <span class="good">Deploys as a station mining ${s.mining * 2} kT/mineral/turn with ${300 + s.cargo * 2} kT storage</span>` : ''} · Scanner ${s.scan} ly${s.canColonize ? ' · Colonizer' : ''}<br>
        Cost: ${costStr(s.cost)}${r.error ? `<div class="error">${esc(r.error)}</div>` : ''}`;
    } catch { /* ignore */ }
  }

  panelMessages(el) {
    const m = this.me.messages || [];
    const battles = this.view.battles || [];
    let k = 0;
    el.innerHTML = `<h3>Turn ${this.view.turn} report</h3>` + (m.length ? m.map((x) => {
      // Battle reports appear in the same order as the recorded battles.
      const replay = x.startsWith('Battle at ') && battles[k] ? `<button class="small primary" data-replay="${k++}">▶ Replay</button> ` : '';
      return `<div class="msg">${replay}${this.linkify(x)}</div>`;
    }).join('') : '<p class="muted">Nothing to report.</p>');
    $$('[data-replay]', el).forEach((b) => (b.onclick = () => this.replay(+b.dataset.replay)));
    this.bindPlanetLinks(el);
    $$('[data-goto-fleet]', el).forEach((a) => (a.onclick = (e) => {
      e.preventDefault();
      const f = this.fleet(+a.dataset.gotoFleet);
      if (!f) return toast('That fleet is no longer in sight', true);
      this.sel = { type: 'fleet', id: f.id }; this.tab = 'select'; this.centerOn(f.x, f.y); this.renderPanel(); this.draw();
    }));
    $$('[data-goto-xy]', el).forEach((a) => (a.onclick = (e) => {
      e.preventDefault();
      const [x, y] = a.dataset.gotoXy.split(',').map(Number);
      this.centerOn(x, y); this.draw();
    }));
  }

  // linkify escapes a message and links the planets, fleets, stations and
  // deep-space coordinates it names. Longer names win, so "Vega II" beats "Vega".
  linkify(text) {
    const v = this.view;
    if (this._linkView !== v) {
      const targets = new Map();
      // Fleets are linked only when their name is unique: enemy fleets are
      // seen under generic names like "Vorr Collective fleet".
      const seen = {};
      for (const f of v.fleets || []) seen[f.name] = (seen[f.name] || 0) + 1;
      for (const f of v.fleets || []) if (f.name && seen[f.name] === 1) targets.set(f.name, `data-goto-fleet="${f.id}"`);
      for (const st of v.stations || []) if (st.name && !targets.has(st.name)) targets.set(st.name, `data-planet="${st.planetId}"`);
      for (const p of v.planets) if (p.name) targets.set(p.name, `data-planet="${p.id}"`);
      const reEsc = (n) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      const names = [...targets.keys()].sort((a, b) => b.length - a.length).map(reEsc);
      const named = names.length ? `|(?<![\\w#'])(${names.join('|')})(?![\\w#'])` : '';
      this._linkTargets = targets;
      this._linkRe = new RegExp(`\\((-?\\d+), (-?\\d+)\\)${named}`, 'g');
      this._linkView = v;
    }
    let out = '', last = 0;
    for (const m of text.matchAll(this._linkRe)) {
      out += esc(text.slice(last, m.index));
      if (m[1] !== undefined) out += `<a href="#" class="msg-link" data-goto-xy="${m[1]},${m[2]}" title="Show on the map">${esc(m[0])}</a>`;
      else out += `<a href="#" class="msg-link" ${this._linkTargets.get(m[3])}>${esc(m[3])}</a>`;
      last = m.index + m[0].length;
    }
    return out + esc(text.slice(last));
  }

  replay(i) {
    const b = (this.view.battles || [])[i];
    if (b) new BattleViewer(b, this.view.players, this.me.id);
  }

  panelScores(el) {
    const ps = [...this.view.players].sort((a, b) => b.score - a.score);
    el.innerHTML = `<h3>Scores</h3><table class="grid"><tr><th>Empire</th><th>Race</th><th>Score</th><th>Status</th></tr>
      ${ps.map((p) => `<tr><td><span class="dot" style="display:inline-block;width:10px;height:10px;border-radius:50%;background:${p.color}"></span> ${esc(p.name)}${p.isAI ? ' 🤖' : ''}</td>
      <td>${esc(raceName(p.archetype))}</td><td>${p.score}</td><td>${p.eliminated ? '<span class="bad">eliminated</span>' : p.isAI ? `<span title="${esc(p.aiStyleDesc || '')}">AI · ${esc(p.aiStyle || '')}</span>` : p.submitted ? 'submitted' : 'thinking'}</td></tr>`).join('')}</table>
      ${ps.some((p) => p.isAI) ? `<h4>Computer opponents</h4>${ps.filter((p) => p.isAI).map((p) => `<p style="font-size:12px"><b>${esc(p.name)}</b> · ${esc(p.aiStyle)}: <span class="muted">${esc(p.aiStyleDesc)}</span></p>`).join('')}` : ''}
      <p class="muted" style="font-size:12px">Eliminate every rival empire to win. Score counts planets, population, production, ships and technology.</p>`;
  }
}

// partFits reports whether a part may go on a hull: station-only parts on
// stations, and no engines, cloaks, colony pods or bio-weapons there.
function partFits(hull, c) {
  if (c.obsolete) return false;
  if (hull.station) return !['engine', 'cloak', 'colony', 'blight'].includes(c.kind);
  return !c.stationOnly;
}

function slotAccepts(slot, kind) {
  switch (slot) {
    case 'engine': return kind === 'engine';
    case 'weapon': return kind === 'weapon' || kind === 'blight';
    case 'cargo': return kind === 'cargo';
    case 'colony': return kind === 'colony' || kind === 'cargo';
    case 'general': return kind !== 'engine' && kind !== 'genetics';
  }
  return false;
}

function fuelRateStr(st, warp) {
  const r = st.fuelUse[warp] || 0;
  return `${r < 10 ? r.toFixed(2) : Math.round(r)} mg/ly`;
}

function fuelRangeStr(fuel, rate) {
  return rate > 0 ? `${fmt(Math.floor(fuel / rate))} ly` : 'unlimited';
}

function compSummary(c) {
  switch (c.kind) {
    case 'engine': return `(W${c.idealWarp}/${c.maxWarp}${c.ramscoop ? ', no fuel' : `, ${c.fuelEff || 100}% fuel`}${c.battleSpeed ? `, +${c.battleSpeed} battle speed` : ''})`;
    case 'weapon': return `(${c.class} ${c.damage} dmg, range ${c.range}${c.accuracy ? `, ${c.accuracy}% acc` : ''})`;
    case 'shield': return `(${c.shield} shield${c.regen ? `, ${c.regen}% regen` : ''})`;
    case 'armor': return `(${c.armor} armor, ${c.mass} kT)`;
    case 'scanner': return `(${c.scan} ly${c.targeting ? `, +${c.targeting}% targeting` : ''})`;
    case 'computer': return `(+${c.targeting}% missile accuracy)`;
    case 'cloak': return `(${c.stealth}% stealth: enemy scanners reach only ${100 - c.stealth}% as far against the ship)`;
    case 'fuel': return `(+${c.fuel} fuel${c.refuel ? ', refuels other fleets' : ''})`;
    case 'cargo': return `(${c.cargo} kT)`;
    case 'mining': return `(mines ${c.mining} kT/turn)`;
    case 'station': return c.repair ? `(repair bay: our ships here repair ${c.repair}% of their armor a turn; the station repairs as fast)` : c.stationOnly ? '(orbital dock: refuels our fleets, builds ships)' : c.dock ? '(obsolete kit: deploys an orbital dock)' : `(obsolete kit: deploys a mining station, ${c.mining} kT/turn drill)`;
    case 'colony': return `(colonize, ${c.cargo} kT colonists${c.prefab ? `, lands ${c.prefab} factories + ${c.prefab} mines` : ''}${c.terraform ? `, terraforms ${c.terraform} toward ideal` : ''})`;
    case 'blight': return `(bio-weapon: pushes an enemy world ${c.blight} point${c.blight === 1 ? '' : 's'} a turn away from its owner's ideal, half past defenses)`;
    case 'genetics': return `(empire-wide: ${[c.growthPct ? `+${c.growthPct}% population growth` : '', c.tolBonus ? `±${c.tolBonus} habitable range` : ''].filter(Boolean).join(', ')})`;
  }
  return '';
}

// Scanners detect fleets (as contacts) out to this multiple of their range.
const DETECT_MULT = 2;
// Stealth rules: the cap, and the points each viewer Electronics level cuts.
const MAX_STEALTH = 85;
// Packed stations are towed at this warp.
const HOMEWORLD_MIN_CONC = 30; // matches game.HomeworldMinConc
const TOW_WARP = 4;
// Percent of a ship's armor repaired per turn at our worlds and docks.
const SHIPYARD_REPAIR = 20;
const STEALTH_PER_ELECTRONICS = 2;

// Rock offsets for drawing asteroid fields: [dx, dy, radius].
const ASTEROID_ROCKS = [[-4, -1, 1.8], [2, -3, 1.4], [4, 2, 2], [-1, 3, 1.3], [0, 0, 1.1], [-5, 4, 1]];

// Station drill tiers by refit count.

// ---- ship designer data ----
const SLOT_ORDER = ['engine', 'weapon', 'general', 'cargo', 'colony'];
const SLOT_NAMES = { engine: 'Engine', weapon: 'Weapon', general: 'General', cargo: 'Cargo', colony: 'Colony' };
const KIND_ORDER = ['engine', 'weapon', 'blight', 'armor', 'shield', 'computer', 'scanner', 'cloak', 'fuel', 'cargo', 'colony', 'mining', 'station'];
const KIND_NAMES = { engine: 'Engines', weapon: 'Weapons', blight: 'Bio-weapons', armor: 'Armor', shield: 'Shields', computer: 'Computers', scanner: 'Scanners',
  cloak: 'Cloaks', fuel: 'Fuel', cargo: 'Cargo', colony: 'Colony', mining: 'Mining', station: 'Station modules' };

// partScore ranks parts of one kind, best first.
function partScore(c) {
  switch (c.kind) {
    case 'engine': return c.idealWarp * 10 + (c.battleSpeed || 0) - (c.ramscoop ? 0.5 : 0) - (c.fuelEff || 100) / 1000;
    case 'weapon': return (c.damage || 0) * (c.accuracy ? c.accuracy / 100 : 1) * (1 + 0.15 * (c.range || 0));
    case 'armor': return c.armor || 0;
    case 'shield': return (c.shield || 0) * (1 + (c.regen || 0) / 50);
    case 'scanner': return (c.scan || 0) + (c.targeting || 0);
    case 'computer': return c.targeting || 0;
    case 'fuel': return c.fuel || 0;
    case 'cargo': case 'colony': return c.cargo || 0;
    case 'mining': case 'station': return c.mining || 0;
    case 'blight': return c.blight || 0;
  }
  return 0;
}

// nextMark turns "Hammer" into "Hammer II", and "Hammer II" into "Hammer III".
function nextMark(name) {
  const rom = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X'];
  const m = name.match(/^(.*) (I|II|III|IV|V|VI|VII|VIII|IX|X)$/);
  if (m && rom.indexOf(m[2]) < rom.length - 1) return `${m[1]} ${rom[rom.indexOf(m[2]) + 1]}`;
  const mk = name.match(/^(.*) Mk (\d+)$/);
  if (mk) return `${mk[1]} Mk ${+mk[2] + 1}`;
  return name + ' II';
}

// shipSpeed mirrors the server's battle speed rule for a hull and its parts.
function shipSpeed(hull, slots) {
  let mass = hull.mass, n = 0, warp = 0, bonus = 0;
  for (const id of slots) {
    const c = id && compById(id);
    if (!c) continue;
    mass += c.mass;
    if (c.kind === 'engine') {
      n++;
      warp = warp === 0 ? c.idealWarp : Math.min(warp, c.idealWarp);
      bonus += c.battleSpeed || 0;
    }
  }
  if (!n) return null;
  const penalty = mass / n / 250;
  const raw = 0.5 + warp / 4 + bonus / n - penalty;
  return { final: Math.round(Math.max(0.75, Math.min(5, raw)) * 4) / 4, raw, warp, bonus: bonus / n, penalty, engines: n, mass };
}

// partStats is compSummary without the mass, which the designer shows itself.
function partStats(c) {
  return compSummary(c).replace(/, \d+ kT\)$/, ')');
}
