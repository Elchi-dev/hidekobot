/* Profil: numbers, badges and history follow along live, through the leaderboard's event stream. */
(() => {
const page = document.querySelector('.pf');
if (!page || !('EventSource' in window)) return;
let first = true, t = 0;
const refresh = async () => {
  const html = await (await fetch(location.href, { credentials: 'same-origin' })).text();
  const doc = new DOMParser().parseFromString(html, 'text/html');
  document.querySelectorAll('[data-live]').forEach(el => {
    const next = doc.querySelector(`[data-live="${el.dataset.live}"]`);
    if (next && next.innerHTML !== el.innerHTML) el.innerHTML = next.innerHTML;
  });
};
const es = new EventSource('/api/v1/leaderboard/stream');
es.addEventListener('ranks', () => {
  if (first) { first = false; return }
  clearTimeout(t); t = setTimeout(() => refresh().catch(() => {}), 400);
});
})();
