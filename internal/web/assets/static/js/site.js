/* Every page: the frame, the theme drop, the dive into the panel, the Panel button's daydream, small things. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const root = document.documentElement;
const $ = (s, el = document) => el.querySelector(s), $$ = (s, el = document) => [...el.querySelectorAll(s)];
const world = () => (window.HK && window.HK.world && window.HK.world.ready) ? window.HK.world : null;

/* ---------- toast ---------- */
const toast = $('#toast');
const say = msg => { if (!toast) return; toast.textContent = msg; toast.classList.add('on'); clearTimeout(toast._h); toast._h = setTimeout(() => toast.classList.remove('on'), 2400) };
$$('[data-soon]').forEach(a => a.addEventListener('click', e => { e.preventDefault(); say(a.dataset.soon) }));

/* ---------- the opening screen folds into a frame ---------- */
const hero = $('[data-hero]'), bar = $('[data-bar]'), corner = $('[data-corner]');
let p = -1;
const onScroll = () => {
  let next = 1;
  if (hero) { const h = hero.offsetHeight || 1; next = Math.min(1, Math.max(0, (scrollY - h * .4) / (h * .4))) }
  next = Math.round(next * 1000) / 1000;
  if (next === p) return;
  p = next; root.style.setProperty('--p', p);
  const on = p > .6;
  if (bar && bar.classList.contains('on') !== on) { bar.classList.toggle('on', on); $$('a,button', bar).forEach(a => a.tabIndex = on ? 0 : -1) }
  if (corner) { if (p > .45) corner.setAttribute('inert', ''); else corner.removeAttribute('inert') }
};
let ticking = false;
addEventListener('scroll', () => { if (!ticking) { ticking = true; requestAnimationFrame(() => { ticking = false; onScroll() }) } }, { passive: true });
addEventListener('resize', onScroll); onScroll();

/* ---------- sparkles in buttons, things that arrive when they come into view ---------- */
$$('.kira').forEach(b => b.insertAdjacentHTML('beforeend', '<i class="sp"></i><i class="sp"></i><i class="sp"></i><i class="sp"></i>'));
const io = new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target) } }), { threshold: .12 });
const watch = () => $$('[data-in]:not(.in)').forEach((el, i) => { el.style.transitionDelay = (i % 6) * 60 + 'ms'; io.observe(el) });
watch(); window.HK = window.HK || {}; window.HK.watch = watch; window.HK.say = say;
$$('.head h1').forEach(h => { const t = h.textContent; h.textContent = ''; h.setAttribute('aria-label', t); [...t].forEach((c, i) => { const s = document.createElement('span'); s.className = 'ch'; s.setAttribute('aria-hidden', 'true'); s.style.setProperty('--i', i); s.textContent = c === ' ' ? ' ' : c; h.append(s) }) });

