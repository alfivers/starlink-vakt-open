// Starlink-vakt 0.9.5: «Når kommer bruddene?». 24 stolper, én per time på døgnet, for de siste 30 dagene.
// Timene der bruddene samler seg, er oransje. Planlagte brudd og brudd i hjemmenettet er ikke med.
'use strict';
(function () {
  var kort = document.getElementById('bruddtidkort'), boks = document.getElementById('bm-stolper'); if (!kort || !boks) return;
  var sist = 0;
  function to(n) { return (n < 10 ? '0' : '') + n; }
  function tid(s) { return s < 60 ? s + ' sek' : s < 3600 ? Math.floor(s / 60) + ' min' : (s / 3600).toFixed(1).replace('.', ',') + ' t'; }
  function vis(d) {
    var tt = d.timer || [], topp = Math.max.apply(null, tt.map(function (x) { return x.antall; }).concat([1]));
    kort.hidden = false; boks.textContent = '';
    tt.forEach(function (x, h) {
      var i = document.createElement('i'), iVindu = d.fra >= 0 && ((h - d.fra + 24) % 24) < ((d.til - d.fra + 24) % 24);
      i.style.height = (x.antall ? Math.max(8, x.antall / topp * 100) : 2) + '%';
      i.className = !x.antall ? 'bm-tom' : iVindu ? 'bm-topp' : '';
      i.title = 'Kl. ' + to(h) + '–' + to((h + 1) % 24) + ': ' + (x.antall ? x.antall + ' brudd, ' + tid(x.sek) + ' til sammen' : 'ingen brudd');
      boks.appendChild(i);
    });
    boks.setAttribute('aria-label', 'Brudd per time på døgnet de siste ' + d.dager + ' dagene. ' + d.dom);
    document.getElementById('bm-dom').textContent = d.dom || '';
    document.getElementById('bm-fot').textContent = 'Brudd på linja de siste ' + d.dager + ' dagene, etter når på døgnet de begynte. Planlagte brudd og brudd i hjemmenettet er ikke med.';
  }
  function hent() {
    if (document.hidden || Date.now() - sist < 15 * 60000) return; sist = Date.now();
    fetch('/api/bruddmonster', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(vis).catch(function () { sist = 0; });
  }
  document.addEventListener('vakt-status', hent);
})();
