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
  if ($('[data-live="chat"]')) es.addEventListener('chat', () => { clearTimeout(t); t = setTimeout(() => refreshRegions().catch(() => {}), 120) });
  es.addEventListener('gone', () => { es.close(); location.href = '/panel' });
};
if ('EventSource' in window) connect();

/* ---------- the sidebar: Befehle folds open to its categories ---------- */
$$('[data-navgroup]').forEach(g => {
  const b = $('.nav-fold', g);
  b.addEventListener('click', () => { const open = !g.classList.contains('open'); g.classList.toggle('open', open); b.setAttribute('aria-expanded', open) });
});

/* ---------- chat colours: dots in the colour someone has in Twitch chat ---------- */
$$('[data-color]').forEach(el => el.style.setProperty('--chat', el.dataset.color));

/* ---------- economy: every value, an estimate, a save bar ---------- */
const econ = $('#econ');
if (econ) {
  const ro = econ.hasAttribute('data-readonly');
  const bar = $('#savebar');
  const num = n => Number(econ.elements[n] && econ.elements[n].value) || 0;
  const fmt = n => Math.round(n).toLocaleString('de-DE');
  const estimate = () => {
    const watch = num('econ_watch') * 12, active = (num('econ_watch') + num('econ_active')) * 12;
    $('[data-est=watch]').textContent = fmt(watch);
    $('[data-est=active]').textContent = fmt(active);
    $('[data-est=evening]').textContent = fmt(active * 3 + num('econ_hello') + Math.min(num('econ_streak_step'), num('econ_streak_max')));
  };
  const snapshot = () => JSON.stringify(collect());
  const collect = () => {
    const out = {};
    for (const el of econ.elements) {
      if (!el.name || el.name === 'se_channel') continue;
      out[el.name] = el.type === 'number' ? Number(el.value) : el.value;
    }
    $$('[data-switch]', econ).forEach(b => { out[b.dataset.switch] = b.getAttribute('aria-checked') === 'true' });
    return out;
  };
  let saved = snapshot();
  const dirty = () => { const d = snapshot() !== saved; bar.hidden = ro || !d; estimate() };
  const syncText = () => $$('.et', econ).forEach(et => { const sw = $(`[data-switch="${et.dataset.group}"]`, econ); et.classList.toggle('off', !!sw && sw.getAttribute('aria-checked') !== 'true') });
  econ.addEventListener('input', dirty);
  $$('[data-switch]', econ).forEach(b => b.addEventListener('click', () => {
    if (ro) return;
    const on = b.getAttribute('aria-checked') !== 'true';
    // the two Hype Train texts share one switch
    $$(`[data-switch="${b.dataset.switch}"]`, econ).forEach(x => x.setAttribute('aria-checked', on));
    syncText(); dirty();
  }));
  $('#econ-reset').addEventListener('click', () => location.reload());
  econ.addEventListener('submit', async e => {
    e.preventDefault();
    const bad = [...econ.elements].find(el => el.willValidate && !el.checkValidity());
    if (bad) { bad.focus(); say('Bitte eine Zahl im erlaubten Bereich.'); return }
    const btn = $('[type=submit]', bar); btn.disabled = true;
    try { await api('/panel/api/economy', collect()); saved = snapshot(); dirty(); say('Gespeichert') }
    catch (err) { say(err.message) }
    finally { btn.disabled = false }
  });
  window.addEventListener('beforeunload', e => { if (!bar.hidden) e.preventDefault() });
  const imp = $('#se-import');
  imp && imp.addEventListener('click', async () => {
    const res = $('#imp-res'); imp.disabled = true; res.classList.add('busy');
    imp.textContent = 'Läuft, kann eine Minute dauern';
    try {
      const r = await api('/panel/api/economy/import', { channel: econ.elements.se_channel.value });
      say(`${r.imported.toLocaleString('de-DE')} Zuschauer übernommen`);
      await refreshRegions();
    } catch (err) { say(err.message) }
    finally { imp.disabled = false; imp.textContent = 'Übernehmen'; $('#imp-res').classList.remove('busy') }
  });
  syncText(); estimate();
}

