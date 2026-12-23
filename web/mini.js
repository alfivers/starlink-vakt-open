// Starlink-vakt 0.8.7: minivinduet. På Windows åpner programmet det når du minimerer oversikten, eller med knappen
// «Minivindu». Ellers åpner nettleseren det, øverst på skjermen der den kan. Vinduet henter tallene selv: status hvert
// femte sekund, og den siste timen, været og det som er viktig hvert femtende.
'use strict';
(function () {
  var TEGN = {
    varme: 'M12 3c1 4 5 5 5 10a5 5 0 0 1-10 0c0-2 1-3 2-4 0 2 1 3 2 3 1-3-1-5 1-9z', strom: 'M13 3L5 14h6l-1 7 9-12h-6z',
    ute: 'M10 14V5a2 2 0 1 1 4 0v9a4 4 0 1 1-4 0z', sno: 'M12 3v18M4 7.5l16 9M20 7.5l-16 9'
  };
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
    var d = w.document, s = null, mer = null, svikt = 0;
    function el(t, kl, tx) { var e = d.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
    function legg(til) { for (var i = 1; i < arguments.length; i++) til.appendChild(arguments[i]); return til; }
    function sett(e, tx) { if (e.textContent !== tx) e.textContent = tx; }
    function felt(tegn, navn) {
      var f = el('span', 'mini-felt'), g = d.createElementNS('http://www.w3.org/2000/svg', 'svg'), p = d.createElementNS('http://www.w3.org/2000/svg', 'path');
      g.setAttribute('viewBox', '0 0 24 24'); g.setAttribute('aria-hidden', 'true'); g.setAttribute('class', 'mt-' + tegn); p.setAttribute('d', TEGN[tegn]); g.appendChild(p);
      f.title = navn; legg(f, g, el('span', 'sr-only', navn + ': '), el('b')); f.hidden = true; f.tegn = p; f.verdi = f.lastChild; return f;
    }
    var boks = el('div', 'mini'), prikk = el('i'), dom = el('b', '', 'Henter …'), aapne = el('button', 'mini-aapne', 'Oppskaler'),
      hode = legg(el('div', 'mini-hode'), prikk, dom, aapne),
      vTit = el('b'), vTx = el('p'), vOg = el('small'), viktig = legg(el('div', 'mini-viktig'), vTit, vTx, vOg),
      pi = el('strong', '', '–'), piE = el('small', '', 'ms ping'), ned = el('span'), opp = el('span'), enhet = el('small', '', 'Mbit/s'), tall = legg(el('div', 'mini-tall'), legg(el('span'), pi, piE), ned, legg(el('span'), opp, enhet)),
      kv = el('canvas'), varme = felt('varme', 'Snøsmelting'), strom = felt('strom', 'Strømmen antennen bruker'), ute = felt('ute', 'Ute nå'),
      ant = legg(el('div', 'mini-ant'), varme, strom, ute), tap = el('span'), jit = el('span'), brudd = el('span'), bunn = legg(el('div', 'mini-bunn'), tap, jit, brudd);
    aapne.type = 'button'; aapne.title = 'Åpne hele Starlink-vakt igjen'; viktig.hidden = true; viktig.setAttribute('role', 'status'); dom.setAttribute('role', 'status'); kv.setAttribute('role', 'img');
    legg(boks, hode, viktig, tall, kv, ant, bunn); d.body.textContent = ''; d.body.className = 'mini-kropp'; d.body.appendChild(boks); d.title = 'Starlink-vakt mini';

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
    function vis() {
      if (!s) return;
      var L = window.vaktLinje(s, mer && mer.punkter), n = s.naa || {}, lk = s.lokal || {}, a = lk.dish, ute_ = L.slag === 'brudd', kjent = L.slag === 'maalt' || L.slag === 'test';
      prikk.className = ute_ ? 'bad' : L.slag === 'pause' || L.slag === 'starter' ? '' : L.slag === 'maalt' ? { godt: 'ok', middels: 'warn', daarlig: 'bad' }[L.niva] : L.slag === 'test' ? 'ok' : 'warn';
      sett(dom, L.slag === 'starter' ? 'Starter målingen …' : L.ord);
      // Tallene er gamle når programmet står på pause, nettopp har startet eller maskinen er uten nett: da dempes de.
      boks.classList.toggle('mini-stille', L.slag === 'pause' || L.slag === 'starter' || L.slag === 'utennett');
      var v = kjent ? n.A || n.B || 0 : 0; sett(pi, v > 0 ? String(Math.round(v)) : '–'); piE.hidden = !(v > 0); pi.className = v > 0 ? window.vaktGrense.ping(v) : ''; pi.parentNode.title = v > 0 ? 'Ping ut på internett akkurat nå' : 'Ingen ping å vise akkurat nå';
      ned.hidden = opp.hidden = enhet.hidden = !a; if (a) { sett(ned, '↓ ' + fart(a.ned)); sett(opp, '↑ ' + fart(a.opp)); ned.title = 'Trafikk ned nå, Mbit/s'; opp.title = 'Trafikk opp nå, Mbit/s'; }
      varme.hidden = !(a && a.varsler && a.varsler.indexOf('is_heating') >= 0); sett(varme.verdi, 'Smelter');
      var watt = a && lk.hist && lk.hist.watt; strom.hidden = !(watt > 0); sett(strom.verdi, k(watt || 0, 0) + ' W');
      var vr = mer && mer.vaer, vo = vr && vaerOrd(vr.sym); ute.hidden = !(vr && vr.temp != null);
      if (!ute.hidden) { sett(ute.verdi, String(Math.round(vr.temp)).replace('-', '−').replace(/^−0$/, '0') + ' °C' + (vo ? ', ' + vo : '')); ute.tegn.setAttribute('d', vo === 'snø' ? TEGN.sno : TEGN.ute); }
      ant.hidden = varme.hidden && strom.hidden && ute.hidden;
      var t = window.vaktSiste(mer && mer.punkter, 60);
      tap.hidden = jit.hidden = !t; if (t) { sett(tap, 'Tap ' + k(t.tap, 1) + ' %'); sett(jit, 'Jitter ' + k(t.jitter, 0) + ' ms'); tap.title = 'Pakketap, snitt den siste timen'; jit.title = 'Jitter (hvor mye pingen hopper), snitt den siste timen'; }
      brudd.hidden = !mer; if (mer) { sett(brudd, mer.brudd ? mer.brudd + ' brudd i døgnet' : 'Ingen brudd i døgnet'); brudd.title = mer.brudd ? 'Til sammen ' + varighet(mer.ute) + ' de siste 24 timene' : ''; }

      // Det viktigste øverst. Et brudd går foran alt annet.
      var liste = ((mer && mer.viktig) || []).slice();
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
      w.fetch(location.origin + '/api/status', { cache: 'no-store' }).then(json).then(function (x) { svikt = 0; s = x; vis(); tikk(); }).catch(function () {
        if (++svikt < 2) return;
        prikk.className = ''; sett(dom, 'Programmet svarer ikke'); sett(pi, '–'); pi.className = ''; piE.hidden = true; boks.classList.add('mini-stille'); viktig.hidden = true; boks.classList.remove('har-viktig');
      });
    }
    function hentMer() { w.fetch(location.origin + '/api/mini-data', { cache: 'no-store' }).then(json).then(function (x) { mer = x; vis(); tikk(); }).catch(function () { }); }
    hentMer(); hent();
    var id = [w.setInterval(hent, 5000), w.setInterval(hentMer, 15000), w.setInterval(tikk, 1000)];
    w.addEventListener('pagehide', function () { id.forEach(function (i) { w.clearInterval(i); }); }); w.addEventListener('resize', graf);
  }

  if (document.body && document.body.getAttribute('data-mini')) { start(window, window.opener ? function () { window.opener.focus(); } : null); return; }
  var knapp = document.getElementById('b-mini'), naa = null; if (!knapp) return;
  document.addEventListener('vakt-status', function (e) { naa = e.detail; });
  function lite() { if (!window.open('/mini.html', 'starlink-vakt-mini', 'popup,width=310,height=230') && window.vaktToast) window.vaktToast('Nettleseren stoppet vinduet. Tillat sprettoppvinduer for denne siden, og prøv igjen.'); }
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
