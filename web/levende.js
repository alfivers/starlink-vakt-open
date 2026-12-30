// Starlink-vakt 0.8.3: den levende forsiden. Veien fra PC-en til internett med ekte tall over hver ring,
// målinger som oppdateres hvert sekund, og en graf over de siste 15 minuttene.
// Tallene kommer fra /api/levende.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var NETT = 'https://starlink.iversenonline.no', N = 900, PI2 = Math.PI * 2;
  var ro = matchMedia('(prefers-reduced-motion:reduce)').matches;
  var F = { warn: 'gul', bad: 'rod' };
  var FELT = ['ned', 'opp', 'pcn', 'pco', 'rut', 'watt', 'pop', 'ptap', 'a', 'b', 'v']; // samme rekkefølge som i levende.go, etter tiden
  var H = {}, slutt = 0, rev = 0, svar = {}, s = null, token = '', sat = null, vis = {}, sl = true;
  FELT.concat('jit', 'tap', 'wifi').forEach(function (f) { H[f] = new Array(N).fill(-1); }); // -1 = ikke målt, 0 = ikke svar (ping)
  function k(x, d) { return x.toFixed(d).replace('.', ','); }
  function el(t, tx, kl) { var e = document.createElement(t); if (tx != null) e.textContent = tx; if (kl) e.className = kl; return e; }
  function gb(x) { return x >= 1e12 ? k(x / 1e12, 2) + ' TB' : x >= 1e9 ? k(x / 1e9, 1) + ' GB' : Math.round(x / 1e6) + ' MB'; }
  function sett(e, t) { if (e.textContent !== t) e.textContent = t; }

  // ---------- Siste verdi: fra den tette målingen, ellers fra den vanlige statusen ----------
  // Gamle tall er ikke «nå»: under pause og etter dvale vises en strek til neste måling kommer.
  // Forbruket vises på andre enheter hjemme bare når det er slått på (0.9.14).
  var SKJULT = 'Forbruket vises bare på maskinen Linjevakt kjører på. Vil du se det her også, slår du på «Vis forbruket på andre enheter» under Innstillinger på den maskinen.';
  function skjult() { return !!s && !s.fraLager && s.ser_bruk === false; }
  function reserve(f) {
    if (!s || s.fraLager || s.pause) return -1;
    var n = s.naa || {}, l = s.lokal || {}, d = l.dish, na = Date.now() / 1000, grense = 2 * (s.ping_hver || 5) + 5;
    var fersk = n.Tid && na - n.Tid < grense;
    if (f === 'a') return fersk ? n.A : -1;
    if (f === 'b') return fersk ? n.B : -1;
    if (f === 'v') return fersk && n.V > 0 ? n.V : -1;
    if (f === 'rut') return l.ruter_tid && na - l.ruter_tid < Math.max(grense, 90) ? l.ruter_ms : -1;
    if (skjult() && (f === 'ned' || f === 'opp')) return -1; // 0 fra programmet betyr her at tallet er holdt tilbake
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
    pc: { i: 0, n: 'PC', f: 'pcn', to: 'pco', d: 0, e: 'Mbit/s', t: 'Trafikk på denne PC-en', knapp: 'Se hastighetstestene', til: 'k-fart',
      fakta: function () { var w = s && s.lokal && s.lokal.wifi; return [['Laster ned', tx('pcn', 1, 'Mbit/s')], ['Laster opp', tx('pco', 1, 'Mbit/s')], ['Tilkobling', w && w.signal ? 'Wi-Fi, ' + w.signal + ' %' : w && w.ukjent ? 'Wi-Fi' : 'Kabel eller ukjent']]; }, note: 'Bare det denne maskinen sender og mottar.' },
    rut: { i: 1, n: 'Ruter', f: 'rut', d: 1, e: 'ms', t: 'Svartid til ruteren', knapp: 'Åpne hjemmenettet', til: 'lokalkort',
      fakta: function () { var v = siste('rut'); if (stum()) return [['Svartid', 'Kan ikke måles'], ['Internett', tx('a', 0, 'ms')]]; if (rettPaa()) return [['Svartid', tx('rut', 0, 'ms')], ['Internett', tx('a', 0, 'ms')]]; return [['Svartid', tx('rut', 1, 'ms')], ['Vurdering', v < 0 ? '–' : v === 0 ? 'Svarer ikke' : v < 10 ? 'Rask' : v < 25 ? 'Grei' : 'Treg']].concat(tall3('rut', 1, 'ms').slice(1), wifiFakta()); }, note: function () { return stum() ? 'Ruteren er satt opp til å ikke svare på måling. Det er ikke en feil: nettet går gjennom den. Vi prøver igjen hvert tiende minutt.' : rettPaa() ? 'Maskinen står rett på antennen (bypass). Default gateway er hos Starlink, så turen går om satellitten.' : 'Bare turen hjemme i huset.'; } },
    ant: { i: 2, under: function () { return fraAntennen() ? { tekst: 'Lest fra antennen', tittel: 'Tallene leses rett fra Starlink-antennen din og gjelder hele huset' } : null; }, n: 'Antenne', f: 'ned', to: 'opp', d: 0, e: 'Mbit/s', t: 'Trafikk gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort',
      fakta: function () { var d = svar.dish || {}; return [['Ned til huset', tx('ned', 1, 'Mbit/s')], ['Opp fra huset', tx('opp', 1, 'Mbit/s')], ['Strøm', tx('watt', 0, 'W')], ['Hindret', d.hindring != null ? k(d.hindring, 2) + ' %' : '–']]; }, note: 'Alt nettet hele huset bruker, lest fra antennen.' },
    sat: { i: 3, n: 'Satellitt', f: 'km', d: 0, e: 'km', t: 'Satellitten: avstand og svartid', graf: 'pop', ge: 'ms', knapp: 'Åpne satellittkartet', til: 'satkort',
      fakta: function () { var v = siste('km'); return [['Trolig', v < 0 ? '–' : sat.navn], ['Avstand', v < 0 ? '–' : k(v, 0) + ' km'], ['Lyset bruker opp', v < 0 ? '–' : k(v / 299.8, 1) + ' ms'], ['Fart', 'ca. 7,6 km/s']]; }, note: 'Beregnet fra åpne banedata. Antennen forteller ikke hvilken satellitt den bruker.' },
    bak: { i: 4, n: 'Starlink bakkestasjon', f: 'pop', d: 0, e: 'ms', t: 'Svartid til Starlink-punktet', knapp: 'Se all statistikk', til: 'k-ping',
      fakta: function () { var p = s && s.status && s.status.pop; return tall3('pop', 0, 'ms').concat([['Pakketap', tx('ptap', 0, '%')], ['Punkt', p ? p.navn || p.kode : '–']]).slice(0, 5); }, note: 'Fra antennen, opp til satellitten og ned igjen. Målt av antennen selv.' },
    net: { i: 5, n: 'Internett', f: 'a', d: 0, e: 'ms', t: 'Ping ut på internett', knapp: 'Se all statistikk', til: 'k-ping',
      fakta: function () { return [['Cloudflare', tx('a', 0, 'ms')], ['Google', tx('b', 0, 'ms')], ['vg.no', tx('v', 0, 'ms')]]; }, note: 'Målt med ping fra denne maskinen.' }
  };
  function sortert(f) { return H[f].filter(function (x) { return f === 'jit' || f === 'tap' || f === 'ptap' ? x >= 0 : x > 0; }).sort(function (a, b) { return a - b; }); }
  function tall3(f, d, e) { var v = sortert(f), n = v.length; return [['Nå', tx(f, d, e)], ['Vanligvis', n ? k(v[n >> 1], d) + ' ' + e : '–'], ['Høyest', n ? k(v[n - 1], d) + ' ' + e : '–']]; }
  function ping(f, n) {
    return function () { var p = (s && s.ping_snitt) || {}, t = p.time && p.time[n], d = p.dogn && p.dogn[n]; return tall3(f, 0, 'ms').concat([['Siste time', t ? k(t, 0) + ' ms' : '–'], ['Siste døgn', d ? k(d, 0) + ' ms' : '–']]); };
  }
  var HIST = 'Se all statistikk';
  function trafikk(f, retn) {
    return function () {
      var d = svar.data || {}, t = d['topp_' + f], sn = d['snitt_' + f], r = tall3(f, 1, 'Mbit/s'); r[2][0] = 'Høyest siste 15 min';
      return [r[0], r[2], ['Høyest i dag', t > 0 ? k(t, 1) + ' Mbit/s' : '–'], ['Snitt i dag', t > 0 ? k(sn, 1) + ' Mbit/s' : '–'], [retn + ' i dag', d[f] >= 0 ? gb(d[f]) : '–']];
    };
  }
  var MAAL = [
    { n: 'Antenne ned akkurat nå', ns: 'Antenne ned', u: 'hele huset, ikke bare én PC', under: merkeAntenne, f: 'ned', d: 1, e: 'Mbit/s', slBare: true, t: 'Ned gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort', fakta: trafikk('ned', 'Lastet ned'), note: 'Det hele huset laster ned akkurat nå, lest fra antennen hvert sekund.' },
    { n: 'Antenne opp akkurat nå', ns: 'Antenne opp', u: 'hele huset, ikke bare én PC', under: merkeAntenne, f: 'opp', farge: 'opp', d: 1, e: 'Mbit/s', slBare: true, t: 'Opp gjennom antennen', knapp: 'Åpne forbruket', til: 'forbrukkort', fakta: trafikk('opp', 'Sendt opp'), note: 'Det hele huset sender akkurat nå: videosamtaler, sikkerhetskopi og bilder til skyen.' },
    { n: 'Antennens egen ping', u: 'Starlink-linja alene, uten Wi-Fi, ruter og VPN', under: merkeAntenne, f: 'pop', d: 0, e: 'ms', slBare: true, t: 'Antennens egen ping til Starlink', knapp: HIST, til: 'k-ping',
      fakta: function () { return tall3('pop', 0, 'ms').concat([['Pakketap', tx('ptap', 0, '%')]]); }, note: 'Antennen måler selv svartiden til Starlinks bakkestasjon. Tallet gjelder Starlink-linja alene. Wi-Fi, ruter og VPN på maskinen din påvirker det ikke.' },
    { n: 'Denne PC-en ned akkurat nå', ns: 'PC ned', u: 'bare denne maskinen', f: 'pcn', d: 1, e: 'Mbit/s', annetBare: true, t: 'Ned på denne PC-en', knapp: 'Se hastighetstestene', til: 'k-fart', fakta: function () { return tall3('pcn', 1, 'Mbit/s'); }, note: 'Det denne maskinen laster ned akkurat nå. Resten av huset er ikke med.' },
    { n: 'Denne PC-en opp akkurat nå', ns: 'PC opp', u: 'bare denne maskinen', f: 'pco', farge: 'opp', d: 1, e: 'Mbit/s', annetBare: true, t: 'Opp fra denne PC-en', knapp: 'Se hastighetstestene', til: 'k-fart', fakta: function () { return tall3('pco', 1, 'Mbit/s'); }, note: 'Det denne maskinen sender akkurat nå: videosamtaler, sikkerhetskopi og bilder til skyen.' },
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
        if (n < 0) return [['Siste døgn', 'Kommer etter første hastighetstest']];
        var r = [['Ned, på det meste', k(n, 0) + ' %'], ['Opp, på det meste', o < 0 ? '–' : k(o, 0) + ' %']];
        if (b.kap_ned > 0) r.push(['Vanlig fart ned', k(b.kap_ned, 0) + ' Mbit/s']);
        if (b.kap_opp > 0) r.push(['Vanlig fart opp', k(b.kap_opp, 0) + ' Mbit/s']);
        if (b.tester > 0) r.push(['Hastighetstester siste uke', String(b.tester)]);
        return r;
      },
      note: function () {
        var n = brukt('ned'), o = brukt('opp'), b = window.vaktBrukt || {};
        if (n < 0) return 'Kommer etter første hastighetstest. Tallet viser hvor mye av linja dere bruker på det meste.';
        return 'På det meste brukte dere ' + k(n, 0) + ' % av linja ned' + (o < 0 ? '' : ' og ' + k(o, 0) + ' % opp') + ' siste døgn. Regnet mot medianen av hastighetstestene siste uke' + (b.kap_ned > 0 && b.kap_opp > 0 ? ' (' + k(b.kap_ned, 0) + ' ned, ' + k(b.kap_opp, 0) + ' opp)' : '') + '. Under 50 % har linja god plass. Over 80 % fyller dere den, og da er det forbruket som gir treghet.';
      } },
    { n: 'Wi-Fi-signal', ns: 'Wi-Fi-signal', u: 'mellom denne maskinen og ruteren', under: wifiDetalj, vis: function () { return !!wifi(); }, kl: 'hel', f: 'wifi', d: 0, e: '%', t: 'Wi-Fi-signal', knapp: 'Åpne Nettet mitt', til: 'lokalkort', fakta: wifiAlt,
      note: 'Signalet mellom denne maskinen og ruteren. Over 60 % er godt. Svakt Wi-Fi gir lav fart og hakking, selv om linja er bra.' }
  ];

  var kjede = [], valgt = LEDD.net, peker = null, br = 99, brFarge = F.bad, obs = false, utenom = false, smal = false, hodeB = 0;
  MAAL.forEach(function (m) {
    var b = el('button', null, m.kl || (m.bred ? 'bred' : '')), v = el('b'), kv = el('canvas'); b.type = 'button';
    m.navn = document.createTextNode(m.n); m.un = m.u ? el('i', m.u) : null; var sp = el('span'); sp.appendChild(m.navn); b.appendChild(sp); v.appendChild(document.createTextNode('–')); v.appendChild(el('small', m.e)); b.appendChild(v); if (m.un) b.appendChild(m.un);
    if (m.under) { m.b = b; m.u = el('em'); m.u.hidden = true; m.usum = ''; b.appendChild(m.u); } // Wi-Fi-en du måler over
    b.appendChild(kv);
    b.addEventListener('click', function () { velg(m); $('lv-graf').parentNode.scrollIntoView({ block: 'nearest', behavior: ro ? 'auto' : 'smooth' }); });
    // Grafen ligger under vinduene, så siden ruller ned til den.
    $('lv-maal').appendChild(b); m.b = b; m.v = v.firstChild; m.enhet = v.lastChild; m.k = kv;
  });
  // Ikonene i kjeden: strektegninger på 24 x 24
  var NS = 'http://www.w3.org/2000/svg', IKON = {
    pc: ['M5.5 5h13A1.5 1.5 0 0 1 20 6.5v8a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 14.5v-8A1.5 1.5 0 0 1 5.5 5z', 'M2 19h20'],
    rut: ['M5 13h14a2 2 0 0 1 2 2v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-2a2 2 0 0 1 2-2z', 'M8 9a6 6 0 0 1 8 0M7 16h.01'],
    ant: ['M4 9l14-5 2 5-14 5z', 'M11 12l1 8M8 20h8'],
    sat: ['M12 8.5l3.5 3.5-3.5 3.5L8.5 12z', 'M5 9l4-4 3 3-4 4zM12 16l4-4 3 3-4 4zM5 16a4 4 0 0 0 3 3'],
    bak: ['M5 5a10 10 0 0 0 14 14z', 'M12 12l5-5M10 20H4'],
    net: ['M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z', 'M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18']
  };
  Object.keys(LEDD).forEach(function (x) { LEDD[x].id = x; });
  function ikon(x) { var v = document.createElementNS(NS, 'svg'); v.setAttribute('viewBox', '0 0 24 24'); v.setAttribute('aria-hidden', 'true'); IKON[x].forEach(function (d) { var p = document.createElementNS(NS, 'path'); p.setAttribute('d', d); v.appendChild(p); }); return v; }
  var ledd = null, leddValgt = false; // punktet på linja som vises i ruta under, og om du har valgt det selv
  function byggKjede() { // Starlink har seks ledd. Andre nett har ikke antenne og satellitt, så der er veien tre ledd.
    kjede = (sl ? ['pc', 'rut', 'ant', 'sat', 'bak', 'net'] : ['pc', 'rut', 'net']).map(function (x) { return LEDD[x]; });
    if (kjede.indexOf(valgt) < 0 && MAAL.indexOf(valgt) < 0 || !sl && valgt.slBare || sl && valgt.annetBare) valgt = LEDD.net;
    if (!leddValgt || kjede.indexOf(ledd) < 0) ledd = sl ? LEDD.ant : LEDD.net;
    var boks = $('lv-kjede'); boks.textContent = '';
    kjede.forEach(function (l, i) {
      if (i) { l.strek = el('i', null, 'lv-strek'); l.strek.setAttribute('aria-hidden', 'true'); boks.appendChild(l.strek); }
      var b = el('button', null, 'lv-ledd'), r = el('span', null, 'lv-ikon'), t = el('b'); b.type = 'button';
      r.appendChild(ikon(l.id)); b.appendChild(r); l.navn = el('span', l.n, 'lv-navn'); b.appendChild(l.navn);
      t.appendChild(document.createTextNode('–')); t.appendChild(el('small', l.e)); b.appendChild(t);
      b.addEventListener('click', function () { ledd = l; leddValgt = true; punkt(); });
      boks.appendChild(b); l.b = b; l.v = t.firstChild; l.enhet = t.lastChild;
    });
    MAAL.forEach(function (m) { m.b.hidden = !!m.slBare && !sl || !!m.annetBare && sl; });
    $('lv-maal').className = 'lv-maal' + (sl ? '' : ' fem');
    maalOpp(); punkt();
  }
  function velg(x) { valgt = x; peker = null; detaljer(); graf(1); if (ro) tegn(performance.now()); }
  // Boksene på forsiden (naa.js) velger hva den store grafen viser.
  window.vaktVelg = function (f) { var x = MAAL.filter(function (m) { return m.f === f && !(m.slBare && !sl) && !(m.annetBare && sl); })[0] || LEDD.net; if (x !== valgt) velg(x); };

  // ---------- Ruta under linja: hva punktet sier akkurat nå ----------
  var TITTEL = {
    pc: function () { var w = wifi(), q = ((s && s.lokal) || {}).wifi; if (!w) return [s && s.kan_endre === false && !s.fraLager ? 'Maskinen Linjevakt kjører på' : 'Denne PC-en', q ? 'På Wi-Fi, men signalet kan ikke leses nå.' : 'Programmet ser ikke noe Wi-Fi-signal. Maskinen kan stå på kabel.']; return [w.signal >= 60 ? 'Wi-Fi-en er god' : w.signal >= 40 ? 'Wi-Fi-en er grei' : 'Wi-Fi-en er svak', w.signal + ' % signal' + (w.baand ? ' på ' + w.baand : '') + '.' + (w.signal < 40 ? ' Bruk maskinen nærmere ruteren en stund, og se om det hjelper.' : '')]; },
    rut: function () { var v = siste('rut'); if (stum()) return ['Ruteren svarer ikke på måling', LEDD.rut.note()]; if (rettPaa()) return ['Du står rett på antennen', LEDD.rut.note()]; if (v < 0) return ['Ruteren', 'Venter på neste måling.']; if (v === 0) return ['Ruteren svarer ikke', 'Er nettet ellers i orden, kan ruteren ha hoppet over en måling.']; return [v < 10 ? 'Ruteren svarer raskt' : v < 25 ? 'Ruteren svarer greit' : 'Ruteren svarer tregt', v < 25 ? 'Turen hjemme i huset er i orden.' : 'Det er turen hjemme i huset som tar tid: Wi-Fi, kabel eller ruteren selv.']; },
    ant: function () {
      var d = s && s.lokal && s.lokal.dish; if (!d) return ['Får ikke lest antennen', 'Det er vanlig med egen ruter. Resten av målingene virker som før.'];
      if (d.sperre) return ['Antennen er sperret', 'Se Starlink-appen for hva som må gjøres.'];
      if (d.aarsak) return ['Antennen er ikke på nett', 'Den melder selv at noe er galt. Det går som regel over av seg selv.'];
      if (d.hindret_naa) return ['Noe står i veien akkurat nå', 'Prikkene viser hvor antennen har målt at noe står i veien.'];
      if (d.hindring > 0) return [d.hindring < 1 ? 'Antennen har det bra' : 'Noe står i veien for antennen', 'Fri sikt ' + k(Math.max(0, 100 - d.hindring), d.hindring < 1 ? 2 : 1) + ' %. De røde prikkene viser hvor noe har stått i veien.'];
      return ['Antennen har det bra', d.hindring === 0 ? 'Den har fri sikt mot hele himmelen.' : 'Den er på nett.'];
    },
    sat: function () { var v = siste('km'); return v < 0 ? ['Satellitten', 'Avstanden kommer når satellittkartet er lest.'] : ['Satellitten er ca. ' + k(v, 0) + ' km unna', 'Den flyr rundt 7,6 km i sekundet, så antennen bytter satellitt hele tiden. Hvilken den bruker er beregnet, for antennen sier det ikke.']; },
    bak: function () { var p = popNavn(); return [p ? 'Du går ut på nettet i ' + p : 'Starlink bakkestasjon', 'Her går Starlink-linja over til det vanlige internettet. Svartiden er antennens egen måling, uten Wi-Fi og ruter.']; },
    net: function () { var a = ['a', 'b', 'v'].map(siste), svar = a.filter(function (x) { return x > 0; }).length; return svar === 3 ? ['Internett svarer som det skal', 'Alle tre målene svarer.'] : svar ? ['Internett svarer', svar + ' av 3 mål svarer akkurat nå. Er bare ett av dem borte, ligger det trolig hos dem.'] : ['Venter på svar fra internett', 'Ingen av de tre målene har svart i siste måling.']; }
  };
  function popNavn() { var p = s && s.status && s.status.pop; return p && p.navn || ''; }
  function antFakta() {
    var d = s && s.lokal && s.lokal.dish || {}, r = LEDD.ant.fakta();
    if (d.signal > 0) r.push(['Signal', Math.round(d.signal) + ' %']);
    if (d.kabel > 0) r.push(['Kabel', d.kabel >= 1000 ? k(d.kabel / 1000, d.kabel % 1000 ? 1 : 0) + ' Gbit/s' : d.kabel + ' Mbit/s']);
    return r;
  }
  function punkt() {
    if (!ledd) return;
    var sp = !!window.vaktSpol, x = sp ? [ledd.t, typeof ledd.note === 'function' ? ledd.note() : ledd.note] : s && s.pause ? [ledd.t, 'Målingene står på pause.'] : TITTEL[ledd.id](), d = $('nt-p-fakta'), r = ledd === LEDD.ant ? antFakta() : ledd.fakta();
    sett($('nt-p-tittel'), x[0]); sett($('nt-p-tekst'), x[1]); sett($('nt-p-til'), ledd.knapp);
    fyllDl(d, r); $('nt-kuppel').hidden = ledd !== LEDD.ant || sp || !(s && s.lokal && s.lokal.hist && s.lokal.hist.himmel);
    kjede.forEach(function (l) { l.b.setAttribute('aria-pressed', l === ledd ? 'true' : 'false'); });
    if (LEDD.bak.navn) sett(LEDD.bak.navn, popNavn() || 'Bakkestasjon');
  }
  function fyllDl(d, r) {
    if (d.children.length !== r.length) { d.textContent = ''; r.forEach(function () { var q = el('div'); q.appendChild(el('dt')); q.appendChild(el('dd')); d.appendChild(q); }); }
    r.forEach(function (x, i) { sett(d.children[i].firstChild, x[0]); sett(d.children[i].lastChild, x[1]); });
  }
  $('nt-p-til').addEventListener('click', function () { history.replaceState(null, '', '#' + ledd.til); window.dispatchEvent(new HashChangeEvent('hashchange')); });
  $('nt-p-graf').addEventListener('click', function () { if (window.vaktVisDel) window.vaktVisDel('linja'); if (window.vaktBoks) window.vaktBoks('linja', 0, true); velg(ledd); $('lv-graf').parentNode.scrollIntoView({ block: 'center', behavior: ro ? 'auto' : 'smooth' }); });

  function visUnder() {
    MAAL.forEach(function (m) { if (m.vis) { m.b.hidden = !m.vis(); if (m.b.hidden && valgt === m) valgt = LEDD.net; } });
    MAAL.forEach(function (l) {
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
    br = 99; brFarge = F.bad; obs = false; utenom = false;
    var d = svar.dish || {}, n = (s && s.naa) || {}, i = function (x) { return kjede.indexOf(LEDD[x]); };
    if (window.vaktSpol) {
      var b = window.vaktSpol.brudd; if (!b) return;
      br = b.k === 'lokal' ? 0 : !sl ? i('rut') : b.k === 'hindring' ? i('ant') : b.k === 'antenne' ? i('rut') : b.k === 'nett' ? i('sat') : i('bak');
      if (b.k === 'hindring') brFarge = F.warn; return;
    }
    utenom = !!(window.vaktReserve && window.vaktReserve(s)); if (utenom) { br = i('ant'); return; } // antennen er uten nett, men resten går en annen vei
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
  var c = $('lv-c'), g = c.getContext('2d'), W = 0, Hh = 0, start = 0, forrige = 0, synlig = true;
  function maalOpp() { // bildet ligger bak toppen. Teksten øverst flytter sola og månen på en smal skjerm.
    var r = Math.min(devicePixelRatio || 1, 2); W = c.clientWidth; if (!W) return;
    smal = matchMedia('(max-width:820px)').matches; hodeB = hodeBunn(); Hh = c.clientHeight;
    c.width = Math.round(W * r); c.height = Math.round(Hh * r); g.setTransform(r, 0, 0, r, 0, 0);
  }
  function hodeBunn() { var h = c.parentNode.querySelector('.nt-hode'); return h ? Math.round(h.getBoundingClientRect().bottom - c.getBoundingClientRect().top) : 0; }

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
    var tid = ro ? 99 : (t - start) / 1000;
    g.clearRect(0, 0, W, Hh); glidd = {};
    window.himmelScene.tegn(g, W, Hh, t, smal ? hodeB : 0); // sola, månen og stjernene slik de står over huset nå
    if (!ro) window.vaerScene.tegn(g, W, Hh, t, dt); // snø, regn og vind når det er meldt
    kjedeTall(dt); ruteTall(dt);
    if (tid < 3 || !tegn.ferdig) { tegn.ferdig = tid >= 3; grafer(mykt((tid - 0.9) / 1.6)); } // åpningen: grafene tegnes inn
  }
  // Tallene under hvert punkt, og hvor på veien det stopper
  function kjedeTall(dt) {
    kjede.forEach(function (l, i) {
      var feil = br < 99 && i === br + 1 || i === br && l === LEDD.ant, varsel = !feil && obs && l === LEDD.ant;
      var kl = 'lv-ledd' + (varsel ? ' obs' : feil && i > br ? (brFarge === F.warn ? ' obs' : ' feil') : i > br && !(utenom && l === LEDD.net) ? ' borte' : ''); if (l.b.className !== kl) l.b.className = kl;
      if (i) { var ks = 'lv-strek' + (i - 1 === br ? ' brutt' : i - 1 > br ? ' borte' : ''); if (l.strek.className !== ks) l.strek.className = ks; }
      var tekst = tallet(l, dt);
      if (l.to) { // PC og antenne: både ned og opp
        var o = tekst === '–' ? -1 : glid(l.to, siste(l.to), dt); if (tekst !== '–') tekst = '↓' + tekst + (o < 0 ? '' : ' ↑' + k(o, 0));
      }
      if (l.v.data !== tekst) l.v.data = tekst;
    });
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
      if (m.un && m.un.hidden !== spolt) { m.un.hidden = spolt; m.navn.data = spolt && m.ns || m.n; } // spolt tilbake er ikke «nå»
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
    var so = sortert(f), tekst = so.length > 1 ? (v2 ? 'Blå er ned, lilla er opp. Høyest ' : 'Vanligvis ' + k(so[so.length >> 1], d) + ', høyest ') + k(so[so.length - 1], d) + ' ' + e : skjult() && /^(ned|opp)$/.test(f) ? 'Vises bare på maskinen Linjevakt kjører på.' : 'Samler tall. Grafen fylles mens du ser på.';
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
    visUnder(); visValg(); hentLang(); punkt();
    MAAL.forEach(function (l) { l.b.setAttribute('aria-pressed', l === valgt ? 'true' : 'false'); });
    sett($('lv-tittel'), valgt.t); sett($('lv-videre'), valgt.knapp); sett($('lv-note'), skjult() && /^(ned|opp|data|brukt)$/.test(valgt.f) ? SKJULT : typeof valgt.note === 'function' ? valgt.note() : valgt.note);
    fyllDl($('lv-fakta'), valgt.fakta());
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
    if (!synlig && !document.hidden && c.offsetParent) { glidd = {}; kjedeTall(1e4); ruteTall(1e4); } // scenen er rullet ut av syne: rutene under skal likevel følge med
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
