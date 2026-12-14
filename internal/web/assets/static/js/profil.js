/* Profil: the chat colour, progress bars that fill once, and numbers that follow along live
   through the leaderboard's event stream. */
(() => {
const page = document.querySelector('.pf');
if (!page) return;
const paint = root => {
  root.querySelectorAll('[data-color]').forEach(el => el.style.setProperty('--chat', el.dataset.color));
  root.querySelectorAll('.meter[data-p]').forEach(b => requestAnimationFrame(() => requestAnimationFrame(() => b.style.setProperty('--p', b.dataset.p))));
};
paint(document);
/* achievements: show what someone has, what is still open, or all; hide empty groups */
const ach = document.querySelector('.pf-ach');
const filter = f => {
  if (!ach) return;
  ach.dataset.f = f;
  ach.querySelectorAll('[data-f]').forEach(b => b.tagName === 'BUTTON' && b.setAttribute('aria-pressed', b.dataset.f === f));
  ach.querySelectorAll('.ach-group').forEach(g => {
    const n = f === 'all' ? 1 : g.querySelectorAll(f === 'have' ? '.ach.has' : '.ach:not(.has)').length;
    g.classList.toggle('empty', n === 0);
  });
};
if (ach) {
  ach.querySelectorAll('button[data-f]').forEach(b => b.addEventListener('click', () => filter(b.dataset.f)));
  filter(ach.dataset.f);
}
/* Mein Bereich: pick up to six achievements for the showcase */
const vit = document.getElementById('vitrine'), save = document.getElementById('vit-save');
if (vit && save) {
  const n = document.getElementById('vit-n');
  const picked = () => [...vit.querySelectorAll('[aria-pressed=true]')].map(b => b.dataset.ach);
  let saved = picked().join(',');
  const sync = () => { const p = picked(); n.textContent = p.length + ' / 6'; save.disabled = p.join(',') === saved };
  vit.addEventListener('click', e => {
    const b = e.target.closest('[data-ach]'); if (!b) return;
    const on = b.getAttribute('aria-pressed') !== 'true';
    if (on && picked().length >= 6) { window.HK && window.HK.say('Höchstens sechs'); return }
    b.setAttribute('aria-pressed', on); sync();
  });
  save.addEventListener('click', async () => {
    save.disabled = true;
    try {
      const r = await fetch('/ich/vitrine', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF': page.dataset.csrf }, body: JSON.stringify({ ids: picked() }) });
      if (!r.ok) throw new Error();
      saved = picked().join(','); sync(); window.HK && window.HK.say('Gespeichert');
    } catch (_) { save.disabled = false; window.HK && window.HK.say('Das hat nicht geklappt.') }
  });
}
if (!('EventSource' in window) || !page.dataset.login) return;
// refresh only when this profile's own line in the top list changes, and at most every 5 s:
// during a stream the list changes with nearly every chat message
let mine = null, t = 0, lastRun = 0;
const refresh = async () => {
  lastRun = Date.now();
  const html = await (await fetch(location.href, { credentials: 'same-origin' })).text();
  const doc = new DOMParser().parseFromString(html, 'text/html');
  document.querySelectorAll('[data-live]').forEach(el => {
    const next = doc.querySelector(`[data-live="${el.dataset.live}"]`);
    if (next && next.innerHTML !== el.innerHTML) { el.innerHTML = next.innerHTML; paint(el) }
  });
  if (ach) filter(ach.dataset.f);
};
const login = page.dataset.login.toLowerCase();
const es = new EventSource('/api/v1/leaderboard/stream');
es.addEventListener('ranks', e => {
  let list; try { list = JSON.parse(e.data) } catch (_) { return }
  const i = list.findIndex(r => (r.login || '').toLowerCase() === login);
  const now = i < 0 ? 'out' : `${i}:${list[i].tokens}`;
  if (mine === null || now === mine) { mine = now; return }
  mine = now;
  clearTimeout(t);
  t = setTimeout(() => refresh().catch(() => {}), Math.max(400, 5000 - (Date.now() - lastRun)));
});
})();
