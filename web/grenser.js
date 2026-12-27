// Dommene grønt, gult og rødt (0.8.6). Selve tallene står i grensetall.js, som programmet også leser (0.9.11).
// Bygger på det Starlink selv oppgir (ping 25–60 ms på land, tilgjengelighet minst 99 %) og på det som er vanlig
// i målingene fra Starlink-vakt og hastighetstestene på starlink.iversenonline.no i 2026.
// Grønt skal bety «som det pleier å være på Starlink», gult «dårligere enn vanlig», rødt «noe er galt».
'use strict';
window.vaktGrense = (function () {
  function trinn(god, grei) { return function (v) { return v <= god ? 'godt' : v <= grei ? 'middels' : 'daarlig'; }; }
  // Andre nett (0.9.5): fiber og kabel skal ligge langt under Starlink, mobilnett litt over. «Annet nett» fikk egne grenser i
  // 0.9.11. Tallene bygger på dem som deler målingene sine.
  var T = window.vaktTall, valgt = 'sl';
  function par(a) { return trinn(a[0], a[1]); }
  function minst(a) { return function (p) { return p >= a[0] ? 'godt' : p >= a[1] ? 'middels' : 'daarlig'; }; }
  var G = {
    // Kalles med statusen hver gang den kommer. Bytter grensene når nettypen er en annen enn Starlink.
    nett: function (s) {
      var st = (s && s.status) || {}, n = st.nett || (s && s.nett) || 'sl'; if (n === valgt) return; valgt = n;
      var x = T.nett[n] || T.nett.sl;
      G.ping = par(x.ping); G.jitter = par(x.jitter); G.dns = par(x.dns);
    },
    ping: par(T.nett.sl.ping),      // 96 av 100 timer ligger under 60 ms
    jitter: par(T.nett.sl.jitter),     // halvparten av timene ligger over 15 ms, men 96 av 100 er under 30 ms
    tap: par(T.tap),          // snitt over timer eller dager. 95 av 100 timer er under 1 %
    tapKort: par(T.tapKort),      // siste kvarter: én tapt ping alene er rundt 1 %
    hindring: par(T.hindring),
    ruter: par(T.ruter),
    dns: par(T.nett.sl.dns),       // et oppslag kan ikke gå raskere enn pingen
    oppetid: minst(T.oppetid), // Starlink oppgir minst 99 %
    wifi: minst(T.wifi),
    // Mange linjer samlet, som et fylke. Ett brudd på én linje er som regel noe hjemme hos den ene, og sier lite om området.
    // Gult krever minst to linjer og hver tiende, rødt minst to og nesten hver tredje. Tomt = for lite til å si noe.
    omraade: function (brudd, av) { return !brudd ? 'godt' : brudd < 2 || brudd / av < 0.1 ? (av >= 10 ? 'godt' : '') : brudd / av >= 0.3 ? 'daarlig' : 'middels'; },
    verst: function (a, b) { var r = ['godt', 'middels', 'daarlig']; return r[Math.max(r.indexOf(a), r.indexOf(b))]; }
  };
  document.addEventListener('vakt-status', function (e) { G.nett(e.detail && e.detail.s); });
  return G;
})();
// «Bra for …» (0.9.5): tre enkle dommer ut fra ping, jitter, tap og farten fra fartstestene. Grensene er våre egne
// tommelfingerregler, ikke en standard. De står i grensetall.js, så ingen kort sier hver sin ting. f er medianen av siste ukes fartstester (kan mangle).
// Fra 0.9.11: tom liste til det er målt i fem minutter, og grunnen står med når dommen ikke er «Bra».
// Fra 0.9.12: er alt bra, sies det etter to minutter. Noe dårligere venter i fem, for én tapt ping veier tungt i starten.
window.vaktBraFor = function (L, f) {
  if (!L.nok && !(L.min >= 2)) return [];
  var p = L.ping, j = L.jitter || 0, t = L.tap || 0, ned = f && f.ned, opp = f && f.opp, ord = ['Bra', 'Greit', 'Dårlig'], kl = ['godt', 'middels', 'daarlig'];
  function trinn(a, b) { return a ? 0 : b ? 1 : 2; }
  var S = window.vaktTall.klar.spill, M = window.vaktTall.klar.samtale, F = window.vaktTall.klar.film;
  function spiller(i) { return p <= S.ping[i] && j <= S.jitter[i] && t <= S.tap[i]; }
  function moter(i) { return p <= M.ping[i] && j <= M.jitter[i] && t <= M.tap[i] && !(opp > 0 && opp < M.opp[i]); }
  function ser(i) { return t <= F.tap[i] && !(ned > 0 && ned < F.ned[i]); }
  var spill = trinn(spiller(0), spiller(1)), mote = trinn(moter(0), moter(1)), strom = trinn(ser(0), ser(1));
  if (!(ned > 0)) strom = 0; // farten er ikke målt: strømming tas ikke med i svaret
  if (!L.nok && spill + mote + strom > 0) return [];
  function over(v, g, o) { return [v > g[0], v > g[1]].concat(o); }
  function under(v, g, o) { return [v > 0 && v < g[0], v > 0 && v < g[1]].concat(o); }
  // Den første grensen som ryker, er grunnen. Hver prøve: brutt for «Bra», brutt for «Greit», ord for greit, ord for dårlig.
  function grunn(n, prover) { for (var i = 0; i < prover.length; i++) if (n && prover[i][n - 1]) return prover[i][n + 1]; return ''; }
  var hopp = ['pingen hopper litt', 'pingen hopper mye'], hoy = ['litt høy ping', 'høy ping'], borte = ['noen pakker blir borte', 'mange pakker blir borte'];
  var hvorfor = [
    grunn(strom, [under(ned, F.ned, ['litt lav fart ned', 'lav fart ned']), over(t, F.tap, borte)]),
    grunn(mote, [over(p, M.ping, hoy), over(t, M.tap, borte), over(j, M.jitter, hopp), under(opp, M.opp, ['litt lav fart opp', 'lav fart opp'])]),
    grunn(spill, [over(p, S.ping, hoy), over(t, S.tap, borte), over(j, S.jitter, hopp)])
  ];
  return [['Strømming', strom, 'Film og TV i god kvalitet trenger fart ned og lite tap' + (ned > 0 ? '. Farten din ned er ' + Math.round(ned) + ' Mbit/s' : '')], ['Videomøter', mote, 'Møter trenger jevn ping og litt fart opp' + (opp > 0 ? '. Farten din opp er ' + Math.round(opp) + ' Mbit/s' : '')], ['Spill', spill, 'Spill trenger lav og jevn ping. Pingen din er ' + Math.round(p) + ' ms, jitter ' + Math.round(j) + ' ms']]
    .map(function (x, i) { return { navn: x[0], ord: ord[x[1]], niva: kl[x[1]], grunn: hvorfor[i], hvorfor: x[2] }; }).slice(ned > 0 ? 0 : 1);
};
// De siste minuttene: snittet av tapet, og typisk jitter og ping, slik som i klarFor i vinduer.go. Minutter med
// hastighetstest er ikke med (0.9.11): testen fyller linja, så pingen hopper da uansett. n er antall minutter.
window.vaktNok = window.vaktTall.nok; // så mange minutter må være målt før vi sier hva linja holder til
window.vaktSiste = function (punkter, min) {
  var fra = Date.now() / 1000 - min * 60, l = 0, n = 0, j = [], a = [];
  (punkter || []).forEach(function (m) { if (m.t >= fra && !m.f) { l += m.l; n++; if (m.a > 0 || m.b > 0) { a.push(m.a > 0 ? m.a : m.b); j.push(m.j || 0); } } });
  function midt(x) { x.sort(function (y, z) { return y - z; }); return x.length ? x[x.length >> 1] : 0; }
  return n ? { n: n, tap: l / n, jitter: midt(j), ping: midt(a) } : null;
};
// Navnet på stedet brukeren har valgt. Et punkt fra kartet eller GPS har ingen gate, bare kommunen.
window.vaktStedNavn = function (a) { return a.gate ? a.gate + (a.kommune ? ', ' + a.kommune : '') : a.kommune ? 'valgt punkt i ' + a.kommune : 'valgt punkt'; };
// Oppetid rundes alltid ned til to desimaler, så 100 % bare står der når linja aldri var nede.
window.vaktOppe = function (v) { return Math.floor(v * 100 + 1e-6) / 100; };
// Fargen byttes først når den nye har holdt seg i tre minutter (0.9.11). Ligger pingen rett ved grensen, ville den ellers
// skiftet fram og tilbake. Et brudd vises med en gang.
window.vaktRolig = (function () {
  var vist = '', ny = '', fra = 0, sist = 0, trinn = ['godt', 'middels', 'daarlig'];
  return function (niva, na) {
    // Har vinduet vært skjult en stund, eller hopper linja rett fra god til treg, vises det nye med en gang.
    var borte = na - sist > 60, hopp = Math.abs(trinn.indexOf(niva) - trinn.indexOf(vist)) > 1; sist = na;
    if (!vist || niva === vist || borte || hopp) { vist = niva; ny = ''; return vist; }
    if (niva !== ny) { ny = niva; fra = na; }
    if (na - fra >= 180) { vist = niva; ny = ''; }
    return vist;
  };
})();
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
  var fersk = G.verst(G.ping(p), G.tapKort(tap)), niva = window.vaktRolig(fersk, Date.now() / 1000);
  return { slag: 'maalt', niva: niva, fersk: fersk, ping: p, kvarter: !!(k && k.ping), min: k ? k.n : 0, nok: !!(k && k.n >= window.vaktNok), tap: tap, jitter: k ? k.jitter : 0, ord: { godt: 'Linja er god', middels: 'Linja er grei', daarlig: 'Linja er treg' }[niva] };
};
// Navnet på abonnementet, som på nettsiden. Tomt når det ikke er valgt.
window.vaktPlanNavn = function (p) { return { 100: 'Bolig 100', 200: 'Bolig 200', max: 'Bolig Max', lite: 'Bolig Lite', roam: 'Roaming' }[p] || ''; };
// «N av 10» (0.9.12): aldri 10, for ingen er bedre enn alle.
window.vaktAvTi = function (p) { return Math.max(0, Math.min(9, Math.round(p / 10))); };
window.vaktBedreEnn = function (p) { var n = window.vaktAvTi(p); return n ? 'Bedre enn ' + n + ' av 10' : 'Blant de svakeste'; };
