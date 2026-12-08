/* Befehle: a menu with a sliding cursor, and a chat that shows what the bot answers. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const list = document.getElementById('list'), wrap = list && list.parentElement, cursor = wrap && wrap.querySelector('.cursor');
const log = document.getElementById('log'), typing = document.getElementById('typing');
if (!list || !log) return;
const rows = [...list.querySelectorAll('.cmd-row')];
if (!rows.length) return;
const viewers = [['nachtfalter_', 'c-orange'], ['Kekskruemel', 'c-sky'], ['mirai_moon', 'c-sakura'], ['Tofu_Toni', 'c-violet'], ['laternenlicht', 'c-mint'], ['koffein_kitsune', 'c-lemon']];
const badgeTpl = document.getElementById('tpl-botbadge');
let active = null, seq = 0, vi = 0, auto = 0, userTouched = false;

const place = row => {
  if (!cursor) return;
  if (!row) { cursor.classList.remove('on'); return }
  const a = row.getBoundingClientRect(), b = wrap.getBoundingClientRect();
  cursor.style.transform = `translateY(${a.top - b.top}px)`;
  cursor.style.height = a.height + 'px';
  cursor.style.setProperty('--c', getComputedStyle(row).getPropertyValue('--c'));
  cursor.classList.add('on');
};
const line = (cls, name, tone, text) => {
  const d = document.createElement('div'); d.className = 'msg ' + cls;
  if (cls === 'bot' && badgeTpl) d.append(badgeTpl.content.cloneNode(true));
  const b = document.createElement('b'); b.textContent = name; b.className = tone;
  d.append(b, ': ' + text);
  log.append(d); while (log.children.length > 7) log.firstElementChild.remove();
};
const args = { so: 'anga', permit: 'laternenlicht', gamble: '200' };
const names = viewers.map(v => v[0]);
// the example's first name is the person who typed the command: swap it for the one typing now
const answer = (ex, who) => ex.replace(/^(@?)([A-Za-z0-9_]+)/, (m, at, name) => (at || names.includes(name)) ? at + who : m);
const play = row => {
  const my = ++seq, [who, tone] = viewers[vi++ % viewers.length], name = row.dataset.name, cmd = '!' + name + (args[name] ? ' ' + args[name] : '');
  const send = () => {
    if (my !== seq) return;
    typing.textContent = '';
    line('', who, tone, cmd);
    setTimeout(() => { if (my === seq) line('bot', 'HidekoBot', 'c-sakura', (row.dataset.kind === 'mods' ? (row.dataset.ex || '') : answer(row.dataset.ex || '', who))) }, RM ? 0 : 650);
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