/* ---------- theme: a drop falls, lands, and the other time of day spreads from where it landed ---------- */
const dropSVG = night => `<svg viewBox="0 0 26 34" aria-hidden="true"><defs><radialGradient id="dg" cx=".35" cy=".6" r=".8"><stop offset="0" stop-color="${night ? '#8f87e8' : '#ffe1a8'}"/><stop offset=".6" stop-color="${night ? '#3b3590' : '#ff9a6b'}"/><stop offset="1" stop-color="${night ? '#1b1a4a' : '#e8608a'}"/></radialGradient></defs><path d="M13 1C13 1 2 15.5 2 22a11 11 0 0 0 22 0C24 15.5 13 1 13 1z" fill="url(#dg)"/><path d="M8.5 20.5a4.5 4.5 0 0 0 3 5" fill="none" stroke="rgba(255,255,255,.7)" stroke-width="2" stroke-linecap="round"/></svg>`;
let busy = false;
const applyTheme = next => {
  root.dataset.theme = next;
  const m = $('meta[name=theme-color]'); if (m) m.content = next === 'light' ? '#f4efe7' : '#0b0d1c';
  const w = world(); if (w) { w.state.night = next === 'dark' ? 1 : 0; w.draw() }
  fetch('/theme', { method: 'POST', body: new URLSearchParams({ theme: next }), credentials: 'same-origin' }).catch(() => {});
};
const toggleTheme = from => {
  const next = root.dataset.theme === 'light' ? 'dark' : 'light';
  if (RM || !document.startViewTransition || busy) { applyTheme(next); return }
  busy = true;
  const r = from.getBoundingClientRect(), x = r.left + r.width / 2, y = r.bottom;
  const H = innerHeight, W = innerWidth, land = Math.min(H - 70, y + H * .45);
  const R = Math.hypot(Math.max(x, W - x), Math.max(land, H - land)) * 1.05;
  const drop = document.createElement('div'); drop.className = 'drop'; drop.innerHTML = dropSVG(next === 'dark');
  drop.style.left = (x - 13) + 'px'; drop.style.top = (y - 8) + 'px';
  document.body.append(drop);
  const fall = drop.animate([
    { transform: 'translateY(-14px) scale(.2)', opacity: 0 },
    { transform: 'translateY(0) scale(1)', opacity: 1, offset: .18 },
    { transform: `translateY(${(land - y) * .7}px) scale(.86, 1.18)`, offset: .8 },
    { transform: `translateY(${land - y}px) scale(1.5, .5)` }], { duration: 680, easing: 'cubic-bezier(.45,0,.9,.6)', fill: 'forwards' });
  fall.onfinish = () => {
    const vt = document.startViewTransition(() => { drop.remove(); applyTheme(next) });
    vt.ready.then(() => root.animate({ clipPath: [`circle(8px at ${x}px ${land + 12}px)`, `circle(${R}px at ${x}px ${land + 12}px)`] },
      { duration: 900, easing: 'cubic-bezier(.3,.7,.2,1)', pseudoElement: '::view-transition-new(root)' })).catch(() => {});
    vt.finished.finally(() => { busy = false; drop.remove() });
  };
};
$$('[data-theme-toggle]').forEach(b => b.addEventListener('click', () => toggleTheme(b)));

/* ---------- into the panel: the camera sinks below the ground, the page becomes one calm colour ---------- */
const go = href => { location.href = href };
$$('[data-panel]').forEach(a => a.addEventListener('click', e => {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  const w = world(); if (!w || RM) return;
  e.preventDefault();
  root.classList.add('diving');
  w.dive(1150).then(() => go(a.href));
}));
// coming back from the panel: rise out of the ground
try { if (sessionStorage.getItem('hk-rise') && world()) { sessionStorage.removeItem('hk-rise'); root.classList.add('rising'); world().rise(1300).then(() => root.classList.remove('rising')) } } catch (_) {}
addEventListener('pageshow', e => { if (e.persisted) { root.classList.remove('diving'); const w = world(); if (w) { w.state.cam = 0; w.draw() } } });

/* ---------- the Panel button daydreams after five seconds under the pointer ---------- */
let still = null;
$$('.btn.panel').forEach(b => {
  let t = 0;
  const dream = document.createElement('span'); dream.className = 'dream'; dream.setAttribute('aria-hidden', 'true'); b.prepend(dream);
  const open = () => {
    const w = world(); if (!w) return;
    if (!still) still = w.snapshot(0, .6);
    // a miniature of the whole evening: sky, clouds, the low sun and the grass fit inside the button
    const r = b.getBoundingClientRect(), ih = r.height * 2.7, iw = ih * still.canvas.width / still.canvas.height;
    const fx = (still.sun[0] - .06) * iw, fy = (1 - still.sun[1]) * ih - r.height * .08;
    let img = dream.firstChild;
    if (!img) { img = new Image(); img.alt = ''; img.src = still.canvas.toDataURL('image/png'); dream.append(img) }
    img.style.width = iw + 'px'; img.style.height = ih + 'px';
    img.style.left = (r.width / 2 - fx) + 'px'; img.style.top = (r.height * .62 - fy) + 'px';
    b.classList.add('dreaming');
  };
  b.addEventListener('pointerenter', e => {
    const r = b.getBoundingClientRect();
    b.style.setProperty('--dx', (e.clientX - r.left) + 'px'); b.style.setProperty('--dy', (e.clientY - r.top) + 'px');
    clearTimeout(t); t = setTimeout(open, 5000);
  });
  b.addEventListener('pointerleave', () => { clearTimeout(t); b.classList.remove('dreaming') });
});
addEventListener('resize', () => { still = null; $$('.btn.panel .dream').forEach(d => d.replaceChildren()) });
})();