/* ---------- users: search and sort without reloading ---------- */
const urows = $('#urows');
if (urows) {
  const tpl = $('#tpl-urow'), more = $('#u-more'), q = $('#u-q'), total = $('#u-total');
  let sort = new URLSearchParams(location.search).get('sort') || '', shown = $$('.urow', urows).length, t = 0, seq = 0;
  const chip = u => {
    const role = u.role || (u.twitchAs !== 'everyone' ? u.twitchAs : '');
    if (!role) return null;
    const names = { broadcaster: 'Broadcaster', mod: 'Mod', vip: 'VIP', sub: 'Sub', everyone: 'Zuschauer', ignore: 'Ignoriert' };
    const tones = { ignore: 'c-coral', mod: 'c-mint', vip: 'c-sakura', sub: 'c-violet', everyone: 'c-sky' };
    const b = document.createElement('span');
    b.className = u.role ? 'badge fill ' + tones[u.role] : 'badge';
    if (u.role) b.title = 'Im Panel festgelegt';
    b.textContent = names[role];
    return b;
  };
  const rowFor = u => {
    const a = tpl.content.firstElementChild.cloneNode(true);
    a.href = '/panel/nutzer/' + u.id;
    const av = $('.av', a);
    if (u.avatar) { const i = document.createElement('img'); i.src = u.avatar; i.alt = ''; i.width = i.height = 36; i.loading = 'lazy'; av.append(i) } else av.textContent = (u.name[0] || '?').toUpperCase();
    const b = $('.u-who b', a);
    if (u.color) { const d = document.createElement('i'); d.className = 'u-dot'; d.style.setProperty('--chat', u.color); b.append(d) }
    b.append(u.name);
    $('.u-who small', a).textContent = '@' + u.login;
    const c = chip(u); if (c) $('.u-role', a).append(c);
    const nums = $$('.u-num', a); nums[0].textContent = u.tokens.toLocaleString('de-DE'); nums[1].textContent = u.watch;
    $('.u-seen', a).textContent = u.seen;
    return a;
  };
  const load = async (append = false) => {
    const my = ++seq;
    const p = new URLSearchParams({ q: q.value, sort, ab: append ? shown : 0 });
    const r = await api('/panel/api/nutzer?' + p);
    if (my !== seq) return;
    const rows = r.users.map(rowFor);
    if (append) urows.append(...rows); else urows.replaceChildren(...rows);
    if (!append && !rows.length) { const e = document.createElement('p'); e.className = 'u-empty'; e.textContent = q.value ? 'Niemand mit diesem Namen.' : 'Noch niemand.'; urows.append(e) }
    shown = (append ? shown : 0) + rows.length;
    more.hidden = shown >= r.total;
    total.textContent = r.total.toLocaleString('de-DE');
    history.replaceState(null, '', '?' + new URLSearchParams(Object.entries({ q: q.value, sort }).filter(([, v]) => v)));
  };
  q.addEventListener('input', () => { clearTimeout(t); t = setTimeout(() => load().catch(e => say(e.message)), 180) });
  $$('[data-sort]').forEach(b => b.addEventListener('click', () => {
    sort = b.dataset.sort;
    $$('[data-sort]').forEach(x => x.setAttribute('aria-pressed', x === b));
    load().catch(e => say(e.message));
  }));
  more.addEventListener('click', () => load(true).catch(e => say(e.message)));
}

