// Starlink-vakt: statistikk over tid. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var hver = function (sel, f) { Array.prototype.forEach.call(document.querySelectorAll(sel), f); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function sv(navn, a) { var e = document.createElementNS('http://www.w3.org/2000/svg', navn); for (var k in a) e.setAttribute(k, a[k]); return e; }
  function tall(v, d) { return Number(v || 0).toLocaleString('nb-NO', { minimumFractionDigits: 0, maximumFractionDigits: d == null ? 1 : d }); }
  function varighet(s) { s = Math.round(s); return s < 60 ? s + ' sek' : s < 3600 ? Math.floor(s / 60) + ' min ' + (s % 60) + ' s' : s < 86400 ? Math.floor(s / 3600) + ' t ' + Math.round(s % 3600 / 60) + ' min' : Math.floor(s / 86400) + ' d ' + Math.round(s % 86400 / 3600) + ' t'; }
  function dato(t, opt) { return new Date(t * 1000).toLocaleDateString('nb-NO', opt || { day: 'numeric', month: 'short' }); }
  function klokke(t) { return new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  var UKE = ['mandag', 'tirsdag', 'onsdag', 'torsdag', 'fredag', 'lørdag', 'søndag'];
  var NAVN = { '1t': 'timen', '24t': 'døgnet', '7d': 'uka', '30d': 'måneden', '6m': 'halvåret', '1aa': 'året' };
  var AARSAK = { hindring: 'Hindringer foran antennen', sok: 'Antennen søkte etter satellitt', nett: 'Nettet hos Starlink', antenne: 'Antennen', ruter: 'Ruteren', lokal: 'Hjemmenettet', ukjent: 'Ukjent' };
  var per = '24t', n = 0, H = null, nr = 0;

  function punktTid(p) {
    if (H.rute >= 86400) return dato(p.t, { weekday: 'short', day: 'numeric', month: 'short' });
    if (H.rute >= 1800) return dato(p.t, { weekday: 'short', day: 'numeric' }) + ' kl. ' + klokke(p.t);
    return 'kl. ' + klokke(p.t);
  }

  // Ett diagram med én y-akse. type 'linje' (med valgfritt bånd lav–høy) eller 'stolpe'.
  function diagram(boks, o) {
    boks.textContent = '';
    var pk = o.punkter, B = 640, Hh = 170, v = 44, b = 8, t = 8, u = 22, i, maks = 0;
    for (i = 0; i < pk.length; i++) {
      o.serier.forEach(function (s) { maks = Math.max(maks, pk[i][s.felt] || 0); });
      if (o.tak) maks = Math.max(maks, Math.min(pk[i][o.tak] || 0, (pk[i][o.serier[0].felt] || 0) * 3));
    }
    var har = pk.some(function (p) { return o.serier.some(function (s) { return o.harVerdi(p, s); }); });
    var hode = el('h3', 'statt', o.navn); boks.appendChild(hode);
    if (!har) { boks.appendChild(el('p', 'liten', o.tomt || 'Ingen målinger i denne perioden.')); return; }
    maks = o.fast || maks || 1;
    var steg = Math.pow(10, Math.floor(Math.log10(maks))), f = maks / steg;
    maks = steg * (f <= 1 ? 1 : f <= 2 ? 2 : f <= 4 ? 4 : f <= 5 ? 5 : 10);
    var g = sv('svg', { viewBox: '0 0 ' + B + ' ' + Hh, class: 'statsvg', role: 'img', 'aria-label': o.navn });
    var bredde = (B - v - b) / pk.length;
    var X = function (k) { return v + bredde * (k + 0.5); };
    var Y = function (y) { return t + (Hh - t - u) * (1 - Math.min(y, maks) / maks); };
    [0, 0.5, 1].forEach(function (a) {
      g.appendChild(sv('line', { x1: v, x2: B - b, y1: Y(maks * a), y2: Y(maks * a), class: 'rutenett' }));
      var tx = sv('text', { x: v - 6, y: Y(maks * a) + 4, 'text-anchor': 'end' }); tx.textContent = tall(maks * a, maks < 4 ? 2 : 0); g.appendChild(tx);
    });
    [0, Math.floor(pk.length / 2), pk.length - 1].forEach(function (k, j) {
      var tx = sv('text', { x: j === 0 ? v : j === 1 ? X(k) : B - b, y: Hh - 6, 'text-anchor': ['start', 'middle', 'end'][j] });
      tx.textContent = o.akse ? o.akse(pk[k]) : H.rute >= 1800 ? dato(pk[k].t) : klokke(pk[k].t); g.appendChild(tx);
    });
    o.serier.forEach(function (s, nr2) {
      if (o.type === 'stolpe') {
        var bb = Math.max(1, bredde / o.serier.length - (bredde > 4 ? 2 : 0));
        pk.forEach(function (p, k) {
          if (!(p[s.felt] > 0)) return;
          var x = v + bredde * k + (bredde / o.serier.length) * nr2 + 0.5;
          g.appendChild(sv('rect', { x: x, width: bb, y: Y(p[s.felt]), height: Math.max(1.5, Y(0) - Y(p[s.felt])), rx: Math.min(3, bb / 2), class: s.klasse }));
        });
        return;
      }
      // Hull i målingene gir brudd i linja, ikke en rett strek over.
      var biter = [], bit = [];
      pk.forEach(function (p, k) { if (o.harVerdi(p, s)) bit.push(k); else if (bit.length) { biter.push(bit); bit = []; } });
      if (bit.length) biter.push(bit);
      biter.forEach(function (bt) {
        if (o.lav && bt.length > 1) {
          var d = bt.map(function (k, j) { return (j ? 'L' : 'M') + X(k) + ' ' + Y(pk[k][o.tak]); }).join('') + bt.slice().reverse().map(function (k) { return 'L' + X(k) + ' ' + Y(pk[k][o.lav]); }).join('') + 'Z';
          g.appendChild(sv('path', { d: d, class: 'baand' }));
        }
        if (bt.length === 1) g.appendChild(sv('circle', { cx: X(bt[0]), cy: Y(pk[bt[0]][s.felt] || 0), r: 2.5, class: s.klasse }));
        else g.appendChild(sv('path', { d: bt.map(function (k, j) { return (j ? 'L' : 'M') + X(k) + ' ' + Y(pk[k][s.felt] || 0); }).join(''), class: 'strek ' + s.klasse }));
      });
    });
    var sikte = sv('line', { y1: t, y2: Hh - u, class: 'sikte', visibility: 'hidden' }); g.appendChild(sikte);
    var les = el('p', 'liten statles', o.hjelp || 'Pek eller trykk i grafen for detaljer.');
    function pek(e) {
      var r = g.getBoundingClientRect(); if (!r.width) return;
      var k = Math.max(0, Math.min(pk.length - 1, Math.floor(((e.clientX - r.left) / r.width * B - v) / bredde)));
      sikte.setAttribute('x1', X(k)); sikte.setAttribute('x2', X(k)); sikte.setAttribute('visibility', 'visible');
      les.textContent = (o.akse ? o.akse(pk[k]) : punktTid(pk[k])) + ': ' + (o.les(pk[k]) || 'ikke målt');
    }
    g.addEventListener('pointermove', pek); g.addEventListener('pointerdown', pek);
    boks.appendChild(g); boks.appendChild(les);
  }

  function endring(na, for_, enhet, lavtErBra, d) {
    if (for_ == null) return null;
    var diff = na - for_;
    if (Math.abs(diff) < (d ? Math.pow(10, -d) : 0.5)) return { t: 'likt som forrige', k: '' };
    return { t: (diff > 0 ? '▲ ' : '▼ ') + tall(Math.abs(diff), d) + enhet + ' mot forrige', k: (diff < 0) === lavtErBra ? 'god' : 'daarlig' };
  }
  function flis(boks, navn, verdi, under, e) {
    var d = el('div', 'naaflis'); d.appendChild(el('span', null, navn)); d.appendChild(el('b', null, verdi));
    if (under) d.appendChild(el('small', null, under));
    if (e) d.appendChild(el('small', 'endr ' + e.k, e.t));
    boks.appendChild(d);
  }

  function fliser() {
    var s = H.sum, f = H.for && H.for.min > s.min / 4 ? H.for : null, b = $('stat-fliser'); b.textContent = '';
    flis(b, 'Oppetid', s.min ? tall(s.oppetid, 3) + ' %' : '–', 'nede ' + varighet(s.ute), f && endring(s.oppetid, f.oppetid, ' pp', false, 2));
    flis(b, 'Brudd', tall(s.brudd, 0), s.brudd ? 'lengste ' + varighet(s.lengste) : 'ingen registrert', f && endring(s.brudd, f.brudd, '', true, 0));
    flis(b, 'Lengste rolige strekk', s.min ? varighet(s.rolig) : '–', 'uten brudd', null);
    flis(b, 'Typisk ping', s.ping ? tall(s.ping, 0) + ' ms' : '–', s.min ? 'snitt ' + tall(s.snitt) + ' ms' : '', f && endring(s.ping, f.ping, ' ms', true, 0));
    flis(b, '95 % under', s.p95 ? tall(s.p95, 0) + ' ms' : '–', '99 % under ' + tall(s.p99, 0) + ' ms', f && endring(s.p95, f.p95, ' ms', true, 0));
    flis(b, 'Laveste / høyeste', s.lav ? tall(s.lav) + ' / ' + tall(s.hoy, 0) : '–', 'ms', null);
    flis(b, 'Jitter', s.min ? tall(s.jitter) + ' ms' : '–', 'variasjon i ping', f && endring(s.jitter, f.jitter, ' ms', true, 1));
    flis(b, 'Pakketap', s.min ? tall(s.tap, 2) + ' %' : '–', tall(s.hakk, 0) + ' korte hakk', f && endring(s.tap, f.tap, ' pp', true, 2));
    flis(b, 'Nedlasting', s.tester ? tall(s.ned, 0) + ' Mbit/s' : '–', s.tester ? 'best ' + tall(s.ned_maks, 0) + ', ' + s.tester + ' tester' : 'ingen fartstest', f && s.tester && f.tester ? endring(s.ned, f.ned, '', false, 0) : null);
    flis(b, 'Opplasting', s.tester ? tall(s.opp, 0) + ' Mbit/s' : '–', s.tester ? 'best ' + tall(s.opp_maks, 0) : '', f && s.tester && f.tester ? endring(s.opp, f.opp, '', false, 0) : null);
    flis(b, 'Ping sendt', tall(s.pinger, 0), 'av denne maskinen', null);
    flis(b, 'Målt', tall(s.dekning, 0) + ' %', 'av perioden', null);
  }

  // Ytterpunkter blant punktene med nok målinger, så én tilfeldig minuttverdi ikke kåres.
  function ytterst(liste, felt, minst) {
    var l = liste.filter(function (p) { return p.min >= minst && p[felt] > 0; });
    if (l.length < 2) return null;
    l.sort(function (a, b) { return a[felt] - b[felt]; });
    return [l[0], l[l.length - 1]];
  }
  function innsikt() {
    var s = H.sum, ul = $('stat-innsikt'), ut = [], y, navn = NAVN[per]; ul.textContent = '';
    if (!s.min) { ul.appendChild(el('li', null, 'Ingen målinger her. Programmet må stå på for å samle tall.')); return; }
    if (s.dekning < 90) ut.push('Bare ' + tall(s.dekning, 0) + ' % av perioden er målt, så tallene bygger på ' + varighet(s.min * 60) + '.');
    ut.push(s.ute ? 'Linja var oppe ' + tall(s.oppetid, 3) + ' % av den målte tiden. I samme takt blir det ' + varighet(s.ute / (s.min * 60) * 2592000) + ' nede på 30 dager.' : 'Ingen sekunder nede i den målte tiden.');
    y = ytterst(H.timer, 'ping', 30);
    if (y && y[1].ping - y[0].ping >= 2) ut.push('Pingen er lavest rundt kl. ' + y[0].t + ' (' + tall(y[0].ping, 0) + ' ms) og høyest rundt kl. ' + y[1].t + ' (' + tall(y[1].ping, 0) + ' ms).');
    var dg = H.dager.filter(function (p) { return p.min >= 120; });
    if (dg.length > 2) {
      dg.sort(function (a, b) { return (a.ute / a.min - b.ute / b.min) || (a.ping - b.ping); });
      ut.push('Beste dag: ' + dato(dg[0].t, { weekday: 'long', day: 'numeric', month: 'long' }) + '. Verste: ' + dato(dg[dg.length - 1].t, { weekday: 'long', day: 'numeric', month: 'long' }) + ' (' + varighet(dg[dg.length - 1].ute) + ' nede).');
      y = ytterst(H.ukedager, 'ping', 360);
      if (y && y[1].ping - y[0].ping >= 2) ut.push('Av ukedagene har ' + UKE[y[0].t] + ' lavest ping og ' + UKE[y[1].t] + ' høyest.');
    }
    var a = Object.keys(H.aarsaker).sort(function (x, z) { return H.aarsaker[z] - H.aarsaker[x]; })[0];
    if (a) ut.push('Vanligste årsak til brudd i ' + navn + ': ' + (AARSAK[a] || a).toLowerCase() + ' (' + H.aarsaker[a] + ').');
    ut.forEach(function (t) { ul.appendChild(el('li', null, t)); });
  }
  function funfacts() {
    var s = H.sum, ul = $('stat-fakta'), ut = []; ul.textContent = '';
    if (s.ping) {
      // Lys i vakuum går ca. 300 km per millisekund. Starlinks laveste baner ligger rundt 550 km.
      ut.push('På ' + tall(s.ping, 0) + ' ms rekker lyset omtrent ' + tall(s.ping * 300, 0) + ' km. Turen opp til satellitten og ned igjen, begge veier, er bare rundt 2 200 km, så resten er bakkenett og ventetid.');
    }
    if (s.pinger > 100) ut.push(tall(s.pinger, 0) + ' ping er ett hvert ' + tall(s.min * 60 / s.pinger) + '. sekund mens programmet har målt.');
    if (s.min > 60) ut.push('En Starlink-satellitt går rundt jorda på omtrent 95 minutter. Mens du målte, rakk hver av dem rundt ' + tall(s.min / 95, s.min < 950 ? 1 : 0) + ' runder.');
    if (s.test_mb > 100) ut.push('Fartstestene har brukt ' + tall(s.test_mb / 1000) + ' GB, omtrent like mye som ' + tall(s.test_mb / 3000, 1) + ' timer film i HD.');
    if (s.ned) ut.push('Med ' + tall(s.ned, 0) + ' Mbit/s tar en film på 5 GB rundt ' + varighet(40000 / s.ned) + '.');
    ut.forEach(function (t) { ul.appendChild(el('li', null, t)); });
    $('stat-faktadel').hidden = !ut.length;
  }

  function grafer() {
    var p = H.punkter, malt = function (x) { return x.min > 0; };
    diagram($('stg-ping'), { navn: 'Ping (ms)', punkter: p, type: 'linje', serier: [{ felt: 'ping', klasse: 's1' }], lav: 'lav', tak: 'hoy', harVerdi: function (x) { return x.ping > 0; },
      hjelp: 'Linja er typisk ping, det lyse feltet laveste til høyeste.', les: function (x) { return x.ping ? tall(x.ping, 0) + ' ms (' + tall(x.lav) + '–' + tall(x.hoy, 0) + '), målt ' + x.min + ' min' : ''; } });
    diagram($('stg-ute'), { navn: 'Nede (sekunder)', punkter: p, type: 'stolpe', serier: [{ felt: 'ute', klasse: 'sbad' }], harVerdi: malt,
      les: function (x) { return x.min ? (x.ute ? 'nede ' + varighet(x.ute) : 'ingen brudd') : ''; } });
    diagram($('stg-jitter'), { navn: 'Jitter (ms)', punkter: p, type: 'linje', serier: [{ felt: 'jitter', klasse: 's1' }], harVerdi: malt, les: function (x) { return x.min ? tall(x.jitter) + ' ms' : ''; } });
    diagram($('stg-tap'), { navn: 'Pakketap (%)', punkter: p, type: 'stolpe', serier: [{ felt: 'tap', klasse: 'sbad' }], harVerdi: malt, les: function (x) { return x.min ? tall(x.tap, 2) + ' %' : ''; } });
    diagram($('stg-fart'), { navn: 'Fart (Mbit/s): blå ned, lilla opp', punkter: p, type: 'stolpe', serier: [{ felt: 'ned', klasse: 's1' }, { felt: 'opp', klasse: 's2' }], harVerdi: function (x, s) { return x[s.felt] > 0; },
      tomt: 'Ingen fartstester i denne perioden.', les: function (x) { return x.ned ? 'ned ' + tall(x.ned, 0) + ', opp ' + tall(x.opp, 0) + ' Mbit/s' : ''; } });
    var les = function (x) { return x.min ? tall(x.ping, 0) + ' ms, nede ' + varighet(x.ute) + ', ' + varighet(x.min * 60) + ' målt' : ''; };
    diagram($('stg-timer'), { navn: 'Døgnrytmen: typisk ping per klokketime', punkter: H.timer, type: 'stolpe', serier: [{ felt: 'ping', klasse: 's1' }], harVerdi: function (x) { return x.ping > 0; }, akse: function (x) { return 'kl. ' + x.t; }, les: les });
    $('stg-uke').hidden = H.rute < 1800;
    if (H.rute >= 1800) diagram($('stg-uke'), { navn: 'Typisk ping per ukedag', punkter: H.ukedager, type: 'stolpe', serier: [{ felt: 'ping', klasse: 's1' }], harVerdi: function (x) { return x.ping > 0; }, akse: function (x) { return UKE[x.t]; }, les: les });
    var grenser = ['under 20', '20–40', '40–60', '60–100', '100–200', 'over 200'], sum = H.fordeling.reduce(function (a, b) { return a + b; }, 0);
    diagram($('stg-ford'), { navn: 'Hvor ofte pingen lå hvor (% av minuttene, ms)', punkter: H.fordeling.map(function (v, i) { return { t: i, andel: sum ? v / sum * 100 : 0, m: v }; }), type: 'stolpe', serier: [{ felt: 'andel', klasse: 's1' }],
      harVerdi: function () { return sum > 0; }, akse: function (x) { return grenser[x.t] + ' ms'; }, les: function (x) { return tall(x.andel) + ' % (' + varighet(x.m * 60) + ')'; } });
  }

  function tabell() {
    var tb = $('stat-tab'); tb.textContent = '';
    var liste = H.rute >= 1800 ? H.dager : H.punkter.filter(function (p) { return p.min > 0; });
    $('stat-tabnavn').textContent = H.rute >= 1800 ? 'Tabell: dag for dag' : 'Tabell: alle punktene';
    liste.slice().reverse().forEach(function (p) {
      var tr = document.createElement('tr');
      [H.rute >= 1800 ? dato(p.t, { weekday: 'short', day: 'numeric', month: 'short' }) : klokke(p.t), tall(p.ping, 0), tall(p.jitter), tall(p.tap, 2), varighet(p.ute || 0), tall(p.min / 60)].forEach(function (c) { tr.appendChild(el('td', null, c)); });
      tb.appendChild(tr);
    });
  }

  function tegn() {
    var iDag = H.rute >= 86400 || per === '30d' || per === '7d';
    $('stat-naar').textContent = iDag ? dato(H.fra, { day: 'numeric', month: 'short', year: 'numeric' }) + ' – ' + dato(H.til - 1, { day: 'numeric', month: 'short', year: 'numeric' }) : dato(H.fra) + ' kl. ' + klokke(H.fra) + ' – ' + klokke(H.til);
    $('stat-frem').disabled = n === 0;
    $('stat-bak').disabled = !H.forste || H.fra <= H.forste;
    $('stat-siden').textContent = H.forste ? 'Du har målinger tilbake til ' + dato(H.forste, { day: 'numeric', month: 'long', year: 'numeric' }) + '. De lagres på maskinen din i 400 dager.' : 'Ingen målinger ennå.';
    fliser(); innsikt(); funfacts(); grafer(); tabell();
  }
  function synlig() { var k = $('statkort'); return !!k && k.offsetParent !== null && !document.hidden; }
  function hent() {
    var mitt = ++nr;
    fetch('/api/historikk?p=' + per + '&n=' + n).then(function (r) { if (!r.ok) throw 0; return r.json(); })
      .then(function (h) { if (mitt !== nr) return; H = h; tegn(); })
      .catch(function () { if (mitt === nr) $('stat-naar').textContent = 'Fikk ikke hentet tallene. Prøver igjen.'; });
  }
  hver('#stat-per button', function (b) {
    b.addEventListener('click', function () { per = b.getAttribute('data-p'); n = 0; hver('#stat-per button', function (x) { x.classList.toggle('paa', x === b); x.setAttribute('aria-pressed', x === b); }); hent(); });
  });
  $('stat-bak').addEventListener('click', function () { n++; hent(); });
  $('stat-frem').addEventListener('click', function () { if (n > 0) { n--; hent(); } });
  function kanskje() { setTimeout(function () { if (synlig()) hent(); }, 50); }
  window.addEventListener('hashchange', kanskje);
  document.addEventListener('click', function (e) { if (e.target.closest && e.target.closest('[data-fane="historikk"]')) kanskje(); });
  setInterval(function () { if (synlig() && n === 0) hent(); }, 60000);
  kanskje();
  setTimeout(function () { if (!H && synlig()) hent(); }, 1500);
})();
