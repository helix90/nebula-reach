'use strict';
// Battle replay viewer. Plays back a BattleRecord from the server: each round
// units first move, then fire. Rounds[0] is the initial deployment.

class BattleViewer {
  constructor(record, players, meId) {
    this.b = record;
    this.players = players;
    this.meId = meId;
    this.t = 0; // playback position in rounds (float)
    this.playing = false;
    this.speed = 1;
    this.showRanges = true;
    this.hover = -1;
    this.last = 0;
    this.maxT = record.rounds.length - 1;
    this.build();
    this.fitView();
    this.render();
  }

  build() {
    const b = this.b;
    const el = document.createElement('div');
    el.className = 'modal-backdrop';
    const names = b.players.map((p) => `<span style="color:${this.players[p].color}">${esc(this.players[p].name)}</span>`).join(' vs ');
    el.innerHTML = `<div class="modal battle">
      <div class="modal-head"><b>Battle at ${esc(b.where)}</b> <span class="muted">— ${names}</span><span class="spacer"></span>
        <button class="small" data-act="close" title="Close (Esc)">✕</button></div>
      <div class="battle-body">
        <div class="battle-stage"><canvas></canvas><div class="battle-round"></div></div>
        <div class="battle-side"><h4>Forces</h4><table class="grid battle-units"></table><h4>This round</h4><div class="battle-log"></div></div>
      </div>
      <div class="battle-controls">
        <button data-act="start" title="First round">⏮</button>
        <button data-act="prev" title="Previous round">◀</button>
        <button data-act="play" class="primary" title="Play / pause (space)">▶ Play</button>
        <button data-act="next" title="Next round">▶︎|</button>
        <button data-act="end" title="Last round">⏭</button>
        <input type="range" min="0" max="${this.maxT}" step="0.01" value="0" class="grow">
        <select data-act="speed"><option value="0.5">½×</option><option value="1" selected>1×</option><option value="2">2×</option><option value="4">4×</option></select>
        <label class="muted"><input type="checkbox" data-act="ranges" checked> Ranges</label>
      </div>
      <div class="muted battle-legend">Solid lines: beams · dashed: missiles · dotted: kinetic · cyan ring: shields · dashed circle: weapon range</div>
    </div>`;
    document.body.appendChild(el);
    this.el = el;
    this.canvas = el.querySelector('canvas');
    this.ctx = this.canvas.getContext('2d');
    this.slider = el.querySelector('input[type=range]');
    const act = (name, fn) => (el.querySelector(`[data-act=${name}]`).onclick = fn);
    act('close', () => this.close());
    act('start', () => this.seek(0));
    act('end', () => this.seek(this.maxT));
    act('prev', () => this.seek(Math.max(0, Math.ceil(this.t) - 1)));
    act('next', () => this.seek(Math.min(this.maxT, Math.floor(this.t) + 1)));
    act('play', () => this.toggle());
    el.querySelector('[data-act=speed]').onchange = (e) => (this.speed = +e.target.value);
    el.querySelector('[data-act=ranges]').onchange = (e) => { this.showRanges = e.target.checked; this.render(); };
    this.slider.oninput = () => { this.playing = false; this.t = +this.slider.value; this.render(); };
    el.addEventListener('click', (e) => { if (e.target === el) this.close(); });
    this.onKey = (e) => {
      if (e.key === 'Escape') this.close();
      else if (e.key === ' ') { e.preventDefault(); this.toggle(); }
      else if (e.key === 'ArrowRight') this.seek(Math.min(this.maxT, Math.floor(this.t) + 1));
      else if (e.key === 'ArrowLeft') this.seek(Math.max(0, Math.ceil(this.t) - 1));
    };
    window.addEventListener('keydown', this.onKey, true);
    this.onResize = () => { this.fitView(); this.render(); };
    window.addEventListener('resize', this.onResize);
    this.canvas.addEventListener('mousemove', (e) => {
      const r = this.canvas.getBoundingClientRect();
      const h = this.hitTest(e.clientX - r.left, e.clientY - r.top);
      if (h !== this.hover) { this.hover = h; this.render(); }
    });
  }

  close() {
    this.playing = false;
    cancelAnimationFrame(this.raf);
    window.removeEventListener('keydown', this.onKey, true);
    window.removeEventListener('resize', this.onResize);
    this.el.remove();
  }

  toggle() {
    if (this.t >= this.maxT) this.t = 0;
    this.playing = !this.playing;
    this.last = performance.now();
    if (this.playing) this.tick();
    this.render();
  }

  seek(t) { this.playing = false; this.t = t; this.render(); }

  tick() {
    if (!this.playing) return;
    const now = performance.now();
    this.t = Math.min(this.maxT, this.t + ((now - this.last) / 1600) * this.speed);
    this.last = now;
    if (this.t >= this.maxT) this.playing = false;
    this.render();
    if (this.playing) this.raf = requestAnimationFrame(() => this.tick());
  }

