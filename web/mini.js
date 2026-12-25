// Starlink-vakt 0.8.7: minivinduet. På Windows åpner programmet det når du minimerer oversikten, eller med knappen
// «Minivindu». Ellers åpner nettleseren det, øverst på skjermen der den kan. Vinduet henter tallene selv: status hvert
// femte sekund, og den siste timen, været og det som er viktig hvert femtende.
'use strict';
(function () {
  var AARSAK = {
    hindring: 'Noe står i veien for antennen. Hjemmenettet er i orden.', nett: 'Antennen har strøm, men får ikke kontakt med Starlink.',
    antenne: 'Antennen er selv ute av drift, for eksempel omstart eller oppdatering.', lokal: 'Ruteren svarer ikke. Feilen ligger i hjemmenettet.',
    ute: 'Hjemmenettet er i orden. Feilen ligger lenger ute.'
  };
  function k(x, d) { return Number(x).toFixed(d).replace('.', ','); }
  function fart(x) { return x >= 10 ? k(x, 0) : k(x || 0, 1); }
  function vaerOrd(sym) { sym = sym || ''; return /thunder/.test(sym) ? 'torden' : /sleet/.test(sym) ? 'sludd' : /snow/.test(sym) ? 'snø' : /rain/.test(sym) ? 'regn' : /fog/.test(sym) ? 'tåke' : ''; }

  function start(w, tilbake) {
    var d = w.document, s = null, mer = null, bruk = null, brukT = 0, brukD = '', svikt = 0, pc = null, NS = 'http://www.w3.org/2000/svg';
    function el(t, kl, tx) { var e = d.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
    function sv(t, a) { var e = d.createElementNS(NS, t); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); return e; }
    function legg(til) { for (var i = 1; i < arguments.length; i++) til.appendChild(arguments[i]); return til; }
    function sett(e, tx) { if (e.textContent !== tx) e.textContent = tx; }
    function gb(x) { x /= 1e9; return x >= 100 ? k(x, 0) : k(x, 1); }
    function kl(t) { var x = new Date(t * 1000); return ('0' + x.getHours()).slice(-2) + '.' + ('0' + x.getMinutes()).slice(-2); }
    function naar(t) { var x = new Date(t * 1000); return x.toDateString() === new Date().toDateString() ? 'I dag kl. ' + kl(t) : x.getDate() + '.' + (x.getMonth() + 1) + '. kl. ' + kl(t); }
    // Dommen øverst med én linje under, den store pingen med grafen for den siste timen, og tre felt nederst (0.9.9).
    var boks = el('div', 'mini'), inni = el('div', 'mini-i'), prikk = el('i'), domT = el('span', '', 'Henter …'), dom = legg(el('b'), prikk, domT), aapne = el('button', '', 'Oppskaler'), linje = el('p'),
      stor = el('strong', '', '–'), enhet = el('small'), under = el('span'), topp = el('span', 'mini-topp'), graf = sv('svg', { viewBox: '0 0 200 100', preserveAspectRatio: 'none', role: 'img' }),
      flate = sv('path', { 'class': 'fl' }), strek = sv('path', { 'class': 'st' }), brudd = sv('g'), felt = el('div', 'mini-f'), F = [0, 1, 2].map(function () { var o = { h: el('small'), b: el('b'), u: el('span') }; felt.appendChild(legg(el('div'), o.h, o.b, o.u)); return o; });
    aapne.type = 'button'; aapne.title = 'Åpne hele Starlink-vakt igjen'; dom.setAttribute('role', 'status'); legg(graf, flate, strek, brudd);
    legg(inni, legg(el('div', 'mini-h'), dom, aapne, linje), legg(el('div', 'mini-p'), legg(el('div', 'mini-t'), legg(el('div'), stor, enhet), under), legg(el('div', 'mini-g'), graf, topp)), felt); boks.appendChild(inni);
    d.body.textContent = ''; d.body.className = 'mini-kropp'; d.body.appendChild(boks); d.title = 'Starlink-vakt mini';

    // Hele vinduet kan trykkes på. Knappen er der for den som bruker tastaturet.
    boks.addEventListener('click', function () {
      if (tilbake) { tilbake(); return; }
      if (s && s.token) w.fetch('/api/vis', { method: 'POST', headers: { 'X-Vakt': s.token }, body: '{}' }).catch(function () { });
    });

    // ned og opp skrives med blå piler foran. opp er null når feltet bare har én verdi.
    function fyll(o, navn, ned, opp, u) {
      var sum = [navn, ned, opp, u].join('|'); if (o.sum === sum) return; o.sum = sum; sett(o.h, navn); sett(o.u, u || ''); o.b.textContent = '';
      if (opp == null) o.b.textContent = ned; else legg(o.b, el('s', '', '↓'), d.createTextNode(ned + ' '), el('s', '', '↑'), d.createTextNode(opp));
      o.b.parentNode.title = navn + ': ' + (opp == null ? ned : ned + ' ned, ' + opp + ' opp') + (u ? '. ' + u : '');
    }
    function tegn(nede) {
      var pk = (mer && mer.punkter) || [], fra = Date.now() / 1000 - 3600, X = function (t) { return Math.max(0, Math.min(200, (t - fra) / 18)); }, v = [], p = '', f = '', forrige = null;
      pk.forEach(function (m) { var y = m.a > 0 ? m.a : m.b; if (y > 0 && m.t > fra) v.push({ t: m.t, y: y }); });
      var hoy = Math.max.apply(null, v.map(function (q) { return q.y; }).concat(0)), tak = Math.max(hoy, 30) * 1.15, x0 = 0;
      v.forEach(function (q) {
        var ny = !forrige || q.t - forrige.t > 150, xy = X(q.t).toFixed(1) + ' ' + (100 - q.y / tak * 100).toFixed(1); if (ny) { if (forrige) f += 'L' + X(forrige.t).toFixed(1) + ' 100L' + x0 + ' 100Z'; x0 = X(q.t).toFixed(1); }
        p += (ny ? 'M' : 'L') + xy; f += (ny ? 'M' : 'L') + xy; forrige = q;
      });
      if (forrige) f += 'L' + X(forrige.t).toFixed(1) + ' 100L' + x0 + ' 100Z';
      strek.setAttribute('d', p); flate.setAttribute('d', f); brudd.textContent = '';
      pk.forEach(function (m) { if (m.o > 0 && m.t > fra) brudd.appendChild(sv('rect', { x: Math.max(0, X(m.t) - 1.2).toFixed(1), y: 0, width: 3, height: 100 })); });
      if (nede) { var b = X(s.naa.BruddFra); brudd.appendChild(sv('rect', { x: Math.min(196, b).toFixed(1), y: 0, width: Math.max(4, 200 - b).toFixed(1), height: 100 })); }
      sett(topp, !v.length ? '' : nede ? 'Siste time' : 'Høyest ' + Math.round(hoy) + ' ms'); topp.className = 'mini-topp' + (nede ? ' v' : '');
      graf.setAttribute('aria-label', v.length ? 'Ping den siste timen, høyest ' + Math.round(hoy) + ' ms' : 'Ingen målinger den siste timen');
    }
    // Går trafikken en annen vei enn gjennom antennen? VPN er sitt eget tilfelle: under den kan Starlink fortsatt være linja.
    function annenVei() {
      var r = s.reserve || {}, dish = (s.lokal || {}).dish, fast = !!s.nett && s.nett !== 'sl';
      return { felt: !!r.paa || fast || !!r.vpn && !dish, ord: r.vpn ? 'På VPN' : r.paa || fast ? 'Ikke på Starlink' : '' };
    }
    function snitt(V) { // det som er vanlig hos deg, og snittet andre måler
      var e = s.egen7, p = s.ping_snitt && s.ping_snitt.dogn, v = e && e.ping > 0 ? e.ping : p && p.a > 0 ? p.a : 0, sam = s.sammen || {}, r = sam.radar && sam.radar.norge, u = v ? 'Vanlig ' + Math.round(v) : '';
      var n = !V.felt ? (r && r.ping > 0 ? r.ping : sam.norge && sam.norge.ping > 0 ? sam.norge.ping : 0) : 0, g = V.felt && (sam.andre || []).filter(function (x) { return x.kode === ((s.status || {}).nett || s.nett) && x.ping > 0; })[0];
      if (n) u += (u ? ', ' : '') + 'Norge ' + Math.round(n); else if (g) u += (u ? ', ' : '') + g.navn.toLowerCase() + ' ' + Math.round(g.ping);
      return u ? u + ' ms' : '';
    }
    function vis() {
      if (!s) return;
      var V = annenVei(), L = window.vaktLinje(s, mer && mer.punkter), n = s.naa || {}, lk = s.lokal || {}, a = lk.dish, nede = L.slag === 'brudd', pause = L.slag === 'pause', stille = pause || L.slag === 'starter' || L.slag === 'utennett', wf = lk.wifi;
      var niva = nede ? 'bad' : stille ? '' : L.slag === 'maalt' ? { godt: 'ok', middels: 'warn', daarlig: 'bad' }[L.niva] : L.slag === 'test' ? 'ok' : 'warn';
      if (prikk.className !== niva) prikk.className = niva; sett(domT, pause ? 'Pause' : nede ? 'Nettet er borte' : L.slag === 'starter' ? 'Starter målingen …' : L.ord);
      boks.className = 'mini' + (nede ? ' brudd' : '') + (stille ? ' stille' : '');

      // Linja under dommen: brudd først, så det som er viktig, så at trafikken går en annen vei, og ellers jitter, tap og strøm.
      var t = window.vaktSiste(mer && mer.punkter, 60), watt = a && lk.hist && lk.hist.watt, smelter = a && (a.varsler || []).indexOf('is_heating') >= 0, tall = t ? 'Jitter ' + k(t.jitter, 0) + ' ms, ' + k(t.tap, 1) + ' % tap' : '';
      var alle = ((mer && mer.viktig) || []), veien = alle.filter(function (x) { return x.slag === 'reserve'; })[0], l = alle.filter(function (x) { return x.slag !== 'reserve'; }), x = l[0], tx, kls = '';
      if (pause) tx = 'Målingene står stille til du starter dem igjen.';
      else if (nede) tx = AARSAK[n.Aarsak] || 'Ingen svar fra nettet.';
      else if (L.slag === 'utennett') tx = 'Sjekk Wi-Fi eller kabel. Dette regnes ikke som brudd.';
      else if (x) { tx = x.tittel + (l.length > 1 ? ' (1 av ' + l.length + ')' : '') + '. ' + x.tekst; kls = x.niva >= 3 ? 'v3' : 'v'; }
      else if (V.ord) { tx = V.ord + (tall ? '. ' + tall : ''); kls = 'v'; }
      else tx = [tall, watt > 0 ? 'Antennen bruker ' + k(watt, 0) + ' W' + (smelter ? ' og smelter snø' : '') : ''].filter(Boolean).join('. ');
      sett(linje, tx); linje.className = kls; linje.title = l.length > 1 && !nede ? l.map(function (y) { return y.tittel + '. ' + y.tekst; }).join('\n') : veien && !nede ? veien.tittel + '. ' + veien.tekst : tx;

      // Tallene er gamle når programmet står på pause, nettopp har startet eller maskinen er uten nett: da dempes de.
      if (!nede) { var p = stille ? 0 : n.A || n.B || 0; sett(stor, p > 0 ? String(Math.round(p)) : '–'); sett(enhet, p > 0 ? 'ms' : ''); sett(under, pause ? 'Måler ikke' : snitt(V)); }

      var sf = s.siste_fart, vf = s.fart7, andel = !V.felt && a && vf && vf.ned > 0 && a.ned >= 0 ? a.ned / vf.ned * 100 : -1;
      if (V.felt || !a) fyll(F[0], 'PC-en nå, Mbit/s', pc ? fart(pc.ned) : '–', pc ? fart(pc.opp) : null, nede ? 'Venter på nett' : pc ? 'Akkurat nå' : 'Måler …');
      else fyll(F[0], 'Huset nå, Mbit/s', fart(a.ned), fart(a.opp), nede ? 'Venter på nett' : andel < 0 ? 'Gjennom antennen' : (andel > 0 && andel < 1 ? 'Under 1' : Math.round(andel)) + ' % av linja');
      var dt = a && mer && mer.data;
      if (!V.felt && dt) fyll(F[1], 'Data i dag, GB', gb(dt.ned), gb(dt.opp), bruk ? 'I går ' + gb(bruk.ned) + ' / ' + gb(bruk.opp) : 'Hele huset');
      else fyll(F[1], 'Siste test, Mbit/s', sf ? fart(sf.ned) : '–', sf ? fart(sf.opp) : null, sf ? naar(sf.t) : 'Ikke testet ennå');
      var vr = mer && mer.vaer, vo = vr && vaerOrd(vr.sym), vt = vr && vr.temp != null ? String(Math.round(vr.temp)).replace('-', '−').replace(/^−0$/, '0') + ' °C' + (vo ? ', ' + vo : '') : '', rms = lk.ruter_ms > 0 ? k(lk.ruter_ms, lk.ruter_ms < 10 ? 1 : 0) + ' ms' : '';
      if (V.felt) { if (wf && wf.signal) fyll(F[2], 'Wi-Fi', wf.signal + ' %', null, rms ? 'Ruter ' + rms : 'Signal'); else fyll(F[2], 'Ruteren', rms || '–', null, rms ? 'Svartid hjemme' : 'Ikke målt'); }
      else fyll(F[2], 'Siste døgn', !mer ? '–' : mer.brudd ? mer.brudd + ' brudd' : 'Ingen brudd', null, [mer && mer.brudd ? (mer.ute < 60 ? Math.round(mer.ute) + ' sek' : mer.ute < 3600 ? Math.round(mer.ute / 60) + ' min' : k(mer.ute / 3600, 1) + ' t') : mer && mer.planlagt ? 'Oppdaterte seg' : '', mer && mer.brudd ? vt.split(',')[0] : vt].filter(Boolean).join(', '));
      tegn(nede); tikk();
    }
    function tikk() { // bruddet teller sekund for sekund, uten å spørre programmet
      if (!s || !s.naa || !s.naa.Brudd || s.pause || svikt > 1) return;
      var x = Math.max(0, Math.round(Date.now() / 1000 - s.naa.BruddFra)), m = Math.floor(x / 60) % 60, t = Math.floor(x / 3600);
      sett(stor, (t ? t + ':' + ('0' + m).slice(-2) : m) + ':' + ('0' + x % 60).slice(-2)); sett(enhet, ''); sett(under, 'Borte siden ' + kl(s.naa.BruddFra));
    }
    function json(r) { if (!r.ok) throw 0; return r.json(); }
    function hent() {
      w.fetch(location.origin + '/api/status', { cache: 'no-store' }).then(json).then(function (x) { svikt = 0; s = x; vis(); if (annenVei().felt || !(s.lokal || {}).dish) hentPC(); else hentBruk(); }).catch(function () {
        if (++svikt < 2) return;
        boks.className = 'mini stille'; prikk.className = ''; sett(domT, 'Programmet svarer ikke'); sett(linje, 'Start Starlink-vakt på nytt hvis det varer.'); linje.className = ''; sett(stor, '–'); sett(enhet, ''); sett(under, '');
      });
    }
    function hentPC() { w.fetch(location.origin + '/api/mini-data?pc=1', { cache: 'no-store' }).then(json).then(function (x) { pc = x.ned >= 0 ? x : null; vis(); }).catch(function () { }); }
    function hentMer() { w.fetch(location.origin + '/api/mini-data', { cache: 'no-store' }).then(json).then(function (x) { mer = x; vis(); }).catch(function () { }); }
    function hentBruk() { // gårsdagens forbruk. Det endrer seg ikke, så det hentes sjelden
      var g = new Date(); g.setHours(12, 0, 0, 0); g.setDate(g.getDate() - 1); var n = g.getFullYear() + '-' + ('0' + (g.getMonth() + 1)).slice(-2) + '-' + ('0' + g.getDate()).slice(-2);
      if (n !== brukD) { brukD = n; bruk = null; brukT = 0; } if (Date.now() - brukT < 1800000) return; brukT = Date.now();
      w.fetch(location.origin + '/api/forbruk', { cache: 'no-store' }).then(json).then(function (x) { bruk = (x.dager || []).filter(function (y) { return y.d === n; })[0] || null; vis(); }).catch(function () { brukT = Date.now() - 1740000; });
    }
    hentMer(); hent();
    var id = [w.setInterval(hent, 5000), w.setInterval(hentMer, 15000), w.setInterval(tikk, 1000)];
    w.addEventListener('pagehide', function () { id.forEach(function (i) { w.clearInterval(i); }); });
  }

  if (document.body && document.body.getAttribute('data-mini')) { start(window, window.opener ? function () { window.opener.focus(); } : null); return; }
  var knapp = document.getElementById('b-mini'), naa = null; if (!knapp) return;
  document.addEventListener('vakt-status', function (e) { naa = e.detail; });
  function lite() { if (!window.open('/mini.html', 'starlink-vakt-mini', 'popup,width=320,height=270') && window.vaktToast) window.vaktToast('Nettleseren stoppet vinduet. Tillat sprettoppvinduer for denne siden, og prøv igjen.'); }
  function nettleser() {
    var pip = window.documentPictureInPicture;
    if (!pip) { lite(); return; }
    if (pip.window) { pip.window.close(); return; }
    pip.requestWindow({ width: 320, height: 236 }).then(function (w) {
      var l = w.document.createElement('link'); l.rel = 'stylesheet'; l.href = location.origin + '/mini.css'; w.document.head.appendChild(l); w.document.documentElement.lang = 'nb'; start(w, function () { window.focus(); });
    }).catch(lite);
  }
  knapp.addEventListener('click', function () {
    var t = naa && naa.token, m = naa && naa.s && naa.s.mini;
    if (!t || !m || !m.kan) { nettleser(); return; }
    fetch('/api/mini', { method: 'POST', headers: { 'X-Vakt': t }, body: '{}' }).then(function (r) { return r.json(); }).then(function (r) { if (!r.ok) nettleser(); }).catch(nettleser);
  });
})();
