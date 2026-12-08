/* Rangliste: a podium and rows that swap places live (server-sent events). ?beispiel shows sample data. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const board = document.getElementById('board'), pod = document.getElementById('pod'), rowsEl = document.getElementById('rows');
const empty = document.getElementById('empty'), note = document.getElementById('note');
if (!board) return;
const currency = board.dataset.currency || 'Tokens';
const tones = ['c-orange', 'c-mint', 'c-violet', 'c-coral', 'c-sakura', 'c-sky', 'c-lemon'], podTones = ['c-lemon', 'c-sky', 'c-sakura'];
const fmt = n => n.toLocaleString('de-DE');
const H = 68;
let ranks = [];
try { ranks = JSON.parse(document.getElementById('ranks').textContent) || [] } catch (_) {}
const demo = new URLSearchParams(location.search).has('beispiel');
if (demo) {
  ranks = [['nachtfalter_', 4820], ['Kekskruemel', 4310], ['mirai_moon', 3975], ['Tofu_Toni', 3540], ['pixelpaul', 2980], ['kaffeejunkie_', 2610], ['sternschnuppe', 2390], ['jonas_spielt', 2045], ['lofi_lisa', 1720], ['wolke_sieben', 1410]]
    .map(([name, tokens], i) => ({ id: 'demo' + i, name, tokens }));
  note.hidden = false;
}
const crown = '<svg class="crown" viewBox="0 0 54 34" aria-hidden="true"><path class="c1" d="M4 30 7 7l11 11 9-16 9 16 11-11 3 23z"/><path class="c2" d="M4 30h46v3H4z"/><circle class="c3" cx="27" cy="3" r="3"/><circle class="c4" cx="7" cy="7" r="2.6"/><circle class="c5" cx="47" cy="7" r="2.6"/></svg>';
const rowFor = new Map(), shown = new Map();
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e };
/* the Twitch picture if there is one, otherwise the first letter */
const face = (node, r) => {
  const img = node.querySelector('img');
  if (r.avatar) {
    if (img && img.getAttribute('src') === r.avatar) return;
    const i = el('img'); i.src = r.avatar; i.alt = ''; i.loading = 'lazy'; i.decoding = 'async'; node.replaceChildren(i);
  } else node.textContent = (r.name[0] || '?').toUpperCase();
};
const link = (node, r) => { if (r.login) node.href = '/p/@' + r.login; else node.removeAttribute('href') };

const roll = (id, node, to) => {
  const from = shown.get(id) ?? to; shown.set(id, to);
  if (RM || from === to) { node.textContent = fmt(to); return }
  const t0 = performance.now();
  const st = now => { const k = Math.min(1, (now - t0) / 800), v = Math.round(from + (to - from) * (1 - (1 - k) ** 3)); node.textContent = fmt(v); if (k < 1) requestAnimationFrame(st) };
  requestAnimationFrame(st);
};
const podium = list => {
  const top = list.slice(0, 3);
  const prev = [...pod.children].map(c => c.dataset.id);
  // places nobody has yet stay on the podium, empty, so it never looks broken
  const free = [1, 2].filter(i => i >= top.length).map(i => {
    const d = el('div', 'pl free r' + (i + 1));
    const av = el('div', 'av', '?');
    d.append(el('div', 'n', String(i + 1)), av, el('span', 'who', 'Noch frei'));
    return d;
  });
  pod.replaceChildren(...top.map((r, i) => {
    const d = el('div', 'pl r' + (i + 1) + ' ' + podTones[i]); d.dataset.id = r.id;
    if (i === 0) d.insertAdjacentHTML('beforeend', crown);
    const av = el('div', 'av'); face(av, r);
    const who = el('a', 'who', r.name); link(who, r);
    d.append(el('div', 'n', String(i + 1)), av, who);
    const tk = el('div', 'tk'); const num = el('span', '', fmt(r.tokens)); tk.append(num, el('small', '', currency)); d.append(tk);
    if (prev[i] && prev[i] !== r.id && !RM) d.classList.add('bump');
    roll('p' + r.id, num, r.tokens);
    return d;
  }), ...free);
};
const render = (list, gains = {}) => {
  empty.hidden = list.length > 0;
  pod.hidden = rowsEl.hidden = list.length === 0;
  podium(list);
  const rest = list.slice(3), keep = new Set();
  rest.forEach((r, i) => {
    keep.add(r.id);
    let row = rowFor.get(r.id);
    if (!row) {
      row = el('li', 'rank new'); row.append(el('span', 'rk'), el('span', 'av'), el('a', 'nm'));
      const v = el('span', 'v'); v.append(el('span', 'num'), el('small', '', currency)); row.append(v);
      row.style.transform = `translateY(${(i + 1) * H}px)`;
      rowsEl.append(row); rowFor.set(r.id, row);
      requestAnimationFrame(() => row.classList.remove('new'));
    }
    tones.forEach(t => row.classList.toggle(t, t === tones[i % tones.length]));
    row.querySelector('.rk').textContent = r.pos || i + 4;
    face(row.querySelector('.av'), r);
    const nm = row.querySelector('.nm'); nm.textContent = r.name; link(nm, r);
    roll(r.id, row.querySelector('.num'), r.tokens);
    requestAnimationFrame(() => { row.style.transform = `translateY(${i * H}px)` });
    if (gains[r.id] > 0) { const p = el('span', 'plus', '+' + fmt(gains[r.id])); row.append(p); setTimeout(() => p.remove(), 1400) }
  });
  for (const [id, row] of rowFor) if (!keep.has(id)) { row.remove(); rowFor.delete(id) }
  rowsEl.style.height = rest.length * H + 'px';
};
const normalise = list => list.map((r, i) => ({ id: r.id, name: r.name, login: r.login, avatar: r.avatar, tokens: r.tokens, pos: r.pos || i + 1 }));
render(normalise(ranks));

if (demo) {
  if (!RM) setInterval(() => {
    const r = ranks[3 + Math.floor(Math.random() * (ranks.length - 3))], add = 25 + Math.floor(Math.random() * 14) * 40;
    r.tokens += add; ranks.sort((a, b) => b.tokens - a.tokens);
    render(normalise(ranks), { [r.id]: add });
  }, 2600);
  return;
}
/* live: the server sends the full top list whenever it changes */
let last = new Map(ranks.map(r => [r.id, r.tokens]));
const listen = () => {
  const es = new EventSource('/api/v1/leaderboard/stream');
  es.addEventListener('ranks', e => {
    let list; try { list = JSON.parse(e.data) } catch (_) { return }
    const gains = {};
    for (const r of list) { const before = last.get(r.id); if (before != null && r.tokens > before) gains[r.id] = r.tokens - before }
    last = new Map(list.map(r => [r.id, r.tokens]));
    render(normalise(list), gains);
  });
};
if ('EventSource' in window) listen();
})();
