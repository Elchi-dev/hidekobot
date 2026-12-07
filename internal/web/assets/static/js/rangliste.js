/* Rangliste: a podium and rows that swap places live (server-sent events). ?beispiel shows sample data. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const board = document.getElementById('board'), pod = document.getElementById('pod'), rowsEl = document.getElementById('rows');
const empty = document.getElementById('empty'), note = document.getElementById('note');
if (!board) return;
const currency = board.dataset.currency || 'Tokens';
const pal = ['var(--orange)', 'var(--mint)', 'var(--violet)', 'var(--coral)', 'var(--sakura)', 'var(--sky)', 'var(--lemon)'];
const fmt = n => n.toLocaleString('de-DE');
const H = 68;
let ranks = [];
try { ranks = JSON.parse(document.getElementById('ranks').textContent) || [] } catch (_) {}
const demo = new URLSearchParams(location.search).has('beispiel');
if (demo) {
  ranks = [['nachtfalter_', 4820], ['Kekskruemel', 4310], ['mirai_moon', 3975], ['Tofu_Toni', 3540], ['laternenlicht', 2980], ['koffein_kitsune', 2610], ['sternschnuppe', 2390], ['mondkatze', 2045], ['lofi_lisa', 1720], ['wolke_sieben', 1410]]
    .map(([name, tokens], i) => ({ id: 'demo' + i, name, tokens }));
  note.hidden = false;
}
const crown = '<svg class="crown" viewBox="0 0 54 34" aria-hidden="true"><path d="M4 30 7 7l11 11 9-16 9 16 11-11 3 23z" fill="#ffd84d"/><path d="M4 30h46v3H4z" fill="#e8a91c"/><circle cx="27" cy="3" r="3" fill="#ff7eb6"/><circle cx="7" cy="7" r="2.6" fill="#46c4ff"/><circle cx="47" cy="7" r="2.6" fill="#45e0a8"/></svg>';
const rowFor = new Map(), shown = new Map();
const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e };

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
  pod.replaceChildren(...top.map((r, i) => {
    const d = el('div', 'pl r' + (i + 1)); d.dataset.id = r.id;
    if (i === 0) d.insertAdjacentHTML('beforeend', crown);
    d.append(el('div', 'n', String(i + 1)), el('div', 'av', (r.name[0] || '?').toUpperCase()), el('div', 'who', r.name));
    const tk = el('div', 'tk'); const num = el('span', '', fmt(r.tokens)); tk.append(num, el('small', '', currency)); d.append(tk);
    if (prev[i] && prev[i] !== r.id && !RM) d.classList.add('bump');
    roll('p' + r.id, num, r.tokens);
    return d;
  }));
};
const render = (list, gains = {}) => {
  empty.hidden = list.length > 0;
  pod.hidden = rowsEl.hidden = list.length === 0;
  podium(list);
  const rest = list.slice(3), max = list[0] ? list[0].tokens : 1, keep = new Set();
  rest.forEach((r, i) => {
    keep.add(r.id);
    let row = rowFor.get(r.id);
    if (!row) {
      row = el('li', 'row'); row.append(el('span', 'fill'), el('span', 'rk'), el('span', 'av'), el('span', 'nm'));
      const v = el('span', 'v'); v.append(el('span', 'num'), el('small', '', currency)); row.append(v);
      row.style.transform = `translateY(${(i + 1) * H}px)`; row.style.opacity = '0';
      rowsEl.append(row); rowFor.set(r.id, row);
      requestAnimationFrame(() => { row.style.opacity = ''; row.style.transition = 'transform .8s var(--spring), opacity .5s' });
    }
    row.style.setProperty('--c', pal[i % pal.length]);
    row.querySelector('.rk').textContent = r.pos || i + 4;
    row.querySelector('.av').textContent = (r.name[0] || '?').toUpperCase();
    row.querySelector('.nm').textContent = r.name;
    roll(r.id, row.querySelector('.num'), r.tokens);
    row.style.setProperty('--w', Math.max(4, r.tokens / max * 100).toFixed(1) + '%');
    requestAnimationFrame(() => { row.style.transform = `translateY(${i * H}px)` });
    if (gains[r.id] > 0) { const p = el('span', 'plus', '+' + fmt(gains[r.id])); row.append(p); setTimeout(() => p.remove(), 1400) }
  });
  for (const [id, row] of rowFor) if (!keep.has(id)) { row.remove(); rowFor.delete(id) }
  rowsEl.style.height = rest.length * H + 'px';
};
const normalise = list => list.map((r, i) => ({ id: r.id, name: r.name, tokens: r.tokens, pos: r.pos || i + 1 }));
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
