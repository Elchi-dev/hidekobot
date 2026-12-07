/* Start page: the title answers the pointer, the lanterns are the way to the other pages. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const pal = ['#ff7eb6', '#ff9f45', '#ffd84d', '#45e0a8', '#46c4ff', '#a48bff', '#ff5d73', '#ff9f45', '#ff7eb6'];

/* ---------- title: letters lean toward the pointer on springs, glint when touched, shed petals when clicked ---------- */
const word = document.querySelector('.title .word');
if (word) {
  const text = word.textContent;
  word.textContent = '';
  const letters = [...text].map((c, i) => {
    const s = document.createElement('span');
    s.className = 'ch'; s.setAttribute('aria-hidden', 'true');
    s.style.setProperty('--i', i); s.style.setProperty('--c', pal[i % pal.length]);
    const inner = document.createElement('i'); inner.textContent = c;
    const shine = document.createElement('b'); shine.textContent = c;
    s.append(inner, shine); word.append(s);
    return { el: s, inner, y: 0, vy: 0, r: 0, vr: 0, k: 1, vk: 0, hot: false };
  });
  let px = -1e4, py = -1e4, running = false, idle = 0;
  const step = () => {
    let moving = false;
    for (const L of letters) {
      const b = L.el.getBoundingClientRect(), cx = b.left + b.width / 2, cy = b.top + b.height * .55;
      const dx = px - cx, dy = py - cy, d = Math.hypot(dx, dy), f = Math.max(0, 1 - d / 190);
      const ty = -26 * f * f, tr = Math.max(-14, Math.min(14, dx / 14)) * f, tk = 1 + .14 * f;
      if (f > .72 && !L.hot) { L.hot = true; L.el.classList.remove('glint'); void L.el.offsetWidth; L.el.classList.add('glint') }
      if (f < .4) L.hot = false;
      L.vy += (ty - L.y) * .16; L.vy *= .72; L.y += L.vy;
      L.vr += (tr - L.r) * .14; L.vr *= .7; L.r += L.vr;
      L.vk += (tk - L.k) * .18; L.vk *= .68; L.k += L.vk;
      L.inner.style.setProperty('--ly', L.y.toFixed(2) + 'px');
      L.inner.style.setProperty('--lr', L.r.toFixed(2) + 'deg');
      L.inner.style.setProperty('--ls', L.k.toFixed(4));
      if (Math.abs(L.vy) + Math.abs(L.vr) + Math.abs(L.vk) + Math.abs(L.y) + Math.abs(L.r) > .02) moving = true;
    }
    if (moving || idle-- > 0) requestAnimationFrame(step); else running = false;
  };
  const wake = () => { idle = 20; if (!running && !RM) { running = true; requestAnimationFrame(step) } };
  addEventListener('pointermove', e => { px = e.clientX; py = e.clientY; wake() }, { passive: true });
  document.addEventListener('pointerleave', () => { px = py = -1e4; wake() });
  word.addEventListener('click', e => {
    if (RM) return;
    const L = letters.find(l => l.el.contains(e.target)) || letters[0];
    L.vy -= 14; L.vk += .2; wake();
    const b = L.el.getBoundingClientRect();
    for (let i = 0; i < 12; i++) {
      const p = document.createElement('i'); p.className = 'petal'; p.style.setProperty('--c', pal[(i + 2) % pal.length]);
      p.style.left = (b.left + b.width / 2) + 'px'; p.style.top = (b.top + b.height * .4) + 'px';
      document.body.append(p);
      const a = Math.random() * Math.PI * 2, v = 60 + Math.random() * 120;
      p.animate([{ transform: 'translate(0,0) rotate(0)', opacity: 1 },
        { transform: `translate(${Math.cos(a) * v}px, ${Math.sin(a) * v * .6 + 140}px) rotate(${Math.random() * 540 - 270}deg)`, opacity: 0 }],
        { duration: 1300 + Math.random() * 700, easing: 'cubic-bezier(.2,.6,.4,1)' }).onfinish = () => p.remove();
    }
  });
}