  // World→screen transform covering every position in the battle.
  fitView() {
    const c = this.canvas;
    const w = c.clientWidth || 600, h = c.clientHeight || 500;
    const dpr = window.devicePixelRatio || 1;
    c.width = w * dpr; c.height = h * dpr;
    let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
    for (const r of this.b.rounds) for (const u of r.units) { x0 = Math.min(x0, u.x); y0 = Math.min(y0, u.y); x1 = Math.max(x1, u.x); y1 = Math.max(y1, u.y); }
    const pad = 2.5;
    x0 -= pad; y0 -= pad; x1 += pad; y1 += pad;
    const s = Math.min(w / (x1 - x0), h / (y1 - y0));
    this.view = { s, ox: w / 2 - ((x0 + x1) / 2) * s, oy: h / 2 - ((y0 + y1) / 2) * s, w, h, dpr };
  }

  sx(x) { return x * this.view.s + this.view.ox; }
  sy(y) { return y * this.view.s + this.view.oy; }

  // Interpolated state at the current time. Movement happens in the first
  // half of each round, fire in the second half.
  state() {
    const R = this.b.rounds;
    const r = Math.min(Math.floor(this.t), this.maxT);
    const frac = this.t - r;
    if (frac === 0 || r >= this.maxT) {
      return { round: r, units: R[r].units.map((u) => ({ ...u })), shots: r > 0 ? R[r].shots || [] : [], fire: r > 0 ? 1 : 0, counts: R[r].units };
    }
    const a = R[r].units, b = R[r + 1].units;
    const move = Math.min(1, frac / 0.5);
    const ease = move < 1 ? move * move * (3 - 2 * move) : 1;
    const units = a.map((u, i) => ({ ...u, x: u.x + (b[i].x - u.x) * ease, y: u.y + (b[i].y - u.y) * ease, f: frac > 0.5 ? b[i].f : u.f }));
    const fire = frac > 0.5 ? (frac - 0.5) / 0.5 : 0;
    const counts = fire > 0.85 ? b : a;
    units.forEach((u, i) => { u.n = counts[i].n; u.s = counts[i].s; });
    return { round: r + 1, units, shots: fire > 0 ? R[r + 1].shots || [] : [], fire, counts, moving: fire === 0 };
  }

  hitTest(px, py) {
    const st = this.state();
    let best = -1, bd = 16;
    st.units.forEach((u, i) => {
      const d = Math.hypot(this.sx(u.x) - px, this.sy(u.y) - py);
      if (d < bd && u.n > 0) { bd = d; best = i; }
    });
    return best;
  }

  color(owner) { return this.players[owner].color; }

