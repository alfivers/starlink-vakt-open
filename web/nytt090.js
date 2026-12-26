// Starlink-vakt 0.9.0: Wi-Fi-strekene, Wi-Fi-boksen under «Nettet mitt» og oppdateringsknappen ved versjonsnummeret.
// Alt leses fra statusen programmet alt lager. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, s = null, token = '';
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function nivaa(p) { return window.vaktGrense && window.vaktGrense.wifi ? window.vaktGrense.wifi(p) : p >= 60 ? 'godt' : p >= 40 ? 'middels' : 'daarlig'; }

  // Fire streker: én for hver påbegynte fjerdedel av signalet
  window.vaktStreker = function (p) {
    var x = el('span', 'streker ' + nivaa(p)); x.setAttribute('aria-hidden', 'true');
    for (var i = 0; i < 4; i++) x.appendChild(el('u', p > i * 25 ? 'paa' : ''));
    return x;
  };

  // ---------- Wi-Fi under «Nettet mitt» ----------
  function raad(w, f) {
    var ut = [];
    if (w.signal < 40) ut.push('Signalet er svakt. Flytt deg nærmere ruteren, eller sett et meshpunkt halvveis.');
    if (w.baand === '2,4 GHz') ut.push('Du er på 2,4 GHz. Det rekker langt, men er tregere og deles med naboene. I samme rom som ruteren er 5 GHz som regel raskere.');
    else if (w.baand && w.signal < 60) ut.push(w.baand + ' er raskt, men rekker kortere enn 2,4 GHz.');
    if (w.fart && f && f.ned > 0 && w.fart * 0.6 < f.ned) ut.push('I praksis får du gjerne rundt 60 % av koblingsfarten, altså omtrent ' + Math.round(w.fart * 0.6) + ' Mbit/s. Linja har gitt ' + Math.round(f.ned) + ' på det siste, så Wi-Fi kan være det som bremser.');
    return ut.join(' ');
  }
  var sum = '';
  function visWifi() {
    var l = s.lokal || {}, w = l.wifi, b = $('wifi-boks'); b.hidden = !(w && w.signal) || l.paa === false; if (b.hidden) return; hentGraf();
    var r = [['Bånd', w.baand || 'Ikke oppgitt'], ['Kanal', w.kanal ? String(w.kanal) : 'Ikke oppgitt'], ['Type', w.gen ? 'Wi-Fi ' + w.gen : 'Ikke oppgitt'], ['Koblingsfart ned', w.fart ? w.fart + ' Mbit/s' : 'Ikke oppgitt']];
    if (w.fart_ut) r.push(['Koblingsfart opp', w.fart_ut + ' Mbit/s']);
    if (w.dbm) r.push(['Signalstyrke', '\u2212' + -w.dbm + ' dBm']);
    if (l.ruter_ms > 0) r.push(['Svartid til ruteren', l.ruter_ms.toFixed(1).replace('.', ',') + ' ms']);
    var t = raad(w, s.fart7), ny = JSON.stringify([w.signal, r, t]); if (ny === sum) return; sum = ny;
    $('wifi-tegn').textContent = ''; $('wifi-tegn').appendChild(window.vaktStreker(w.signal));
    $('wifi-signal').textContent = 'Wi-Fi ' + w.signal + ' %'; (document.querySelector('.wifi-topp #wifi-dom') || $('wifi-dom')).textContent = { godt: 'Godt signal', middels: 'Brukbart signal', daarlig: 'Svakt signal' }[nivaa(w.signal)] || '';
    var d = $('wifi-rader'); d.textContent = ''; r.forEach(function (x) { var q = el('div'); q.appendChild(el('dt', '', x[0])); q.appendChild(el('dd', '', x[1])); d.appendChild(q); });
    $('wifi-raad').textContent = t;
  }

  // ---------- Signalet over tid ----------
  // Programmet skriver ned signalet og farten hvert minutt. Punktene er [tid, midtverdi, laveste minutt].
  var gp = '24t', gd = {}, henter = '', gx = null, kv = $('wifi-graf');
  function dato(t) { var d = new Date(t * 1000), kl = d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); return gp === '24t' ? 'Kl. ' + kl : d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' kl. ' + kl; }
  function hentGraf() {
    var p = gp; if (document.hidden || !kv.offsetParent || henter === p || gd[p] && Date.now() - gd[p].hentet < 120000) return;
    henter = p;
    function en(f) { return fetch('/api/linje?f=' + f + '&p=' + p, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }
    Promise.all([en('wifi'), en('wf')]).then(function (a) { var m = {}; (a[1].p || []).forEach(function (q) { m[q[0]] = q[1]; }); gd[p] = { hentet: Date.now(), d: a[0], fart: m }; })
      .catch(function () { gd[p] = gd[p] || { d: null }; gd[p].hentet = Date.now() - 90000; })
      .then(function () { if (henter === p) henter = ''; tegnGraf(); });
  }
  function tegnGraf() {
    var w = kv.clientWidth, h = kv.clientHeight, r = Math.min(window.devicePixelRatio || 1, 2), g = gd[gp], ut = $('wifi-gtekst'); if (!w) return;
    if (kv.width !== Math.round(w * r) || kv.height !== Math.round(h * r)) { kv.width = Math.round(w * r); kv.height = Math.round(h * r); }
    var x = kv.getContext('2d'), c = getComputedStyle(document.documentElement), F = function (n) { return c.getPropertyValue(n).trim(); }; x.setTransform(r, 0, 0, r, 0, 0); x.clearRect(0, 0, w, h);
    if (!g) { ut.textContent = 'Henter …'; return; }
    if (!g.d || !g.d.ok) { ut.textContent = 'Fikk ikke hentet tallene.'; return; }
    var d = g.d, p = d.p, v0 = 44, bunn = h - 20, X = function (t) { return v0 + (t - d.fra) / (d.til - d.fra) * (w - v0 - 4); }, Y = function (y) { return bunn - y / 100 * (bunn - 8); };
    x.font = '12px system-ui,sans-serif'; x.fillStyle = F('--mute'); x.strokeStyle = F('--line'); x.lineWidth = 1; x.textAlign = 'right';
    [0, 50, 100].forEach(function (y) { x.beginPath(); x.moveTo(v0, Y(y)); x.lineTo(w, Y(y)); x.stroke(); x.fillText(y + ' %', v0 - 6, Y(y) + 4); });
    x.fillText('Nå', w, h - 4); x.textAlign = 'left'; x.fillText({ '24t': 'For et døgn siden', '7d': 'For 7 dager siden', '30d': 'For en måned siden' }[gp], v0, h - 4);
    if (!p.length) { ut.textContent = 'Programmet skriver ned signalet hvert minutt fra nå. Kurven kommer etter hvert.'; return; }
    var bredde = Math.max(1.5, (w - v0) * d.steg / (d.til - d.fra)), midt = function (q) { return Math.max(v0, X(q[0] + d.steg / 2)); };
    p.forEach(function (q) { // én søyle per steg, i fargen signalet har ellers i programmet
      x.fillStyle = F({ godt: '--ok', middels: '--warn', daarlig: '--bad' }[nivaa(q[1])]); x.globalAlpha = 0.3; x.fillRect(midt(q) - bredde / 2, Y(q[1]), bredde + 0.3, bunn - Y(q[1])); x.globalAlpha = 1; x.fillRect(midt(q) - bredde / 2, Y(q[1]) - 1, bredde + 0.3, 2);
    });
    var so = p.map(function (q) { return q[1]; }).sort(function (a, b) { return a - b; }), lav = p.reduce(function (a, q) { return q[2] < a[2] ? q : a; }), t = 'Vanligvis ' + Math.round(so[so.length >> 1]) + ' %. Lavest ' + Math.round(lav[2]) + ' %, ' + dato(lav[0]).replace('Kl.', 'kl.') + '.';
    if (p[0][0] - d.fra > (d.til - d.fra) * 0.2) t += ' Målt fra ' + dato(p[0][0]).replace('Kl.', 'kl.') + '.';
    if (gx != null) {
      var b = p.reduce(function (a, q) { return Math.abs(midt(q) - gx) < Math.abs(midt(a) - gx) ? q : a; }); x.strokeStyle = F('--fg'); x.globalAlpha = 0.6; x.beginPath(); x.moveTo(midt(b), 4); x.lineTo(midt(b), bunn); x.stroke(); x.globalAlpha = 1;
      t = dato(b[0]) + ': ' + Math.round(b[1]) + ' %' + (g.fart[b[0]] ? ', koblet til med ' + Math.round(g.fart[b[0]]) + ' Mbit/s' : '') + (b[2] < b[1] ? ', laveste minutt ' + Math.round(b[2]) + ' %' : '');
    }
    ut.textContent = t;
  }
  Array.prototype.forEach.call($('wifi-valg').children, function (b) {
    b.addEventListener('click', function () {
      gp = b.getAttribute('data-p'); gx = null; Array.prototype.forEach.call($('wifi-valg').children, function (k) { k.classList.toggle('paa', k === b); k.setAttribute('aria-pressed', k === b); }); tegnGraf(); hentGraf();
    });
  });
  kv.addEventListener('pointermove', function (e) { gx = e.offsetX; tegnGraf(); });
  kv.addEventListener('pointerleave', function () { gx = null; tegnGraf(); });
  window.addEventListener('resize', function () { if (kv.offsetParent) tegnGraf(); });

  // ---------- Oppdatering ved versjonsnummeret ----------
  // Ett trykk ser etter. Finnes det en ny versjon, står den på knappen, og neste trykk installerer den. Er automatisk
  // oppdatering på, installeres den med en gang.
  var trykket = 0, foer = '';
  function visOppd() {
    var st = s.status || {}, k = $('b-side-oppd'), t = $('side-oppd'), nr = st.ny_nr, tekst = st.oppd_tekst || '';
    k.hidden = !s.kan_endre || !!s.butikk;
    var leter = trykket && Date.now() - trykket < 25000 && (tekst === foer && Date.now() - trykket < 4000 || tekst === 'Ser etter oppdatering …');
    k.disabled = !!leter; k.textContent = leter ? 'Ser etter …' : nr ? 'Oppdater til ' + st.ny_versjon : 'Se etter oppdatering'; k.className = 'side-oppd' + (nr && !leter ? ' pri' : '');
    t.hidden = !trykket || !!leter || !tekst; t.textContent = t.hidden ? '' : tekst;
  }
  $('b-side-oppd').addEventListener('click', function () {
    var st = (s && s.status) || {}, nr = st.ny_nr; trykket = Date.now(); foer = st.oppd_tekst || ''; this.disabled = true;
    fetch(nr ? '/api/installer' : '/api/oppdater', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(nr ? { nr: nr } : {}) })
      .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (r) { if (r && r.ok === false) throw new Error(r.why || ''); })
      .catch(function (e) { trykket = 0; $('b-side-oppd').disabled = false; $('side-oppd').hidden = false; $('side-oppd').textContent = 'Fikk ikke gjort det nå. Prøv igjen.' + (e.message && !/^\d+$/.test(e.message) ? ' ' + e.message : ''); });
  });

  document.addEventListener('vakt-status', function (e) { s = e.detail.s; token = e.detail.token || token; visWifi(); visOppd(); });
})();