/* ---------- one user: role, Tokens, profile, badges ---------- */
const ud = $('#ud');
if (ud && !ud.hasAttribute('data-readonly')) {
  const base = '/panel/api/nutzer/' + ud.dataset.id;
  $$('[data-role]').forEach(b => b.addEventListener('click', async () => {
    const before = $('[data-role][aria-checked=true]');
    $$('[data-role]').forEach(x => x.setAttribute('aria-checked', x === b));
    try { await api(base, { role: b.dataset.role }); say('Gespeichert: ' + $('b', b).textContent) }
    catch (err) { $$('[data-role]').forEach(x => x.setAttribute('aria-checked', x === before)); say(err.message) }
  }));
  $$('[data-flag]').forEach(b => b.addEventListener('click', async () => {
    const on = b.getAttribute('aria-checked') !== 'true';
    b.setAttribute('aria-checked', on);
    try { await api(base, { [b.dataset.flag]: b.hasAttribute('data-invert') ? !on : on }); say('Gespeichert') }
    catch (err) { b.setAttribute('aria-checked', !on); say(err.message) }
  }));
  $$('[data-badge]').forEach(b => b.addEventListener('click', async () => {
    const on = b.getAttribute('aria-pressed') !== 'true';
    b.setAttribute('aria-pressed', on);
    try { await api(base + '/abzeichen', { badge: b.dataset.badge, on }) }
    catch (err) { b.setAttribute('aria-pressed', !on); say(err.message) }
  }));
  const form = $('#tok-form');
  if (form) {
    let mode = 'add';
    $$('[data-mode]', form).forEach(b => b.addEventListener('click', () => {
      mode = b.dataset.mode;
      $$('[data-mode]', form).forEach(x => x.setAttribute('aria-checked', x === b));
      form.elements.amount.placeholder = mode === 'set' ? 'Neuer Kontostand' : 'Anzahl';
    }));
    form.addEventListener('submit', async e => {
      e.preventDefault();
      const amount = Number(form.elements.amount.value);
      if (!form.elements.amount.value || !Number.isInteger(amount) || amount < 0) { form.elements.amount.focus(); say('Bitte eine ganze Zahl.'); return }
      try {
        const r = await api(base + '/tokens', { mode, amount, reason: form.elements.reason.value });
        $('#ud-bal').textContent = r.tokens.toLocaleString('de-DE');
        form.reset(); say('Gebucht');
        await refreshRegions();
      } catch (err) { say(err.message) }
    });
  }
}

/* ---------- commands: a table with tabs, sorting, quick switches, bulk actions and the editor inside the row ---------- */
const root = $('#cmdapp');
if (!root) return;
const currency = root.dataset.currency || 'Tokens';
const KIND = { info: 'Infos', fun: 'Spaß', tokens: currency, mods: 'Mods' };
const KORDER = { info: 0, fun: 1, tokens: 2, mods: 3 };
const LEVEL = { everyone: 'Alle', sub: 'Subs', vip: 'VIPs', mod: 'Mods' };
const LORDER = { everyone: 0, sub: 1, vip: 2, mod: 3 };
let cmds = []; try { cmds = JSON.parse($('#cmd-data').textContent) || [] } catch (_) {}
const rows = $('#cmd-rows'), q = $('#cmd-q'), allBox = $('#cmd-all');
let kind = new URLSearchParams(location.search).get('k') || '';
if (!(kind in KIND)) kind = '';
const tplEditor = $('#tpl-editor'), tplTrash = $('#tpl-trash'), tplChev = $('#tpl-chev');
let tab = 'own', sortKey = 'name', sortDir = 1, openName = null, creating = false, editor = null, dirty = false;
const picked = new Set();

const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e };
const iconBtn = (tpl, label, cls) => { const b = el('button', 'btn small icon ghost ' + cls); b.type = 'button'; b.setAttribute('aria-label', label); b.title = label; b.append(tpl.content.cloneNode(true)); return b };
const visible = () => {
  const s = q.value.trim().toLowerCase().replace(/^!/, ''), k = kind;
  const list = cmds.filter(c => (tab === 'own' ? !c.builtin : c.builtin) && (!k || c.kind === k) &&
    (!s || [c.name, c.summary, c.response, c.group, ...(c.aliases || [])].some(v => (v || '').toLowerCase().includes(s))));
  const key = { cooldown: c => c.cooldown, level: c => LORDER[c.level] }[sortKey];
  return list.sort((a, b) => {
    let d = sortKey === 'kind' ? (KORDER[a.kind] - KORDER[b.kind]) || (a.group || '').localeCompare(b.group || '') : sortKey === 'name' ? a.name.localeCompare(b.name) : key(a) - key(b);
    return (d || a.name.localeCompare(b.name)) * sortDir;
  });
};
const counts = () => {
  $$('[data-count]').forEach(n => { const k = n.dataset.count; n.textContent = cmds.filter(c => !k || c.kind === k).length });
  $('[data-tab=own] span', root).textContent = cmds.filter(c => !c.builtin).length;
  $('[data-tab=builtin] span', root).textContent = cmds.filter(c => c.builtin).length;
};

