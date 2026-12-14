/* The HidekoBot mark: the fox on its hill watching the evening sun, or the moon at night.
   Drawn live into every canvas.logo, so it breathes with the page and follows the theme.
   The favicon stays a still SVG: swapping it several times a second flooded the dev tools and kept the tab busy. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const root = document.documentElement;
const body = typeof FOX_BODY === 'string' ? new Path2D(FOX_BODY) : null, tail = typeof FOX_TAIL === 'string' ? new Path2D(FOX_TAIL) : null;
const LOOK = {
  evening: { sky: [[0, '#33286e'], [.45, '#a6578f'], [.72, '#f08a7c'], [.86, '#ffd27e']], glow: '255,225,160', disc: '#fff6dc', far: '#4d3a75', hill: '#1b1538', sun: [45, 46, 9] },
  night: { sky: [[0, '#0d1030'], [.55, '#232463'], [.8, '#4a3f86']], glow: '157,147,255', disc: '#fff4dc', far: '#1e1a4a', hill: '#0c0a24', sun: [44, 20, 7] }
};
const STARS = [[12, 12, 1], [24, 8, .7], [30, 20, .8], [54, 34, .7], [6, 30, .6]];

// draw the mark at time t (seconds) into a square context of side n
const draw = (ctx, n, night, t) => {
  const L = night ? LOOK.night : LOOK.evening, k = n / 64;
  ctx.save(); ctx.clearRect(0, 0, n, n); ctx.scale(k, k);
  ctx.beginPath(); ctx.roundRect(0, 0, 64, 64, 16); ctx.clip();
  const g = ctx.createLinearGradient(0, 0, 0, 64); L.sky.forEach(([o, c]) => g.addColorStop(o, c));
  ctx.fillStyle = g; ctx.fillRect(0, 0, 64, 64);
  const [sx, sy, sr] = L.sun, breathe = 1 + .08 * Math.sin(t * 1.4);
  const glow = ctx.createRadialGradient(sx, sy, 0, sx, sy, 29 * breathe);
  glow.addColorStop(0, `rgba(${L.glow},.9)`); glow.addColorStop(1, `rgba(${L.glow},0)`);
  ctx.fillStyle = glow; ctx.fillRect(0, 0, 64, 64);
  if (night) {
    STARS.forEach(([x, y, r], i) => { ctx.globalAlpha = .35 + .65 * Math.abs(Math.sin(t * (.9 + i * .37) + i * 2.1)); ctx.fillStyle = '#fff4dc'; ctx.beginPath(); ctx.arc(x, y, r, 0, 7); ctx.fill() });
    const st = (t % 6) / .7; // a shooting star every six seconds
    if (st < 1) { const x = 8 + st * 26, y = 4 + st * 12; const tr = ctx.createLinearGradient(x - 9, y - 4, x, y); tr.addColorStop(0, 'rgba(255,244,220,0)'); tr.addColorStop(1, `rgba(255,244,220,${1 - st})`); ctx.globalAlpha = 1; ctx.strokeStyle = tr; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(x - 9, y - 4); ctx.lineTo(x, y); ctx.stroke() }
    ctx.globalAlpha = 1;
  } else {
    const cx = ((t * 2.2) % 96) - 16; // a small cloud drifting past the sun
    ctx.fillStyle = 'rgba(255,190,170,.55)';
    ctx.beginPath(); ctx.ellipse(cx, 27, 9, 2.6, 0, 0, 7); ctx.ellipse(cx + 5, 25.4, 5, 2.4, 0, 0, 7); ctx.fill();
  }
  ctx.fillStyle = L.disc; ctx.beginPath(); ctx.arc(sx, sy, sr, 0, 7); ctx.fill();
  ctx.fillStyle = L.far; ctx.beginPath(); ctx.moveTo(0, 52); ctx.bezierCurveTo(10, 49, 18, 50, 26, 51); ctx.bezierCurveTo(36, 52, 46, 49, 64, 50); ctx.lineTo(64, 64); ctx.lineTo(0, 64); ctx.fill();
  ctx.fillStyle = L.hill; ctx.beginPath(); ctx.moveTo(0, 57); ctx.bezierCurveTo(12, 54, 22, 55, 34, 57); ctx.bezierCurveTo(44, 58, 54, 56, 64, 56); ctx.lineTo(64, 64); ctx.lineTo(0, 64); ctx.fill();
  ctx.strokeStyle = L.hill; ctx.lineWidth = 1.1; ctx.lineCap = 'round'; // grass in the wind
  [[50, 57, 9], [54, 56.5, 12], [58, 56.6, 8], [61, 56.4, 10]].forEach(([x, y, h], i) => {
    const w = Math.sin(t * 1.3 + i * .8) * 1.6;
    ctx.beginPath(); ctx.moveTo(x, y); ctx.quadraticCurveTo(x + w * .3, y - h * .6, x + w, y - h); ctx.stroke();
  });
  if (body) { const s = 34 / 210; ctx.save(); ctx.translate(7, 58 - 209 * s); ctx.scale(s, s); ctx.fillStyle = L.hill; ctx.fill(tail); ctx.fill(body); ctx.restore() }
  ctx.restore();
};

const night = () => root.dataset.theme !== 'light';
const t0 = performance.now(), now = () => (RM ? 0 : (performance.now() - t0) / 1000);

/* favicon: the still SVG of the current theme; only the theme switch changes it */
const icon = document.querySelector('link[rel=icon]');
const ver = icon ? new URL(icon.href, location.href).search : '';
const paintIcon = () => {
  if (!icon) return;
  const want = `/static/img/logo-${night() ? 'night' : 'evening'}.svg${ver}`;
  if (icon.getAttribute('href') !== want) icon.setAttribute('href', want);
};

/* logos on the page */
const logos = [...document.querySelectorAll('canvas.logo')].map(c => ({ c, ctx: c.getContext('2d'), n: 0, seen: true }));
const io = 'IntersectionObserver' in window ? new IntersectionObserver(es => es.forEach(e => { const l = logos.find(l => l.c === e.target); if (l) l.seen = e.isIntersecting })) : null;
logos.forEach(l => io && io.observe(l.c));
const size = () => logos.forEach(l => { const n = Math.round(l.c.clientWidth * Math.min(2, devicePixelRatio || 1)) || 68; if (n !== l.n) { l.n = l.c.width = l.c.height = n } });
size(); addEventListener('resize', size);
const frame = () => { const t = now(), nn = night(); logos.forEach(l => { if (l.seen) draw(l.ctx, l.n, nn, t) }); if (!RM) requestAnimationFrame(frame) };
if (logos.length) frame();
window.HK = window.HK || {}; window.HK.mark = { draw, repaint: () => { paintIcon(); logos.forEach(l => draw(l.ctx, l.n, night(), now())) } };
})();
