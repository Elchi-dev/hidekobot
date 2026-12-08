/* Panel: live updates over server-sent events, and the command list with its editor. Nothing here needs a reload. */
(() => {
const $ = (s, el = document) => el.querySelector(s), $$ = (s, el = document) => [...el.querySelectorAll(s)];
const app = $('.app');
if (!app) return;
const csrf = app.dataset.csrf;
const say = msg => window.HK && window.HK.say && window.HK.say(msg);
const api = async (url, body) => {
  const r = await fetch(url, body === undefined ? { credentials: 'same-origin' } : { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF': csrf }, body: JSON.stringify(body) });
  let data = {}; try { data = await r.json() } catch (_) {}
  if (r.status === 401) { location.href = '/panel'; throw new Error('signed out') }
  if (!r.ok) throw new Error(data.problem || 'Das hat nicht geklappt.');
  return data;
};

/* ---------- live: the server says when something changed, the page fetches what it shows ---------- */
const refreshRegions = async () => {
  const live = $$('[data-live]');
  if (!live.length) return;
  const html = await (await fetch(location.href, { credentials: 'same-origin' })).text();
  const doc = new DOMParser().parseFromString(html, 'text/html');
  live.forEach(el => {
    const next = doc.querySelector(`[data-live="${el.dataset.live}"]`);
    if (!next || el.contains(document.activeElement)) return;
    if (next.innerHTML !== el.innerHTML) el.replaceWith(document.adoptNode(next));
  });
};
let onChange = refreshRegions;
const connect = () => {
  const es = new EventSource('/panel/events');
  let t = 0;
  es.addEventListener('change', () => { clearTimeout(t); t = setTimeout(() => onChange().catch(() => {}), 120) });
  es.addEventListener('gone', () => { es.close(); location.href = '/panel' });
};
if ('EventSource' in window) connect();

/* ---------- commands ---------- */
const root = $('#cmdapp');
if (!root) return;
const currency = root.dataset.currency || 'Tokens';
const KINDS = [['info', 'Infos'], ['fun', 'Spaß'], ['tokens', currency], ['mods', 'Mods']];
const LEVEL = { sub: 'Subs', vip: 'VIPs', mod: 'Mods' };
let cmds = []; try { cmds = JSON.parse($('#cmd-data').textContent) || [] } catch (_) {}
const table = $('#cmd-table'), q = $('#cmd-q'), kinds = $('#cmd-kinds');
let filter = 'all', current = null, creating = false, dirty = false;

const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e };
const matches = c => {
  if (filter === 'own' && c.builtin) return false;
  if (filter === 'off' && c.enabled) return false;
  if (!['all', 'own', 'off'].includes(filter) && c.kind !== filter) return false;
  const s = q.value.trim().toLowerCase().replace(/^!/, '');
  return !s || [c.name, c.summary, c.response, c.group].some(v => (v || '').toLowerCase().includes(s));
};
const counts = () => {
  const n = { all: cmds.length, own: cmds.filter(c => !c.builtin).length, off: cmds.filter(c => !c.enabled).length };
  KINDS.forEach(([k]) => { n[k] = cmds.filter(c => c.kind === k).length });
  $$('.tab', kinds).forEach(t => { $('span', t).textContent = n[t.dataset.k] ?? '' });
};

const row = c => {
  const r = el('div', 'crow' + (c.enabled ? '' : ' off')); r.dataset.name = c.name; r.setAttribute('role', 'listitem');
  if (current === c.name) r.setAttribute('aria-current', 'true');
  const sw = el('button', 'switch'); sw.type = 'button'; sw.setAttribute('role', 'switch'); sw.setAttribute('aria-checked', c.enabled); sw.setAttribute('aria-label', `!${c.name} ${c.enabled ? 'ausschalten' : 'einschalten'}`);
  sw.addEventListener('click', () => toggle(c, sw));
  const main = el('button', 'crow-main'); main.type = 'button';
  main.append(el('b', '', '!' + c.name), el('span', 'crow-text', c.response));
  const meta = el('span', 'crow-meta');
  if (LEVEL[c.level]) meta.append(el('em', 'badge', LEVEL[c.level]));
  if (!c.builtin) meta.append(el('em', 'badge fill c-violet', 'Eigener'));
  meta.append(el('i', '', c.cooldown + ' s'));
  main.append(meta);
  main.addEventListener('click', () => open(c.name));
  r.append(sw, main);
  return r;
};
const render = () => {
  counts();
  const keepScroll = table.scrollTop;
  const frag = document.createDocumentFragment();
  let shown = 0;
  KINDS.forEach(([k, label]) => {
    const list = cmds.filter(c => c.kind === k && matches(c));
    if (!list.length) return;
    shown += list.length;
    const sec = el('section', 'cgroup k-' + k);
    sec.append(el('h2', '', label));
    let grp = null;
    list.forEach(c => {
      if ((c.group || '') !== grp) { grp = c.group || ''; if (grp) sec.append(el('h3', '', grp)) }
      sec.append(row(c));
    });
    frag.append(sec);
  });
  if (!shown) frag.append(el('p', 'cempty', q.value ? 'Kein Befehl passt zur Suche.' : 'Hier ist noch nichts.'));
  table.replaceChildren(frag); table.scrollTop = keepScroll;
  const groups = [...new Set(cmds.map(c => c.group).filter(Boolean))].sort();
  $('#cmd-groups').replaceChildren(...groups.map(g => { const o = el('option'); o.value = g; return o }));
};

const toggle = async (c, sw) => {
  const on = !c.enabled; c.enabled = on; sw.setAttribute('aria-checked', on); sw.closest('.crow').classList.toggle('off', !on);
  try { await api(`/panel/api/befehle/${encodeURIComponent(c.name)}/schalten`, { enabled: on }); counts(); if (current === c.name) $('#ed-on').setAttribute('aria-checked', on) }
  catch (e) { c.enabled = !on; render(); say(e.message) }
};

/* editor */
const edit = $('#cmd-edit'), form = $('#cmd-form'), F = form.elements;
const onBtn = $('#ed-on'), problem = $('#ed-problem');
const sample = { user: 'mirai_moon', target: 'anga', tokens: '3.975', currency, rank: '3' };
const preview = () => {
  $('#pv-cmd').textContent = '!' + ((F.name.value || '').trim().replace(/^!/, '').toLowerCase() || 'befehl');
  $('#pv-out').textContent = (F.response.value.trim() || '...').replace(/\{(\w+)\}/g, (m, k) => sample[k] ?? m);
};
const fill = c => {
  F.name.value = c.name || ''; F.kind.value = c.kind || 'info'; F.group.value = c.group || ''; F.level.value = c.level || 'everyone';
  F.summary.value = c.summary || ''; F.response.value = c.response || ''; F.cooldown.value = c.cooldown ?? 10;
  onBtn.setAttribute('aria-checked', c.enabled !== false);
  F.name.disabled = !creating; F.kind.disabled = !!c.builtin;
  $('#ed-delete').hidden = creating || !!c.builtin; $('#ed-builtin').hidden = !c.builtin;
  $('#ed-title').textContent = creating ? 'Neuer Befehl' : '!' + c.name;
  $('#ed-save').textContent = creating ? 'Anlegen' : 'Speichern';
  problem.hidden = true; dirty = false; preview();
};
const open = name => {
  creating = !name; current = name || null;
  fill(name ? cmds.find(c => c.name === name) || {} : { kind: filter in { info: 1, fun: 1, tokens: 1, mods: 1 } ? filter : 'info', level: 'everyone', cooldown: 10, enabled: true });
  edit.hidden = false; root.classList.add('editing');
  $$('.crow', table).forEach(r => r.toggleAttribute('aria-current', r.dataset.name === current));
  (creating ? F.name : F.response).focus({ preventScroll: true });
};
const close = () => { edit.hidden = true; root.classList.remove('editing'); current = null; creating = false; $$('.crow[aria-current]', table).forEach(r => r.removeAttribute('aria-current')) };
$('#ed-close').addEventListener('click', close);
$('#cmd-new').addEventListener('click', () => open(null));
form.addEventListener('input', () => { dirty = true; preview() });
onBtn.addEventListener('click', () => { onBtn.setAttribute('aria-checked', onBtn.getAttribute('aria-checked') !== 'true'); dirty = true });
$$('[data-var]', form).forEach(b => b.addEventListener('click', () => {
  const r = F.response, s = r.selectionStart ?? r.value.length, e = r.selectionEnd ?? s;
  r.setRangeText(b.dataset.var, s, e, 'end'); r.focus(); dirty = true; preview();
}));
form.addEventListener('submit', async e => {
  e.preventDefault();
  const body = { name: F.name.value, kind: F.kind.value, group: F.group.value, level: F.level.value, summary: F.summary.value, response: F.response.value, cooldown: +F.cooldown.value || 0, enabled: onBtn.getAttribute('aria-checked') === 'true' };
  const save = $('#ed-save'); save.disabled = true;
  try {
    const { command } = await api(creating ? '/panel/api/befehle' : `/panel/api/befehle/${encodeURIComponent(current)}`, body);
    const i = cmds.findIndex(c => c.name === command.name); if (i >= 0) cmds[i] = command; else cmds.push(command);
    say(creating ? `!${command.name} ist angelegt` : 'Gespeichert');
    creating = false; current = command.name; render(); fill(command);
  } catch (err) { problem.textContent = err.message; problem.hidden = false }
  save.disabled = false;
});
/* delete asks once more, on the button itself */
let armed = 0;
$('#ed-delete').addEventListener('click', async ev => {
  const b = ev.currentTarget;
  if (!armed) { const t = b.textContent; b.textContent = 'Wirklich löschen?'; armed = setTimeout(() => { armed = 0; b.textContent = t }, 3000); return }
  clearTimeout(armed); armed = 0; b.textContent = 'Löschen';
  try { const name = current; await api(`/panel/api/befehle/${encodeURIComponent(name)}/loeschen`, {}); cmds = cmds.filter(c => c.name !== name); close(); render(); say(`!${name} ist gelöscht`) }
  catch (err) { say(err.message) }
});

/* filters, search, keys */
$$('.tab', kinds).forEach(t => t.addEventListener('click', () => { filter = t.dataset.k; $$('.tab', kinds).forEach(x => x.setAttribute('aria-pressed', x === t)); render() }));
q.addEventListener('input', render);
addEventListener('keydown', e => {
  if (e.key === '/' && document.activeElement === document.body) { e.preventDefault(); q.focus() }
  if (e.key === 'Escape' && !edit.hidden) close();
});

/* live: someone else changed something */
onChange = async () => {
  const { commands } = await api('/panel/api/befehle');
  cmds = commands; render();
  if (current) { const c = cmds.find(x => x.name === current); if (!c) close(); else if (!dirty) fill(c) }
};
render();
const pick = new URLSearchParams(location.search).get('b');
if (pick === 'neu') open(null); else if (pick && cmds.some(c => c.name === pick)) open(pick);
})();
