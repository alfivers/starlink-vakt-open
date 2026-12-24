// Starlink-vakt 0.8.3: den levende forsiden. Veien fra PC-en til internett med ekte tall over hver ring,
// målinger som oppdateres hvert sekund, og en graf over de siste 15 minuttene.
// Tallene kommer fra /api/levende. Lysprikkene er bare en illustrasjon av trafikken.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var NETT = 'https://starlink.iversenonline.no', N = 900, PI2 = Math.PI * 2, rnd = Math.random;
  var ro = matchMedia('(prefers-reduced-motion:reduce)').matches;
  var F = { acc: '56,189,248', opp: '167,139,250', warn: '255,183,77', bad: '255,107,104' };
  var FELT = ['ned', 'opp', 'pcn', 'pco', 'rut', 'watt', 'pop', 'ptap', 'a', 'b', 'v']; // samme rekkefølge som i levende.go, etter tiden
  var H = {}, slutt = 0, rev = 0, svar = {}, s = null, token = '', sat = null, vis = {}, sl = true;
  FELT.concat('jit', 'tap', 'wifi').forEach(function (f) { H[f] = new Array(N).fill(-1); }); // -1 = ikke målt, 0 = ikke svar (ping)
  function k(x, d) { return x.toFixed(d).replace('.', ','); }
  function el(t, tx, kl) { var e = document.createElement(t); if (tx != null) e.textContent = tx; if (kl) e.className = kl; return e; }
  function gb(x) { return x >= 1e12 ? k(x / 1e12, 2) + ' TB' : x >= 1e9 ? k(x / 1e9, 1) + ' GB' : Math.round(x / 1e6) + ' MB'; }
  function sett(e, t) { if (e.textContent !== t) e.textContent = t; }

  // ---------- Siste verdi: fra den tette målingen, ellers fra den vanlige statusen ----------
  // Gamle tall er ikke «nå»: under pause og etter dvale vises en strek til neste måling kommer.
  function reserve(f) {
    if (!s || s.fraLager || s.pause) return -1;
    var n = s.naa || {}, l = s.lokal || {}, d = l.dish, na = Date.now() / 1000, grense = 2 * (s.ping_hver || 5) + 5;
    var fersk = n.Tid && na - n.Tid < grense;
    if (f === 'a') return fersk ? n.A : -1;
    if (f === 'b') return fersk ? n.B : -1;
    if (f === 'v') return fersk && n.V > 0 ? n.V : -1;
    if (f === 'rut') return l.ruter_tid && na - l.ruter_tid < Math.max(grense, 90) ? l.ruter_ms : -1;
    if (d && f === 'ned') return d.ned || 0;
    if (d && f === 'opp') return d.opp || 0;
    if (d && f === 'pop') return d.pop_ping > 0 ? d.pop_ping : -1; // 0 betyr her at tallet mangler, ikke at punktet er stille
    if (f === 'watt' && l.hist && l.hist.watt) return l.hist.watt;
    return -1;
  }
  function brukt(retn) { var d = svar.data, v = d ? d['brukt_' + retn] : -1; return v >= 0 ? v : -1; }
  // Egen rute for Wi-Fi (0.9.2): alt programmet får lest om koblingen mellom maskinen og ruteren.
  function wifiDetalj() {
    var w = wifi(); if (!w) return null;
    var d = [w.kanal ? 'kanal ' + w.kanal : '', w.gen ? 'Wi-Fi ' + w.gen : '', w.fart ? w.fart + ' Mbit/s ned' : '', w.fart_ut ? w.fart_ut + ' Mbit/s opp' : '', w.dbm ? '\u2212' + -w.dbm + ' dBm' : ''].filter(Boolean).join(' · ');
    return { signal: w.signal, merke: w.baand, tekst: d, tittel: 'Wi-Fi mellom denne maskinen og ruteren' };
  }
  function wifiAlt() {
    var w = wifi(); if (!w) return [['Wi-Fi', 'Ikke i bruk nå']];
    var r = [['Signal', w.signal + ' %'], ['Bånd', w.baand || 'Ikke oppgitt'], ['Kanal', w.kanal ? String(w.kanal) : 'Ikke oppgitt'], ['Type', w.gen ? 'Wi-Fi ' + w.gen : 'Ikke oppgitt'], ['Koblingsfart ned', w.fart ? w.fart + ' Mbit/s' : 'Ikke oppgitt']];
    if (w.fart_ut) r.push(['Koblingsfart opp', w.fart_ut + ' Mbit/s']);
    if (w.dbm) r.push(['Signalstyrke', '\u2212' + -w.dbm + ' dBm']);
    return r;
  }
  function siste(f) {
    if (f === 'wifi') { var wf = wifi(); return wf ? wf.signal : -1; }
    if (window.vaktSpol) return window.vaktSpol.verdi(f); // forsiden er spolt tilbake
    if (f === 'km') return sat && Date.now() - sat.tid < 60000 ? sat.km : -1;
    if (f === 'data') return svar.data && svar.data.ned + svar.data.opp > 0 ? svar.data.ned + svar.data.opp : -1;
    if (f === 'brukt') return brukt('ned');
    var h = H[f], gyldig = f === 'jit' || f === 'tap' ? 30 : 15;
    if (h && Date.now() / 1000 - slutt < 30) for (var i = N - 1; i >= N - gyldig; i--) if (h[i] >= 0) return h[i];
    return reserve(f);
  }
  function tx(f, d, e) { var v = siste(f); return v < 0 ? '–' : v === 0 && /^(rut|pop|a|b|v)$/.test(f) ? 'Svarer ikke' : k(v, d) + ' ' + e; }

  function stum() { return !!(s && s.lokal && s.lokal.ruter_maate === 'stum'); } // ruteren svarer ikke på noen av måtene vi kan måle den på

  // Wi-Fi-en mellom maskinen og ruteren: fire streker for signalet, og båndet
  function wifi() { var w = s && !s.fraLager && !window.vaktSpol && s.lokal && s.lokal.wifi; return w && w.signal ? w : null; }
  function wifiFakta() {
    var w = wifi(); if (!w) return [];
    return [['Wi-Fi-signal', w.signal + ' %'], ['Bånd', [w.baand || 'Ikke oppgitt', w.kanal ? 'kanal ' + w.kanal : ''].filter(Boolean).join(', ')]].concat(w.fart ? [['Koblingsfart', w.fart + ' Mbit/s']] : []);
  }
  function fraAntennen() { return !window.vaktSpol && s && !s.fraLager && siste('ned') >= 0; }
  function merkeAntenne() { return fraAntennen() ? { merke: 'Direkte fra antennen', tekst: '', tittel: 'Leses rett fra Starlink-antennen din flere ganger i minuttet' } : null; }

  function rettPaa() { return !!(s && s.lokal && s.lokal.ruter_kilde === 'starlink'); } // bypass uten egen ruter: gatewayen er hos Starlink

  // ---------- Leddene og målingene ----------
  var LEDD = {
    pc: { i: 0, n: 'PC', f: 'pcn', to: 'pco', d: 0, e: 'Mbit/s', t: 'Trafikk på denne PC-en', knapp: 'Se fartstestene', til: 'k-fart',
      fakta: function () { var w = s && s.lokal && s.lokal.wifi; return [['Laster ned', tx('pcn', 1, 'Mbit/s')], ['Laster opp', tx('pco', 1, 'Mbit/s')], ['Tilkobling', w && w.signal ? 'Wi-Fi, ' + w.signal + ' %' : w && w.ukjent ? 'Wi-Fi' : 'Kabel eller ukjent']]; }, note: 'Bare det denne maskinen sender og mottar.' },
    rut: { i: 1, n: 'Ruter', f: 'rut', d: 1, e: 'ms', t: 'Svartid til ruteren', knapp: 'Åpne hjemmenettet', til: 'lokalkort',
      fakta: function () { var v = siste('rut'); if (stum()) return [['Svartid', 'Kan ikke måles'], ['Internett', tx('a', 0, 'ms')]]; if (rettPaa()) return [['Svartid', tx('rut', 0, 'ms')], ['Internett', tx('a', 0, 'ms')]]; return [['Svartid', tx('rut', 1, 'ms')], ['Vurdering', v < 0 ? '–' : v === 0 ? 'Svarer ikke' : v < 10 ? 'Rask' : v < 25 ? 'Grei' : 'Treg']].concat(tall3('rut', 1, 'ms').slice(1), wifiFakta()); }, note: function () { return stum() ? 'Ruteren er satt opp til å ikke svare på måling. Det er ikke en feil: nettet går gjennom den. Vi prøver igjen hvert tiende minutt.' : rettPaa() ? 'Maskinen står rett på antennen (bypass). Default gateway er hos Starlink, så turen går om satellitten.' : 'Bare turen hjemme i huset.'; } },
    ant: { i: 2, under: function () { return fraAntennen() ? { tekst: 'Lest fra antennen', tittel: 'Tallene leses rett fra Starlink-antennen din og gjelder hele huset' } : null; }, n: 'Antenne', f: 'ned', to: 'opp', d: 0, e: 'Mbit/s', t: 'Trafikk gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort',
      fakta: function () { var d = svar.dish || {}; return [['Ned til huset', tx('ned', 1, 'Mbit/s')], ['Opp fra huset', tx('opp', 1, 'Mbit/s')], ['Strøm', tx('watt', 0, 'W')], ['Hindret', d.hindring != null ? k(d.hindring, 2) + ' %' : '–']]; }, note: 'Alt nettet hele huset bruker, lest fra antennen.' },
    sat: { i: 3, n: 'Satellitt', f: 'km', d: 0, e: 'km', t: 'Satellitten: avstand og svartid', graf: 'pop', ge: 'ms', knapp: 'Åpne satellittkartet', til: 'satkort',
      fakta: function () { var v = siste('km'); return [['Trolig', v < 0 ? '–' : sat.navn], ['Avstand', v < 0 ? '–' : k(v, 0) + ' km'], ['Lyset bruker opp', v < 0 ? '–' : k(v / 299.8, 1) + ' ms'], ['Fart', 'ca. 7,6 km/s']]; }, note: 'Beregnet fra åpne banedata. Antennen forteller ikke hvilken satellitt den bruker.' },
    bak: { i: 4, n: 'Starlink bakkestasjon', f: 'pop', d: 0, e: 'ms', t: 'Svartid til Starlink-punktet', knapp: 'Se hele historikken', til: 'k-ping',
      fakta: function () { var p = s && s.status && s.status.pop; return tall3('pop', 0, 'ms').concat([['Pakketap', tx('ptap', 0, '%')], ['Punkt', p ? p.navn || p.kode : '–']]).slice(0, 5); }, note: 'Fra antennen, opp til satellitten og ned igjen. Målt av antennen selv.' },
    net: { i: 5, n: 'Internett', f: 'a', d: 0, e: 'ms', t: 'Ping ut på internett', knapp: 'Se hele historikken', til: 'k-ping',
      fakta: function () { return [['Cloudflare', tx('a', 0, 'ms')], ['Google', tx('b', 0, 'ms')], ['vg.no', tx('v', 0, 'ms')]]; }, note: 'Målt med ping fra denne maskinen.' }
  };
  function sortert(f) { return H[f].filter(function (x) { return f === 'jit' || f === 'tap' || f === 'ptap' ? x >= 0 : x > 0; }).sort(function (a, b) { return a - b; }); }
  function tall3(f, d, e) { var v = sortert(f), n = v.length; return [['Nå', tx(f, d, e)], ['Vanligvis', n ? k(v[n >> 1], d) + ' ' + e : '–'], ['Høyest', n ? k(v[n - 1], d) + ' ' + e : '–']]; }
  function ping(f, n) {
    return function () { var p = (s && s.ping_snitt) || {}, t = p.time && p.time[n], d = p.dogn && p.dogn[n]; return tall3(f, 0, 'ms').concat([['Siste time', t ? k(t, 0) + ' ms' : '–'], ['Siste døgn', d ? k(d, 0) + ' ms' : '–']]); };
  }
  var HIST = 'Se hele historikken';
  function trafikk(f, retn) {
    return function () {
      var d = svar.data || {}, t = d['topp_' + f], sn = d['snitt_' + f], r = tall3(f, 1, 'Mbit/s'); r[2][0] = 'Høyest siste 15 min';
      return [r[0], r[2], ['Høyest i dag', t > 0 ? k(t, 1) + ' Mbit/s' : '–'], ['Snitt i dag', t > 0 ? k(sn, 1) + ' Mbit/s' : '–'], [retn + ' i dag', d[f] >= 0 ? gb(d[f]) : '–']];
    };
  }
  var MAAL = [
    { n: 'Antenne ned akkurat nå', ns: 'Antenne ned', u: 'hele huset, ikke bare denne PC-en', under: merkeAntenne, f: 'ned', d: 1, e: 'Mbit/s', slBare: true, t: 'Ned gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort', fakta: trafikk('ned', 'Lastet ned'), note: 'Det hele huset laster ned akkurat nå, lest fra antennen hvert sekund.' },
    { n: 'Antenne opp akkurat nå', ns: 'Antenne opp', u: 'hele huset, ikke bare denne PC-en', under: merkeAntenne, f: 'opp', farge: 'opp', d: 1, e: 'Mbit/s', slBare: true, t: 'Opp gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort', fakta: trafikk('opp', 'Sendt opp'), note: 'Det hele huset sender akkurat nå: videosamtaler, sikkerhetskopi og bilder til skyen.' },
    { n: 'Antennens egen ping', u: 'Starlink-linja alene, uten Wi-Fi, ruter og VPN', under: merkeAntenne, f: 'pop', d: 0, e: 'ms', slBare: true, t: 'Antennens egen ping til Starlink', knapp: HIST, til: 'k-ping',
      fakta: function () { return tall3('pop', 0, 'ms').concat([['Pakketap', tx('ptap', 0, '%')]]); }, note: 'Antennen måler selv svartiden til Starlinks bakkestasjon. Tallet gjelder Starlink-linja alene. Wi-Fi, ruter og VPN på maskinen din påvirker det ikke.' },
    { n: 'Denne PC-en ned akkurat nå', ns: 'PC ned', u: 'bare denne maskinen', f: 'pcn', d: 1, e: 'Mbit/s', annetBare: true, t: 'Ned på denne PC-en', knapp: 'Se fartstestene', til: 'k-fart', fakta: function () { return tall3('pcn', 1, 'Mbit/s'); }, note: 'Det denne maskinen laster ned akkurat nå. Resten av huset er ikke med.' },
    { n: 'Denne PC-en opp akkurat nå', ns: 'PC opp', u: 'bare denne maskinen', f: 'pco', farge: 'opp', d: 1, e: 'Mbit/s', annetBare: true, t: 'Opp fra denne PC-en', knapp: 'Se fartstestene', til: 'k-fart', fakta: function () { return tall3('pco', 1, 'Mbit/s'); }, note: 'Det denne maskinen sender akkurat nå: videosamtaler, sikkerhetskopi og bilder til skyen.' },
    { n: 'Ruteren', u: 'svartid i hjemmenettet', f: 'rut', d: 1, e: 'ms', annetBare: true, t: 'Svartid til ruteren', knapp: 'Åpne hjemmenettet', til: 'lokalkort', fakta: function () { return tall3('rut', 1, 'ms'); }, note: 'Er ruteren treg mens internett ellers svarer, ligger det i Wi-Fi-et eller kabelen hjemme, ikke hos leverandøren.' },
    { n: 'Ping Cloudflare', f: 'a', d: 0, e: 'ms', t: 'Ping til Cloudflare (1.1.1.1)', knapp: HIST, til: 'k-ping', fakta: ping('a', 'a'), note: 'Svartiden til en av verdens største nettjenester. Lavere er bedre.' },
    { n: 'Ping Google', f: 'b', d: 0, e: 'ms', t: 'Ping til Google (8.8.8.8)', knapp: HIST, til: 'k-ping', fakta: ping('b', 'b'), note: 'Er bare én av de tre treg, ligger det trolig hos dem, ikke på linja di.' },
    { n: 'Ping vg.no', f: 'v', d: 0, e: 'ms', t: 'Ping til vg.no', knapp: HIST, til: 'k-ping', fakta: ping('v', 'v'), note: 'Svartiden til en norsk nettside.' },
    { n: 'Jitter', f: 'jit', d: 1, e: 'ms', t: 'Jitter', knapp: HIST, til: 'jitterkort', fakta: function () { return tall3('jit', 1, 'ms'); }, note: 'Hvor mye pingen hopper. Under 15 ms er bra for samtaler og spill.' },
    { n: 'Pakketap', f: 'tap', d: 1, e: '%', t: 'Pakketap siste minutt', knapp: HIST, til: 'k-ping', fakta: function () { return tall3('tap', 1, '%'); }, note: 'Pakker som aldri kom fram. Over 1 til 2 % merkes som hakking.' },
    { n: 'Data i dag, akkurat nå', ns: 'Data i dag', u: 'teller mens du ser på', f: 'data', graf: 'ned', to: 'opp', ge: 'Mbit/s', d: 0, e: '', slBare: true, t: 'Data gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort',
      fakta: function () { var d = svar.data; return d ? [['Ned i dag', gb(d.ned)], ['Opp i dag', gb(d.opp)], ['Ned denne måneden', gb(d.mnd_ned)], ['Opp denne måneden', gb(d.mnd_opp)]] : [['I dag', '–']]; }, note: 'Alt som går inn og ut av antennen, talt opp mens programmet kjører. Grafen viser farten.' },
    // Toppen siste døgn mot medianen av fartstestene siste uke. Prosentene kommer med /api/levende, resten fra forbrukskortet (nytt.js).
    { n: 'Mest brukt siste døgn', f: 'brukt', graf: 'ned', to: 'opp', ge: 'Mbit/s', d: 0, e: '%', slBare: true, bred: true, t: 'Mest brukt av linja siste døgn', knapp: 'Åpne forbruket', til: 'forbrukkort',
      fakta: function () {
        var n = brukt('ned'), o = brukt('opp'), b = window.vaktBrukt || {};
        if (n < 0) return [['Siste døgn', 'Kommer etter første fartstest']];
        var r = [['Ned, på det meste', k(n, 0) + ' %'], ['Opp, på det meste', o < 0 ? '–' : k(o, 0) + ' %']];
        if (b.kap_ned > 0) r.push(['Vanlig fart ned', k(b.kap_ned, 0) + ' Mbit/s']);
        if (b.kap_opp > 0) r.push(['Vanlig fart opp', k(b.kap_opp, 0) + ' Mbit/s']);
        if (b.tester > 0) r.push(['Fartstester siste uke', String(b.tester)]);
        return r;
      },
      note: function () {
        var n = brukt('ned'), o = brukt('opp'), b = window.vaktBrukt || {};
        if (n < 0) return 'Kommer etter første fartstest. Tallet viser hvor mye av linja dere bruker på det meste.';
        return 'På det meste brukte dere ' + k(n, 0) + ' % av linja ned' + (o < 0 ? '' : ' og ' + k(o, 0) + ' % opp') + ' siste døgn. Regnet mot medianen av fartstestene siste uke' + (b.kap_ned > 0 && b.kap_opp > 0 ? ' (' + k(b.kap_ned, 0) + ' ned, ' + k(b.kap_opp, 0) + ' opp)' : '') + '. Under 50 % har linja god plass. Over 80 % fyller dere den, og da er det forbruket som gir treghet.';
      } },
    { n: 'Wi-Fi-signal', ns: 'Wi-Fi-signal', u: 'mellom denne maskinen og ruteren', under: wifiDetalj, vis: function () { return !!wifi(); }, kl: 'hel', f: 'wifi', d: 0, e: '%', t: 'Wi-Fi-signal', knapp: 'Åpne Nettet mitt', til: 'lokalkort', fakta: wifiAlt,
      note: 'Signalet mellom denne maskinen og ruteren. Over 60 % er godt. Svakt Wi-Fi gir lav fart og hakking, selv om linja er bra.' }
  ];

  var kjede = [], valgt = LEDD.net, over = null, peker = null, br = 99, brFarge = F.bad, obs = false, smal = false, hodeB = 0;
  MAAL.forEach(function (m) {
    var b = el('button', null, m.kl || (m.bred ? 'bred' : '')), v = el('b'), kv = el('canvas'); b.type = 'button';
    m.navn = document.createTextNode(m.n); m.un = m.u ? el('i', m.u) : null; var sp = el('span'); sp.appendChild(m.navn); b.appendChild(sp); v.appendChild(document.createTextNode('–')); v.appendChild(el('small', m.e)); b.appendChild(v); if (m.un) b.appendChild(m.un);
    if (m.under) { m.b = b; m.u = el('em'); m.u.hidden = true; m.usum = ''; b.appendChild(m.u); } // Wi-Fi-en du måler over
    b.appendChild(kv);
    b.addEventListener('click', function () { velg(m); $('lv-graf').parentNode.scrollIntoView({ block: 'nearest', behavior: ro ? 'auto' : 'smooth' }); });
    // Grafen ligger under vinduene, så siden ruller ned til den.
    $('lv-maal').appendChild(b); m.b = b; m.v = v.firstChild; m.enhet = v.lastChild; m.k = kv;
  });
  function byggKjede() { // Starlink har seks ledd. Andre nett har ikke antenne og satellitt, så der er veien tre ledd.
    kjede = (sl ? ['pc', 'rut', 'ant', 'sat', 'bak', 'net'] : ['pc', 'rut', 'net']).map(function (x) { return LEDD[x]; });
    if (kjede.indexOf(valgt) < 0 && MAAL.indexOf(valgt) < 0 || !sl && valgt.slBare || sl && valgt.annetBare) valgt = LEDD.net;
    var boks = $('lv-kjede'); boks.textContent = '';
    kjede.forEach(function (l) {
      var b = el('button', null, 'lv-ledd venter'), t = el('b'); b.type = 'button';
      t.appendChild(document.createTextNode('–')); t.appendChild(el('small', l.e)); b.appendChild(t); b.appendChild(el('span', l.n));
      b.addEventListener('click', function () { velg(l); });
      b.addEventListener('pointerenter', function () { over = l; }); b.addEventListener('pointerleave', function () { over = null; });
      if (l.under) { l.u = el('em'); l.u.hidden = true; l.usum = ''; b.appendChild(l.u); }
      boks.appendChild(b); l.b = b; l.v = t.firstChild; l.enhet = t.lastChild;
    });
    MAAL.forEach(function (m) { m.b.hidden = !!m.slBare && !sl || !!m.annetBare && sl; });
    $('lv-maal').className = 'lv-maal' + (sl ? '' : ' fem');
    maalOpp();
  }
  function velg(x) { valgt = x; peker = null; detaljer(); graf(1); if (ro) tegn(performance.now()); }

  function visUnder() {
    MAAL.forEach(function (m) { if (m.vis) { m.b.hidden = !m.vis(); if (m.b.hidden && valgt === m) valgt = LEDD.net; } });
    kjede.concat(MAAL).forEach(function (l) {
      if (!l.under) return;
      var x = l.under(), sum = JSON.stringify(x); if (l.usum === sum) return; l.usum = sum;
      l.u.textContent = ''; l.u.hidden = !x; l.b.title = x ? x.tittel : ''; if (!x) return;
      if (x.signal) l.u.appendChild(window.vaktStreker(x.signal));
      if (x.signal) l.u.appendChild(el('span', 'Wi-Fi'));
      if (x.merke) l.u.appendChild(el('i', x.merke, 'lv-baand'));
      if (x.tekst) l.u.appendChild(el('span', x.tekst, x.signal ? 'lv-fart' : ''));
    });
  }

  // ---------- Hvor på veien stopper det? ----------
  function finnBrudd() {
    br = 99; brFarge = F.bad; obs = false;
    var d = svar.dish || {}, n = (s && s.naa) || {}, i = function (x) { return kjede.indexOf(LEDD[x]); };
    if (window.vaktSpol) {
      var b = window.vaktSpol.brudd; if (!b) return;
      br = b.k === 'lokal' ? 0 : !sl ? i('rut') : b.k === 'hindring' ? i('ant') : b.k === 'antenne' ? i('rut') : b.k === 'nett' ? i('sat') : i('bak');
      if (b.k === 'hindring') brFarge = F.warn; return;
    }
    if (!s || s.fraLager || s.pause) return;
    if (s.dom && s.dom.uten_nett) { br = 0; return; }
    if (sl && d.hindret && !n.Brudd) { obs = true; return; } // noe i veien, men linja virker: bare antennen merkes
    if (!n.Brudd) return;
    var a = n.Aarsak;
    if (a === 'lokal') br = 0;
    else if (!sl) br = i('rut');
    else if (a === 'hindring' || d.hindret) { br = i('ant'); brFarge = F.warn; }
    else if (a === 'antenne' || !(s.lokal && s.lokal.dish)) br = i('rut');
    else if (a === 'nett') br = i('sat');
    else br = i('bak');
  }

  // ---------- Scenen ----------
  var c = $('lv-c'), g = c.getContext('2d'), W = 0, Hh = 0, P = [], start = 0, forrige = 0, synlig = true;
  function maalOpp() {
    var r = Math.min(devicePixelRatio || 1, 2); W = c.clientWidth; if (!W) return;
    smal = matchMedia('(max-width:820px)').matches; // samme grense som i style.css
    // Teksten står øverst, og leddene under den. Er teksten lang, flyttes leddene ned og bildet blir høyere.
    hodeB = hodeBunn();
    var sy = Math.max(232, hodeB + 92), y0 = smal ? 452 : 404, y = Math.max(y0, smal ? sy + 122 : hodeB + 80), pl;
    c.parentNode.style.height = y > y0 ? (smal ? 640 : 570) + y - y0 + 'px' : ''; Hh = c.clientHeight;
    c.width = Math.round(W * r); c.height = Math.round(Hh * r); g.setTransform(r, 0, 0, r, 0, 0);

    if (sl) pl = smal ? [[.085, y], [.25, y + 8], [.415, y - 6], [.58, sy], [.755, y - 6], [.915, y + 4]] : [[.075, y + 14], [.225, y + 22], [.375, y], [.565, 158], [.765, y - 8], [.925, y + 10]];
    else pl = smal ? [[.14, y], [.5, y - 60], [.86, y]] : [[.14, y], [.5, y - 40], [.86, y - 8]];
    P = pl.map(function (p) { return { x: p[0] * W, y: p[1] }; });
    P.forEach(function (p, i) { kjede[i].b.style.left = p.x + 'px'; kjede[i].b.style.top = (p.y - 76) + 'px'; });
  }
  function hodeBunn() { var h = c.parentNode.querySelector('.helt-hoved'); return h ? Math.round(h.getBoundingClientRect().bottom - c.getBoundingClientRect().top) : 0; }
  function straale(i) { return kjede[i] === LEDD.ant || kjede[i] === LEDD.sat; }
  function punkt(i, t) { // rolig bue på bakken, rette stråler mot satellitten
    var a = P[i], b = P[i + 1], bue = straale(i) ? 0 : kjede[i] === LEDD.bak ? -34 : -12;
    return [a.x + (b.x - a.x) * t, a.y + (b.y - a.y) * t + Math.sin(t * Math.PI) * bue];
  }
  function strekk(i, til) { g.beginPath(); for (var t = 0; t <= 24; t++) { var q = punkt(i, t / 24 * til); if (t) g.lineTo(q[0], q[1]); else g.moveTo(q[0], q[1]); } }
  var glimt = []; for (var gi = 0; gi < 46; gi++) glimt.push({ p: rnd() * 5, v: 0.75 + rnd() * 0.5, ned: gi % 4 !== 0 });
  function ikon(i, x, y, f) {
    g.save(); g.translate(x, y); g.strokeStyle = f; g.lineWidth = 1.7; g.lineCap = g.lineJoin = 'round'; g.beginPath();
    if (i === 0) { g.rect(-8, -7, 16, 10); g.moveTo(-11, 7); g.lineTo(11, 7); }
    else if (i === 1) { g.rect(-9, 1, 18, 7); g.moveTo(5, 4.5); g.lineTo(5.1, 4.5); g.moveTo(-4.5, -3); g.arc(0, 0, 5.5, -2.5, -0.64); g.moveTo(-7.4, -6); g.arc(0, 0, 9.6, -2.46, -0.68); }
    else if (i === 2) { g.moveTo(-10, 1); g.lineTo(8, -8); g.lineTo(9.5, -5); g.lineTo(-8.5, 4); g.closePath(); g.moveTo(0.5, 0); g.lineTo(0.5, 10); g.moveTo(-5, 10); g.lineTo(6, 10); }
    else if (i === 3) { g.rotate(-0.35); g.rect(-3, -4, 6, 8); g.rect(-13, -3, 8, 6); g.rect(5, -3, 8, 6); g.moveTo(-9, -3); g.lineTo(-9, 3); g.moveTo(9, -3); g.lineTo(9, 3); g.moveTo(-5, 0); g.lineTo(-3, 0); g.moveTo(3, 0); g.lineTo(5, 0); }
    else if (i === 4) { g.moveTo(-8, -6); g.quadraticCurveTo(-7, 5, 5, 5); g.closePath(); g.moveTo(-1, -1); g.lineTo(5, -7); g.moveTo(-3, 4); g.lineTo(-6, 10); g.lineTo(3, 10); g.lineTo(0, 5); }
    else { g.arc(0, 0, 9, 0, PI2); g.moveTo(-9, 0); g.lineTo(9, 0); g.moveTo(4, 0); g.ellipse(0, 0, 4, 9, 0, 0, PI2); }
    g.stroke(); g.restore();
  }
  // Står vinduet åpent uten at noen bruker det, hviler bildet, så en eldre maskin ikke arbeider for ingenting (0.9.1).
  var hviler = false, rort = 0, hvilt = 0;
  function hvilSjekk() { var h = Date.now() - rort > 180000; if (h !== hviler) { hviler = h; document.body.classList.toggle('hviler', h); } }
  function ror() { rort = Date.now(); if (hviler) hvilSjekk(); }
  ['pointermove', 'pointerdown', 'keydown', 'wheel', 'touchstart', 'focus'].forEach(function (x) { window.addEventListener(x, ror, { passive: true }); });
  document.addEventListener('visibilitychange', ror); ror(); setInterval(hvilSjekk, 10000);

  function mykt(x) { x = Math.max(0, Math.min(1, x)); return 1 - Math.pow(1 - x, 3); }

  function tegn(t) {
    if (!ro) requestAnimationFrame(tegn);
    if (!ro && t - forrige < (hviler ? 1000 : 32)) return; // høyst 30 bilder i sekundet, og ett når ingen har rørt siden på en stund
    if (document.hidden || !synlig || !c.offsetParent) { forrige = t; return; } // ingenting tegnes når ingen ser det
    if (c.clientWidth !== W || c.clientHeight !== Hh) maalOpp();
    if (!W) return;
    var dt = Math.min(60, t - forrige); forrige = t; if (!start) start = t;
    var tid = ro ? 99 : (t - start) / 1000, ant = kjede.length - 1, si = kjede.indexOf(LEDD.sat);
    g.clearRect(0, 0, W, Hh); glidd = {};
    window.himmelScene.tegn(g, W, Hh, t, smal ? hodeB : 0); // sola, månen og stjernene slik de står over huset nå
    if (!ro) { window.vaerScene.tegn(g, W, Hh, t, dt); window.juleScene.tegn(g, W, Hh, t, dt); } // snø, regn og vind når det er meldt, og nissen i romjula

    window.himmelScene.bakke(g, W, Hh, ro ? 1000 : dt); // snøen som ligger igjen

    // Satellitten driver sakte, og knappen følger med
    var sx = 0, sy = 0;
    if (si >= 0) {
      sx = P[si].x; sy = P[si].y; var dx = ro ? 0 : Math.sin(t / 9000) * W * 0.022; P[si].x += dx; P[si].y += Math.abs(dx) * 0.12;
      LEDD.sat.b.style.left = P[si].x + 'px'; LEDD.sat.b.style.top = (P[si].y - 76) + 'px';
      [si - 1, si].forEach(function (i) {
        var a = mykt((tid - 0.3 * i - 0.5) / 0.6); if (a <= 0 || br < i) return;
        var fra = P[si], til = i === si ? P[si + 1] : P[si - 1], f = br === i ? brFarge : F.acc, gr = g.createLinearGradient(fra.x, fra.y, til.x, til.y);
        gr.addColorStop(0, 'rgba(' + f + ',' + 0.3 * a + ')'); gr.addColorStop(1, 'rgba(' + f + ',.02)'); g.fillStyle = gr;
        g.beginPath(); g.moveTo(fra.x - 3, fra.y); g.lineTo(til.x - 38, til.y); g.lineTo(til.x + 38, til.y); g.lineTo(fra.x + 3, fra.y); g.fill();
      });
    }
    for (var i = 0; i < ant; i++) {
      var a2 = mykt((tid - 0.3 * i - 0.35) / 0.5); if (a2 <= 0) continue;
      strekk(i, a2); g.setLineDash(i === br ? [5, 7] : []); g.lineWidth = 2; g.strokeStyle = i === br ? 'rgb(' + brFarge + ')' : 'rgba(' + F.acc + ',' + (i > br ? 0.14 : 0.5) + ')'; g.stroke();
    }
    g.setLineDash([]);

    // Lysprikkene: en illustrasjon av trafikken. Flere og raskere når det går mer data.
    if (tid > 1.9 && !(s && s.pause)) {
      var last = Math.min(1, Math.max(0, vis[sl ? 'ned' : 'pcn'] || 0) / 200), maks = Math.min(ant, br);
      g.lineCap = 'round';
      glimt.slice(0, 10 + Math.round(last * 36)).forEach(function (q) {
        if (!ro) q.p += (q.ned ? -1 : 1) * q.v * dt * (0.00075 + last * 0.0019);
        if (q.p > maks) q.p = 0; if (q.p < 0) q.p = maks;
        if (maks < ant && q.ned) return; // ingenting kommer inn når linja er brutt
        var f = q.ned ? F.acc : F.opp, hale = (q.ned ? 1 : -1) * (0.05 + last * 0.09);
        for (var j = 0; j < 6; j++) {
          var z = q.p + hale * j / 6, z2 = q.p + hale * (j + 1) / 6, n = Math.floor(z); if (z2 < 0 || z < 0 || z2 >= ant || n !== Math.floor(z2) || z >= maks) continue;
          var A = punkt(n, z - n), B = punkt(n, z2 - n);
          g.strokeStyle = 'rgba(' + (j ? f : '235,248,255') + ',' + (1 - j / 6) + ')'; g.lineWidth = 3.4 - j * 0.4; g.beginPath(); g.moveTo(A[0], A[1]); g.lineTo(B[0], B[1]); g.stroke();
        }
      });
    }

    kjede.forEach(function (l, i) {
      var a = mykt((tid - 0.3 * i - 0.1) / 0.55), p = P[i], feil = i === br + 1 || i === br && l === LEDD.ant, varsel = !feil && obs && l === LEDD.ant, vg = l === valgt;
      var kl = 'lv-ledd' + (tid <= 0.3 * i + 0.4 ? ' venter' : '') + (varsel ? ' obs' : feil && i > br ? (brFarge === F.warn ? ' obs' : ' feil') : i > br ? ' borte' : ''); if (l.b.className !== kl) l.b.className = kl;
      if (a > 0) {
        var f = varsel ? F.warn : feil ? brFarge : F.acc, r = (smal ? 19 : 24) + (vg ? 3 : 0) + (over === l ? 2 : 0);
        if (vg && !ro) { var pu = (t / 1800) % 1; g.strokeStyle = 'rgba(' + f + ',' + 0.55 * (1 - pu) + ')'; g.lineWidth = 2; g.beginPath(); g.arc(p.x, p.y, r + pu * 16, 0, PI2); g.stroke(); }
        g.globalAlpha = i > br && !feil ? 0.55 : 1;
        g.fillStyle = vg ? 'rgb(12,52,88)' : 'rgb(8,16,34)'; g.beginPath(); g.arc(p.x, p.y, r * a, 0, PI2); g.fill();
        g.strokeStyle = 'rgb(' + f + ')'; g.lineWidth = vg ? 3 : 2; g.beginPath(); g.arc(p.x, p.y, r, -Math.PI / 2, -Math.PI / 2 + PI2 * a); g.stroke();
        if (a > 0.6) ikon(l.i, p.x, p.y, varsel || feil ? 'rgb(' + f + ')' : '#eaf6ff'); g.globalAlpha = 1;
      }
      var tekst = tallet(l, dt);
      if (l.to) { // PC og antenne: både ned og opp. På smal skjerm står opp på linja under.
        var o = tekst === '–' ? -1 : glid(l.to, siste(l.to), dt), opp = o < 0 ? '' : k(o, 0) + ' ↑';
        if (tekst !== '–') tekst += ' ↓' + (!smal && opp ? ' ' + opp : '');
        sett(l.enhet, smal && opp ? opp + ' ' + l.e : l.e);
      }
      if (l.v.data !== tekst) l.v.data = tekst;
    });
    ruteTall(dt);
    if (si >= 0) { P[si].x = sx; P[si].y = sy; }
    if (tid < 3 || !tegn.ferdig) { tegn.ferdig = tid >= 3; grafer(mykt((tid - 0.9) / 1.6)); } // åpningen: grafene tegnes inn
  }
  // Tallene glir mot siste måling
  // Samme tall kan stå både over en ring og i en rute. Det flyttes bare én gang per bilde.
  var glidd = {};
  function glid(f, v, dt) {
    if (v < 0) { vis[f] = 0; return -1; }
    if (!glidd[f]) { glidd[f] = true; vis[f] = (vis[f] || 0) + (v - (vis[f] || 0)) * (ro ? 1 : Math.min(1, dt * 0.006)); }
    return vis[f];
  }
  function ruteTall(dt) {
    var spolt = !!window.vaktSpol;
    MAAL.forEach(function (m) {
      var tekst = tallet(m, dt); if (m.v.data !== tekst) m.v.data = tekst;
      if (m.un && m.un.hidden !== spolt) { m.un.hidden = spolt; m.navn.data = spolt ? m.ns : m.n; } // spolt tilbake er ikke «nå»
      if (m.f === 'brukt') { var o = brukt('opp'); sett(m.enhet, tekst === '–' || o < 0 ? '%' : '% · opp ' + k(o, 0) + ' %'); }
    });
  }
  function tallet(l, dt) {
    var v = siste(l.f);
    if (l.f === 'data') return v < 0 ? '–' : v >= 1e12 ? gb(v) : v >= 1e9 ? k(v / 1e9, 2) + ' GB' : k(v / 1e6, 1) + ' MB'; // nok desimaler til at man ser det telle
    if (l.f === 'brukt') return v < 0 ? '–' : k(v, 0);
    if (v < 0 || v === 0 && /^(rut|pop|a|b|v)$/.test(l.f)) { vis[l.f] = 0; return '–'; }
    return k(glid(l.f, v, dt), l.d);
  }

  // ---------- Grafene ----------
  var stil = {};
  function farger() { var x = getComputedStyle(document.documentElement), v = function (n) { return x.getPropertyValue(n).trim(); }; stil = { a: v('--c-a'), opp: v('--c-j'), bad: v('--bad'), mute: v('--mute'), line: v('--line'), fg: v('--fg') }; }
  function lerret(kv, h) {
    var r = Math.min(devicePixelRatio || 1, 2), w = kv.clientWidth, x = kv.getContext('2d'); if (!w) return null;
    if (kv.width !== Math.round(w * r) || kv.height !== Math.round(h * r)) { kv.width = Math.round(w * r); kv.height = Math.round(h * r); }
    x.setTransform(r, 0, 0, r, 0, 0); x.clearRect(0, 0, w, h); return { x: x, w: w };
  }
  // Linja brytes der det ikke kom svar, og der det ikke er målt på over et minutt. Fyllet følger hver bit for seg.
  function kurve(x, v, fraI, tilI, X, Y, bunn, farge, fyll, nullErTap) {
    var bit = [], sist = -99;
    function ferdig() {
      if (bit.length > 1) {
        x.beginPath(); bit.forEach(function (p, i) { if (i) x.lineTo(p[0], p[1]); else x.moveTo(p[0], p[1]); }); x.strokeStyle = farge; x.lineWidth = 1.6; x.lineJoin = 'round'; x.stroke();
        if (fyll) { x.lineTo(bit[bit.length - 1][0], bunn); x.lineTo(bit[0][0], bunn); x.globalAlpha = 0.15; x.fillStyle = farge; x.fill(); x.globalAlpha = 1; }
      }
      bit = [];
    }
    for (var i = fraI; i < tilI; i++) {
      if (v[i] < 0) continue;
      if (nullErTap && v[i] === 0) { ferdig(); x.fillStyle = stil.bad; x.fillRect(X(i) - 0.75, bunn - 7, 1.5, 7); continue; }
      if (i - sist > 65) ferdig(); sist = i; bit.push([X(i), Y(v[i])]);
    }
    var ende = bit[bit.length - 1]; ferdig(); return ende;
  }
  function erPing(f) { return /^(rut|pop|a|b|v)$/.test(f); }
  function grafer(andel) { // de små i rutene, og den store
    MAAL.forEach(function (m) {
      var l = m.b.hidden ? null : lerret(m.k, 28); if (!l || andel <= 0) return;
      var f = m.graf || m.f, v = H[f], fra = N - 90, mx = f === 'tap' ? 4 : 1; for (var i = fra; i < N; i++) mx = Math.max(mx, v[i]); mx *= 1.15;
      kurve(l.x, v, fra, fra + Math.floor(90 * andel), function (i) { return (i - fra) / 89 * l.w; }, function (y) { return 27 - y / mx * 25; }, 28, m.farge ? stil[m.farge] : stil.a, true, erPing(f));
    });
    graf(andel);
  }
  function graf(andel) {
    var kv = $('lv-graf'), h = kv.clientHeight, l = lerret(kv, h); if (!l) return;
    if (periode !== '15m') { grafLang(l.x, l.w, h); return; }
    var x = l.x, w = l.w, f = valgt.graf || valgt.f, e = valgt.ge || valgt.e, d = valgt.graf ? 0 : valgt.d, v = H[f], v2 = valgt.to ? H[valgt.to] : null, bunn = h - 22, v0 = 40, mx = f === 'tap' ? 4 : 1, i;
    for (i = 0; i < N; i++) mx = Math.max(mx, v[i], v2 ? v2[i] : 0);
    var steg = [1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500].filter(function (q) { return mx / q <= 4; })[0] || 5000, topp = Math.ceil(mx / steg) * steg;
    var X = function (i) { return v0 + i / (N - 1) * (w - v0 - 5); }, Y = function (y) { return bunn - y / topp * (bunn - 10); };
    x.font = '12px system-ui,sans-serif'; x.fillStyle = stil.mute; x.strokeStyle = stil.line; x.lineWidth = 1; x.textAlign = 'right';
    for (var y = 0; y <= topp; y += steg) { x.beginPath(); x.moveTo(v0, Y(y)); x.lineTo(w, Y(y)); x.stroke(); x.fillText(y, v0 - 8, Y(y) + 4); }
    (w < 460 ? [15] : [15, 10, 5]).forEach(function (m) { x.textAlign = m === 15 ? 'left' : 'center'; x.fillText(m + ' min siden', v0 + (15 - m) / 15 * (w - v0), h - 4); }); x.textAlign = 'right'; x.fillText('Nå', w, h - 4);
    if (andel <= 0) return;
    var til = Math.max(2, Math.floor(N * andel));
    if (v2) kurve(x, v2, 0, til, X, Y, bunn, stil.opp, false, false);
    var p = kurve(x, v, 0, til, X, Y, bunn, valgt.farge ? stil[valgt.farge] : stil.a, true, erPing(f)); if (p) { x.fillStyle = stil.fg; x.beginPath(); x.arc(p[0], p[1], 3.2, 0, PI2); x.fill(); }
    var so = sortert(f), tekst = so.length > 1 ? (v2 ? 'Blå er ned, lilla er opp. Høyest ' : 'Vanligvis ' + k(so[so.length >> 1], d) + ', høyest ') + k(so[so.length - 1], d) + ' ' + e : 'Samler tall. Grafen fylles mens du ser på.';
    if (peker != null && so.length) {
      var ix = Math.max(0, Math.min(N - 1, Math.round((peker - v0) / (w - v0 - 5) * (N - 1)))), best = -1;
      for (i = 0; i < 40 && best < 0; i++) best = v[ix - i] >= 0 ? ix - i : v[ix + i] >= 0 ? ix + i : -1;
      if (best >= 0) {
        x.globalAlpha = 0.5; x.strokeStyle = stil.fg; x.beginPath(); x.moveTo(X(best), 6); x.lineTo(X(best), bunn); x.stroke(); x.globalAlpha = 1; x.fillStyle = stil.fg; x.beginPath(); x.arc(X(best), Y(v[best]), 4.5, 0, PI2); x.fill();
        var kl = new Date((slutt - (N - 1 - best)) * 1000).toLocaleTimeString('nb-NO'); tekst = 'Kl. ' + kl + ': ' + (v[best] === 0 && erPing(f) ? 'ikke svar' : k(v[best], d) + ' ' + e + (v2 && v2[best] >= 0 ? ' ned, ' + k(v2[best], d) + ' opp' : ''));
      }
    }
    sett($('lv-verdi'), tekst);
  }
  $('lv-graf').addEventListener('pointermove', function (e) { peker = e.offsetX; graf(1); });
  $('lv-graf').addEventListener('pointerleave', function () { peker = null; graf(1); });

  // ---------- Tidsrommet i den store grafen ----------
  var periode = '15m', lang = {}, langHenter = '', LANG = { '15m': 0, '1t': 1, '24t': 1, '7d': 1, '30d': 1 }, PNAVN = { '15m': 'de siste 15 minuttene', '1t': 'den siste timen', '24t': 'det siste døgnet', '7d': 'de siste 7 dagene', '30d': 'den siste måneden' };
  function langFelt() { var f = valgt.graf || valgt.f; return f === 'opp' ? 'ned' : f; }
  function kanVise(p) { var f = langFelt(); return p === '15m' || !/^(pcn|pco|km|watt)$/.test(f) && !(f === 'ned' && p === '1t'); }
  function hentLang() {
    if (periode === '15m' || !kanVise(periode) || document.hidden || !c.offsetParent) return;
    var n = langFelt() + '|' + periode, g0 = lang[n]; if (langHenter === n || g0 && Date.now() - g0.hentet < (periode === '1t' ? 30000 : 120000)) return;
    langHenter = n;
    fetch('/api/linje?f=' + langFelt() + '&p=' + periode, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (d) { d.hentet = Date.now(); lang[n] = d; }).catch(function () { lang[n] = g0 || { ok: false }; lang[n].hentet = Date.now() - 100000; })
      .then(function () { if (langHenter === n) langHenter = ''; graf(1); });
  }
  function visValg() {
    if (!kanVise(periode)) periode = '15m';
    Array.prototype.forEach.call($('lv-valg').children, function (b) {
      var p = b.getAttribute('data-p'), kan = kanVise(p), paa = p === periode; b.disabled = !kan; b.title = kan ? '' : 'Dette lagres ikke så lenge';
      b.classList.toggle('paa', paa); b.setAttribute('aria-pressed', paa);
    });
    $('lv-graf').setAttribute('aria-label', 'Graf over ' + PNAVN[periode]);
  }
  Array.prototype.forEach.call($('lv-valg').children, function (b) { b.addEventListener('click', function () { periode = b.getAttribute('data-p'); peker = null; visValg(); hentLang(); graf(1); }); });
  function tidTekst(t, full) {
    var d = new Date(t * 1000), kl = d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' });
    if (periode === '1t' || periode === '24t') return kl;
    return d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + (full ? ' kl. ' + kl : '');
  }
  function grafLang(x, w, h) {
    var d = lang[langFelt() + '|' + periode], v0 = 40, bunn = h - 22, p = d && d.p || [], trafikk = langFelt() === 'ned', e = trafikk ? 'Mbit/s' : valgt.ge || valgt.e, f = valgt.graf || valgt.f, bytt = f === 'opp', mx = f === 'tap' ? 4 : 1, i;
    if (!d) { x.fillStyle = stil.mute; x.font = '14px system-ui,sans-serif'; x.fillText('Henter …', v0, h / 2); sett($('lv-verdi'), ''); return; }
    if (!d.ok) { sett($('lv-verdi'), 'Fikk ikke hentet tallene.'); return; }
    // Punktene er [tid, verdi, høyeste minutt], og for trafikk [tid, ned, opp, høyeste sekund]
    var V = function (q) { return trafikk ? q[bytt ? 2 : 1] : q[1]; }, V2 = function (q) { return q[bytt ? 1 : 2]; };
    // Én enkelt topp får ikke trykke resten av grafen flat: høyden følger de vanlige tallene, og toppene kuttes i kanten.
    var alle = p.map(function (q) { return trafikk ? Math.max(q[1], q[2]) : q[2]; }).sort(function (a, b) { return a - b; }), maksV = p.reduce(function (m, q) { return Math.max(m, V(q)); }, 0);
    if (alle.length) mx = Math.max(mx, maksV, Math.min(alle[alle.length - 1], alle[Math.floor(alle.length * 0.95)] * 1.3));
    var steg = [1, 2, 5, 10, 25, 50, 100, 250, 500, 1000, 2500].filter(function (q) { return mx / q <= 4; })[0] || 5000, topp = Math.ceil(mx / steg) * steg;
    var X = function (t) { return v0 + Math.max(0, Math.min(1, (t - d.fra) / (d.til - d.fra))) * (w - v0 - 5); }, Y = function (y) { return bunn - Math.min(1, y / topp) * (bunn - 10); };
    x.font = '12px system-ui,sans-serif'; x.fillStyle = stil.mute; x.strokeStyle = stil.line; x.lineWidth = 1; x.textAlign = 'right';
    for (var y = 0; y <= topp; y += steg) { x.beginPath(); x.moveTo(v0, Y(y)); x.lineTo(w, Y(y)); x.stroke(); x.fillText(y, v0 - 8, Y(y) + 4); }
    var deler = w < 460 ? 2 : 4;
    for (i = 0; i < deler; i++) { x.textAlign = i ? 'center' : 'left'; x.fillText(tidTekst(d.fra + (d.til - d.fra) * i / deler), X(d.fra + (d.til - d.fra) * i / deler), h - 4); } x.textAlign = 'right'; x.fillText('Nå', w, h - 4);
    var farge = valgt.farge ? stil[valgt.farge] : stil.a;
    function linje(hent, strek, fyll) {
      var bit = [];
      function ferdig() {
        if (bit.length === 1) { x.fillStyle = strek; x.beginPath(); x.arc(bit[0][0], bit[0][1], 2, 0, PI2); x.fill(); }
        if (bit.length > 1) {
          x.beginPath(); bit.forEach(function (q, j) { if (j) x.lineTo(q[0], q[1]); else x.moveTo(q[0], q[1]); }); x.strokeStyle = strek; x.lineWidth = 1.8; x.lineJoin = 'round'; x.stroke();
          if (fyll) { x.lineTo(bit[bit.length - 1][0], bunn); x.lineTo(bit[0][0], bunn); x.globalAlpha = 0.15; x.fillStyle = strek; x.fill(); x.globalAlpha = 1; }
        }
        bit = [];
      }
      p.forEach(function (q, j) { if (j && q[0] - p[j - 1][0] > d.steg * 1.5) ferdig(); bit.push([X(q[0] + d.steg / 2), Y(hent(q))]); }); ferdig();
    }
    if (!trafikk) { x.fillStyle = farge; x.globalAlpha = 0.28; var br2 = Math.max(1, (w - v0 - 5) * d.steg / (d.til - d.fra) - 1); p.forEach(function (q) { var a = Y(q[2]), b = Y(q[1]); if (b - a > 0.5) x.fillRect(X(q[0] + d.steg / 2) - br2 / 2, a, br2, b - a); }); x.globalAlpha = 1; }
    else if (valgt.to) linje(V2, stil.opp, false);
    linje(V, farge, true);
    x.fillStyle = stil.bad; (d.brudd || []).forEach(function (b) { x.fillRect(X(b[0]), bunn - 7, Math.max(2, X(b[0] + b[1]) - X(b[0])), 7); });
    var tekst;
    if (!p.length) tekst = 'Ikke målt i dette tidsrommet ennå.';
    else {
      var so = p.map(V).sort(function (a, b) { return a - b; }), mest = Math.max.apply(null, p.map(function (q) { return q[trafikk ? 3 : 2]; })), n = (d.brudd || []).length;
      tekst = trafikk ? (valgt.to ? 'Blå er ned, lilla er opp. ' : '') + 'Snitt per time. Høyeste sekund ' + k(mest, 0) + ' Mbit/s' : 'Vanligvis ' + k(so[so.length >> 1], valgt.d) + ' ' + e + ', høyeste minutt ' + k(mest, valgt.d) + ' ' + e + (n ? ' · ' + n + ' brudd i rødt' : '');
      var dekket = d.til - p[0][0]; if (dekket < (d.til - d.fra) * 0.8) tekst += ' · målt fra ' + tidTekst(p[0][0], true);
    }
    if (peker != null && p.length) {
      var best = p[0]; p.forEach(function (q) { if (Math.abs(X(q[0] + d.steg / 2) - peker) < Math.abs(X(best[0] + d.steg / 2) - peker)) best = q; });
      var px = X(best[0] + d.steg / 2); x.globalAlpha = 0.5; x.strokeStyle = stil.fg; x.beginPath(); x.moveTo(px, 6); x.lineTo(px, bunn); x.stroke(); x.globalAlpha = 1; x.fillStyle = stil.fg; x.beginPath(); x.arc(px, Y(V(best)), 4.5, 0, PI2); x.fill();
      tekst = (/^(1t|24t)$/.test(periode) ? 'Kl. ' : '') + tidTekst(best[0], true) + ': ' + k(V(best), trafikk ? 1 : valgt.d) + ' ' + e + (trafikk ? (valgt.to ? ' ned, ' + k(V2(best), 1) + ' opp' : '') : d.steg > 60 ? ', høyeste minutt ' + k(best[2], valgt.d) : '');
    }
    sett($('lv-verdi'), tekst);
  }

  function detaljer() {
    visUnder(); visValg(); hentLang();
    kjede.concat(MAAL).forEach(function (l) { l.b.setAttribute('aria-pressed', l === valgt ? 'true' : 'false'); });
    sett($('lv-tittel'), valgt.t); sett($('lv-videre'), valgt.knapp); sett($('lv-note'), typeof valgt.note === 'function' ? valgt.note() : valgt.note);
    var d = $('lv-fakta'), r = valgt.fakta();
    if (d.children.length !== r.length) { d.textContent = ''; r.forEach(function () { var q = el('div'); q.appendChild(el('dt')); q.appendChild(el('dd')); d.appendChild(q); }); }
    r.forEach(function (x, i) { sett(d.children[i].firstChild, x[0]); sett(d.children[i].lastChild, x[1]); });
  }
  $('lv-videre').addEventListener('click', function () { history.replaceState(null, '', '#' + valgt.til); window.dispatchEvent(new HashChangeEvent('hashchange')); });

  // ---------- Tallene ----------
  function flett(r) {
    if (!r || !r.na) return;
    var flytt = slutt ? r.na - slutt : N;
    if (flytt < 0 || flytt >= N || r.rev !== rev) { FELT.forEach(function (f) { H[f].fill(-1); }); }
    else if (flytt) FELT.forEach(function (f) { H[f].splice(0, flytt); while (H[f].length < N) H[f].push(-1); });
    slutt = r.na; rev = r.rev; svar = r; window.vaktData = r.data || null;
    if (flytt < 0 || flytt >= N) H.wifi.fill(-1); else if (flytt) { H.wifi.splice(0, flytt); while (H.wifi.length < N) H.wifi.push(-1); }
    var wn = wifi(); H.wifi[N - 1] = wn ? wn.signal : -1;
    (r.p || []).forEach(function (p) { var i = N - 1 - (slutt - p[0]); if (i >= 0 && i < N) FELT.forEach(function (f, j) { H[f][i] = p[j + 1]; }); });
    // Jitter: snittet av hoppene mellom pinger på rad siste 20 sekunder eller siste sju pinger. Pakketap: siste minutt.
    var hopp = [], forr = { a: -1, b: -1 }, sendt = [], i, j;
    for (i = 0; i < N; i++) {
      ['a', 'b'].forEach(function (f) { var v = H[f][i]; if (v < 0) return; sendt.push([i, v === 0 ? 1 : 0]); if (v > 0 && forr[f] > 0) hopp.push([i, Math.abs(v - forr[f])]); forr[f] = v; });
      while (hopp.length > 7 && hopp[0][0] < i - 20 || hopp.length && hopp[0][0] < i - 180) hopp.shift();
      while (sendt.length && sendt[0][0] < i - 59) sendt.shift();
      var sum = 0; for (j = 0; j < hopp.length; j++) sum += hopp[j][1]; H.jit[i] = hopp.length > 2 ? sum / hopp.length : -1;
      sum = 0; for (j = 0; j < sendt.length; j++) sum += sendt[j][1]; H.tap[i] = sendt.length > 5 ? 100 * sum / sendt.length : -1;
    }
  }
  var henter = false;
  function hent() {
    if (henter || !s || !s.godtatt || s.fraLager || document.hidden || !c.offsetParent) return; // da går målingene i vanlig takt
    if (hviler && ++hvilt % 5) return; // ingen har rørt vinduet på en stund: vis målingene i vanlig takt, uten å be om flere
    henter = true;
    fetch('/api/levende?siden=' + slutt + '&rev=' + rev + (hviler ? '&hvil=1' : ''), { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }).then(flett).catch(function () {}).then(function () { henter = false; oppdater(); });
  }
  function oppdater() {
    finnBrudd(); detaljer(); grafer(1);
    if (!synlig && !document.hidden && c.offsetParent) { glidd = {}; ruteTall(1e4); } // scenen er rullet ut av syne: rutene under skal likevel følge med
    if (ro) tegn(performance.now());
  }
  setInterval(hent, 1000);

  window.vaktLevende = function () { finnBrudd(); detaljer(); if (ro) tegn(performance.now()); }; // spol.js har flyttet tiden

  function nyStatus(ny, nokkel) {
    var forste = !s; s = ny; token = nokkel || token;
    var st = s.status || {}, nett = st.nett || s.nett || 'sl', erSl = nett === 'sl' || !!(s.lokal && s.lokal.dish);
    if (erSl !== sl) { sl = erSl; byggKjede(); detaljer(); }
    else if (c.offsetParent && Math.abs(hodeBunn() - hodeB) > 4) maalOpp(); // teksten øverst har fått flere eller færre linjer
    finnBrudd(); $('b-hurtigfart').disabled = !!st.fart_kjorer || !s.kan_endre || !!s.pause;
    $('b-skjul').hidden = !(s.kan_endre && s.klokke && s.klokke.kan); // «Legg ved klokka»
    lastSatellitt();
    if (forste) hent(); if (ro) oppdater();
  }
  document.addEventListener('vakt-status', function (e) { nyStatus(e.detail.s, e.detail.token); });

  // ---------- Legg vinduet ved klokka ----------
  $('b-skjul').addEventListener('click', function () {
    fetch('/api/skjul', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: '{}' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (r) { if (!r.ok) toast('Lukk denne fanen. Programmet måler videre, og ikonet ligger ved klokka.'); }).catch(function () { toast('Fikk ikke lagt vinduet bort. Du kan lukke det, programmet måler videre.'); });
  });

  // ---------- Fartstest rett fra forsiden ----------
  var toastTid = 0; // nytt.js eier beskjeden nederst. Uten den vises den herfra.
  function toast(t) {
    if (window.vaktToast) { window.vaktToast(t, 4500); return; }
    var b = $('toast'); b.textContent = t; b.hidden = false; clearTimeout(toastTid); toastTid = setTimeout(function () { b.hidden = true; }, 4500);
  }
  $('b-hurtigfart').addEventListener('click', function () {
    window.vaktFart(); // nytt091.js viser testen her, mens den går
  });

  // ---------- Satellitten: samme beregning som kartet under «Nettet mitt» ----------
  function lastSatellitt() { var f = document.querySelector('#kart iframe'); if (sl && f && f.loading === 'lazy') f.loading = 'eager'; }
  window.addEventListener('message', function (e) {
    var v = e.origin === NETT && e.data && e.data.vaktSat; if (!v || typeof v.navn !== 'string' || !(v.km > 0 && v.km < 3000)) return;
    sat = { navn: v.navn.slice(0, 30), km: v.km, tid: Date.now() };
  });

  // Kortet «Akkurat nå» tegner små grafer av de samme tallene
  // For ping betyr 0 «ikke svar». Det er ikke en svartid, og tas ikke med i kurven.
  window.vaktSerie = function (f, n) { var p = erPing(f); return Date.now() / 1000 - slutt < 30 ? H[f].slice(-n).filter(function (x) { return p ? x > 0 : x >= 0; }) : []; };

  window.addEventListener('resize', function () { if (c.offsetParent) { maalOpp(); grafer(1); if (ro) tegn(performance.now()); } });
  if (window.IntersectionObserver) new IntersectionObserver(function (x) { synlig = x[x.length - 1].isIntersecting; }).observe(c);
  farger(); byggKjede(); detaljer(); requestAnimationFrame(tegn);
  if (window.vaktStatus) nyStatus(window.vaktStatus, ''); // app.js har alt vist forrige status: da er nettypen kjent med en gang
})();
