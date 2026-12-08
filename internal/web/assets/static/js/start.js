/* Start page: the title answers the pointer calmly, the lanterns lead to the other pages. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const tones = ['c-sakura', 'c-orange', 'c-lemon', 'c-mint', 'c-sky', 'c-violet', 'c-coral'];

/* ---------- title: letters near the pointer lift a little and glow in their colour; a sheen crosses once on entering ---------- */
const word = document.querySelector('.title .word');
if (word) {
  const text = word.textContent;
  word.textContent = '';
  const letters = [...text].map((c, i) => {
    const s = document.createElement('span');
    s.className = 'ch ' + tones[i % tones.length]; s.setAttribute('aria-hidden', 'true');
    s.style.setProperty('--i', i);
    const inner = document.createElement('i'); inner.textContent = c; inner.dataset.c = c;
    s.append(inner); word.append(s);
    return { s, inner, x: 0, y: 0, g: 0, hop: 0 };
  });

  // letter centres from layout (offsets ignore transforms, so lifting never moves the targets)
  const measure = () => letters.forEach(L => { L.x = L.s.offsetLeft + L.s.offsetWidth / 2 });
  measure(); addEventListener('resize', measure); document.fonts && document.fonts.ready.then(measure);

  let px = null, inside = false, running = false, last = 0;
  const step = now => {
    const dt = Math.min(.05, (now - (last || now)) / 1000); last = now;
    const k = 1 - Math.exp(-dt * 14);
    let busy = false;
    for (const L of letters) {
      const f = px === null ? 0 : Math.exp(-(((L.x - px) / 80) ** 2));
      const ty = -12 * f;
      L.y += (ty - L.y) * k; L.g += (f - L.g) * k;
      L.hop *= Math.exp(-dt * 7);
      L.inner.style.setProperty('--ly', (L.y + L.hop).toFixed(2) + 'px');
      L.inner.style.setProperty('--lg', L.g.toFixed(3));
      if (Math.abs(ty - L.y) > .05 || Math.abs(f - L.g) > .005 || Math.abs(L.hop) > .05) busy = true;
    }
    if (busy) requestAnimationFrame(step); else { running = false; last = 0 }
  };
  const wake = () => { if (!running && !RM) { running = true; requestAnimationFrame(step) } };
  addEventListener('pointermove', e => {
    const r = word.getBoundingClientRect();
    const near = e.clientX > r.left - 40 && e.clientX < r.right + 40 && e.clientY > r.top - 50 && e.clientY < r.bottom + 30;
    if (near && !inside && !RM) { word.classList.remove('go'); void word.offsetWidth; word.classList.add('go') }
    inside = near; px = near ? e.clientX - r.left : null; wake();
  }, { passive: true });
  document.addEventListener('pointerleave', () => { inside = false; px = null; wake() });

  word.addEventListener('click', e => {
    if (RM) return;
    const L = letters.find(l => l.s.contains(e.target)) || letters[0];
    L.hop = -16; wake();
    const b = L.s.getBoundingClientRect();
    for (let i = 0; i < 12; i++) {
      const p = document.createElement('i'); p.className = 'petal ' + tones[(i + 2) % tones.length];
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
    { label: 'Befehle', kanji: '呪文', href: '/befehle', tone: 'c-orange', drop: 18 },
    { label: 'Rangliste', kanji: '番付', href: '/rangliste', tone: 'c-sky', drop: 46 },
    { label: 'Pokédex', kanji: '図鑑', href: '#', soon: 'Der Pokédex kommt bald :3', tone: 'c-mint', drop: 26 },
    { label: 'Zum Stream', kanji: '配信', href: 'https://www.twitch.tv/kazumihideko', tone: 'c-sakura', drop: 52 },
    { label: 'Panel', kanji: '管理', href: '/panel', panel: true, tone: 'c-violet', drop: 20 }];
  lanterns.forEach((l, i) => {
    const x = 10 + i * 20, t = (x + 2) / 104, ropeY = 34 + 172 * t * (1 - t);
    const a = document.createElement('a');
    a.className = 'lan ' + l.tone; a.href = l.href;
    if (l.soon) a.dataset.soon = l.soon;
    if (l.panel) a.dataset.panel = '';
    if (l.href.startsWith('http')) a.rel = 'noopener';
    a.setAttribute('aria-label', l.label);
    a.style.setProperty('--x', x + '%'); a.style.setProperty('--y', ropeY.toFixed(1) + 'px');
    a.style.setProperty('--s', (4 + i * .6) + 's'); a.style.setProperty('--d', `-${i * 1.3}s`);
    const g = 'lg' + i, ribs = Array.from({ length: 7 }, (_, k) => { const y = 34 + k * 13, w = 46 * Math.sin(Math.PI * (k + 1) / 8); return `<path class="rib" d="M${50 - w} ${y}Q50 ${y + 3} ${50 + w} ${y}"/>` }).join('');
    a.innerHTML = `<svg viewBox="0 -${l.drop} 100 ${160 + l.drop}" aria-hidden="true">
      <defs><radialGradient id="${g}" cx=".45" cy=".42" r=".62"><stop class="s0" offset="0"/><stop class="s1" offset=".33"/><stop class="s2" offset="1"/></radialGradient>
      <radialGradient id="${g}h"><stop class="h0" offset="0"/><stop class="h1" offset="1"/></radialGradient></defs>
      <ellipse class="halo" cx="50" cy="76" rx="74" ry="78" fill="url(#${g}h)"/>
      <line class="cord" x1="50" y1="-${l.drop}" x2="50" y2="16"/><circle class="knot" cx="50" cy="-${l.drop}" r="2.6"/>
      <rect class="cap" x="30" y="14" width="40" height="11" rx="2.5"/>
      <path class="paper" d="M30 24C4 40 2 104 30 124H70C98 104 96 40 70 24Z" fill="url(#${g})"/>
      <ellipse class="flame" cx="46" cy="64" rx="14" ry="22"/>
      ${ribs}
      <text class="kanji" x="50" y="74" text-anchor="middle" letter-spacing="2">${l.kanji}</text>
      <rect class="cap" x="30" y="122" width="40" height="10" rx="2.5"/>
      <path class="tassel" d="M46 132h8l2 18c-3 3-9 3-12 0z"/>
    </svg><span class="tag">${l.label}</span>`;
    a.setAttribute('data-in', '');
    rope.append(a);
  });
  if (window.HK && window.HK.watch) window.HK.watch();
}
})();
