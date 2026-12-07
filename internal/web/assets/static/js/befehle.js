/* Befehle: a menu with a sliding cursor, and a chat that shows what the bot answers. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const list = document.getElementById('list'), wrap = list && list.parentElement, cursor = wrap && wrap.querySelector('.cursor');
const log = document.getElementById('log'), typing = document.getElementById('typing');
if (!list || !log) return;
const rows = [...list.querySelectorAll('.row')];
if (!rows.length) return;
const viewers = [['nachtfalter_', '#ff9f45'], ['Kekskruemel', '#46c4ff'], ['mirai_moon', '#ff7eb6'], ['Tofu_Toni', '#a48bff'], ['laternenlicht', '#45e0a8'], ['koffein_kitsune', '#ffd84d']];
const botSVG = '<span class="badge" title="Chat-Bot"><svg viewBox="0 0 12 12" fill="#fff" aria-hidden="true"><rect x="2" y="3" width="8" height="7" rx="2"/><rect x="5.4" y="1" width="1.2" height="2"/><circle cx="4.6" cy="6.4" r=".9" fill="#5c6cff"/><circle cx="7.4" cy="6.4" r=".9" fill="#5c6cff"/></svg></span>';
let active = null, seq = 0, vi = 0, auto = 0, userTouched = false;

const place = row => {
  if (!cursor) return;
  if (!row) { cursor.classList.remove('on'); return }
  const a = row.getBoundingClientRect(), b = wrap.getBoundingClientRect();
  cursor.style.transform = `translateY(${a.top - b.top}px)`;
  cursor.style.height = a.height + 'px';
  cursor.style.setProperty('--k', getComputedStyle(row).getPropertyValue('--k'));
  cursor.classList.add('on');
};
const line = (cls, name, color, text, k) => {
  const d = document.createElement('div'); d.className = 'msg ' + cls;
  if (cls === 'bot') { d.innerHTML = botSVG; d.style.setProperty('--k', k) }
  const b = document.createElement('b'); b.textContent = name; b.style.color = color;
  d.append(b, ': ' + text);
  log.append(d); while (log.children.length > 7) log.firstElementChild.remove();
};
const args = { so: 'anga', permit: 'laternenlicht', gamble: '200' };
const names = viewers.map(v => v[0]);
// the example's first name is the person who typed the command: swap it for the one typing now
const answer = (ex, who) => ex.replace(/^(@?)([A-Za-z0-9_]+)/, (m, at, name) => (at || names.includes(name)) ? at + who : m);
const play = row => {
  const my = ++seq, [who, col] = viewers[vi++ % viewers.length], name = row.dataset.name, cmd = '!' + name + (args[name] ? ' ' + args[name] : ''), k = getComputedStyle(row).getPropertyValue('--k');
  const send = () => {
    if (my !== seq) return;
    typing.textContent = '';
    line('', who, col, cmd);
    setTimeout(() => { if (my === seq) line('bot', 'HidekoBot', '#ff7eb6', (row.dataset.kind === 'mods' ? (row.dataset.ex || '') : answer(row.dataset.ex || '', who)), k) }, RM ? 0 : 650);
  };
  if (RM) { send(); return }
  typing.textContent = '';
  let i = 0;
  const type = () => { if (my !== seq) return; typing.textContent = cmd.slice(0, ++i); if (i < cmd.length) setTimeout(type, 55 + Math.random() * 50); else setTimeout(send, 260) };
  type();
};
const select = (row, fromUser) => {
  if (!row || row === active) return;
  if (active) active.setAttribute('aria-pressed', 'false');
  active = row; row.setAttribute('aria-pressed', 'true');
  place(row); play(row);
  if (fromUser) { userTouched = true; clearInterval(auto) }
};
rows.forEach(r => {
  r.addEventListener('pointerenter', e => { if (e.pointerType === 'mouse') select(r, true) });
  r.addEventListener('click', () => select(r, true));
  r.addEventListener('focus', () => select(r, true));
});

/* filters */
const tabs = [...document.querySelectorAll('.tab')];
tabs.forEach(t => t.addEventListener('click', () => {
  tabs.forEach(x => x.setAttribute('aria-pressed', String(x === t)));
  const f = t.dataset.f;
  rows.forEach(r => r.classList.toggle('hide', f !== 'all' && r.dataset.kind !== f));
  const first = rows.find(r => !r.classList.contains('hide'));
  if (active && active.classList.contains('hide')) { active.setAttribute('aria-pressed', 'false'); active = null }
  requestAnimationFrame(() => { if (active) place(active); else select(first, true) });
}));
addEventListener('resize', () => active && place(active));

/* until someone touches it, the menu walks through the commands by itself */
let ai = 0;
select(rows[0]);
if (!RM) auto = setInterval(() => { if (userTouched || document.hidden) return; const vis = rows.filter(r => !r.classList.contains('hide')); ai = (ai + 1) % vis.length; select(vis[ai]) }, 4200);
})();