const row = c => {
  const r = el('div', 'crow k-' + c.kind + (c.enabled ? '' : ' off') + (openName === c.name ? ' open' : '')); r.setAttribute('role', 'row'); r.dataset.name = c.name;
  const sel = el('span', 'c-sel'); const box = el('input', 'check'); box.type = 'checkbox'; box.checked = picked.has(c.name); box.setAttribute('aria-label', '!' + c.name + ' auswählen');
  box.addEventListener('change', () => { box.checked ? picked.add(c.name) : picked.delete(c.name); bulkBar() }); sel.append(box);
  const on = el('span', 'c-on'); const sw = el('button', 'switch'); sw.type = 'button'; sw.setAttribute('role', 'switch'); sw.setAttribute('aria-checked', c.enabled); sw.setAttribute('aria-label', `!${c.name} ${c.enabled ? 'ausschalten' : 'einschalten'}`);
  sw.addEventListener('click', () => toggle(c)); on.append(sw);
  const name = el('span', 'c-name'); name.append(el('b', '', '!' + c.name)); if (c.aliases && c.aliases.length) name.append(el('small', '', 'auch ' + c.aliases.map(a => '!' + a).join(', ')));
  const resp = el('span', 'c-resp', c.response);
  const kind = el('span', 'c-kind', KIND[c.kind]); if (c.group) kind.append(el('i', '', '· ' + c.group));
  const cd = el('span', 'c-cd', `${c.cooldown} s · ${c.userCooldown} s`); cd.title = `Für alle ${c.cooldown} s, pro Person ${c.userCooldown} s`;
  const lv = el('span', 'c-level', LEVEL[c.level]);
  const act = el('span', 'c-act');
  if (!c.builtin) { const del = iconBtn(tplTrash, '!' + c.name + ' löschen', 'c-coral'); del.addEventListener('click', e => { e.stopPropagation(); confirmDelete(del, [c.name]) }); act.append(del) }
  const ob = iconBtn(tplChev, '!' + c.name + ' bearbeiten', 'c-sky open-btn'); ob.addEventListener('click', e => { e.stopPropagation(); openName === c.name ? close() : open(c.name) }); act.append(ob);
  r.append(sel, on, name, resp, kind, cd, lv, act);
  r.addEventListener('click', e => { if (e.target.closest('button, input')) return; openName === c.name ? close() : open(c.name) });
  return r;
};

const render = () => {
  counts();
  const list = visible(), frag = document.createDocumentFragment();
  if (creating) frag.append(editor);
  list.forEach(c => { frag.append(row(c)); if (!creating && openName === c.name && editor) frag.append(editor) });
  if (!list.length && !creating) {
    const p = el('div', 'cempty', q.value || kind ? 'Kein Befehl passt dazu.' : tab === 'own' ? 'Noch keine eigenen Befehle.' : 'Keine eingebauten Befehle.');
    if (tab === 'own' && !q.value && !kind) { const b = el('button', 'btn primary c-sky', 'Ersten Befehl anlegen'); b.type = 'button'; b.addEventListener('click', () => open(null)); p.append(el('br'), b) }
    frag.append(p);
  }
  rows.replaceChildren(frag);
  allBox.checked = list.length > 0 && list.every(c => picked.has(c.name));
  $('#cmd-groups').replaceChildren(...[...new Set(cmds.map(c => c.group).filter(Boolean))].sort().map(g => { const o = el('option'); o.value = g; return o }));
  bulkBar();
};

