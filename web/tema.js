// Fargetema for Starlink-vakt: «System» følger maskinen, ellers «Lys» eller «Mørk». Lastes i <head>, så siden
// ikke blinker i feil farge før resten er lastet. Valget lagres bare i nettleseren på denne maskinen.
'use strict';
(function () {
  var valg = 'system';
  try { valg = localStorage.getItem('vakt-tema') || 'system'; } catch (e) {}
  if (valg !== 'lys' && valg !== 'mork') valg = 'system';
  var mq = window.matchMedia ? window.matchMedia('(prefers-color-scheme: light)') : null;
  function bruk() {
    var t = valg === 'system' ? (mq && mq.matches ? 'lys' : 'mork') : valg;
    document.documentElement.setAttribute('data-tema', t);
  }
  function varsle() { document.dispatchEvent(new Event('vakt-tema')); }
  bruk();
  if (mq && mq.addEventListener) mq.addEventListener('change', function () { if (valg === 'system') { bruk(); varsle(); } });
  window.vaktTema = function (ny) {
    valg = ny === 'lys' || ny === 'mork' ? ny : 'system';
    try { localStorage.setItem('vakt-tema', valg); } catch (e) {}
    bruk(); varsle();
  };
  window.vaktTemaValg = function () { return valg; };
})();
