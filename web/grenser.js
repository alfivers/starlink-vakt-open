// Grensene for grønt, gult og rødt, samlet på ett sted (0.8.6).
// Bygger på det Starlink selv oppgir (ping 25–60 ms på land, tilgjengelighet minst 99 %) og på det som er vanlig
// i målingene fra Starlink-vakt og hastighetstestene på starlink.iversenonline.no i 2026.
// Grønt skal bety «som det pleier å være på Starlink», gult «dårligere enn vanlig», rødt «noe er galt».
// De samme tallene står i undersok.go.
'use strict';
window.vaktGrense = (function () {
  function trinn(god, grei) { return function (v) { return v <= god ? 'godt' : v <= grei ? 'middels' : 'daarlig'; }; }
  return {
    ping: trinn(60, 100),      // 96 av 100 timer ligger under 60 ms
    jitter: trinn(30, 50),     // halvparten av timene ligger over 15 ms, men 96 av 100 er under 30 ms
    tap: trinn(1, 3),          // snitt over timer eller dager. 95 av 100 timer er under 1 %
    tapKort: trinn(2, 5),      // siste kvarter: én tapt ping alene er rundt 1 %
    hindring: trinn(1, 2),
    ruter: trinn(15, 30),
    dns: trinn(60, 100),       // et oppslag kan ikke gå raskere enn pingen
    oppetid: function (p) { return p >= 99.5 ? 'godt' : p >= 99 ? 'middels' : 'daarlig'; }, // Starlink oppgir minst 99 %
    wifi: function (p) { return p >= 60 ? 'godt' : p >= 40 ? 'middels' : 'daarlig'; },
    verst: function (a, b) { var r = ['godt', 'middels', 'daarlig']; return r[Math.max(r.indexOf(a), r.indexOf(b))]; }
  };
})();
// Snittet av de siste minuttene: tap, jitter og typisk ping.
window.vaktSiste = function (punkter, min) {
  var fra = Date.now() / 1000 - min * 60, l = 0, n = 0, j = 0, a = [];
  (punkter || []).forEach(function (m) { if (m.t >= fra) { l += m.l; j += m.j; n++; if (m.a > 0 || m.b > 0) a.push(m.a > 0 ? m.a : m.b); } });
  a.sort(function (x, y) { return x - y; });
  return n ? { tap: l / n, jitter: j / n, ping: a.length ? a[a.length >> 1] : 0 } : null;
};
// Hvordan linja er nå. Forsiden og minivinduet (0.8.7) bruker den samme, så de alltid sier det samme.
// Fargen følger det siste kvarteret, ikke én enkelt ping: én treg eller tapt ping er helt vanlig.
window.vaktLinje = function (s, punkter) {
  var G = window.vaktGrense, n = s.naa || {};
  if (s.pause) return { slag: 'pause', ord: 'Satt på pause' };
  if (s.dom && s.dom.uten_nett) return { slag: 'utennett', ord: 'Maskinen er uten nett' };
  if (!n.Tid || Date.now() / 1000 - n.Tid > 2 * (s.ping_hver || 5) + 5) return { slag: 'starter', ord: 'Starter' };
  if (n.Brudd) return { slag: 'brudd', ord: 'Brudd nå' };
  if (s.status && s.status.fart_kjorer) return { slag: 'test', ord: 'Tester farten' };
  var k = window.vaktSiste(punkter, 15), tap = k ? k.tap : 0, p = k && k.ping || (n.A > 0 ? n.A : n.B);
  if (!(p > 0)) return { slag: 'ujevn', ord: 'Ujevn' };
  var niva = G.verst(G.ping(p), G.tapKort(tap));
  return { slag: 'maalt', niva: niva, ping: p, tap: tap, ord: { godt: 'Linja er god', middels: 'Linja er grei', daarlig: 'Linja er treg' }[niva] };
};