/* quick switch, optimistic */
const toggle = async c => {
  const on = !c.enabled; c.enabled = on; render();
  try { await api(`/panel/api/befehle/${encodeURIComponent(c.name)}/schalten`, { enabled: on }) }
  catch (e) { c.enabled = !on; render(); say(e.message) }
};

/* delete asks once more, on the button itself */
const confirmDelete = (btn, names) => {
  if (!btn._armed) {
    btn._armed = true; btn.classList.add('is-hot'); const label = btn.getAttribute('aria-label'); btn.title = 'Nochmal klicken zum Löschen';
    if (!btn.classList.contains('icon')) { btn._text = btn.textContent; btn.textContent = 'Wirklich löschen?' }
    btn._t = setTimeout(() => { btn._armed = false; btn.classList.remove('is-hot'); btn.title = label; if (btn._text) btn.textContent = btn._text }, 3000);
    return;
  }
  clearTimeout(btn._t); btn._armed = false;
  bulk('delete', names);
};

/* bulk */
const bulkBar = () => {
  const n = [...picked].filter(x => cmds.some(c => c.name === x)).length;
  $('#cmd-bulk').hidden = n === 0;
  $('#bulk-n').textContent = n === 1 ? '1 ausgewählt' : n + ' ausgewählt';
  $('#bulk-del').hidden = tab === 'builtin';
};
const bulk = async (action, names) => {
  try {
    await api('/panel/api/befehle-sammel', { action, names });
    if (action === 'delete') { cmds = cmds.filter(c => !names.includes(c.name)); names.forEach(n => picked.delete(n)); if (names.includes(openName)) close(); say(names.length === 1 ? `!${names[0]} ist gelöscht` : `${names.length} Befehle gelöscht`) }
    else { cmds.forEach(c => { if (names.includes(c.name) && !(c.builtin && action === 'delete')) c.enabled = action === 'on' }); say(action === 'on' ? 'Angeschaltet' : 'Ausgeschaltet') }
    render();
  } catch (e) { say(e.message) }
};
$$('[data-bulk]', root).forEach(b => b.addEventListener('click', () => {
  const names = [...picked].filter(x => cmds.some(c => c.name === x));
  if (b.dataset.bulk === 'delete') confirmDelete(b, names); else bulk(b.dataset.bulk, names);
}));
$('#bulk-clear').addEventListener('click', () => { picked.clear(); render() });
allBox.addEventListener('change', () => { visible().forEach(c => allBox.checked ? picked.add(c.name) : picked.delete(c.name)); render() });