  render() {
    const { ctx } = this;
    const v = this.view, b = this.b;
    const st = this.state();
    ctx.setTransform(v.dpr, 0, 0, v.dpr, 0, 0);
    ctx.clearRect(0, 0, v.w, v.h);

    // Grid: one line per battle unit of distance.
    ctx.strokeStyle = 'rgba(80,100,160,.12)';
    ctx.lineWidth = 1;
    const step = v.s;
    if (step > 6) {
      for (let x = v.ox % step; x < v.w; x += step) { ctx.beginPath(); ctx.moveTo(x, 0); ctx.lineTo(x, v.h); ctx.stroke(); }
      for (let y = v.oy % step; y < v.h; y += step) { ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(v.w, y); ctx.stroke(); }
    }
    // Scale bar.
    ctx.fillStyle = '#7d8bab'; ctx.strokeStyle = '#7d8bab';
    ctx.beginPath(); ctx.moveTo(12, v.h - 14); ctx.lineTo(12 + step, v.h - 14); ctx.stroke();
    ctx.font = '11px system-ui'; ctx.textAlign = 'left';
    ctx.fillText('1 unit', 16 + step, v.h - 10);

    // Weapon ranges.
    st.units.forEach((u, i) => {
      const info = b.units[i];
      if (u.n <= 0 || u.f || !info.range) return;
      if (!this.showRanges && this.hover !== i) return;
      ctx.strokeStyle = this.color(info.owner);
      ctx.globalAlpha = this.hover === i ? 0.7 : 0.22;
      ctx.setLineDash([4, 5]);
      ctx.beginPath(); ctx.arc(this.sx(u.x), this.sy(u.y), info.range * v.s, 0, Math.PI * 2); ctx.stroke();
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;
    });

    // Shots.
    const glow = st.fire > 0 ? Math.sin(Math.min(1, st.fire) * Math.PI) : 0;
    const alpha = this.playing || st.fire < 1 ? glow : 0.55;
    for (const s of st.shots) {
      const a = st.units[s.from], t = st.units[s.to];
      const x1 = this.sx(a.x), y1 = this.sy(a.y), x2 = this.sx(t.x), y2 = this.sy(t.y);
      const owner = b.units[s.from].owner;
      ctx.globalAlpha = Math.max(0.15, alpha);
      ctx.lineWidth = Math.min(5, 1 + Math.log10(1 + s.dmg));
      if (s.class === 'beam') { ctx.strokeStyle = this.color(owner); ctx.setLineDash([]); }
      else if (s.class === 'missile') { ctx.strokeStyle = '#e9a23b'; ctx.setLineDash([7, 5]); }
      else { ctx.strokeStyle = '#e8ecf5'; ctx.setLineDash([2, 4]); }
      ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(x2, y2); ctx.stroke();
      ctx.setLineDash([]);
      // Projectile travelling along the line.
      if (s.class !== 'beam' && st.fire > 0 && st.fire < 1) {
        const p = Math.min(1, st.fire * 1.3);
        ctx.fillStyle = ctx.strokeStyle;
        ctx.beginPath(); ctx.arc(x1 + (x2 - x1) * p, y1 + (y2 - y1) * p, 3, 0, Math.PI * 2); ctx.fill();
      }
      ctx.globalAlpha = 1;
      ctx.lineWidth = 1;
    }

    // Place labels greedily below each unit, pushing down past any label
    // already placed so bunched-up units stay readable.
    const labelY = [];
    const placed = [];
    ctx.font = '11px system-ui';
    st.units.forEach((u, i) => {
      const info = b.units[i];
      if (u.n <= 0 && this.hover !== i) return;
      const text = `${info.name} ×${u.n}${u.f ? ' (escaped)' : ''}`;
      const w = ctx.measureText(text).width;
      const x = this.sx(u.x);
      let y = this.sy(u.y) + 30;
      // Each push moves the label down by at least half a pixel, and the
      // number of passes is capped, so this always terminates.
      for (let pass = 0, moved = true; moved && pass < 50; pass++) {
        moved = false;
        for (const r of placed) {
          if (Math.abs(r.x - x) < (r.w + w) / 2 + 4 && Math.abs(r.y - y) < 12.5) { y = Math.max(y + 0.5, r.y + 13); moved = true; }
        }
      }
      placed.push({ x, y, w });
      labelY[i] = y - this.sy(u.y);
    });
    // Units.
    st.units.forEach((u, i) => {
      const info = b.units[i];
      const x = this.sx(u.x), y = this.sy(u.y);
      const col = this.color(info.owner);
      const dead = u.n <= 0;
      ctx.globalAlpha = dead ? 0.25 : u.f ? 0.45 : 1;
      if (dead) {
        ctx.strokeStyle = col; ctx.lineWidth = 2;
        ctx.beginPath(); ctx.moveTo(x - 6, y - 6); ctx.lineTo(x + 6, y + 6); ctx.moveTo(x + 6, y - 6); ctx.lineTo(x - 6, y + 6); ctx.stroke();
        ctx.lineWidth = 1;
      } else if (info.station) {
        // Stations: a square with a ring.
        ctx.fillStyle = col;
        ctx.fillRect(x - 9, y - 9, 18, 18);
        ctx.strokeStyle = '#fff'; ctx.strokeRect(x - 12, y - 12, 24, 24);
      } else if (info.planet) {
        ctx.fillStyle = col;
        ctx.beginPath(); ctx.arc(x, y, 11, 0, Math.PI * 2); ctx.fill();
        ctx.strokeStyle = '#fff'; ctx.beginPath(); ctx.arc(x, y, 15, 0, Math.PI * 2); ctx.stroke();
      } else {
        // Point the ship at the nearest living enemy.
        let ang = -Math.PI / 2, bd = Infinity;
        st.units.forEach((o, j) => {
          if (o.n > 0 && b.units[j].owner !== info.owner) {
            const d = Math.hypot(o.x - u.x, o.y - u.y);
            if (d < bd) { bd = d; ang = Math.atan2(o.y - u.y, o.x - u.x); }
          }
        });
        const sz = 7 + Math.min(9, Math.sqrt(u.n) * 2);
        ctx.fillStyle = col; ctx.strokeStyle = '#000';
        ctx.beginPath();
        ctx.moveTo(x + Math.cos(ang) * sz, y + Math.sin(ang) * sz);
        ctx.lineTo(x + Math.cos(ang + 2.5) * sz, y + Math.sin(ang + 2.5) * sz);
        ctx.lineTo(x + Math.cos(ang - 2.5) * sz, y + Math.sin(ang - 2.5) * sz);
        ctx.closePath(); ctx.fill(); ctx.stroke();
      }
      // Shield ring proportional to the remaining shield pool.
      if (!dead && info.shieldMax > 0 && u.s > 0) {
        ctx.strokeStyle = '#5fd4c4'; ctx.lineWidth = 2;
        ctx.beginPath(); ctx.arc(x, y, info.planet || info.station ? 19 : 18, -Math.PI / 2, -Math.PI / 2 + 2 * Math.PI * Math.min(1, u.s / info.shieldMax)); ctx.stroke();
        ctx.lineWidth = 1;
      }
      if (this.hover === i) { ctx.strokeStyle = '#e9a23b'; ctx.beginPath(); ctx.arc(x, y, 22, 0, Math.PI * 2); ctx.stroke(); }
      if (!dead || this.hover === i) {
        ctx.fillStyle = '#d8e0f2';
        ctx.font = '11px system-ui'; ctx.textAlign = 'center';
        ctx.fillText(`${info.name} ×${u.n}${u.f ? ' (escaped)' : ''}`, x, y + labelY[i]);
      }
      ctx.globalAlpha = 1;
    });

    // Damage numbers at targets during the fire phase.
    if (st.fire > 0) {
      const byTarget = {};
      for (const s of st.shots) {
        const k = byTarget[s.to] || (byTarget[s.to] = { dmg: 0, kills: 0 });
        k.dmg += s.dmg; k.kills += s.kills || 0;
      }
      ctx.font = 'bold 12px system-ui'; ctx.textAlign = 'center';
      for (const [to, k] of Object.entries(byTarget)) {
        const u = st.units[to];
        const lift = st.fire < 1 ? st.fire * 14 : 14;
        ctx.globalAlpha = this.playing ? Math.min(1, st.fire * 2) : 1;
        ctx.fillStyle = '#e35d6a';
        ctx.fillText(`−${k.dmg}${k.kills ? ` ✖${k.kills}` : ''}`, this.sx(u.x), this.sy(u.y) - 22 - lift);
        ctx.globalAlpha = 1;
      }
    }

    // Overlay, controls and side panel.
    // An ambush adds a free opening round before round 1.
    const amb = this.b.rounds[1] && this.b.rounds[1].ambush ? 1 : 0;
    const phase = st.moving ? ' — moving' : st.fire > 0 && st.fire < 1 ? ' — firing' : '';
    const label = st.round === 0 ? 'Deployment' : amb && st.round === 1 ? `Ambush — unseen cloaked ships strike first${phase}`
      : `Round ${st.round - amb} of ${this.maxT - amb}${phase}`;
    this.el.querySelector('.battle-round').textContent = label;
    this.slider.value = this.t;
    this.el.querySelector('[data-act=play]').textContent = this.playing ? '⏸ Pause' : '▶ Play';
    this.renderSide(st);
  }

