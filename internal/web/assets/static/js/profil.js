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
if (!('EventSource' in window)) return;
let first = true, t = 0;
const refresh = async () => {
  const html = await (await fetch(location.href, { credentials: 'same-origin' })).text();
  const doc = new DOMParser().parseFromString(html, 'text/html');
  document.querySelectorAll('[data-live]').forEach(el => {
    const next = doc.querySelector(`[data-live="${el.dataset.live}"]`);
    if (next && next.innerHTML !== el.innerHTML) { el.innerHTML = next.innerHTML; paint(el) }
  });
};
const es = new EventSource('/api/v1/leaderboard/stream');
es.addEventListener('ranks', () => {
  if (first) { first = false; return }
  clearTimeout(t); t = setTimeout(() => refresh().catch(() => {}), 400);
});
})();