/* the editor inside the row */
const sample = { user: 'mirai_moon', target: 'anga', tokens: '3.975', currency, rank: '3', uptime: '2 Stunden 14 Minuten', game: 'Minecraft', followage: '1 Jahr 3 Monate', login: 'anga', clip: 'https://clips.twitch.tv/SchuechternerFuchs' };
const makeEditor = c => {
  const f = tplEditor.content.firstElementChild.cloneNode(true), F = f.elements;
  let aliases = [...(c.aliases || [])], reply = c.reply || 'say', flags = { enabled: c.enabled !== false, public: !c.hidden };
  const tagList = $('.tag-list', f), count = $('.count', f);
  const paint = () => {
    tagList.replaceChildren(...aliases.map(a => { const t = el('button', 'chip', '!' + a); t.type = 'button'; t.title = 'Alias entfernen'; t.addEventListener('click', () => { aliases = aliases.filter(x => x !== a); dirty = true; paint() }); return t }));
    $$('[data-reply]', f).forEach(b => b.setAttribute('aria-checked', b.dataset.reply === reply));
    $$('[data-flag]', f).forEach(b => b.setAttribute('aria-checked', flags[b.dataset.flag]));
    const n = (F.name.value || '').trim().replace(/^!/, '').toLowerCase() || 'befehl';
    const text = (F.response.value.trim() || '...').replace(/\{(\w+)\}/g, (m, k) => sample[k] ?? m);
    $('[data-pv-cmd]', f).textContent = '!' + n; $('[data-pv-cmd2]', f).textContent = '!' + n;
    $('[data-pv-replyline]', f).hidden = reply !== 'reply';
    $('[data-pv-out]', f).textContent = (reply === 'mention' ? '@mirai_moon ' : '') + text;
    const al = $('[data-pv-aliases]', f); al.replaceChildren(...(aliases.length ? aliases.map(a => el('b', '', '!' + a)) : [el('span', '', 'Keine Aliase')]));
    const len = F.response.value.length; count.textContent = len + '/450'; count.classList.toggle('near', len > 400);
  };
  F.name.value = c.name || ''; F.response.value = c.response || ''; F.kind.value = c.kind || 'info'; F.group.value = c.group || '';
  F.level.value = c.level || 'everyone'; F.cooldown.value = c.cooldown ?? 5; F.userCooldown.value = c.userCooldown ?? 15; F.summary.value = c.summary || '';
  F.name.disabled = !creating; F.kind.disabled = !!c.builtin;
  $('[data-delete]', f).hidden = creating || !!c.builtin; $('[data-builtin]', f).hidden = !c.builtin;
  $('[data-save]', f).textContent = creating ? 'Anlegen' : 'Speichern';
  f.addEventListener('input', e => { if (e.target !== F.alias) { dirty = true; paint() } });
  F.alias.addEventListener('keydown', e => {
    if ((e.key === 'Enter' || e.key === ',' || e.key === ' ') && F.alias.value.trim()) { e.preventDefault(); const a = F.alias.value.trim().replace(/^!/, '').toLowerCase(); if (!aliases.includes(a)) aliases.push(a); F.alias.value = ''; dirty = true; paint() }
    else if (e.key === 'Enter') e.preventDefault();
    else if (e.key === 'Backspace' && !F.alias.value && aliases.length) { aliases.pop(); dirty = true; paint() }
  });
  $$('[data-reply]', f).forEach(b => b.addEventListener('click', () => { reply = b.dataset.reply; dirty = true; paint() }));
  $$('[data-flag]', f).forEach(b => b.addEventListener('click', () => { flags[b.dataset.flag] = !flags[b.dataset.flag]; dirty = true; paint() }));
  $('[data-cancel]', f).addEventListener('click', close);
  $('[data-delete]', f).addEventListener('click', e => confirmDelete(e.currentTarget, [openName]));
  f.addEventListener('submit', async e => {
    e.preventDefault();
    if (F.alias.value.trim()) { aliases.push(F.alias.value.trim().replace(/^!/, '').toLowerCase()); F.alias.value = '' }
    const body = { name: F.name.value.trim().replace(/^!/, ''), kind: F.kind.value, group: F.group.value, level: F.level.value, summary: F.summary.value, response: F.response.value,
      cooldown: +F.cooldown.value || 0, userCooldown: +F.userCooldown.value || 0, aliases, reply, hidden: !flags.public, enabled: flags.enabled };
    if (!body.summary.trim()) body.summary = body.response.slice(0, 120);
    const save = $('[data-save]', f), prob = $('[data-problem]', f); save.disabled = true;
    try {
      const { command } = await api(creating ? '/panel/api/befehle' : `/panel/api/befehle/${encodeURIComponent(openName)}`, body);
      const i = cmds.findIndex(x => x.name === command.name); if (i >= 0) cmds[i] = command; else cmds.push(command);
      say(creating ? `!${command.name} ist angelegt` : 'Gespeichert');
      dirty = false; creating = false; openName = null; editor = null;
      if (command.builtin !== (tab === 'builtin')) setTab(command.builtin ? 'builtin' : 'own');
      render();
      const r = $(`.crow[data-name="${CSS.escape(command.name)}"]`, rows); if (r) { r.scrollIntoView({ block: 'nearest' }); r.animate([{ background: 'var(--tint-mint)' }, { background: 'transparent' }], { duration: 1200 }) }
    } catch (err) { prob.textContent = err.message; prob.hidden = false }
    save.disabled = false;
  });
  paint();
  return f;
};
const open = name => {
  creating = !name; openName = name || null; dirty = false;
  const c = name ? cmds.find(x => x.name === name) : { kind: kind || 'info', level: 'everyone', cooldown: 5, userCooldown: 15, enabled: true, reply: 'say', aliases: [] };
  if (!c) return;
  if (creating && tab !== 'own') setTab('own');
  editor = makeEditor(c); render();
  const F = editor.elements; (creating ? F.name : F.response).focus({ preventScroll: true });
  editor.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
};
const close = () => { openName = null; creating = false; editor = null; dirty = false; render() };

