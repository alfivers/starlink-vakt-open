// Starlink-vakt 0.9.4: fanene utenom forsiden bruker samme uttrykk som den. Her settes hvor ferske tallene i
// «Nettet mitt» er. Dommen i «Saker» settes i saker.js. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var e = document.getElementById('nett-fersk'); if (!e) return;
  function kl(t) { return new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  document.addEventListener('vakt-status', function (h) {
    var s = h.detail.s || {}, l = s.lokal || {}, d = l.dish, n = s.naa || {};
    var t = l.paa === false ? '' : d && d.tid ? 'Antennen lest kl. ' + kl(d.tid) : n.Tid ? 'Siste måling kl. ' + kl(n.Tid) : '';
    if (e.textContent !== t) e.textContent = t; e.hidden = !t;
  });
})();
