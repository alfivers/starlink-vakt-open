// Starlink-vakt 0.8.10: seks vinduer under målingene på forsiden, med to eller tre ting i hvert.
// Tallene kommer fra /api/vinduer og den vanlige statusen. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, rot = $('vinduer');
  var s = null, d = null, hentet = 0, henter = false, R = {}, varsel = null;
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function k(x, n) { return Number(x).toFixed(n).replace('.', ','); }
  function pst(x) { return k(Math.floor(x * 100) / 100, x >= 100 ? 0 : 2); } // rundes ned, så 99,996 ikke blir 100
  function gb(x) { return x >= 1e12 ? k(x / 1e12, 2) + ' TB' : x >= 1e9 ? k(x / 1e9, 1) + ' GB' : Math.round(x / 1e6) + ' MB'; }
  function to(x) { return (x < 10 ? '0' : '') + x; }
  function kl(t) { var x = new Date(t * 1000); return to(x.getHours()) + ':' + to(x.getMinutes()); }
  function tid(x) {
    x = Math.round(x); if (x < 60) return x + ' sek';
    if (x < 3600) return Math.floor(x / 60) + ' min' + (x < 600 && x % 60 ? ' ' + x % 60 + ' sek' : '');
    if (x < 86400) return Math.floor(x / 3600) + ' t ' + Math.floor(x % 3600 / 60) + ' min';
    var dg = Math.floor(x / 86400), t = Math.floor(x % 86400 / 3600); return dg + (dg === 1 ? ' dag' : ' dager') + (t && dg < 10 ? ' ' + t + ' t' : '');
  }
  function til(id) { var e = $(id); if (!e || e.hidden) id = 'statkort'; history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }

  // Hver ting er en knapp som åpner detaljene. Alt inni er tekst og enkle streker.
  function ting(boks, navn, tittel, maal, hint) {
    var b = el('button', 'vd'); b.type = 'button'; if (hint) b.title = hint;
    var o = { b: b, t: el('span', 'vd-navn', tittel), v: el('b'), m: el('span', 'vd-liten'), x: null };
    b.appendChild(o.t); b.appendChild(o.v); b.appendChild(o.m); b.addEventListener('click', function () { til(maal); });
    boks.appendChild(b); R[navn] = o; return o;
  }
  function graf(o, kl) { o.x = el('span', kl); o.x.setAttribute('aria-hidden', 'true'); o.b.insertBefore(o.x, o.m); }
  function sett(navn, stor, enhet, under) {
    var o = R[navn], sum = stor + '|' + (enhet || '') + '|' + (under || ''); if (o.sum === sum) return; o.sum = sum;
    o.v.textContent = stor; if (enhet) { o.v.appendChild(document.createTextNode(' ')); o.v.appendChild(el('small', '', enhet)); }
    o.m.textContent = under || ''; o.m.hidden = !under;
  }
  function rader(navn, liste) {
    var o = R[navn], sum = JSON.stringify(liste); if (o.rsum === sum) return; o.rsum = sum;
    if (!o.r) { o.r = el('span', 'vd-rader'); o.b.appendChild(o.r); }
    o.r.textContent = ''; liste.forEach(function (x) { var r = el('span', 'vd-rad'); r.appendChild(el('span', '', x[0])); r.appendChild(el('span', x[2] || '', x[1])); o.r.appendChild(r); });
  }
  function strek(o, biter) { // biter: [fra %, bredde %, klasse]
    var sum = JSON.stringify(biter); if (o.ssum === sum) return; o.ssum = sum; o.x.textContent = '';
    biter.forEach(function (x) { var i = el('i', x[2]); i.style.left = x[0] + '%'; i.style.width = x[1] + '%'; o.x.appendChild(i); });
  }

  function bygg() {
    var V = [0, 1, 2, 3, 4, 5].map(function () { var x = el('div', 'vindu'); rot.appendChild(x); return x; });
    graf(ting(V[0], 'brudd', 'Brudd i dag', 'k-brudd'), 'vd-strek');
    ting(V[0], 'rolig', 'Uten brudd i', 'statkort', 'Teller bare tiden programmet måler. Var maskinen av, begynner tellingen på nytt.');
    graf(ting(V[1], 'oppe', 'Oppetid i dag', 'oppetidkort'), 'vd-strek');
    ting(V[1], 'plass', 'Du mot Norge', 'norgekort', 'Pingen din de siste 30 dagene mot de andre som deler målingene sine.');
    graf(ting(V[2], 'data', 'Data i dag mot i går', 'forbrukkort'), 'vd-strek');
    ting(V[2], 'fart', 'Siste hastighetstest', 'k-fart');
    ting(V[3], 'klar', 'Klar for', 'videokort', 'Bygger på pingen, jitteren og pakketapet det siste kvarteret, og farten i hastighetstestene.');
    ting(V[3], 'hjemme', 'Hjemme hos deg', 'lokalkort');
    ting(V[3], 'antenne', 'Antennen', 'helsekort', 'Strømmen er regnet med spotpris, strømstøtte og nettleie.');
    ting(V[4], 'vaer', 'Været og linja', 'vaerkort', 'En vurdering ut fra værvarselet de neste tolv timene.');
    graf(ting(V[4], 'dogn', 'Når på døgnet', 'timekort', 'Pingen time for time de siste fire ukene. Lave stolper er best.'), 'vd-soyler');
    ting(V[4], 'natt', 'Natta som gikk', 'fortellkort', 'Fra midnatt til klokka sju.');
    ting(V[5], 'norge', 'Norge den siste timen', 'radarkort', 'Linjevakter som har sendt målinger den siste timen, og hvor mange av dem som var uten nett i minst 15 sekunder.');
    ting(V[5], 'mnd', 'Denne måneden', 'maanedkort');
  }

  var JA = { ja: ['Ja', 'ok'], greit: ['Greit', 'gul'], nei: ['Nei', 'rod'], '': ['Om noen minutter', ''] };
  function vis() {
    if (!s || !d || !rot) return;
    if (!rot.firstChild) bygg();
    rot.hidden = false;
    var l = s.lokal || {}, dish = l.dish, st = s.status || {}, sl = (st.nett || s.nett || 'sl') === 'sl' || !!dish, naa = s.naa || {}, nede = !!naa.Brudd && !s.pause && !s.fraLager, na = Date.now() / 1000;
    var egen = !!s.ser_bruk && !s.fraLager; // forbruket vises her

    // Stabilitet
    var b = d.brudd, sisteB = b.siste > 0 ? b.siste : b.naar.length ? b.naar[b.naar.length - 1][0] : 0, ute = nede && naa.BruddFra ? na - naa.BruddFra : 0, maalt = d.oppe.idag >= 0;
    if (!maalt && !b.antall) sett('brudd', '–', '', 'Kommer etter første minutt med målinger');
    else sett('brudd', String(b.antall), b.antall ? '· ' + tid(b.ute) + ' til sammen' : '', b.antall > 1 ? 'Lengste ' + tid(b.lengste) + ' · siste kl. ' + kl(sisteB) : b.antall ? 'Kl. ' + kl(b.siste > 0 ? b.siste : b.naar[0][0]) : 'Ingen brudd så langt');
    var dogn = Math.max(3600, d.na - d.midnatt), P = function (t) { return Math.max(0, Math.min(100, (t - d.midnatt) / dogn * 100)); };
    // Streken er dagen fra midnatt til nå, med brudd i rødt. Uten brudd sier den ingenting, og da vises den ikke.
    if (!R.brudd.akse) { R.brudd.akse = el('span', 'vd-akse'); ['Midnatt', 'Rødt er brudd', 'Nå'].forEach(function (x) { R.brudd.akse.appendChild(el('span', '', x)); }); R.brudd.b.insertBefore(R.brudd.akse, R.brudd.m); }
    R.brudd.x.hidden = R.brudd.akse.hidden = !b.antall;
    strek(R.brudd, !b.antall ? [] : [[0, 100, 'ok']].concat(b.naar.slice(-60).map(function (x) { return [Math.round(P(x[0]) * 100) / 100, Math.max(0.7, Math.round(x[1] / dogn * 10000) / 100), 'rod']; })));
    var r = d.rolig, rek = r.rekord - r.naa < 120;
    if (nede) sett('rolig', 'Brudd nå', ute > 0 ? '· ' + tid(ute) : '', 'Nettet svarer ikke');
    else sett('rolig', r.naa >= 60 ? tid(r.naa) : '–', '', r.rekord >= 3600 ? rek && r.naa >= 3600 ? 'Det er det lengste de siste 30 dagene' : 'Det lengste de siste 30 dagene er ' + tid(r.rekord) : r.naa >= 60 ? 'Teller videre fra første måling' : 'Kommer etter første minutt med målinger');

    rader('rolig', [['Siste 7 dager', d.brudd7], ['Siste 30 dager', d.brudd30]].filter(function (x) { return x[1]; }).map(function (x) { return [x[0], x[1].antall ? x[1].antall + ' brudd · ' + tid(x[1].ute) : 'Ingen brudd']; }));

    // Oppetid og Norge
    var o = d.oppe;
    if (o.idag >= 0) sett('oppe', pst(o.idag), '%', [o.d7 != null ? '7 dager ' + pst(o.d7) + ' %' : '', o.d30 != null ? '30 dager ' + pst(o.d30) + ' %' : ''].filter(Boolean).join(' · '));
    else sett('oppe', '–', '', 'Ikke målt i dag ennå');
    strek(R.oppe, [[0, Math.max(0, o.idag), 'ok']]);
    var q = d.kval; // kvaliteten i dag, på linja som er i bruk
    rader('oppe', q && q.min > 0 && q.ping > 0 ? [['Ping i dag', Math.round(q.ping) + ' ms'], ['Jitter i dag', k(q.jit, 1) + ' ms'], ['Pakketap i dag', k(q.tap, q.tap > 0 && q.tap < 0.1 ? 2 : 1) + ' %']] : []);
    var pl = window.vaktPlass;
    R.plass.b.hidden = !sl;
    if (d.annen) sett('plass', '–', '', 'Sammenlignes når trafikken går via Starlink');
    else if (pl) sett('plass', window.vaktBedreEnn(pl.p), '', (pl.n ? 'Pingen din mot ' + pl.n + ' andre' : 'Gjelder pingen din') + (pl.min < 1440 ? '. Foreløpig, målt i ' + tid(pl.min * 60) : ''));
    else if (window.vaktMidt > 0 && s.deler !== false) sett('plass', Math.round(window.vaktMidt) + ' ms', 'er vanlig i Norge', 'Plassen din kommer etter 3 timer med målinger');
    else sett('plass', '–', '', s.deler === false ? 'Vises når du deler målingene dine' : 'Kommer etter 3 timer med målinger');

    // Data og fart
    var lv = window.vaktData, idag = lv ? lv.ned + lv.opp : -1, ig = d.igaar;
    R.data.b.hidden = !sl || !egen;
    if (idag >= 0) sett('data', gb(idag), ig > 0 ? '· i går ' + gb(ig) : '', 'Ned ' + gb(lv.ned) + ' · opp ' + gb(lv.opp) + (ig > 0 ? '' : '. Gårsdagen er ikke målt'));
    else sett('data', '–', '', 'Kommer når antennen er lest');
    strek(R.data, ig > 0 && idag >= 0 ? [[0, Math.min(100, Math.round(idag / ig * 1000) / 10), 'bla']] : []);
    var f = s.siste_fart;
    if (f) {
      var dt = new Date(f.t * 1000), midn = new Date(); midn.setHours(0, 0, 0, 0);
      sett('fart', Math.round(f.ned) + ' ↓  ' + Math.round(f.opp) + ' ↑', 'Mbit/s', (dt >= midn ? 'I dag' : midn - dt < 864e5 ? 'I går' : dt.toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' })) + ' kl. ' + kl(f.t));
    } else sett('fart', '–', '', 'Kommer etter første hastighetstest');
    var ts = d.tester, rf = [];
    if (f && ts) {
      if (ts.n > 1) rf.push(['Vanligvis', Math.round(ts.ned) + ' ↓  ' + Math.round(ts.opp) + ' ↑'], ['Raskeste siste 30 dager', Math.round(ts.topp) + ' Mbit/s']);
      if (ts.ping > 0) rf.push(['Ping i testen', Math.round(ts.ping) + ' ms']);
      if (ts.last > 0) rf.push(['Ping når linja er full', Math.round(ts.last) + ' ms']);
    }
    rader('fart', rf);

    // Akkurat nå
    var kn = nede ? { samtale: 'nei', film: 'nei', spill: 'nei' } : d.klar;
    sett('klar', '', '', ''); R.klar.v.hidden = true;
    rader('klar', [['Videosamtale', kn.samtale], ['Strømming i 4K', kn.film], ['Raske spill', kn.spill]].map(function (x) { var j = JA[x[1]] || JA['']; return [x[0], x[1] ? j[0] : x[0] === 'Strømming i 4K' && kn.samtale ? 'Kjør en hastighetstest' : 'Om noen minutter', j[1]]; }));
    var w = l.wifi, under = [];
    if (l.ruter_ms > 0) under.push((l.ruter_ms < 10 ? k(l.ruter_ms, 1) : Math.round(l.ruter_ms)) + ' ms til ruteren');
    if (d.enheter > 0) under.push(d.enheter + (d.enheter === 1 ? ' enhet' : ' enheter') + ' funnet');
    if (w && w.signal) { if (w.baand) under.unshift(w.baand + (w.fart ? ', ' + w.fart + ' Mbit/s' : '')); sett('hjemme', String(w.signal), '% Wi-Fi-signal', under.join(' · ')); }
    else sett('hjemme', w && w.ukjent ? 'Wi-Fi' : s.lokal_paa === false ? 'Av' : 'Kabel eller ukjent', '', under.join(' · ') || (s.lokal_paa === false ? 'Måling av hjemmenettet er slått av' : 'Ruteren er ikke målt'));
    var wd = d.wifi || [];
    if (!R.hjemme.x) graf(R.hjemme, 'vd-soyler vd-wifi');
    R.hjemme.x.hidden = !(w && w.signal && wd.length > 1);
    if (!R.hjemme.x.hidden) {
      var ws = wd.map(function (q) { return q[1]; }).join(), lavest = wd.reduce(function (a, q) { return q[2] < a[2] ? q : a; });
      if (R.hjemme.gsum !== ws) { R.hjemme.gsum = ws; R.hjemme.x.textContent = ''; wd.forEach(function (q) { var i = el('i', q[1] >= 60 ? 'bla' : q[1] >= 40 ? 'gul' : 'rod'); i.style.height = Math.max(6, q[1]) + '%'; R.hjemme.x.appendChild(i); }); }
      rader('hjemme', [['Lavest siste døgn', Math.round(lavest[2]) + ' % kl. ' + to(new Date(lavest[0] * 1000).getHours())]]);
    } else rader('hjemme', []);
    var watt = l.hist && l.hist.watt, kr = d.kr;
    R.antenne.b.hidden = !sl;
    if (dish) sett('antenne', watt > 0 ? String(Math.round(watt)) : '–', watt > 0 ? 'W' + (kr >= 0 ? ' · ' + k(kr, 2) + ' kr i dag' : '') : '', dish.hindring != null ? k(dish.hindring, 1) + ' % av himmelen er hindret' : 'Sikten er ikke målt');
    else sett('antenne', '–', '', 'Får ikke lest antennen');

    // Vær og tid
    var v = d.vaer; if (v) sett('vaer', v.tittel, '', v.tekst); else sett('vaer', '–', '', 'Velg stedet ditt, så kommer været');
    var g = d.dogn; R.dogn.x.hidden = !g;
    if (g) {
      sett('dogn', '', '', (g.norge ? 'Hele Norge: best kl. ' + to(g.best) + ' · tregest kl. ' + to(g.treg) + '. Dine egne timer kommer etter 3 timer' : g.best === g.treg ? 'Omtrent likt hele døgnet' : 'Best kl. ' + to(g.best) + ' · tregest kl. ' + to(g.treg)) + (!g.norge && g.timer < 24 ? ' · målt i ' + g.timer + ' av 24 timer' : '')); R.dogn.v.hidden = true;
      var maks = Math.max.apply(null, g.ping), sum = g.ping.join(); if (R.dogn.gsum !== sum) { R.dogn.gsum = sum; R.dogn.x.textContent = ''; g.ping.forEach(function (p, h) { var i = el('i', h === g.best ? 'ok' : h === g.treg ? 'gul' : ''); i.style.height = p > 0 ? Math.max(8, Math.round(p / maks * 100)) + '%' : '2px'; R.dogn.x.appendChild(i); }); }
    } else { R.dogn.v.hidden = false; sett('dogn', '–', '', 'Kommer etter 3 timer med målinger'); }
    var n = d.natt; R.natt.t.textContent = n.paagaar ? 'Natta så langt' : 'Natta som gikk';
    if (n.maalt < 30) sett('natt', '–', '', n.paagaar ? 'Kommer når det er målt i en halvtime' : 'Programmet målte ikke i natt');
    else sett('natt', n.antall ? n.antall + ' brudd' : 'Ingen brudd', n.antall ? '· ' + tid(n.ute) : '', [n.ping > 0 ? n.ping + ' ms' : '', n.antenne ? n.oppd ? 'antennen fikk ny programvare' : 'antennen ble ikke oppdatert' : '', n.maalt < 360 && !n.paagaar ? 'målt i ' + tid(n.maalt * 60) : ''].filter(Boolean).join(' · '));

    if (!varsel) { varsel = el('p', 'liten vd-annen'); rot.parentNode.insertBefore(varsel, rot); }
    varsel.hidden = !d.annen; varsel.textContent = d.annen ? 'Trafikken går ikke ut via Starlink nå. Tallene under gjelder linja du bruker, og blandes ikke med Starlink.' : '';

    // Det store bildet
    var ra = s.sammen && s.sammen.radar, no = ra && ra.norge, hvor = ((ra && ra.fylker) || []).filter(function (x) { return x.brudd > 0; }).map(function (x) { return x.navn; });
    if (no && no.av > 0) sett('norge', no.brudd + ' av ' + no.av, 'hadde brudd', no.brudd ? hvor.slice(0, 3).join(', ') || 'Spredt på fylker med få som måler' : 'Rolig i hele landet');
    else sett('norge', '–', '', s.deler === false ? 'Vises når du deler målingene dine' : 'Kommer når programmet har sendt første gang');
    var np = [];
    if (window.vaktMidt > 0 && s.deler !== false) np.push(['Vanlig ping i Norge', Math.round(window.vaktMidt) + ' ms']);
    if (q && q.ping > 0 && !d.annen) np.push(['Din ping i dag', Math.round(q.ping) + ' ms']);
    rader('norge', np);
    var m = d.mnd, mot = m.mot, ra2 = [], dg = m.dager || [];
    if (!R.mnd.x) graf(R.mnd, 'vd-dager');
    R.mnd.x.hidden = !dg.length; var dsum = JSON.stringify(dg);
    if (R.mnd.gsum !== dsum) {
      R.mnd.gsum = dsum; R.mnd.x.textContent = '';
      dg.forEach(function (x, i) { var f = el('i', x.b ? 'rod' : x.m ? 'ok' : ''); f.title = i + 1 + '.: ' + (x.b ? x.b + ' brudd' : x.m ? 'ingen brudd' : 'ikke målt'); R.mnd.x.appendChild(f); });
    }
    if (lv && egen && sl) sett('mnd', gb(lv.mnd_ned + lv.mnd_opp), 'så langt', '');
    else sett('mnd', m.oppe >= 0 ? pst(m.oppe) : '–', m.oppe >= 0 ? '% oppetid' : '', '');
    if (m.oppe >= 0 && lv && egen && sl) ra2.push(['Oppetid', pst(m.oppe) + ' %']);
    ra2.push(['Brudd', String(m.brudd)], ['Uten nett', m.ute ? tid(m.ute) : 'Aldri']);
    if (sl && m.borte && m.borte.min > 0) ra2.push(['Utenom Starlink', tid(m.borte.min * 60) + (m.borte.ganger > 1 ? ', ' + m.borte.ganger + ' ganger' : '')]); // reservelinje, mobildeling eller VPN
    if (mot) {
      var db = mot.naa.brudd - mot['for'].brudd, dd = mot.naa.data - mot['for'].data;
      ra2.push([mot.dager === 1 ? 'Den første dagen mot ' + mot.navn : 'De første ' + mot.dager + ' dagene mot ' + mot.navn, '', 'hode']);
      if (sl && mot['for'].data > 0) ra2.push(['Data', Math.abs(dd) < 5e8 ? 'Omtrent likt' : gb(Math.abs(dd)) + (dd > 0 ? ' mer' : ' mindre')]);
      ra2.push(['Brudd', db === 0 ? 'Like mange' : Math.abs(db) + (db > 0 ? ' flere' : ' færre')]);
      var md = Math.round(mot['for'].min / 1440); if (mot['for'].min < mot.dager * 1440 * 0.8) ra2.push(['Målt i ' + mot.navn, md < 1 ? 'under en dag' : md + ' av ' + mot.dager + ' dager']);
    }
    rader('mnd', ra2);
  }

  function hent() {
    if (henter || !s || !s.godtatt || s.fraLager || document.hidden || !rot || !$('f-scene').offsetParent || Date.now() - hentet < 30000) return;
    henter = true; hentet = Date.now();
    fetch('/api/vinduer', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }).then(function (x) { if (x && x.brudd) { d = x; window.vaktVinduer = x; vis(); } }).catch(function () { hentet = Date.now() - 20000; }).then(function () { henter = false; });
  }
  document.addEventListener('vakt-status', function (e) { s = e.detail.s; hent(); vis(); });
  document.addEventListener('visibilitychange', hent); window.addEventListener('hashchange', hent);
  setInterval(function () { hent(); if (!document.hidden && rot.offsetParent) vis(); }, 5000);
})();
