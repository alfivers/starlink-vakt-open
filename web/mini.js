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
  function varighet(s) { s = Math.max(0, Math.round(s)); return s < 60 ? s + ' sek' : s < 3600 ? Math.floor(s / 60) + ' min ' + s % 60 + ' sek' : Math.floor(s / 3600) + ' t ' + Math.floor(s % 3600 / 60) + ' min'; }
  function vaerOrd(sym) { sym = sym || ''; return /thunder/.test(sym) ? 'torden' : /sleet/.test(sym) ? 'sludd' : /snow/.test(sym) ? 'snø' : /rain/.test(sym) ? 'regn' : /fog/.test(sym) ? 'tåke' : ''; }

  function start(w, tilbake) {
    var d = w.document, s = null, mer = null, svikt = 0, pc = null;
    function el(t, kl, tx) { var e = d.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
    function legg(til) { for (var i = 1; i < arguments.length; i++) til.appendChild(arguments[i]); return til; }
    function sett(e, tx) { if (e.textContent !== tx) e.textContent = tx; }
    // Fire ruter (0.9.5): navn øverst, tallet i midten og én linje under. Innholdet følger nettet du har.
    function rute(navn) {
      var r = el('div', 'mini-rute'), n = el('small', '', navn), v = el('strong', '', '–'), e = el('em'), u = el('span');
      legg(r, n, legg(el('div'), v, e), u); r.n = n; r.v = v; r.e = e; r.u = u; return r;
    }
    function fyll(r, navn, verdi, enhet, under, niva) { sett(r.n, navn); sett(r.v, verdi); sett(r.e, enhet || ''); sett(r.u, under || ''); r.v.className = niva || ''; r.title = navn + ': ' + verdi + (enhet ? ' ' + enhet : '') + (under ? '. ' + under : ''); }
    function gb(x) { return x >= 1e12 ? k(x / 1e12, 2) + ' TB' : x >= 1e9 ? k(x / 1e9, 1) + ' GB' : Math.round(x / 1e6) + ' MB'; }
    function kl(t) { var x = new Date(t * 1000); return ('0' + x.getHours()).slice(-2) + '.' + ('0' + x.getMinutes()).slice(-2); }
    var boks = el('div', 'mini'), prikk = el('i'), dom = el('b', '', 'Henter …'), merke = el('span', 'mini-merke'), aapne = el('button', 'mini-aapne', 'Oppskaler'),
      hode = legg(el('div', 'mini-hode'), prikk, dom, merke, aapne),
      vTit = el('b'), vTx = el('p'), vOg = el('small'), viktig = legg(el('div', 'mini-viktig'), vTit, vTx, vOg),
      r1 = rute('Ping'), r2 = rute('Fart nå'), r3 = rute('Data i dag'), r4 = rute('Siste døgn'), ruter = legg(el('div', 'mini-ruter'), r1, r2, r3, r4), pi = r1.v, piE = r1.e,
      kv = el('canvas');
    merke.hidden = true; aapne.type = 'button'; aapne.title = 'Åpne hele Starlink-vakt igjen'; viktig.hidden = true; viktig.setAttribute('role', 'status'); dom.setAttribute('role', 'status'); kv.setAttribute('role', 'img');
    legg(boks, hode, viktig, ruter, kv); d.body.textContent = ''; d.body.className = 'mini-kropp'; d.body.appendChild(boks); d.title = 'Starlink-vakt mini';

    // Hele vinduet kan trykkes på. Knappen er der for den som bruker tastaturet.
    boks.addEventListener('click', function () {
      if (tilbake) { tilbake(); return; }
      if (s && s.token) w.fetch('/api/vis', { method: 'POST', headers: { 'X-Vakt': s.token }, body: '{}' }).catch(function () { });
    });

    function graf() {
      var b = kv.clientWidth, h = kv.clientHeight; if (!b || !h) return;
      var pk = (mer && mer.punkter) || [], r = Math.min(w.devicePixelRatio || 1, 2), g = kv.getContext('2d'), na = Date.now() / 1000, fra = na - 3600, hv = function (m) { return m.a > 0 ? m.a : m.b; };
      kv.width = b * r; kv.height = h * r; g.setTransform(r, 0, 0, r, 0, 0);
      var v = pk.map(hv).filter(function (x) { return x > 0; }), topp = Math.max.apply(null, v.concat([40])) * 1.1, forrige = 0;
      g.lineWidth = 1.8; g.lineJoin = 'round'; g.strokeStyle = '#38bdf8'; g.beginPath();
      pk.forEach(function (m) {
        var x = (m.t - fra) / 3600 * b, y = hv(m); if (!(y > 0)) { forrige = 0; return; }
        y = h - 1 - y / topp * (h - 3); if (forrige && m.t - forrige < 150) g.lineTo(x, y); else g.moveTo(x, y); forrige = m.t;
      });
      g.stroke();
      if (h >= 44 && b >= 150) { g.fillStyle = '#9aa8c7'; g.font = '10px system-ui, sans-serif'; g.textBaseline = 'top'; g.fillText('Ping siste time', 0, 0); }
      g.fillStyle = '#ef5350';
      pk.forEach(function (m) { if (m.o > 0) g.fillRect((m.t - fra) / 3600 * b - 1, 0, 3, h); });
      kv.setAttribute('aria-label', v.length ? 'Ping den siste timen, fra ' + Math.round(Math.min.apply(null, v)) + ' til ' + Math.round(Math.max.apply(null, v)) + ' ms' : 'Ingen målinger den siste timen');
    }
    // Går trafikken en annen vei enn gjennom antennen? VPN er sitt eget merke: under den kan Starlink fortsatt være linja.
    function annenVei() {
      var r = s.reserve || {}, dish = (s.lokal || {}).dish, fast = !!s.nett && s.nett !== 'sl';
      return { ruter: !!r.paa || fast || !!r.vpn && !dish, merke: r.vpn ? 'På VPN' : r.paa || fast ? 'Ikke på Starlink' : '' };
    }
    function naar(t) { var x = new Date(t * 1000); return x.toDateString() === new Date().toDateString() ? 'kl. ' + kl(t) : x.getDate() + '.' + (x.getMonth() + 1) + '. kl. ' + kl(t); }
    function visAndreRuter(lk, sf, G) {
      var w2 = lk.wifi, rms = lk.ruter_ms > 0 ? k(lk.ruter_ms, lk.ruter_ms < 10 ? 1 : 0) + ' ms' : '';
      fyll(r2, 'Denne PC-en nå', pc ? '↓ ' + fart(pc.ned) + '  ↑ ' + fart(pc.opp) : '–', pc ? 'Mbit/s' : '', pc ? 'Inn og ut akkurat nå' : 'Måler …');
      if (w2 && w2.signal) fyll(r3, 'Wi-Fi og ruter', w2.signal + ' %', '', rms ? 'Signal · ruteren ' + rms : 'Signalet på Wi-Fi', G.wifi(w2.signal));
      else fyll(r3, 'Ruteren', rms ? rms.slice(0, -3) : '–', rms ? 'ms' : '', rms ? 'Svartid på hjemmenettet' : 'Ruteren er ikke målt', rms ? G.ruter(lk.ruter_ms) : '');
      fyll(r4, 'Siste fartstest', sf ? '↓ ' + fart(sf.ned) + '  ↑ ' + fart(sf.opp) : '–', sf ? 'Mbit/s' : '', sf ? 'Målt ' + naar(sf.t) : 'Ikke testet ennå');
    }
    function vis() {
      if (!s) return;
      var V = annenVei(), L = window.vaktLinje(s, mer && mer.punkter), n = s.naa || {}, lk = s.lokal || {}, a = lk.dish, ute_ = L.slag === 'brudd', kjent = L.slag === 'maalt' || L.slag === 'test';
      prikk.className = ute_ ? 'bad' : L.slag === 'pause' || L.slag === 'starter' ? '' : L.slag === 'maalt' ? { godt: 'ok', middels: 'warn', daarlig: 'bad' }[L.niva] : L.slag === 'test' ? 'ok' : 'warn';
      sett(dom, L.slag === 'starter' ? 'Starter målingen …' : L.ord);
      // Tallene er gamle når programmet står på pause, nettopp har startet eller maskinen er uten nett: da dempes de.
      var G = window.vaktGrense, t = window.vaktSiste(mer && mer.punkter, 60), v = kjent ? n.A || n.B || 0 : 0;
      // 1: pingen, med jitter og tap den siste timen. Fargen følger dommen over, så én treg ping ikke blir rød under «Linja er god».
      fyll(r1, 'Ping', v > 0 ? String(Math.round(v)) : '–', v > 0 ? 'ms' : '', t ? 'Jitter ' + k(t.jitter, 0) + ' ms · tap ' + k(t.tap, 1) + ' %' : v > 0 ? '' : 'Ingen ping å vise nå', v > 0 ? (L.slag === 'maalt' ? L.niva : G.ping(v)) : '');
      // 2: med antenne vises det hele huset bruker nå. Uten antenne (fiber, mobil, kabel) vises den siste fartstesten.
      var watt = a && lk.hist && lk.hist.watt, smelter = a && a.varsler && a.varsler.indexOf('is_heating') >= 0, sf = s.siste_fart;
      if (V.ruter) visAndreRuter(lk, sf, G);
      else if (a) fyll(r2, 'Fart nå, hele huset', '↓ ' + fart(a.ned) + '  ↑ ' + fart(a.opp), 'Mbit/s', [watt > 0 ? k(watt, 0) + ' W' : '', smelter ? 'smelter snø' : ''].filter(Boolean).join(' · '));
      else fyll(r2, 'Siste fartstest', sf ? '↓ ' + fart(sf.ned) + '  ↑ ' + fart(sf.opp) : '–', sf ? 'Mbit/s' : '', sf ? 'Målt kl. ' + kl(sf.t) : 'Ikke testet ennå');
      // 3: alt som har gått gjennom antennen i dag. Uten antenne: hjemmenettet (ruteren og Wi-Fi-et).
      var dt = a && mer && mer.data, w = lk.wifi;
      if (V.ruter) { /* rutene er alt fylt */ }
      else if (dt) fyll(r3, 'Data i dag', gb(dt.ned + dt.opp), '', '↓ ' + gb(dt.ned) + ' · ↑ ' + gb(dt.opp));
      else if (lk.ruter_ms > 0) fyll(r3, 'Hjemmenettet', k(lk.ruter_ms, lk.ruter_ms < 10 ? 1 : 0), 'ms', w && w.signal ? 'Ruteren · Wi-Fi ' + w.signal + ' %' : 'Svartid til ruteren', G.ruter(lk.ruter_ms));
      else fyll(r3, 'Hjemmenettet', w && w.signal ? w.signal + ' %' : '–', '', w && w.signal ? 'Wi-Fi-signal' : 'Ruteren er ikke målt', w && w.signal ? G.wifi(w.signal) : '');
      // 4: bruddene det siste døgnet, og været ute.
      var vr = mer && mer.vaer, vo = vr && vaerOrd(vr.sym), vt = vr && vr.temp != null ? String(Math.round(vr.temp)).replace('-', '−').replace(/^−0$/, '0') + ' °C' + (vo ? ', ' + vo : '') : '';
      if (!V.ruter) fyll(r4, 'Siste døgn', !mer ? '–' : mer.brudd ? mer.brudd + ' brudd' : 'Ingen brudd', '', [mer && mer.planlagt && !mer.brudd ? 'antennen oppdaterte seg' : '', mer && mer.brudd ? (mer.ute < 60 ? Math.round(mer.ute) + ' sek' : mer.ute < 3600 ? Math.round(mer.ute / 60) + ' min' : k(mer.ute / 3600, 1) + ' t') + ' borte' : '', vt].filter(Boolean).join(' · '), mer ? (mer.brudd ? 'middels' : 'godt') : '');
      boks.classList.toggle('mini-stille', L.slag === 'pause' || L.slag === 'starter' || L.slag === 'utennett');

      // Det viktigste øverst. Et brudd går foran alt annet.
      // At trafikken går en annen vei, står som et merke på linja øverst, ikke som en melding.
      var liste = ((mer && mer.viktig) || []).slice(), veien = liste.filter(function (x) { return x.slag === 'reserve'; })[0];
      liste = liste.filter(function (x) { return x.slag !== 'reserve'; });
      merke.hidden = !V.merke || ute_; sett(merke, V.merke); merke.title = veien ? veien.tittel + '. ' + veien.tekst : 'Trafikken går ikke gjennom Starlink nå.';
      if (ute_) { liste = liste.filter(function (x) { return x.slag !== 'tilbake' && x.slag !== 'linja'; }); liste.unshift({ slag: 'brudd', niva: 3, tittel: 'Nettet er borte', tekst: AARSAK[n.Aarsak] || 'Ingen svar fra nettet.' }); }
      if (s.pause) liste = [];
      var x = liste[0]; viktig.hidden = !x; boks.classList.toggle('har-viktig', !!x);
      if (x) {
        viktig.className = 'mini-viktig n' + x.niva; sett(vTit, x.tittel); sett(vTx, x.tekst);
        sett(vOg, liste.length > 1 ? 'Også: ' + liste.slice(1).map(function (y) { return y.tittel; }).join(' · ') : ''); vOg.hidden = liste.length < 2;
      }
      graf();
    }
    function tikk() { // bruddet teller sekund for sekund, uten å spørre programmet
      if (!s || !s.naa || !s.naa.Brudd || s.pause || svikt > 1) return;
      sett(dom, 'Brudd nå · ' + varighet(Date.now() / 1000 - s.naa.BruddFra));
    }
    function json(r) { if (!r.ok) throw 0; return r.json(); }
    function hent() {
      w.fetch(location.origin + '/api/status', { cache: 'no-store' }).then(json).then(function (x) { svikt = 0; s = x; vis(); tikk(); if (annenVei().ruter) hentPC(); }).catch(function () {
        if (++svikt < 2) return;
        prikk.className = ''; sett(dom, 'Programmet svarer ikke'); sett(pi, '–'); pi.className = ''; sett(piE, ''); boks.classList.add('mini-stille'); viktig.hidden = true; boks.classList.remove('har-viktig');
      });
    }
    function hentPC() { w.fetch(location.origin + '/api/mini-data?pc=1', { cache: 'no-store' }).then(json).then(function (x) { pc = x.ned >= 0 ? x : null; vis(); tikk(); }).catch(function () { }); }
    function hentMer() { w.fetch(location.origin + '/api/mini-data', { cache: 'no-store' }).then(json).then(function (x) { mer = x; vis(); tikk(); }).catch(function () { }); }
    hentMer(); hent();
    var id = [w.setInterval(hent, 5000), w.setInterval(hentMer, 15000), w.setInterval(tikk, 1000)];
    w.addEventListener('pagehide', function () { id.forEach(function (i) { w.clearInterval(i); }); }); w.addEventListener('resize', graf);
  }

  if (document.body && document.body.getAttribute('data-mini')) { start(window, window.opener ? function () { window.opener.focus(); } : null); return; }
  var knapp = document.getElementById('b-mini'), naa = null; if (!knapp) return;
  document.addEventListener('vakt-status', function (e) { naa = e.detail; });
  function lite() { if (!window.open('/mini.html', 'starlink-vakt-mini', 'popup,width=320,height=270') && window.vaktToast) window.vaktToast('Nettleseren stoppet vinduet. Tillat sprettoppvinduer for denne siden, og prøv igjen.'); }
  function nettleser() {
    var pip = window.documentPictureInPicture;
    if (!pip) { lite(); return; }
    if (pip.window) { pip.window.close(); return; }
    pip.requestWindow({ width: 310, height: 230 }).then(function (w) {
      var l = w.document.createElement('link'); l.rel = 'stylesheet'; l.href = location.origin + '/style.css'; w.document.head.appendChild(l); w.document.documentElement.lang = 'nb'; start(w, function () { window.focus(); });
    }).catch(lite);
  }
  knapp.addEventListener('click', function () {
    var t = naa && naa.token, m = naa && naa.s && naa.s.mini;
    if (!t || !m || !m.kan) { nettleser(); return; }
    fetch('/api/mini', { method: 'POST', headers: { 'X-Vakt': t }, body: '{}' }).then(function (r) { return r.json(); }).then(function (r) { if (!r.ok) nettleser(); }).catch(nettleser);
  });
})();
