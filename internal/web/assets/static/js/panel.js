/* Panel: the command editor with its live preview, switches, and deleting in two clicks. */
(() => {
const cur = document.querySelector('.cmdlist [aria-current=page]');
if (cur) cur.scrollIntoView({ block: 'nearest' });
const form = document.getElementById('cmdform');
if (!form) return;
const name = form.elements.name, response = form.elements.response, out = document.getElementById('pv-out'), cmd = document.getElementById('pv-cmd');
const sample = { user: 'mirai_moon', target: 'anga', tokens: '3.975', currency: document.querySelector('select[name=kind] option[value=tokens]')?.textContent || 'Tokens', rank: '3', game: 'Minecraft' };
const render = () => {
  const n = (name.value || '').trim().replace(/^!/, '').toLowerCase() || 'befehl';
  cmd.textContent = '!' + n;
  out.textContent = (response.value.trim() || '...').replace(/\{(\w+)\}/g, (m, k) => sample[k] ?? m);
};
form.addEventListener('input', render); render();

form.querySelectorAll('[data-var]').forEach(b => b.addEventListener('click', () => {
  const v = b.dataset.var, s = response.selectionStart ?? response.value.length, e = response.selectionEnd ?? s;
  response.setRangeText(v, s, e, 'end'); response.focus(); render();
}));

form.querySelectorAll('.switch').forEach(sw => {
  const input = sw.parentElement.querySelector('input[type=hidden]');
  const flip = () => { const on = sw.getAttribute('aria-checked') !== 'true'; sw.setAttribute('aria-checked', on); if (input) input.value = on ? '1' : '0' };
  sw.addEventListener('click', flip);
  const label = sw.parentElement.querySelector('span'); if (label) label.addEventListener('click', flip);
});

/* delete asks once more, on the button itself */
const del = document.querySelector('[form=delform]'), delForm = document.getElementById('delform');
if (del && delForm) {
  let armed = 0;
  del.addEventListener('click', e => {
    if (armed) return;
    e.preventDefault();
    const text = del.textContent; del.textContent = 'Wirklich löschen?'; del.classList.add('is-hot');
    armed = setTimeout(() => { armed = 0; del.textContent = text; del.classList.remove('is-hot') }, 3000);
  });
}
})();
