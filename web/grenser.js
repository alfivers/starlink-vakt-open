// Grensene for grønt, gult og rødt, samlet på ett sted (0.8.6).
// Bygger på det Starlink selv oppgir (ping 25–60 ms på land, tilgjengelighet minst 99 %) og på det som er vanlig
// i målingene fra Starlink-vakt og hastighetstestene på starlink.iversenonline.no i 2026.
// Grønt skal bety «som det pleier å være på Starlink», gult «dårligere enn vanlig», rødt «noe er galt».
// De samme tallene står i undersok.go.
'use strict';
window.vaktGrense = (function () {
  function trinn(god, grei) { return function (v) { return v <= god ? 'godt' : v <= grei ? 'middels' : 'daarlig'; }; }
  // Andre nett (0.9.5): fiber og kabel skal ligge langt under Starlink, mobilnett litt over. «Annet nett» bruker
  // Starlink-grensene. Tallene for fiber bygger på dem som deler målingene sine (median 11,5 ms i desember 2026).
  var NETT = { fiber: { ping: [25, 50], jitter: [10, 25], dns: [30, 60] }, kabel: { ping: [35, 70], jitter: [15, 30], dns: [40, 80] }, mobil: { ping: [80, 130], jitter: [35, 60], dns: [80, 130] } }, valgt = 'sl';
  var G = {
    // Kalles med statusen hver gang den kommer. Bytter grensene når nettypen er en annen enn Starlink.
    nett: function (s) {
      var st = (s && s.status) || {}, n = st.nett || (s && s.nett) || 'sl'; if (n === valgt) return; valgt = n;
      var x = NETT[n] || { ping: [60, 100], jitter: [30, 50], dns: [60, 100] };
      G.ping = trinn(x.ping[0], x.ping[1]); G.jitter = trinn(x.jitter[0], x.jitter[1]); G.dns = trinn(x.dns[0], x.dns[1]);
    },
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
  document.addEventListener('vakt-status', function (e) { G.nett(e.detail && e.detail.s); });
  return G;
})();
// «Bra for …» (0.9.5): tre enkle dommer ut fra ping, jitter, tap og farten fra fartstestene. Grensene er våre egne
// tommelfingerregler, ikke en standard. De er de samme som i klarFor i vinduer.go, så ingen kort sier hver sin ting. f er medianen av siste ukes fartstester (kan mangle).
window.vaktBraFor = function (L, f) {
  var p = L.ping, j = L.jitter || 0, t = L.tap || 0, ned = f && f.ned, opp = f && f.opp, ord = ['Bra', 'Greit', 'Dårlig'], kl = ['godt', 'middels', 'daarlig'];
  function trinn(a, b) { return a ? 0 : b ? 1 : 2; }
  var spill = trinn(p <= 50 && j <= 15 && t <= 1, p <= 100 && j <= 30 && t <= 2);
  var mote = trinn(p <= 100 && j <= 30 && t <= 2 && !(opp > 0 && opp < 3), p <= 200 && j <= 50 && t <= 5 && !(opp > 0 && opp < 1.5));
  var strom = trinn(t <= 5 && !(ned > 0 && ned < 25), t <= 10 && !(ned > 0 && ned < 8));
  return [['Strømming', strom, 'Film og TV i god kvalitet trenger fart ned og lite tap' + (ned > 0 ? '. Farten din ned er ' + Math.round(ned) + ' Mbit/s' : '')], ['Videomøter', mote, 'Møter trenger jevn ping og litt fart opp' + (opp > 0 ? '. Farten din opp er ' + Math.round(opp) + ' Mbit/s' : '')], ['Spill', spill, 'Spill trenger lav og jevn ping. Pingen din er ' + Math.round(p) + ' ms, jitter ' + Math.round(j) + ' ms']]
    .map(function (x) { return { navn: x[0], ord: ord[x[1]], niva: kl[x[1]], hvorfor: x[2] }; });
};
// Snittet av de siste minuttene: tap, jitter og typisk ping.
window.vaktSiste = function (punkter, min) {
  var fra = Date.now() / 1000 - min * 60, l = 0, n = 0, j = 0, a = [];
  (punkter || []).forEach(function (m) { if (m.t >= fra) { l += m.l; j += m.j; n++; if (m.a > 0 || m.b > 0) a.push(m.a > 0 ? m.a : m.b); } });
  a.sort(function (x, y) { return x - y; });
  return n ? { tap: l / n, jitter: j / n, ping: a.length ? a[a.length >> 1] : 0 } : null;
};
// Oppetid rundes alltid ned til to desimaler, så 100 % bare står der når linja aldri var nede.
window.vaktOppe = function (v) { return Math.floor(v * 100 + 1e-6) / 100; };
// Hvordan linja er nå. Forsiden og minivinduet (0.8.7) bruker den samme, så de alltid sier det samme.
// Fargen følger det siste kvarteret, ikke én enkelt ping: én treg eller tapt ping er helt vanlig.
window.vaktLinje = function (s, punkter) {
  var G = window.vaktGrense, n = s.naa || {}; G.nett(s);
  if (s.pause) return { slag: 'pause', ord: 'Satt på pause' };
  if (s.dom && s.dom.uten_nett) return { slag: 'utennett', ord: 'Maskinen er uten nett' };
  if (!n.Tid || Date.now() / 1000 - n.Tid > 2 * (s.ping_hver || 5) + 5) return { slag: 'starter', ord: 'Starter' };
  if (n.Brudd) return { slag: 'brudd', ord: 'Brudd nå' };
  if (s.status && s.status.fart_kjorer) return { slag: 'test', ord: 'Tester farten' };
  var k = window.vaktSiste(punkter, 15), tap = k ? k.tap : 0, p = k && k.ping || (n.A > 0 ? n.A : n.B);
  if (!(p > 0)) return { slag: 'ujevn', ord: 'Ujevn' };
  var niva = G.verst(G.ping(p), G.tapKort(tap));
  return { slag: 'maalt', niva: niva, ping: p, kvarter: !!(k && k.ping), tap: tap, jitter: k ? k.jitter : 0, ord: { godt: 'Linja er god', middels: 'Linja er grei', daarlig: 'Linja er treg' }[niva] };
};
// Navnet på abonnementet, som på nettsiden. Tomt når det ikke er valgt.
window.vaktPlanNavn = function (p) { return { 100: 'Bolig 100', 200: 'Bolig 200', max: 'Bolig Max', lite: 'Bolig Lite', roam: 'Roaming' }[p] || ''; };