/* tabs, filters, sorting, variables */
const setTab = t => { tab = t; $$('.ctabs .tab', root).forEach(b => b.setAttribute('aria-pressed', b.dataset.tab === t)); picked.clear() };
$$('.ctabs .tab', root).forEach(b => b.addEventListener('click', () => { setTab(b.dataset.tab); openName = null; creating = false; editor = null; render() }));
q.addEventListener('input', render);
/* categories live in the sidebar, under Befehle; on this page they filter without reloading */
const subs = $$('.sub-item');
const setKind = (k, push) => {
  kind = k; openName = null; creating = false; editor = null;
  subs.forEach(a => a.toggleAttribute('aria-current', a.dataset.k === k));
  $('#cmd-title').textContent = k ? KIND[k] : 'Befehle';
  document.title = (k ? KIND[k] + ' · ' : '') + 'Befehle · HidekoBot';
  if (push) history.pushState({ k }, '', k ? '/panel/befehle?k=' + k : '/panel/befehle');
  render();
};
subs.forEach(a => a.addEventListener('click', e => { if (e.metaKey || e.ctrlKey) return; e.preventDefault(); setKind(a.dataset.k, true) }));
addEventListener('popstate', () => setKind(new URLSearchParams(location.search).get('k') || '', false));
$$('.sort', root).forEach(b => b.addEventListener('click', () => {
  sortDir = sortKey === b.dataset.sort ? -sortDir : 1; sortKey = b.dataset.sort;
  $$('.sort', root).forEach(x => x.toggleAttribute('aria-sort', x === b)); b.setAttribute('aria-sort', sortDir > 0 ? 'ascending' : 'descending'); render();
}));
$('.sort[data-sort=name]', root).setAttribute('aria-sort', 'ascending');
$('#cmd-new').addEventListener('click', () => open(null));
const varsBtn = $('#cmd-vars'), varsPanel = $('#vars-panel');
varsBtn.addEventListener('click', () => { varsPanel.hidden = !varsPanel.hidden; varsBtn.setAttribute('aria-expanded', !varsPanel.hidden) });
$$('[data-var]', varsPanel).forEach(b => b.addEventListener('click', async () => {
  const ta = editor && editor.elements.response;
  if (ta) { const s = ta.selectionStart ?? ta.value.length, e = ta.selectionEnd ?? s; ta.setRangeText(b.dataset.var, s, e, 'end'); ta.dispatchEvent(new Event('input', { bubbles: true })); ta.focus() }
  else { try { await navigator.clipboard.writeText(b.dataset.var); say(b.dataset.var + ' kopiert') } catch (_) {} }
}));
addEventListener('keydown', e => {
  if (e.key === '/' && document.activeElement === document.body) { e.preventDefault(); q.focus() }
  if (e.key === 'Escape' && editor && !dirty) close();
});

/* live: someone else changed something */
onChange = async () => {
  const { commands } = await api('/panel/api/befehle');
  cmds = commands;
  if (openName && !cmds.some(c => c.name === openName)) { openName = null; editor = null; dirty = false }
  else if (openName && !dirty) editor = makeEditor(cmds.find(c => c.name === openName));
  render();
};
setKind(kind, false);
const pick = new URLSearchParams(location.search).get('b');
if (pick === 'neu') open(null); else if (pick) { const c = cmds.find(x => x.name === pick); if (c) { setTab(c.builtin ? 'builtin' : 'own'); open(pick) } }
})();
