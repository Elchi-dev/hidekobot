/* Panel pages: going back to the site rises out of the ground. */
(() => {
document.querySelectorAll('[data-rise]').forEach(a => a.addEventListener('click', () => {
  try { sessionStorage.setItem('hk-rise', '1') } catch (_) {}
}));
})();
