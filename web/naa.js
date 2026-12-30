// Starlink-vakt 0.9.9: toppen på «Nå» og de aktive boksene i hver del.
// Toppen: stor ping med det som er vanlig hos deg og i Norge, grafen for den siste timen, og fem tall.
// Boksene: fire per del. Et trykk åpner kortene som hører til, og de er de samme som før. Kortene ligger fortsatt rett
// under #oversikt, så fanene, «Tilpass» og festede kort virker som før.
// Alt leses fra programmet på maskinen. Ingenting sendes herfra. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, rot = $('oversikt'), NS = 'http://www.w3.org/2000/svg';
  var s = null, serie = null, sist = 0;
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function sv(t, a) { var e = document.createElementNS(NS, t); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); return e; }
  function sett(e, t) { if (e && e.textContent !== t) e.textContent = t; }
  function k(x, d) { return Number(x).toFixed(d || 0).replace('.', ','); }
  function to(x) { return (x < 10 ? '0' : '') + x; }
  function kl(t) { var x = new Date(t * 1000); return to(x.getHours()) + '.' + to(x.getMinutes()); }
  function dag(t) { var x = new Date(t * 1000), m = new Date(); m.setHours(0, 0, 0, 0); return x >= m ? 'i dag' : m - x <= 864e5 ? 'i går' : x.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }); }
  function tid(x) {
    x = Math.round(x); if (x < 60) return x + ' sek'; if (x < 3600) return Math.floor(x / 60) + ' min' + (x < 600 && x % 60 ? ' ' + x % 60 + ' sek' : '');
    if (x < 86400) return Math.floor(x / 3600) + ' t ' + Math.floor(x % 3600 / 60) + ' min'; var d = Math.floor(x / 86400); return d + (d === 1 ? ' dag' : ' dager');
  }
  function gb(x) { x /= 1e9; return x >= 1000 ? k(x / 1000, 2) + ' TB' : (x >= 100 ? k(x, 0) : k(x, 1)) + ' GB'; }
  function gbt(x) { x /= 1e9; return x >= 100 ? k(x, 0) : k(x, 1); }
  function mb(x) { return x < 10 ? k(x, 1) : k(x, 0); }
  function pst(x) { return k(Math.floor(x * 100) / 100, x >= 100 ? 0 : 2); }
  function andel(x) { return x > 0 && x < 1 ? 'under 1 %' : Math.round(x) + ' %'; }
  function flere(n, en, fl) { return n + ' ' + (n === 1 ? en : fl); }
  function les(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
  function husket(n, std) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? std : v; } catch (e) { return std; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) { /* fullt eller sperret */ } }
  function siste(f, n) { var v = window.vaktSerie(f, n || 15); return v.length ? v[v.length - 1] : -1; }
  function nett() { return ((s && s.status) || {}).nett || (s && s.nett) || 'sl'; }
  function erSl() { return nett() === 'sl' || !!(s && s.lokal && s.lokal.dish); }
  function dish() { return s && s.lokal && s.lokal.dish; }
  function synlig() { return !document.hidden && !!$('f-scene').offsetParent; }
  function gruppe() { return !erSl() && ((s.sammen && s.sammen.andre) || []).filter(function (x) { return x.kode === nett(); })[0] || null; }
  function vanligPing() { var e = s.egen7, p = s.ping_snitt && s.ping_snitt.dogn; return e && e.ping > 0 ? e.ping : p && p.a > 0 ? p.a : 0; }
  function vanligFart() { var f = s.fart7, b = window.vaktAbo && window.vaktAbo.brukt; return { ned: b && b.kap_ned > 0 ? b.kap_ned : f && f.ned > 0 ? f.ned : 0, opp: b && b.kap_opp > 0 ? b.kap_opp : f && f.opp > 0 ? f.opp : 0 }; }

  // Hvor mye av linja huset har brukt, time for time det siste døgnet. Prosent av det linja vanligvis gir ned.
  function linjebruk() {
    var a = window.vaktAbo, kap = vanligFart().ned; if (!a || !kap) return null;
    var na = Date.now() / 1000, t0 = Math.floor(na / 3600) * 3600 - 23 * 3600, per = {}, v = [], b = 0, sek = 0, maks = -1, mt = 0;
    (a.timer || []).forEach(function (x) { if (x.t >= t0 && x.s > 0) per[x.t] = x; });
    for (var i = 0; i < 24; i++) { var x = per[t0 + i * 3600], p = x ? x.ned * 8 / 1e6 / x.s / kap * 100 : -1; v.push(p); if (x) { b += x.ned * 8 / 1e6; sek += x.s; if (x.s >= 600 && p > maks) { maks = p; mt = x.t; } } }
    return sek < 600 ? null : { v: v, t0: t0, snitt: b / sek / kap * 100, maks: maks, kl: mt };
  }

  // ---------- Toppen ----------
  var time = null, timeHentet = 0;
  function hentTime() {
    if (!synlig() || !s || !s.godtatt || s.fraLager || Date.now() - timeHentet < 30000) return; timeHentet = Date.now();
    les('/api/linje?f=a&p=1t').then(function (d) { time = d && d.ok ? d : null; tegnTime(); }).catch(function () { timeHentet = Date.now() - 20000; });
  }
  var TP = [], TM = 60;
  function forste() { return window.vaktForste ? window.vaktForste(s) : null; }
  function akse(f) { // den første timen går aksen fra du startet, ikke fra en time siden
    var x = document.querySelectorAll('.nt-x span'), kort = f && time && time.fra < f.t; if (kort) time.fra = f.t;
    sett(document.querySelector('.nt-graf p b'), f && time && time.fra >= f.t ? 'Svartid (ping) siden start' : 'Svartid (ping) siste time'); if (f && time && time.fra >= f.t) { sett(x[0], 'Startet kl. ' + kl(f.t)); sett(x[1], ''); } else { sett(x[0], 'For en time siden'); sett(x[1], '30 min siden'); }
  }
  function tegnTime() {
    akse(forste()); var p = ((time && time.p) || []).filter(function (q) { return q[0] >= time.fra - (time.steg || 60); }); TP = p;
    ['nt-y1', 'nt-y2', 'nt-hoy'].forEach(function (x) { $(x).hidden = p.length < 2; });
    if (p.length < 2) { $('nt-strek').setAttribute('d', ''); $('nt-flate').setAttribute('d', ''); sett($('nt-norge'), 'kommer etter noen minutter med målinger'); return; }
    var v = p.map(function (q) { return q[1]; }), hoy = Math.max.apply(null, v), lav = Math.min.apply(null, v), qh = v.indexOf(hoy), n = (time.brudd || []).length;
    TM = [20, 30, 40, 60, 80, 100, 150, 200, 300, 500, 1000, 2000].filter(function (x) { return x >= hoy * 1.25; })[0] || hoy * 1.25;
    var X = function (t) { return Math.max(0, Math.min(800, (t + (time.steg || 60) / 2 - time.fra) / (time.til - time.fra) * 800)); }, Y = function (y) { return 112 - y / TM * 112; }, d = '', fl = '', fra = 0;
    p.forEach(function (q, i) {
      var ny = !i || q[0] - p[i - 1][0] > (time.steg || 60) * 1.5, xy = X(q[0]).toFixed(1) + ' ' + Y(q[1]).toFixed(1);
      if (ny) { if (i) fl += 'L' + X(p[i - 1][0]).toFixed(1) + ' 112L' + fra + ' 112Z'; fra = X(q[0]).toFixed(1); }
      d += (ny ? 'M' : 'L') + xy; fl += (ny ? 'M' : 'L') + xy;
    });
    fl += 'L' + X(p[p.length - 1][0]).toFixed(1) + ' 112L' + fra + ' 112Z';
    $('nt-strek').setAttribute('d', d); $('nt-flate').setAttribute('d', fl);
    var g = $('nt-brudd'); g.textContent = ''; (time.brudd || []).forEach(function (b) { var a = (b[0] - time.fra) / (time.til - time.fra) * 800, w = Math.max(4, b[1] / (time.til - time.fra) * 800); g.appendChild(sv('rect', { x: Math.max(0, a).toFixed(1), y: 0, width: w.toFixed(1), height: 112 })); });
    sett($('nt-y1'), k(TM) + ' ms'); sett($('nt-y2'), k(TM / 2) + ' ms'); $('nt-y1').style.top = '0px'; $('nt-y2').style.top = '92px';
    var h = $('nt-hoy'); sett(h, k(hoy) + ' ms'); h.style.top = Math.max(18, Y(hoy) * 184 / 112 - 6) + 'px'; h.style.left = Math.max(4, Math.min(96, X(p[qh][0]) / 8)) + '%';
    sett($('nt-norge'), 'mellom ' + k(lav) + ' og ' + k(hoy) + ' ms, ' + (n ? flere(n, 'brudd', 'brudd') : 'ingen brudd'));
  }
  $('nt-fl').addEventListener('pointermove', function (e) {
    if (TP.length < 2) return; var r = $('nt-fl').getBoundingClientRect(), t = time.fra + (e.clientX - r.left) / r.width * (time.til - time.fra), b = TP[0];
    TP.forEach(function (q) { if (Math.abs(q[0] - t) < Math.abs(b[0] - t)) b = q; });
    var x = Math.max(0, Math.min(100, (b[0] + 30 - time.fra) / (time.til - time.fra) * 100)); $('nt-kors').hidden = $('nt-tip').hidden = false; $('nt-kors').style.left = x + '%'; $('nt-tip').style.left = Math.max(9, Math.min(91, x)) + '%'; sett($('nt-tip'), 'Kl. ' + kl(b[0]) + ': ' + k(b[1]) + ' ms');
  });
  $('nt-fl').addEventListener('pointerleave', function () { $('nt-kors').hidden = $('nt-tip').hidden = true; });

  function pingNaa() { // under spoling: minuttet du ser på. Hviler målingen lenger enn 15 sekunder, brukes siste svar.
    var n = s.naa || {}, stille = s.fraLager || s.pause; if (window.vaktSpol) return window.vaktSpol.verdi('a'); if (stille) return -1; var p = siste('a');
    return p >= 0 ? p : n.Tid && Date.now() / 1000 - n.Tid < 2 * (s.ping_hver || 5) + 5 && !n.Brudd ? n.A || n.B || -1 : -1;
  }
  function visPing() {
    var p = pingNaa();
    if ((s.naa || {}).Brudd && !window.vaktSpol) p = -1; // under et brudd finnes det ingen svartid
    sett($('nt-ping'), p > 0 ? k(p) : '–'); $('nt-ping').classList.toggle('uten-tall', !(p > 0));
    var v = forste() ? 0 : vanligPing(), r = s.sammen && s.sammen.radar && s.sammen.radar.norge, g = gruppe(), l2 = '';
    if (window.vaktSpol) l2 = ''; else if (erSl()) l2 = r && r.ping > 0 ? 'Snitt målinger Norge siste time: ' + k(r.ping) + ' ms' : s.sammen && s.sammen.norge && s.sammen.norge.ping > 0 ? 'Vanlig i Norge siste 7 dager: ' + k(s.sammen.norge.ping) + ' ms' : '';
    else if (g && g.ping > 0) l2 = 'Andre på ' + g.navn.toLowerCase() + ': ' + k(g.ping) + ' ms';
    var u = $('nt-ping-u'), sum = v + l2 + !!window.vaktSpol; if (u.getAttribute('data-sum') === sum) return; u.setAttribute('data-sum', sum); u.textContent = '';
    u.appendChild(document.createTextNode((window.vaktSpol ? 'Svartid da.' : 'Svartid nå.') + (v ? ' Vanlig her: ' + k(v) + ' ms' : ''))); if (l2) { u.appendChild(el('br')); u.appendChild(document.createTextNode(l2)); }
  }

  // Hvorfor mangler farten til andre? Enten er de for få, eller så har vi ikke fått noe svar.
  function utenAndre(navn) { var a = s.sammen && s.sammen.andre_plan, f = s.fart7; if (s.deler === false) return 'Vises når du deler målingene'; if (!a || a.plan !== s.plan) return 'Kommer etter første sending'; return a.ned > 0 && !(f && f.ned > 0) ? 'Kommer etter første hastighetstest' : 'For få andre på ' + navn + ' ennå'; }
  // Sammenligningen av fart gjelder alltid samme abonnement. Uten valgt abonnement sies det, i stedet for å gjette.
  function fartMot() {
    var f = s.fart7, g = gruppe(), a = s.sammen && s.sammen.andre_plan, navn = window.vaktPlanNavn(s.plan);
    if (!erSl()) return f && f.ned > 0 ? 'Vanlig hos deg: ' + k(f.ned) : g && g.ned > 0 ? 'Andre på ' + g.navn.toLowerCase() + ': ' + k(g.ned) : '';
    if (!navn) return 'Velg abonnement for å sammenligne';
    if (!a || a.plan !== s.plan) return f && f.ned > 0 ? 'Vanlig hos deg: ' + k(f.ned) + ' / ' + k(f.opp) : '';
    return a.ned > 0 ? 'Andre på ' + navn + ' siste ' + (a.dogn ? 'døgn' : '30 dager') + ': ' + k(a.ned) + '\u00a0/\u00a0' + k(a.opp || 0) : 'For få andre på ' + navn + ' ennå';
  }
  var felt = {};
  // et felt: [nøkkel, tittel, ned, opp eller null, enhet, note, prosent til streken]
  function visTall(l) {
    var boks = $('nt-tall'), sum = l.map(function (x) { return x[0]; }).join();
    if (boks.getAttribute('data-sum') !== sum) {
      boks.setAttribute('data-sum', sum); boks.textContent = ''; felt = {};
      l.forEach(function (x) { var d = el('div'), o = { h: el('h3'), b: el('b'), p: el('p') }; d.appendChild(o.h); d.appendChild(o.b); d.appendChild(o.p); if (x[6] !== undefined) { o.m = el('span', 'nt-bruk'); o.i = o.m.appendChild(el('i')); o.p.appendChild(o.m); } o.t = o.p.appendChild(el('span')); boks.appendChild(d); felt[x[0]] = o; });
    }
    l.forEach(function (x) {
      var o = felt[x[0]], n = JSON.stringify(x); if (o.sum === n) return; o.sum = n; sett(o.h, x[1]); sett(o.t, x[5]); o.b.textContent = '';
      if (x[3] == null) o.b.textContent = x[2]; else [['↓', x[2], 'ned'], ['↑', x[3], 'opp']].forEach(function (y) { var p = el('s', '', y[0]); p.title = y[2]; o.b.appendChild(p); o.b.appendChild(el('span', '', y[1])); });
      if (x[4]) o.b.appendChild(el('small', '', x[4])); if (o.i) o.i.style.width = Math.max(0, Math.min(100, x[6])) + '%';
    });
  }
  function skjult() { return !!s && !s.fraLager && s.ser_bruk === false; } // forbruket holdes tilbake for denne enheten
  function brukNaa() { var a = erSl() && dish(), n = siste(a ? 'ned' : 'pcn'), o = siste(a ? 'opp' : 'pco'); if (a && n < 0 && !skjult()) { n = a.ned || 0; o = a.opp || 0; } return { ned: s.fraLager || s.pause ? -1 : n, opp: s.fraLager || s.pause ? -1 : o, hus: !!a }; }
  // Når døgnet spilles av, viser feltene minuttet du ser på, ikke det som gjelder nå.
  function visSpolt() {
    var S = window.vaktSpol, V = function (f) { return S.verdi(f); }, l = [], ms = function (f, n, u) { var x = V(f); l.push([f, n, x > 0 ? k(x, x < 10 ? 1 : 0) : '–', null, x > 0 ? ' ms' : '', x > 0 ? u : 'Ikke målt da']); };
    if (erSl()) l.push(['bruk', 'Hele huset brukte da', V('ned') < 0 ? '–' : mb(V('ned')), V('ned') < 0 ? null : mb(Math.max(0, V('opp'))), V('ned') < 0 ? '' : 'Mbit/s', V('ned') < 0 ? 'Ikke målt da' : 'Snitt for den timen']);
    ms('rut', 'Ping til ruteren', 'Turen hjemme i huset'); if (erSl()) ms('pop', 'Ping til bakkestasjonen', 'Målt av antennen selv');
    var t = V('tap'); l.push(['tap', 'Pakketap', t >= 0 ? k(t, 1) + ' %' : '–', null, '', t < 0 ? 'Ikke målt da' : t > 0 ? 'I det minuttet' : 'Alt kom fram']); visTall(l);
  }
  // Den første timen: det som er kjent med en gang. Resten av tallene trenger et døgn.
  function visForste() {
    var f = s.siste_fart, d = dish(), w = (s.lokal || {}).wifi, l = [], r = (s.lokal || {}).ruter_ms;
    l.push(['fart1', 'Første hastighetstest', f ? k(f.ned) : '–', f ? k(f.opp) : null, f ? 'Mbit/s' : '', f ? fartMot() : (s.status || {}).fart_kjorer ? 'Tester nå' : 'Kommer om et øyeblikk']);
    if (erSl()) l.push(['ant1', 'Antennen', d && d.hindring != null ? k(Math.max(0, 100 - d.hindring), d.hindring > 0 && d.hindring < 1 ? 2 : 1) : '–', null, d && d.hindring != null ? ' % fri sikt' : '', !d ? 'Får ikke lest antennen' : d.hindring == null ? 'Sikten er ikke målt ennå' : { godt: 'God sikt mot himmelen', middels: 'Litt i veien', daarlig: 'Mye i veien' }[window.vaktGrense.hindring(d.hindring)] || '']);
    if (w && w.signal) l.push(['wifi1', 'Wi-Fi på denne PC-en', String(w.signal), null, ' %', [w.baand, { godt: 'Godt signal', middels: 'Middels signal', daarlig: 'Svakt signal' }[window.vaktGrense.wifi(w.signal)]].filter(Boolean).join('. ')]);
    if (!erSl() || !(w && w.signal)) l.push(['rut1', 'Ping til ruteren', r > 0 ? k(r, r < 10 ? 1 : 0) : '–', null, r > 0 ? ' ms' : '', 'Turen hjemme i huset']);
    visTall(l);
  }
  function visTopp() {
    if (window.vaktSpol) { visSpolt(); return; }
    if (forste()) { visForste(); return; }
    var f = s.siste_fart, b = brukNaa(), v = vanligFart(), d = window.vaktData, V = window.vaktVinduer, a = window.vaktAbo, lb = linjebruk(), sl = erSl(), l = [];
    l.push(['fart', 'Siste hastighetstest' + (f ? ', ' + dag(f.t) + ' kl. ' + kl(f.t) : ''), f ? k(f.ned) : '–', f ? k(f.opp) : null, f ? 'Mbit/s' : '', f ? fartMot() : 'Trykk «Hastighetstest»']);
    var bn = b.ned < 0 ? (b.hus && skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : '') : v.ned > 0 ? andel(b.ned / v.ned * 100) + ' av linja ned, ' + (v.opp > 0 ? andel(Math.max(0, b.opp) / v.opp * 100) : '–') + ' opp.' + (lb ? ' Siste døgn: ' + andel(lb.snitt) + ' i snitt' : '') : 'Andelen av linja kommer etter første hastighetstest';
    l.push(['bruk', b.hus ? 'Hele huset bruker nå' : s.kan_endre === false && !s.fraLager ? 'Maskinen med Linjevakt bruker nå' : 'Denne PC-en bruker nå', b.ned < 0 ? '–' : mb(b.ned), b.ned < 0 ? null : mb(Math.max(0, b.opp)), b.ned < 0 ? '' : 'Mbit/s', bn, b.ned > 0 && v.ned > 0 ? b.ned / v.ned * 100 : 0]);
    if (sl) {
      var m30 = 0, o30 = 0, nd = 0; ((a && a.dager) || []).slice(-30).forEach(function (x) { m30 += x.ned; o30 += x.opp; nd++; });
      l.push(['data', 'Data på Starlink i dag', d && d.ned >= 0 ? gbt(d.ned) : '–', d && d.ned >= 0 ? gbt(d.opp) : null, d ? 'GB' : '', skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : !dish() && !d ? 'Kommer når antennen er lest' : 'Hele huset.' + (V && V.igaar > 0 ? ' I går: ' + gb(V.igaar) + ' til sammen' : '')]);
      l.push(['mnd', 'Data på Starlink siste måned', nd ? gbt(m30) : '–', nd ? gbt(o30) : null, nd ? 'GB' : '', nd ? 'Hele huset, siste ' + (nd < 30 ? flere(nd, 'dag', 'dager') : '30 dager') : skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : 'Kommer etter første dag']);
    } else {
      var ps = s.ping_snitt && s.ping_snitt.dogn, b30 = V && V.brudd30;
      l.push(['pd', 'Ping siste døgn', ps && ps.a > 0 ? k(ps.a) : '–', null, ps && ps.a > 0 ? ' ms' : '', gruppe() && gruppe().ping > 0 ? 'Andre på ' + gruppe().navn.toLowerCase() + ': ' + k(gruppe().ping) + ' ms' : 'Mot Cloudflare']);
      l.push(['b30', 'Brudd siste 30 dager', b30 ? String(b30.antall) : '–', null, '', b30 ? b30.antall ? tid(b30.ute) + ' til sammen' : 'Ingen brudd' : '']);
    }
    var o = s.oppetid || {}, na = Date.now() / 1000, br = ((serie && serie.alle_brudd) || []).filter(function (x) { return x.s > na - 86400 && !x.plan; }), ute = br.reduce(function (x, y) { return x + y.d; }, 0);
    l.push(['oppe', 'Oppe siste døgn', o.d1 != null && o.d1 >= 0 ? pst(o.d1) + ' %' : '–', null, '', !serie ? '' : br.length ? flere(br.length, 'brudd', 'brudd') + ', ' + tid(ute) : 'Ingen brudd']);
    visTall(l);
  }

  // ---------- Små grafer i boksene ----------
  function strek(v) { // kurve
    v = v.filter(function (x) { return x >= 0; }); if (v.length < 3) return null;
    var a = Math.min.apply(null, v), b = Math.max.apply(null, v), h = b - a || 1, q = v.map(function (x, i) { return (i * 200 / (v.length - 1)).toFixed(1) + ' ' + (38 - (x - a) / h * 30).toFixed(1); }).join('L');
    var g = sv('svg', { 'class': 'bx-graf', viewBox: '0 0 200 44', preserveAspectRatio: 'none', 'aria-hidden': 'true' }); g.appendChild(sv('path', { d: 'M' + q + 'L200 44L0 44Z', 'class': 'fl' })); g.appendChild(sv('path', { d: 'M' + q, 'class': 'st' })); return g;
  }
  function soyler(v, farge) { // stolper. farge(x, i) gir klassen
    if (!v.length) return null; var m = Math.max.apply(null, v.concat(0.0001)), w = 200 / v.length, l = Math.min(6, w * 0.25), g = sv('svg', { 'class': 'bx-graf', viewBox: '0 0 200 44', preserveAspectRatio: 'none', 'aria-hidden': 'true' });
    v.forEach(function (x, i) { var h = x < 0 ? 1 : Math.max(2, x / m * 36); g.appendChild(sv('rect', { x: (i * w + l / 2).toFixed(1), y: (44 - h).toFixed(1), width: (w - l).toFixed(1), height: h.toFixed(1), 'class': x < 0 ? 'tom' : farge ? farge(x, i) : x === m ? 'hoyest' : '' })); }); return g;
  }
  function maaler(x) { var e = el('span', 'bx-maal'), i = e.appendChild(el('i')); i.style.width = Math.max(2, Math.min(100, x)) + '%'; return e; }
  function prikker(a, b) { var e = el('span', 'bx-prikk'); for (var i = 0; i < b; i++) e.appendChild(el('i', i < a ? '' : 'nei')); return e; }
  function hver(v, n) { if (v.length <= n) return v; var u = [], w = v.length / n; for (var i = 0; i < n; i++) { var d = v.slice(Math.floor(i * w), Math.floor((i + 1) * w)); u.push(d.reduce(function (a, b) { return a + b; }, 0) / d.length); } return u; }

  // ---------- Boksene ----------
  // les() gir { v: tall, e: enhet, u: linja under, g: grafen, n: navnet hvis det skifter }. kort: det som åpnes under.
  // vis: hvilken del av antennekortet som hører til boksen. f: hva den store grafen viser.
  var BOKS = {
    linja: [
      { n: 'Ping nå', f: 'a', kort: ['.rk-graf', '.rk-maal'], les: function () { var p = window.vaktSpol ? siste('a') : pingNaa(), v = vanligPing(); return { v: p > 0 ? k(p) : '–', e: p > 0 ? 'ms' : '', u: v ? 'Vanlig ' + k(v) + ' ms' : 'Mot Cloudflare', g: strek(hver(window.vaktSerie('a', 900), 40)) }; } },
      { n: 'Jitter og pakketap', f: 'jit', kort: ['.rk-graf', 'domkort', 'linjanaakort'], les: function () { var j = siste('jit', 30), t = siste('tap', 30); return { v: j >= 0 ? k(j) : '–', e: j >= 0 ? 'ms' : '', u: t >= 0 ? k(t, 1) + ' % av pakkene går tapt' : 'Kommer om et minutt', g: strek(hver(window.vaktSerie('jit', 900), 40)) }; } },
      { n: 'Huset bruker nå', f: 'ned', f2: 'pcn', kort: ['.rk-graf', 'hendkort'], les: function () { var b = brukNaa(), v = vanligFart().ned; return { n: b.hus ? 'Huset bruker nå' : 'PC-en bruker nå', v: b.ned < 0 ? '–' : mb(b.ned), e: b.ned < 0 ? '' : 'Mbit/s ned', u: b.ned >= 0 && v ? andel(b.ned / v * 100) + ' av det vanlige hos deg' : b.hus && skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : 'Fra ' + (b.hus ? 'antennen' : 'denne maskinen'), g: strek(hver(window.vaktSerie(b.hus ? 'ned' : 'pcn', 900), 40)) }; } },
      { n: 'Klar for', kort: ['videokort'], les: function () { var K = (window.vaktVinduer || {}).klar || {}, nede = (s.naa || {}).Brudd && !s.pause, l = [K.samtale, K.film, K.spill], n = l.filter(function (x) { return x === 'ja' || x === 'greit'; }).length, m = l.filter(Boolean).length; if (nede) n = 0; return { v: m ? n + ' av ' + m : '–', e: '', u: m ? 'Videosamtale' + (K.film ? ', film i 4K' : '') + ' og spill' : 'Kommer om noen minutter', g: m ? prikker(n, m) : null }; } }
    ],
    antennen: [
      { n: 'Fri sikt', vis: 'sikt', kort: ['antkort'], les: function () { var d = dish(); if (!d || d.hindring == null) return { v: '–', e: '', u: d ? 'Ikke målt ennå' : 'Får ikke lest antennen' }; var f = Math.max(0, 100 - d.hindring); return { v: k(f, f < 100 && f > 99 ? 2 : 1), e: '%', u: d.hindret_naa ? 'Noe står i veien nå' : d.hindring > 0 ? k(d.hindring, d.hindring < 1 ? 2 : 1) + ' % av tiden er noe i veien' : 'Ingenting i veien', g: maaler(f) }; } },
      { n: 'Strøm nå', vis: 'strom', kort: ['antkort', 'kostkort'], les: function () { var h = (s.lokal || {}).hist || {}, st = s.strom, w = siste('watt', 60); if (!(w > 0)) w = h.watt || 0; return { v: w > 0 ? k(w) : '–', e: w > 0 ? 'W' : '', u: st && st.kr_norge > 0 ? 'Ca. ' + k(st.kr_norge) + ' kr i måneden, ' + k(aarKr(st)) + ' kr i året' : 'Kostnaden kommer når forbruket er målt', g: strek(hver(window.vaktSerie('watt', 900), 40)) }; } },
      { n: 'Helse', vis: 'start', kort: ['antkort', 'antnaakort', 'flis-ant', 'fwnyttkort', 'vinterkort'], les: function () { var d = dish(); if (!d) return { v: '–', e: '', u: 'Får ikke lest antennen' }; var feil = d.sperre || d.aarsak, n = (d.varsler || []).filter(function (x) { return x !== 'is_heating' && x !== 'is_power_save_idle'; }).length; return { v: feil ? 'Ikke på nett' : n ? 'Se her' : 'God', e: '', u: n ? flere(n, 'melding', 'meldinger') + ' fra antennen' : d.oppe > 0 ? 'Har stått på i ' + tid(d.oppe) : 'Ingen meldinger fra antennen', g: d.signal > 0 ? maaler(d.signal) : null }; } },
      { n: 'Årsak til brudd', vis: 'merket', kort: ['antkort'], les: function () {
        var V = window.vaktVinduer, N = { hindring: 'noe sto i veien', nett: 'Starlink-nettet', antenne: 'antennen selv', lokal: 'hjemmenettet', ute: 'utenfor huset' }, t = {}, l = ((serie && serie.alle_brudd) || []).filter(function (x) { return !x.plan; }), best = '';
        l.forEach(function (x) { if (N[x.k]) t[x.k] = (t[x.k] || 0) + 1; }); Object.keys(t).forEach(function (x) { if (!best || t[x] > t[best]) best = x; });
        var n = V && V.brudd30 ? V.brudd30.antall : l.length; return { v: serie ? String(n) : '–', e: serie ? 'brudd' : '', u: best ? 'Siste 30 dager. Oftest: ' + N[best] : n ? 'Årsaken er ukjent' : 'Ingen brudd', g: best ? soyler(Object.keys(t).map(function (x) { return t[x]; }).sort(function (a, b) { return b - a; })) : null };
      } }
    ],
    hjemme: [
      { n: 'Data i dag', sl: true, kort: ['datakort'], les: function () { var d = window.vaktData, V = window.vaktVinduer; return { v: d && d.ned >= 0 ? gbt(d.ned + d.opp) : '–', e: d ? 'GB' : '', u: skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : V && V.igaar > 0 ? 'I går ' + gb(V.igaar) : 'Ned og opp til sammen', g: soyler(dagsTimer()) }; } },
      { n: 'Linja i bruk siste døgn', sl: true, kort: ['abokort'], les: function () { var b = linjebruk(); return b ? { v: b.snitt < 1 ? 'Under 1' : k(b.snitt), e: '% i snitt', u: b.maks >= 0 ? 'Mest kl. ' + kl(b.kl).slice(0, 2) + ': ' + andel(b.maks) : '', g: soyler(b.v) } : { v: '–', e: '', u: skjult() ? 'Vises bare på maskinen Linjevakt kjører på' : vanligFart().ned ? 'Kommer når antennen har vært lest en stund' : 'Kommer etter første hastighetstest' }; } },
      { n: 'Wi-Fi', kort: ['wifikort'], les: function () { var w = (s.lokal || {}).wifi, W = ((window.vaktVinduer || {}).wifi || []).map(function (x) { return x[1]; }); return w && w.signal ? { n: 'Wi-Fi', v: String(w.signal), e: '%', u: [w.baand, w.fart ? w.fart + ' Mbit/s' : ''].filter(Boolean).join(', '), g: strek(W) || maaler(w.signal) } : { n: 'Kobling', v: s.lokal_paa === false ? 'Av' : w && w.ukjent ? 'Wi-Fi' : 'Kabel', e: '', u: s.lokal_paa === false ? 'Hjemmenettet måles ikke' : w && w.ukjent ? 'Signalet kan ikke leses' : 'Eller ukjent tilkobling' }; } },
      { n: 'Enheter', kort: ['enhnaakort'], les: function () { var V = window.vaktVinduer, l = s.lokal || {}; return { v: V && V.enheter > 0 ? String(V.enheter) : '–', e: '', u: l.ruter_ms > 0 ? k(l.ruter_ms, l.ruter_ms < 10 ? 1 : 0) + ' ms til ruteren' : 'Se etter enheter under Nettet mitt', g: strek(hver(window.vaktSerie('rut', 900), 40)) }; } }
    ],
    dogn: [
      { n: 'Uten brudd i', kort: ['oppetidkort', 'tidslinjekort', 'bruddtidkort'], les: function () { var V = window.vaktVinduer, n = s.naa || {}, d = ((serie && serie.dager) || []).slice(-30); if (n.Brudd && !s.pause && !s.fraLager) return { v: 'Brudd nå', e: '', u: n.BruddFra ? 'Siden kl. ' + kl(n.BruddFra) : '' }; return { v: V && V.rolig.naa >= 60 ? tid(V.rolig.naa) : '–', e: '', u: V && V.oppe.d30 != null ? 'Oppe ' + pst(V.oppe.d30) + ' % siste 30 dager' : 'Kommer etter første minutt', g: d.length ? soyler(d.map(function (x) { return !x.min ? -1 : x.brudd ? Math.sqrt(x.brudd) + 3 : 2; }), function (x) { return x > 2 ? 'gul' : 'ok'; }) : null }; } },
      { n: 'Ping siste døgn', kort: ['pdkort', 'monsterkort'], les: function () { var t = pingTimer().filter(function (x) { return x.v > 0; }), p = s.ping_snitt && s.ping_snitt.dogn, l = t.map(function (x) { return x.v; }); return { v: p && p.a > 0 ? k(p.a) : '–', e: p && p.a > 0 ? 'ms' : '', u: l.length > 2 ? 'Roligste time ' + k(Math.min.apply(null, l)) + ', travleste ' + k(Math.max.apply(null, l)) : 'Kommer etter noen timer', g: strek(l) }; } },
      { n: 'Siste hastighetstest', kort: ['flisene'], les: function () { var f = s.siste_fart, l = ((serie && serie.fart) || []).slice(-7).map(function (x) { return x.ned; }); return { v: f ? k(f.ned) : '–', e: f ? 'ned, ' + k(f.opp) + ' opp' : '', u: f ? fartMot() : 'Ingen test ennå', g: l.length > 1 ? soyler(l) : null }; } },
      { n: 'Natta og uka', kort: ['.rk-vinduer', 'fortellkort', 'ukekort'], les: function () { var V = window.vaktVinduer, n = V && V.natt, d = ((window.vaktAbo || {}).dager || []).slice(-7).map(function (x) { return x.ned; }), sum = d.reduce(function (a, b) { return a + b; }, 0); return { v: !n || n.maalt < 30 ? '–' : n.antall ? flere(n.antall, 'brudd', 'brudd') : 'Rolig natt', e: '', u: erSl() && sum > 0 ? gb(sum) + ' lastet ned på ' + flere(d.length, 'dag', 'dager') : V && V.brudd7 ? V.brudd7.antall ? V.brudd7.antall + ' brudd siste 7 dager' : 'Ingen brudd siste 7 dager' : '', g: erSl() && d.length > 1 ? soyler(d) : null }; } }
    ],
    norge: [
      { n: 'Du mot andre', kort: ['dumotkort', 'samkort'], les: function () { var p = window.vaktPlass, g = gruppe(), v = vanligPing(); if (g && g.ping > 0) return { v: v ? k(v) : '–', e: v ? 'ms' : '', u: 'Andre på ' + g.navn.toLowerCase() + ': ' + k(g.ping) + ' ms' }; if (!erSl()) return { v: '–', e: '', u: 'For få andre med samme nett ennå' }; return p ? { v: String(window.vaktAvTi(p.p)), e: 'av 10', u: 'har høyere ping enn deg', g: prikker(window.vaktAvTi(p.p), 10) } : { v: '–', e: '', u: s.deler === false ? 'Vises når du deler målingene' : 'Kommer etter 3 timer med målinger' }; } },
      { n: 'Uten brudd nå', kort: ['norgenaakort', 'radarkort'], les: function () { var r = s.sammen && s.sammen.radar && s.sammen.radar.norge; return r && r.av > 0 ? { v: String(r.av - r.brudd), e: 'av ' + r.av, u: 'Linjer siste time', g: r.av <= 40 ? prikker(r.av - r.brudd, r.av) : maaler((r.av - r.brudd) / r.av * 100) } : { v: '–', e: '', u: s.deler === false ? 'Vises når du deler målingene' : 'Kommer etter første sending' }; } },
      { n: 'Fart per abonnement', sl: true, kort: ['plankort'], les: function () { var a = s.sammen && s.sammen.andre_plan, navn = window.vaktPlanNavn(s.plan), f = s.fart7, l = planer().map(function (x) { return x.ned; }).filter(function (x) { return x > 0; }); if (navn && a && a.plan === s.plan && a.ned > 0) return { n: 'Andre på ' + navn, v: k(a.ned), e: 'Mbit/s ned', u: f && f.ned > 0 ? 'Du: ' + k(f.ned) + ' Mbit/s' : 'Siste ' + (a.dogn ? 'døgn' : '30 dager'), g: soyler(l) }; return { v: l.length ? k(Math.min.apply(null, l)) + ' til ' + k(Math.max.apply(null, l)) : '–', e: l.length ? 'Mbit/s' : '', u: navn ? utenAndre(navn) : 'Velg abonnementet ditt', g: soyler(l) }; } },
      { n: 'Ping jorda rundt', kort: ['jordakort'], les: function () { var l = jorda && jorda.res ? Object.keys(jorda.res).map(function (x) { return { id: x, v: jorda.res[x] }; }).filter(function (x) { return x.v > 0; }).sort(function (a, b) { return a.v - b.v; }) : []; if (!l.length) return { v: '–', e: '', u: 'Måles én gang i døgnet' }; var r = (jorda.regioner || []).filter(function (x) { return x.id === l[0].id; })[0]; return { v: k(l[0].v), e: 'ms', u: 'Raskest: ' + (r ? r.navn : l[0].id), g: soyler(l.map(function (x) { return x.v; }), function (x, i) { return i ? '' : 'hoyest'; }) }; } }
    ]
  };
  var DELER = Object.keys(BOKS), aapen = husket('bokser', {}), bygd = null, jorda = null, jordaTid = 0;
  if (!aapen || typeof aapen !== 'object' || Array.isArray(aapen)) aapen = {};
  function kortet(x) { return x[0] === '.' ? rot.querySelector(':scope > ' + x) : $(x); }
  function dagsTimer() { var a = window.vaktAbo, m = new Date(); m.setHours(0, 0, 0, 0); var t0 = m / 1000, na = new Date().getHours(), per = {}, u = []; ((a && a.timer) || []).forEach(function (x) { per[x.t] = x.ned; }); for (var i = 0; i <= na; i++) u.push(per[t0 + i * 3600] || 0); return u; }
  function pingTimer() { var u = [], per = {}; ((serie && serie.dogn) || []).forEach(function (x) { if (!(x.a > 0)) return; var t = Math.floor(x.t / 3600) * 3600, p = per[t] || (per[t] = { t: t, s: 0, n: 0 }); p.s += x.a; p.n++; }); Object.keys(per).sort().slice(-24).forEach(function (t) { u.push({ t: +t, v: per[t].s / per[t].n }); }); return u; }
  function aarKr(st) { var x = new Date(), n = new Date(x.getFullYear(), x.getMonth() + 1, 0).getDate(); return Math.round(st.kr_norge / n * 365 / 10) * 10; }
  function planer() { // per abonnement: farten fra hastighetstestene, og pingen fra sammendraget
    var N = window.vaktNorge && window.vaktNorge.norge, o = (N && N.opp) || [], p = (s.sammen && s.sammen.planer) || [], u = {};
    p.forEach(function (x) { u[x.navn] = { navn: x.navn, n: x.n, ned: x.ned, ping: x.ping }; }); o.forEach(function (x) { var y = u[x.navn] || (u[x.navn] = { navn: x.navn, n: x.n }); if (x.ned > 0) y.ned = x.ned; y.opp = x.opp; });
    return Object.keys(u).map(function (x) { return u[x]; });
  }

  function bygg() { // boksene bygges når nettypen er kjent, og på nytt hvis den skifter
    var sl = erSl(); if (bygd === sl) return; bygd = sl;
    DELER.forEach(function (g) {
      var gammel = rot.querySelector('.bx[data-gr="' + g + '"]'); if (gammel) gammel.remove();
      if (g === 'antennen' && !sl) return;
      var l = BOKS[g].filter(function (x) { return sl || !x.sl; }), d = el('div', 'bx' + (g === 'antennen' ? ' sl-bare' : '')); d.setAttribute('data-side', 'oversikt'); d.setAttribute('data-gr', g); d.setAttribute('data-ant', l.length);
      BOKS[g].forEach(function (x) { x.b = null; });
      l.forEach(function (x, i) {
        x.i = i; var b = el('button', 'bk'); b.type = 'button'; x.b = b; x.en = b.appendChild(el('span', 'bk-navn', x.n)); x.ev = b.appendChild(el('b')); x.eu = b.appendChild(el('small', 'bk-under')); x.eg = null; x.sum = '';
        b.addEventListener('click', function () { velg(g, aapen[g] === i || aapen[g] == null && i === 0 ? -1 : i, true); }); d.appendChild(b);
      });
      if (rot.querySelector('[data-side="oversikt"].annen-fane')) d.classList.add('annen-fane');
      var h = $('del-' + g).closest('.delhode'); h.parentNode.insertBefore(d, h.nextSibling);
      velg(g, aapen[g] == null ? 0 : aapen[g], false);
    });
  }
  // Åpner én boks i delen og lukker de andre. -1 lukker alle. Valget huskes på denne maskinen.
  function velg(g, i, lagre) {
    var l = BOKS[g].filter(function (x) { return x.b; }); if (i >= l.length) i = 0;
    aapen[g] = i; if (lagre) husk('bokser', aapen);
    var aapne = i >= 0 ? l[i].kort : [];
    BOKS[g].forEach(function (x) { x.kort.forEach(function (n) { var e = kortet(n); if (e) e.classList.toggle('bx-lukket', aapne.indexOf(n) < 0); }); });
    l.forEach(function (x, j) { x.b.setAttribute('aria-expanded', String(j === i)); });
    if (g === 'antennen') $('antkort').setAttribute('data-vis', i >= 0 ? l[i].vis : '');
    if (g === 'linja' && i >= 0 && l[i].f && window.vaktVelg) window.vaktVelg(erSl() || !l[i].f2 ? l[i].f : l[i].f2);
    window.dispatchEvent(new Event('resize')); // grafene tegnes på nytt når de blir synlige
  }
  window.vaktBoks = function (g, i, aapne) { if (bygd == null) return; if (aapne && aapen[g] !== i) velg(g, i, false); };
  // En lenke til et kort i en lukket boks åpner boksen først, før siden ruller.
  function aapneFor(id) {
    if (bygd == null || !id) return; var m = document.getElementById(id), kort = m && m.closest('#oversikt > *'); if (!kort || !kort.classList.contains('bx-lukket') && kort.id !== 'antkort') return;
    DELER.forEach(function (g) { BOKS[g].filter(function (x) { return x.b; }).some(function (x) { if (!x.kort.some(function (n) { return kortet(n) === kort; })) return false; if (kort.id === 'antkort' && m !== kort && !m.closest('#ant-' + x.vis)) return false; if (kort.classList.contains('bx-lukket') || m !== kort) velg(g, x.i, false); return true; }); });
  }
  window.addEventListener('hashchange', function () { aapneFor(location.hash.slice(1)); }, true);
  document.addEventListener('click', function (e) { var a = e.target.closest && e.target.closest('[data-til],a[href^="#"]'); if (a) aapneFor(a.getAttribute('data-til') || a.getAttribute('href').slice(1)); }, true);

  function visBokser() {
    DELER.forEach(function (g) {
      if (rot.classList.contains('sk-' + g)) return;
      BOKS[g].forEach(function (x) {
        if (!x.b) return; var r = x.les(), nokkel = [r.n || x.n, r.v, r.e, r.u, r.g ? r.g.outerHTML : ''].join('|'); if (x.sum === nokkel) return; x.sum = nokkel;
        sett(x.en, r.n || x.n); x.ev.textContent = r.v; if (r.e) { x.ev.appendChild(document.createTextNode(' ')); x.ev.appendChild(el('small', '', r.e)); } sett(x.eu, r.u || '');
        if (x.eg) x.eg.remove(); x.eg = r.g || null; if (r.g) x.b.appendChild(r.g);
      });
    });
  }

  // ---------- Kortene som er nye i boksene ----------
  function rader(tb, l) { var sum = JSON.stringify(l); if (tb.getAttribute('data-sum') === sum) return; tb.setAttribute('data-sum', sum); tb.textContent = ''; l.forEach(function (r) { var tr = el('tr', r.min ? 'min' : ''); (r.c || r).forEach(function (c, i) { var t = el(i ? 'td' : 'th', '', c); if (!i) t.scope = 'row'; tr.appendChild(t); }); tb.appendChild(tr); }); }
  function stolper(boks, v, tekst, merke, navn) { // stolper med tall over og klokkeslett under
    var m = Math.max.apply(null, v.map(function (x) { return x.v; }).concat(0.0001)), sum = JSON.stringify(v); if (boks.getAttribute('data-sum') === sum) return; boks.setAttribute('data-sum', sum); boks.textContent = '';
    v.forEach(function (x, i) { var d = el('div', x.v > 0 && x.v === m ? 'hoyest' : ''), s1 = el('i'); d.appendChild(el('b', '', x.v > 0 ? tekst(x.v) : '')); s1.style.height = Math.max(2, Math.round(x.v / m * 84)) + 'px'; d.appendChild(s1); d.appendChild(el('span', '', merke(x, i))); d.title = 'Kl. ' + kl(x.t) + ': ' + tekst(x.v); boks.appendChild(d); });
    boks.setAttribute('aria-label', navn);
  }
  function visKort() {
    var a = window.vaktAbo, d = window.vaktData, V = window.vaktVinduer, st = s.strom, sl = erSl();
    // Data
    var m = new Date(); m.setHours(0, 0, 0, 0); var t0 = m / 1000, hh = function (x) { var h = new Date(x.t * 1000).getHours(); return h % 3 ? '' : to(h); };
    $('datakort').hidden = !sl || !a; if (sl && a) {
      stolper($('data-timer'), dagsTimer().map(function (x, i) { return { t: t0 + i * 3600, v: Math.round(x / 1e8) / 10 }; }), function (x) { return k(x, 1); }, hh, 'GB lastet ned time for time i dag');
      var dl = a.dager || [], ig = new Date(m - 432e5), ign = ig.getFullYear() + '-' + to(ig.getMonth() + 1) + '-' + to(ig.getDate()), gd = dl.filter(function (x) { return x.d === ign; })[0], sum = function (n, f) { return dl.slice(-n).reduce(function (x, y) { return x + y[f]; }, 0); }, r = [];
      if (d && d.ned >= 0) r.push(['I dag', gb(d.ned), gb(d.opp)]); if (gd) r.push(['I går', gb(gd.ned), gb(gd.opp)]); if (dl.length > 2) r.push(['Siste 7 dager', gb(sum(7, 'ned')), gb(sum(7, 'opp'))], ['Siste 30 dager', gb(sum(30, 'ned')), gb(sum(30, 'opp'))]);
      if (d && d.mnd_ned >= 0) r.push([new Date().toLocaleDateString('nb-NO', { month: 'long' }).replace(/^./, function (x) { return x.toUpperCase(); }) + ' så langt', gb(d.mnd_ned), gb(d.mnd_opp)]); rader($('data-rader'), r);
    }
    // Hva koster antennen?
    $('kostkort').hidden = !sl || !(st && st.kr_norge > 0 && st.kwh_mnd > 0); if (!$('kostkort').hidden) {
      var x = new Date(), nd = new Date(x.getFullYear(), x.getMonth() + 1, 0).getDate(), mn = x.toLocaleDateString('nb-NO', { month: 'long' }), kr = function (v) { return (v < 10 ? k(v, 1) : k(v)) + ' kr'; }, kwh = function (v) { return (v < 10 ? k(v, 1) : k(v)) + ' kWh'; }, pr = st.kr_norge / st.kwh_mnd, l = [];
      if (st.kwh_hittil > 0) l.push(['Hittil i ' + mn, kwh(st.kwh_hittil), kr(st.kwh_hittil * pr)]); l.push(['Hele ' + mn + ', anslag', 'ca. ' + kwh(st.kwh_mnd), 'ca. ' + kr(st.kr_norge)], ['Per år, anslag', 'ca. ' + kwh(Math.round(st.kwh_mnd / nd * 365 / 10) * 10), 'ca. ' + k(aarKr(st)) + ' kr']); rader($('kost-rader'), l);
      sett($('kost-tekst'), 'Regnet med Norgespris, ' + k(pr * 100) + ' øre per kWh med nettleie. Årsanslaget bygger på forbruket denne måneden, så det blir for høyt når snøsmeltingen har gått mye.');
    }
    // Ping time for time
    var pt = pingTimer(); $('pdkort').hidden = pt.length < 2; stolper($('pd-timer'), pt.map(function (q) { return { t: q.t, v: Math.round(q.v) }; }), function (q) { return k(q); }, hh, 'Ping i millisekunder, time for time det siste døgnet');
    if (pt.length > 1) { var hoy = pt.reduce(function (p, q) { return q.v > p.v ? q : p; }), lav = pt.reduce(function (p, q) { return q.v < p.v ? q : p; }); sett($('pdk-tekst'), 'Snitt i millisekunder for hver time. Lavest kl. ' + kl(lav.t).slice(0, 2) + ', høyest kl. ' + kl(hoy.t).slice(0, 2) + '.'); }
    // Hjemmenettet
    var lo = s.lokal || {}, er = []; er.push(['Enheter på nettet', V && V.enheter > 0 ? String(V.enheter) : 'Ikke søkt ennå']); er.push(['Ping til ruteren', lo.ruter_maate === 'stum' ? 'Ruteren svarer ikke på måling' : lo.ruter_ms > 0 ? k(lo.ruter_ms, lo.ruter_ms < 10 ? 1 : 0) + ' ms' : '–']); if (lo.wifi && lo.wifi.signal) er.push(['Wi-Fi på denne maskinen', lo.wifi.signal + ' %' + (lo.wifi.baand ? ' på ' + lo.wifi.baand : '')]);
    var ul = $('enhnaa-rader'), es = JSON.stringify(er); if (ul.getAttribute('data-sum') !== es) { ul.setAttribute('data-sum', es); ul.textContent = ''; er.forEach(function (q) { var li = el('li'); li.appendChild(el('span', '', q[0])); li.appendChild(el('b', '', q[1])); ul.appendChild(li); }); }
    // Fart per abonnement
    var pl = planer(), navn = window.vaktPlanNavn(s.plan), ap = s.sammen && s.sammen.andre_plan, f = s.fart7, c = function (v, e) { return v > 0 ? k(v) + e : '–'; };
    $('b-plan').hidden = !!navn || !s.kan_endre; rader($('plan-rader'), pl.map(function (q) { return { min: q.navn === navn, c: [q.navn + (q.navn === navn ? ' (ditt)' : ''), c(q.ned, ' Mbit/s'), c(q.opp, ' Mbit/s'), c(q.ping, ' ms'), String(q.n || 0)] }; }));
    sett($('plan-dom'), !navn ? 'Velg abonnementet ditt, så sammenlignes farten bare med andre som har det samme.' : f && f.ned > 0 && ap && ap.plan === s.plan && ap.ned > 0 ? 'Du får vanligvis ' + k(f.ned) + ' ned og ' + k(f.opp) + ' opp. Andre på ' + navn + ' fikk ' + k(ap.ned) + ' ned og ' + k(ap.opp || 0) + ' opp siste ' + (ap.dogn ? 'døgn' : '30 dager') + '. Bygger på ' + flere(ap.n, 'annen linje', 'andre linjer') + '.' : utenAndre(navn) + '.');
  }
  $('b-plan').addEventListener('click', function () { var g = $('ig-linje'); g.open = true; history.replaceState(null, '', '#ig-linje'); window.dispatchEvent(new HashChangeEvent('hashchange')); });

  function hentJorda() { if (!synlig() || !s || !s.godtatt || s.fraLager || Date.now() - jordaTid < 600000) return; jordaTid = Date.now(); les('/api/jorda').then(function (d) { jorda = d; }).catch(function () { jordaTid = Date.now() - 540000; }); }

  // ---------- Samlet ----------
  function vis() {
    if (!s) return; bygg(); if (!synlig()) return;
    visPing(); visTopp(); visBokser(); visKort(); hentTime(); hentJorda(); sist = Date.now();
  }
  document.addEventListener('vakt-status', function (e) { s = e.detail.s; vis(); });
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; vis(); });
  document.addEventListener('vakt-fane', vis); document.addEventListener('visibilitychange', vis);
  setInterval(function () { if (!s || !synlig() || document.body.classList.contains('hviler') && Date.now() - sist < 10000) return; visPing(); if (Date.now() - sist > 1900) vis(); }, 1000);
  document.addEventListener('vakt-spol', function () { if (s) { visPing(); visTopp(); } });
  tegnTime(); if (window.vaktSerien) serie = window.vaktSerien; if (window.vaktStatus) { s = window.vaktStatus; vis(); }
})();
