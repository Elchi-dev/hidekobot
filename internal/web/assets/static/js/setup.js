/* The setup wizard: steps slide in, the state comes from the server and is checked every few seconds. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const wiz = document.getElementById('wiz');
if (!wiz) return;
const slides = [...wiz.querySelectorAll('.slide')], dots = [...wiz.querySelectorAll('.steps li')];
const tones = ['c-sakura', 'c-orange', 'c-lemon', 'c-mint', 'c-sky', 'c-violet'];
let step = 0, has = { channel: wiz.dataset.channel === 'true', mod: wiz.dataset.mod === 'true', bot: wiz.dataset.bot === 'true' };
const paint = () => { wiz.classList.toggle('has-channel', has.channel); wiz.classList.toggle('has-mod', has.mod) };

const confetti = (n = 60) => {
  if (RM) return;
  for (let i = 0; i < n; i++) {
    const c = document.createElement('i'); c.className = 'confetti ' + tones[i % tones.length];
    const x = innerWidth / 2 + (Math.random() - .5) * 160, y = innerHeight * .38;
    c.style.left = x + 'px'; c.style.top = y + 'px'; document.body.append(c);
    const a = -Math.PI / 2 + (Math.random() - .5) * 2.2, v = 260 + Math.random() * 380, dx = Math.cos(a) * v, dy = Math.sin(a) * v;
    c.animate([{ transform: 'translate(0,0) rotate(0)', opacity: 1 }, { transform: `translate(${dx * .6}px, ${dy * .6}px) rotate(${Math.random() * 360}deg)`, opacity: 1, offset: .35 },
      { transform: `translate(${dx}px, ${dy + 520}px) rotate(${Math.random() * 900}deg)`, opacity: 0 }], { duration: 1800 + Math.random() * 900, easing: 'cubic-bezier(.2,.7,.4,1)' }).onfinish = () => c.remove();
  }
};

let adv = 0;
const later = (n, ms) => { clearTimeout(adv); adv = setTimeout(() => { if (step === n - 1) go(n) }, ms) };
const go = n => {
  if (n === step) return;
  step = n; wiz.dataset.step = n;
  slides.forEach(s => { const k = +s.dataset.s; s.classList.toggle('now', k === n); s.classList.toggle('past', k < n) });
  dots.forEach(d => { const k = +d.dataset.s; d.classList.toggle('is-now', k === n); d.classList.toggle('is-done', k < n) });
  try { sessionStorage.setItem('hk-wiz', n) } catch (_) {}
  if (n === 3) chat.start(); else chat.stop();
  // already a mod when this step opens (made a mod before, or back after a reload): go on by itself
  if (n === 3 && has.mod) later(4, RM ? 0 : 1400);
  if (n === 4) setTimeout(() => confetti(), RM ? 0 : 350);
  const h = slides[n - 1].querySelector('h1'); if (h) { h.tabIndex = -1; h.focus({ preventScroll: true }) }
};
wiz.querySelectorAll('[data-go]').forEach(b => b.addEventListener('click', () => go(+b.dataset.go)));
wiz.querySelector('.slide[data-s="2"] a.when-off').addEventListener('click', () => { try { sessionStorage.setItem('hk-wiz-linking', '1') } catch (_) {} });

/* step 3: someone types /mod HidekoBot into a Twitch chat, again and again until it really happened */
const chat = (() => {
  const log = document.getElementById('twlog'), typing = document.getElementById('twtype');
  const badge = document.getElementById('tpl-botbadge'), mod = document.getElementById('tpl-modbadge');
  let run = 0;
  const line = (cls, parts) => { const p = document.createElement('p'); if (cls) p.className = cls; p.append(...parts); log.append(p); while (log.children.length > 6) log.firstElementChild.remove() };
  const name = (cls, text) => { const b = document.createElement('b'); b.className = cls; b.textContent = text; return b };
  const wait = ms => new Promise(r => setTimeout(r, RM ? 0 : ms));
  const loop = async my => {
    while (my === run) {
      log.replaceChildren(); typing.textContent = '';
      line('', [name('kazu', wiz.querySelector('.node.you small').textContent), ': hallo chat :3']);
      await wait(900);
      const cmd = '/mod HidekoBot';
      for (let i = 1; i <= cmd.length && my === run; i++) { typing.textContent = cmd.slice(0, i); await wait(70 + Math.random() * 60) }
      await wait(450); if (my !== run) return;
      typing.textContent = '';
      line('sys', ['Du hast HidekoBot zum Moderator dieses Kanals gemacht.']);
      await wait(900); if (my !== run) return;
      line('', [mod.content.cloneNode(true), badge.content.cloneNode(true), name('bot', 'HidekoBot'), ': Danke! Ich bin startklar :3']);
      await wait(3200);
    }
  };
  return { start: () => { run++; loop(run) }, stop: () => { run++ } };
})();

/* the real state, checked every three seconds */
let polling = 0;
const poll = async () => {
  try {
    const r = await fetch('/panel/einrichtung/status', { credentials: 'same-origin' });
    if (r.ok) {
      const s = await r.json(), wasMod = has.mod;
      has = s; paint();
      if (s.mod && step === 3 && !wasMod) { confetti(30); later(4, RM ? 0 : 1600) }
    }
  } catch (_) {}
  polling = setTimeout(poll, 3000);
};

/* where to start: back from Twitch, show the link closing, then go on */
paint();
let start = 1, linking = false;
try { start = +(sessionStorage.getItem('hk-wiz') || 1); linking = sessionStorage.getItem('hk-wiz-linking') === '1'; sessionStorage.removeItem('hk-wiz-linking') } catch (_) {}
if (has.channel && start < 2) start = 2;
if (linking && has.channel) { wiz.classList.remove('has-channel'); go(2); setTimeout(() => { paint(); setTimeout(() => go(has.mod ? 4 : 3), RM ? 0 : 1500) }, RM ? 0 : 500) }
else go(Math.min(start, has.channel ? 4 : 2));
poll();
document.addEventListener('visibilitychange', () => { if (!document.hidden) { clearTimeout(polling); poll() } });
})();