/* ---------- lanterns ---------- */
const rope = document.getElementById('rope');
if (rope) {
  const lanterns = [
    { label: 'Befehle', kanji: '呪文', href: '/befehle', c: 'var(--orange)', hex: '#ff9f45', drop: 18 },
    { label: 'Rangliste', kanji: '番付', href: '/rangliste', c: 'var(--sky)', hex: '#46c4ff', drop: 46 },
    { label: 'Pokédex', kanji: '図鑑', href: '#', soon: 'Der Pokédex kommt bald :3', c: 'var(--mint)', hex: '#45e0a8', drop: 26 },
    { label: 'Zum Stream', kanji: '配信', href: 'https://www.twitch.tv/kazumihideko', c: 'var(--sakura)', hex: '#ff7eb6', drop: 52 },
    { label: 'Panel', kanji: '管理', href: '/panel', panel: true, c: 'var(--violet)', hex: '#a48bff', drop: 20 }];
  const ns = 'http://www.w3.org/2000/svg';
  lanterns.forEach((l, i) => {
    const x = 10 + i * 20, t = (x + 2) / 104, ropeY = 34 + 172 * t * (1 - t);
    const a = document.createElement('a');
    a.className = 'lan'; a.href = l.href;
    if (l.soon) a.dataset.soon = l.soon;
    if (l.panel) a.dataset.panel = '';
    if (l.href.startsWith('http')) a.rel = 'noopener';
    a.setAttribute('aria-label', l.label);
    a.style.left = x + '%'; a.style.top = ropeY.toFixed(1) + 'px';
    a.style.setProperty('--c', l.c); a.style.setProperty('--s', (4 + i * .6) + 's'); a.style.setProperty('--d', `-${i * 1.3}s`);
    const g = 'lg' + i, ribs = Array.from({ length: 7 }, (_, k) => { const y = 34 + k * 13, w = 46 * Math.sin(Math.PI * (k + 1) / 8); return `<path d="M${50 - w} ${y}Q50 ${y + 3} ${50 + w} ${y}" stroke="#2a1530" stroke-opacity=".2" stroke-width="1.4" fill="none"/>` }).join('');
    a.innerHTML = `<svg viewBox="0 -${l.drop} 100 ${160 + l.drop}" aria-hidden="true">
      <defs><radialGradient id="${g}" cx=".45" cy=".42" r=".62"><stop offset="0" stop-color="#fff6e0"/><stop offset=".33" stop-color="${l.hex}"/><stop offset="1" stop-color="${l.hex}" stop-opacity=".78"/></radialGradient>
      <radialGradient id="${g}h"><stop offset="0" stop-color="${l.hex}" stop-opacity=".6"/><stop offset="1" stop-color="${l.hex}" stop-opacity="0"/></radialGradient></defs>
      <ellipse class="halo" cx="50" cy="76" rx="74" ry="78" fill="url(#${g}h)"/>
      <line x1="50" y1="-${l.drop}" x2="50" y2="16" stroke="#4b4370" stroke-width="2"/><circle cx="50" cy="-${l.drop}" r="2.6" fill="#4b4370"/>
      <rect x="30" y="14" width="40" height="11" rx="2.5" fill="#1b1830"/>
      <path class="paper" d="M30 24C4 40 2 104 30 124H70C98 104 96 40 70 24Z" fill="url(#${g})"/>
      <ellipse class="flame" cx="46" cy="64" rx="14" ry="22" fill="#fff8e6" opacity=".9"/>
      ${ribs}
      <text class="kanji" x="50" y="74" text-anchor="middle" font-family="Mochiy" font-size="21" fill="#24102a" fill-opacity=".72" letter-spacing="2">${l.kanji}</text>
      <rect x="30" y="122" width="40" height="10" rx="2.5" fill="#1b1830"/>
      <path d="M46 132h8l2 18c-3 3-9 3-12 0z" fill="${l.hex}" opacity=".9"/>
    </svg><span class="tag">${l.label}</span>`;
    a.setAttribute('data-in', '');
    rope.append(a);
  });
  if (window.HK && window.HK.watch) window.HK.watch();
}
})();