  renderSide(st) {
    const b = this.b;
    const rows = b.units.map((info, i) => {
      const c = st.counts[i];
      const lost = info.start - c.n;
      const shield = info.shieldMax > 0 ? `<div class="bar shieldbar"><div style="width:${100 * Math.min(1, c.s / info.shieldMax)}%"></div></div>` : '';
      return `<tr data-u="${i}" class="${this.hover === i ? 'hl' : ''}"><td><span class="dot" style="background:${this.color(info.owner)}"></span></td>
        <td>${esc(info.name)}${info.owner === this.meId ? '' : ` <span class="muted">(${esc(this.players[info.owner].name)})</span>`}
        <div class="muted" style="font-size:11px">${info.planet || info.station ? 'static' : `speed ${info.speed}`}${info.range ? ` · range ${info.range}` : ' · unarmed'}</div>${shield}</td>
        <td style="text-align:right">${c.n}/${info.start}${lost ? ` <span class="bad">−${lost}</span>` : ''}${c.f ? ' <span class="warn">fled</span>' : ''}</td></tr>`;
    }).join('');
    const tbl = this.el.querySelector('.battle-units');
    tbl.innerHTML = rows;
    tbl.querySelectorAll('tr').forEach((tr) => {
      tr.onmouseenter = () => { this.hover = +tr.dataset.u; this.render(); };
      tr.onmouseleave = () => { this.hover = -1; this.render(); };
    });
    const r = Math.ceil(this.t);
    const shots = r > 0 && this.b.rounds[r] ? this.b.rounds[r].shots || [] : [];
    this.el.querySelector('.battle-log').innerHTML = r === 0 ? '<p class="muted">Forces deploy. Press play.</p>' : shots.length
      ? shots.map((s) => `<div class="msg"><span style="color:${this.color(b.units[s.from].owner)}">${esc(b.units[s.from].name)}</span> → ${esc(b.units[s.to].name)}:
          ${s.dmg} ${s.class} dmg${s.kills ? `, <b class="bad">${s.kills} destroyed</b>` : ''}</div>`).join('')
      : '<p class="muted">No weapons in range — ships maneuver.</p>';
  }
}
