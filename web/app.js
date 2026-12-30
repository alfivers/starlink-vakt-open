// Starlink-vakt: oversikten. Alt tegnes her, uten eksterne biblioteker. Tekst settes alltid med textContent.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var token = '', periode = '24t', serie = null, status = null;
  var farge = {};
  // Fargene til grafene hentes fra stilarket.
  function lesFarger() {
    var s = getComputedStyle(document.documentElement), c = function (n) { return s.getPropertyValue(n).trim(); };
    farge = { a: c('--c-a'), b: c('--c-b'), x: c('--c-x'), o: c('--c-o'), j: c('--c-j'), l: c('--c-l'), ned: c('--c-ned'), opp: c('--c-j'), v: c('--c-v'), grid: c('--line'), tekst: c('--mute'), fg: c('--fg'), bg: c('--bg'), tom: c('--c-tom'), brudd: c('--c-brudd') };
  }
  lesFarger();

  var herFra = /^(127\.0\.0\.1|localhost)$/.test(location.hostname); // siden vises på maskinen der programmet kjører
  // En avvist endring forklares med hva man gjør, ikke bare «Avvist (403)» (0.9.2).
  window.vaktAvvist = function (kode) {
    if (kode !== 403) return 'Programmet svarte med en feil (' + kode + '). Prøv igjen.';
    if (!herFra && !(status && status.godtatt)) return 'Koden gjelder ikke lenger. Lag en ny på maskinen der programmet kjører, med «~/starlink-vakt/starlink-vakt -kode». Last så denne siden på nytt.';
    if (!herFra) return 'Herfra kan du bare lese. Endringer gjør du på maskinen der programmet kjører.';
    return 'Programmet tok ikke imot endringen. Last siden på nytt, og prøv igjen.';
  };
  function post(sti, data, igjen) {
    return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data || {}) })
      .catch(function () { throw new Error('Fikk ikke kontakt med programmet. Sjekk at det kjører, og prøv igjen.'); })
      .then(function (r) {
        // Programmet kan ha startet på nytt og fått ny nøkkel. Hent den, og prøv én gang til.
        if (r.status === 403 && !igjen && herFra) return oppdaterStatus().then(function () { return post(sti, data, true); });
        if (!r.ok) throw new Error(window.vaktAvvist(r.status)); return r.json();
      });
  }
  // I programvinduet på Windows og Mac ville lenker åpnet i Edge eller Chrome. Be programmet åpne dem i standardnettleseren.
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('a[target="_blank"]');
    if (!a || a.protocol !== 'https:' || !/Windows|Macintosh/.test(navigator.userAgent) || !/^(127\.0\.0\.1|localhost)$/.test(location.hostname)) return;
    e.preventDefault();
    var reserve = function () { window.open(a.href, '_blank', 'noopener'); };
    post('/api/apne', { url: a.href }).then(function (r) { if (!r.ok) reserve(); }).catch(reserve);
  });
  function hent(sti) { return fetch(sti, { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error('Svar ' + r.status); return r.json(); }); }
  function ms(v) { return v > 0 ? (v < 10 ? v.toFixed(1).replace('.', ',') : Math.round(v)) + ' ms' : '–'; }
  function mbit(v) { return v > 0 ? Math.round(v) + ' Mbit/s' : '–'; }
  function tid(t, medDato) {
    var d = new Date(t * 1000);
    var k = d.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' });
    return medDato ? d.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' ' + k : k;
  }
  function varighet(s) {
    if (s < 60) return s + ' sek';
    if (s < 3600) return Math.floor(s / 60) + ' min ' + (s % 60) + ' sek';
    return Math.floor(s / 3600) + ' t ' + Math.floor((s % 3600) / 60) + ' min';
  }

  // ---------- Tegning ----------
  var bildeBredde = 0; // settes bare mens «Lagre bilde» tegner grafen: ligger den i en skjult fane, har den ingen bredde selv
  function lerret(c) {
    // Høyden må huskes: c.height = … under skriver over height-attributtet, og grafen vokser ellers for hver tegning ved skjermforstørring.
    if (!c.dataset.h) c.dataset.h = c.getAttribute('height');
    var dpr = window.devicePixelRatio || 1, w = c.clientWidth || bildeBredde, h = parseInt(c.dataset.h, 10);
    c.style.height = h + 'px';
    c.width = Math.round(w * dpr); c.height = Math.round(h * dpr);
    var g = c.getContext('2d'); g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, w, h);
    g.font = '12px system-ui,sans-serif';
    return { g: g, w: w, h: h };
  }
  function pentMaks(v) {
    if (v <= 0) return 1;
    var e = Math.pow(10, Math.floor(Math.log10(v))), n = v / e;
    return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * e;
  }
  // Akser og rutenett. Returnerer funksjoner som regner om til punkter.
  function akser(L, t0, t1, ymaks, enhet, venstre) {
    var g = L.g, v = venstre || 44, b = 22, o = 8, h = L.h - b - o, w = L.w - v - 10;
    g.strokeStyle = farge.grid; g.fillStyle = farge.tekst; g.lineWidth = 1;
    for (var i = 0; i <= 4; i++) {
      var y = o + h - (h * i / 4);
      g.beginPath(); g.moveTo(v, y + 0.5); g.lineTo(v + w, y + 0.5); g.stroke();
      var trinn = ymaks * i / 4; // lave skalaer trenger en desimal, ellers står samme tall to ganger
      g.textAlign = 'right'; g.fillText((ymaks < 8 && i > 0 ? komma(trinn, 1) : Math.round(trinn)) + (i === 4 ? ' ' + enhet : ''), v - 6, y + 4);
    }
    var span = t1 - t0, steg = span <= 3600 ? 600 : span <= 86400 ? 3 * 3600 : span <= 8 * 86400 ? 86400 : 5 * 86400;
    g.textAlign = 'center';
    var start = Math.ceil(t0 / steg) * steg;
    if (steg >= 86400) { var d = new Date(t0 * 1000); d.setHours(24, 0, 0, 0); start = d.getTime() / 1000; }
    for (var t = start; t <= t1; t += steg) {
      var x = v + (t - t0) / span * w;
      g.fillText(steg >= 86400 ? new Date(t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) : tid(t), x, L.h - 6);
    }
    return { x: function (t) { return v + (t - t0) / span * w; }, y: function (val) { return o + h - Math.min(val, ymaks) / ymaks * h; }, v: v, w: w, o: o, h: h };
  }
  function linje(g, A, pkt, felt, f, bredde) {
    g.strokeStyle = f; g.lineWidth = bredde || 1.6; g.beginPath();
    var paa = false, forrige = 0;
    pkt.forEach(function (p) {
      var val = p[felt];
      var hull = forrige && p.t - forrige > 3 * steglengde();
      if (!(val > 0) || hull) { paa = false; }
      if (val > 0) { var x = A.x(p.t), y = A.y(val); if (paa) g.lineTo(x, y); else { g.moveTo(x, y); paa = true; } }
      forrige = p.t;
    });
    g.stroke();
  }
  function steglengde() { return periode === '7d' ? 900 : periode === '30d' ? 3600 : 60; }
  function tomt(L, tekst) { L.g.fillStyle = farge.tekst; L.g.textAlign = 'center'; L.g.font = '14px system-ui,sans-serif'; L.g.fillText(tekst, L.w / 2, L.h / 2); }
  function spenn() { var t1 = Date.now() / 1000; return [t1 - { '1t': 3600, '24t': 86400, '7d': 7 * 86400, '30d': 30 * 86400 }[periode], t1]; }

  var lag = { a: true, b: true, v: true, x: true, t: true, n: true }; // hva som vises i pinggrafen
  Array.prototype.forEach.call(document.querySelectorAll('#ping-lag .lag'), function (k) {
    k.addEventListener('click', function () {
      var n = k.getAttribute('data-lag'); lag[n] = !lag[n]; k.setAttribute('aria-pressed', lag[n] ? 'true' : 'false'); if (serie) tegnPing();
    });
  });
  function tegnPing() {
    var L = lerret($('c-ping')), p = serie.punkter || [];
    if (!p.length) return tomt(L, 'Målingene kommer etter det første minuttet.');
    var s = spenn(), xs = p.map(function (m) { return m.x; }).filter(function (v) { return v > 0; }).sort(function (a, b) { return a - b; });
    var ymaks = pentMaks(Math.max(60, xs.length ? xs[Math.floor(xs.length * 0.98)] : 60) * 1.1);
    var A = akser(L, s[0], s[1], ymaks, 'ms'), g = L.g;
    grafHusk('c-ping', A, s[0], s[1], minuttLinjer);
    var tilLag = { g: g, A: A, s: s, farge: farge, p: p, serie: serie, bw: Math.max(1, A.w / ((s[1] - s[0]) / steglengde())), topper: lag.t, normalt: lag.n };
    if (window.vaktLag) window.vaktLag.bak(tilLag);
    (serie.brudd || []).forEach(function (b) { g.fillStyle = farge.brudd; var x0 = A.x(b.s), x1 = Math.max(A.x(b.s + b.d), x0 + 2); g.fillRect(x0, A.o, x1 - x0, A.h); });
    if (merke > s[0] && merke < s[1]) { // tidspunktet til saken brukeren kom fra
      g.strokeStyle = farge.fg; g.lineWidth = 1; g.setLineDash([4, 3]); g.beginPath(); g.moveTo(A.x(merke), A.o); g.lineTo(A.x(merke), A.o + A.h); g.stroke(); g.setLineDash([]);
    }
    var bw = Math.max(1, A.w / ((s[1] - s[0]) / steglengde()));
    if (lag.x) p.forEach(function (m) { // spredningen: lyst fra raskeste til de verste 5 %, mørkere for den midterste halvdelen
      if (!(m.x > 0 && m.a > 0)) return;
      var lo = m.mi > 0 ? m.mi : Math.min(m.a, m.b > 0 ? m.b : m.a), y0 = A.y(m.x), X = A.x(m.t);
      g.fillStyle = farge.x; g.fillRect(X, y0, bw, Math.max(1, A.y(lo) - y0));
      if (m.q3 > 0) g.fillRect(X, A.y(m.q3), bw, Math.max(1, A.y(m.q1) - A.y(m.q3)));
    });
    if (lag.v) linje(g, A, p, 'v', farge.v, 1.2);
    if (lag.b) linje(g, A, p, 'b', farge.b, 1.3);
    if (lag.a) linje(g, A, p, 'a', farge.a, 1.8);
    if (window.vaktLag) window.vaktLag.foran(tilLag);
  }
  function tegnJitter() {
    var L = lerret($('c-jitter')), p = serie.punkter || [];
    if (!p.length) return tomt(L, 'Ingen målinger ennå.');
    var s = spenn(), js = p.map(function (m) { return m.j; }).sort(function (a, b) { return a - b; });
    var ymaks = pentMaks(Math.max(10, js[Math.floor(js.length * 0.98)] || 10) * 1.1);
    var A = akser(L, s[0], s[1], ymaks, 'ms'), g = L.g, bw = Math.max(1, A.w / ((s[1] - s[0]) / steglengde()));
    grafHusk('c-jitter', A, s[0], s[1], minuttLinjer);
    g.fillStyle = farge.l;
    p.forEach(function (m) { if (m.l > 0) { var hh = Math.max(2, m.l / 100 * A.h); g.fillRect(A.x(m.t), A.o + A.h - hh, bw, hh); } });
    linje(g, A, p, 'j', farge.j, 1.6);
  }
  function tegnVarme() {
    var L = lerret($('c-varme')), g = L.g, v = serie.varme || [], dager = ['man', 'tir', 'ons', 'tor', 'fre', 'lør', 'søn'];
    var alle = []; v.forEach(function (r) { r.forEach(function (x) { if (x > 0) alle.push(x); }); });
    if (!alle.length) return tomt(L, 'Trenger noen timer med målinger.');
    alle.sort(function (a, b) { return a - b; });
    var lo = alle[0], hi = alle[Math.floor(alle.length * 0.95)] || lo + 1, venstre = 34, topp = 4, bunn = 20;
    var cw = (L.w - venstre - 4) / 24, ch = (L.h - topp - bunn) / 7;
    for (var d = 0; d < 7; d++) {
      g.fillStyle = farge.tekst; g.textAlign = 'right'; g.fillText(dager[d], venstre - 6, topp + d * ch + ch / 2 + 4);
      for (var h = 0; h < 24; h++) {
        var x = v[d] && v[d][h];
        if (!(x > 0)) { g.fillStyle = farge.tom; } else {
          var k = Math.max(0, Math.min(1, (x - lo) / Math.max(1, hi - lo)));
          g.fillStyle = 'rgb(' + Math.round(56 + k * 183) + ',' + Math.round(189 - k * 106) + ',' + Math.round(248 - k * 168) + ')';
        }
        g.fillRect(venstre + h * cw + 1, topp + d * ch + 1, cw - 2, ch - 2);
      }
    }
    g.textAlign = 'center'; g.fillStyle = farge.tekst;
    for (var t = 0; t < 24; t += 3) g.fillText(String(t).padStart(2, '0'), venstre + t * cw + cw / 2, L.h - 5);
  }
  function tegnFordeling() {
    var L = lerret($('c-fordeling')), g = L.g, f = serie.fordeling || [], sum = f.reduce(function (a, b) { return a + b; }, 0);
    if (!sum) return tomt(L, 'Ingen målinger ennå.');
    var navn = ['< 20', '20–30', '30–50', '50–100', '100–200', '> 200'], fa = ['#4ade80', '#67e8f9', '#38bdf8', '#ffd54f', '#ffb74d', '#ef5350'];
    var venstre = 70, rh = (L.h - 8) / f.length;
    f.forEach(function (n, i) {
      var andel = n / sum, w = (L.w - venstre - 60) * andel, y = 4 + i * rh;
      g.fillStyle = farge.tekst; g.textAlign = 'right'; g.fillText(navn[i] + ' ms', venstre - 8, y + rh / 2 + 4);
      g.fillStyle = fa[i]; g.fillRect(venstre, y + 4, Math.max(1, w), rh - 8);
      g.fillStyle = farge.fg; g.textAlign = 'left'; g.fillText(komma(andel * 100, andel < 0.1 ? 1 : 0) + ' %', venstre + w + 6, y + rh / 2 + 4);
    });
  }
  function tegnFart() {
    var L = lerret($('c-fart')), f = serie.fart || [];
    if (!f.length) return tomt(L, 'Ingen hastighetstester ennå. Trykk «Hastighetstest», eller vent på den planlagte.');
    var t1 = Date.now() / 1000, t0 = Math.min(f[0].t - 3600, t1 - 86400), maks = 0;
    f.forEach(function (x) { maks = Math.max(maks, x.ned, x.opp); });
    var A = akser(L, t0, t1 + 3600, pentMaks(maks * 1.1), 'Mbit/s', 64), g = L.g;
    var bw = Math.max(3, Math.min(14, A.w / f.length / 2.4));
    grafHusk('c-fart', A, t0, t1 + 3600, fartLinjer);
    f.forEach(function (x) {
      var cx = A.x(x.t);
      g.fillStyle = farge.ned; g.fillRect(cx - bw, A.y(x.ned), bw, A.o + A.h - A.y(x.ned));
      g.fillStyle = farge.opp; g.fillRect(cx, A.y(x.opp), bw, A.o + A.h - A.y(x.opp));
    });
  }
  // Været og linja, siste 48 timer: øverst ping og pakketap, nederst nedbør og temperatur.
  function tegnVaer() {
    var L = lerret($('c-vaer')), g = L.g, v = serie.vaer || [], tt = serie.timer48 || [];
    $('v-vaer-tom').hidden = v.length > 0;
    if (!v.length && !tt.length) return tomt(L, 'Ingen vær ennå.');
    var t1 = Date.now() / 1000, t0 = t1 - 48 * 3600, hh = Math.floor(L.h / 2);
    var pm = 0; tt.forEach(function (x) { pm = Math.max(pm, x.a); });
    var A = akser({ g: g, w: L.w, h: hh }, t0, t1, pentMaks(Math.max(60, pm) * 1.1), 'ms'), bw = Math.max(2, A.w / 48 - 2);
    grafHusk('c-vaer', A, t0, t1, vaerLinjer);
    g.fillStyle = farge.l;
    tt.forEach(function (x) { if (x.l > 0) { var h = Math.max(2, Math.min(100, x.l * 10) / 100 * A.h); g.fillRect(A.x(x.t), A.o + A.h - h, bw, h); } });
    g.strokeStyle = farge.a; g.lineWidth = 1.8; g.beginPath();
    var forr = 0; tt.forEach(function (x) { if (!(x.a > 0)) { forr = 0; return; } var X = A.x(x.t + 1800), Y = A.y(x.a); if (forr && x.t - forr <= 7200) g.lineTo(X, Y); else g.moveTo(X, Y); forr = x.t; });
    g.stroke();
    g.save(); g.translate(0, hh);
    var nm = 0, tmin = 99, tmax = -99;
    v.forEach(function (x) { if (x.nedbor != null) nm = Math.max(nm, x.nedbor); if (x.temp != null) { tmin = Math.min(tmin, x.temp); tmax = Math.max(tmax, x.temp); } });
    var B = akser({ g: g, w: L.w, h: L.h - hh }, t0, t1, pentMaks(Math.max(2, nm) * 1.1), 'mm');
    g.fillStyle = farge.ned;
    v.forEach(function (x) { if (x.nedbor > 0) { var y = B.y(x.nedbor); g.fillRect(B.x(x.t), y, bw, B.o + B.h - y); } });
    if (tmax > -99) {
      var lo = Math.floor(tmin - 1), hi = Math.ceil(tmax + 1), ty = function (c) { return B.o + B.h - (c - lo) / (hi - lo) * B.h; };
      g.strokeStyle = farge.opp; g.lineWidth = 1.8; g.beginPath(); var paa = false;
      v.forEach(function (x) { if (x.temp == null) { paa = false; return; } var X = B.x(x.t + 1800), Y = ty(x.temp); if (paa) g.lineTo(X, Y); else { g.moveTo(X, Y); paa = true; } });
      g.stroke(); g.fillStyle = farge.opp; g.textAlign = 'right';
      g.fillText(hi + ' °C', L.w - 12, B.o + 10); g.fillText(lo + ' °C', L.w - 12, B.o + B.h - 4);
    }
    g.restore();
  }
  function tegnAlt() { if (!serie) return; tegnPing(); tegnJitter(); tegnVarme(); tegnFordeling(); tegnFart(); tegnVaer(); visTidslinje(); visVarsel(); }
  var vaerNavn = { clearsky: 'Klarvær', fair: 'Lettskyet', partlycloudy: 'Delvis skyet', cloudy: 'Skyet', fog: 'Tåke', rain: 'Regn', lightrain: 'Lett regn', heavyrain: 'Kraftig regn', rainshowers: 'Regnbyger', lightrainshowers: 'Lette regnbyger', heavyrainshowers: 'Kraftige regnbyger', sleet: 'Sludd', lightsleet: 'Lett sludd', heavysleet: 'Kraftig sludd', sleetshowers: 'Sluddbyger', snow: 'Snø', lightsnow: 'Lett snø', heavysnow: 'Kraftig snø', snowshowers: 'Snøbyger', lightsnowshowers: 'Lette snøbyger', heavysnowshowers: 'Kraftige snøbyger' };
  function vaerTekst(sym) { if (!sym) return ''; var b = String(sym).replace(/_(day|night|polartwilight)$/, '').replace(/andthunder$/, ''); return (vaerNavn[b] || b) + (/andthunder/.test(sym) ? ' og torden' : ''); }
  // ---------- Værikoner (egne tegninger, samme symbolkoder som MET/Yr bruker) ----------
  var SVGNS = 'http://www.w3.org/2000/svg';
  function sv(navn, att, foreldre) { var e = document.createElementNS(SVGNS, navn); for (var k in att) { var v = String(att[k]); if (v.indexOf('var(') === 0) e.style.setProperty(k, v); else e.setAttribute(k, v); } if (foreldre) foreldre.appendChild(e); return e; }
  function sol(g, x, y, r) {
    for (var i = 0; i < 8; i++) { var v = i * Math.PI / 4; sv('line', { x1: x + Math.cos(v) * (r + 4), y1: y + Math.sin(v) * (r + 4), x2: x + Math.cos(v) * (r + 9), y2: y + Math.sin(v) * (r + 9), stroke: 'var(--vi-sol)', 'stroke-width': 3, 'stroke-linecap': 'round' }, g); }
    sv('circle', { cx: x, cy: y, r: r, fill: 'var(--vi-sol)' }, g);
  }
  function maane(g, x, y, r) { sv('path', { d: 'M' + (x + r * 0.3) + ' ' + (y - r) + 'A' + r + ' ' + r + ' 0 1 0 ' + (x + r) + ' ' + (y + r * 0.45) + 'A' + (r * 0.8) + ' ' + (r * 0.8) + ' 0 0 1 ' + (x + r * 0.3) + ' ' + (y - r) + 'Z', fill: 'var(--vi-maane)' }, g); }
  function sky(g, mork, dx, dy, s) {
    s = s || 1; dx = dx || 0; dy = dy || 0;
    sv('path', { d: 'M' + (14 * s + dx) + ' ' + (46 * s + dy) + 'h' + (34 * s) + 'a' + (10 * s) + ' ' + (10 * s) + ' 0 0 0 0-' + (20 * s) + 'a' + (14 * s) + ' ' + (14 * s) + ' 0 0 0-' + (26 * s) + '-' + (4 * s) + 'a' + (11 * s) + ' ' + (11 * s) + ' 0 0 0-' + (8 * s) + ' ' + (24 * s) + 'z', fill: mork ? 'var(--vi-sky2)' : 'var(--vi-sky)', stroke: 'var(--vi-kant)', 'stroke-width': 1.5 }, g);
  }
  function vaerIkon(sym, vind) {
    var s = String(sym || ''), natt = /_night/.test(s), b = s.replace(/_(day|night|polartwilight)$/, '');
    var g = sv('svg', { viewBox: '0 0 64 64', role: 'img' });
    var tung = /^heavy/.test(b), lett = /^light/.test(b), torden = /thunder/.test(b);
    var nedbor = /rain/.test(b) ? 'regn' : /sleet/.test(b) ? 'sludd' : /snow/.test(b) ? 'sno' : '';
    if (b === 'clearsky') { if (natt) maane(g, 30, 32, 16); else sol(g, 32, 32, 12); }
    else if (b === 'fair') { if (natt) maane(g, 26, 24, 12); else sol(g, 24, 24, 9); sky(g, false, 10, 8, 0.8); }
    else if (b === 'partlycloudy') { if (natt) maane(g, 22, 20, 11); else sol(g, 22, 20, 9); sky(g, false, 4, 4, 0.95); }
    else if (b === 'fog') { for (var i = 0; i < 4; i++) sv('line', { x1: 10 + (i % 2) * 6, y1: 22 + i * 8, x2: 54 - (i % 2) * 6, y2: 22 + i * 8, stroke: 'var(--vi-taake)', 'stroke-width': 4, 'stroke-linecap': 'round' }, g); }
    else if (b) { if (/showers/.test(b)) { if (natt) maane(g, 20, 16, 9); else sol(g, 20, 16, 7); } sky(g, tung || torden, 0, -6); }
    if (nedbor) {
      var n = tung ? 3 : lett ? 1 : 2, xs = n === 1 ? [32] : n === 2 ? [24, 40] : [18, 32, 46];
      xs.forEach(function (x, i) {
        var type = nedbor === 'sludd' ? (i % 2 ? 'sno' : 'regn') : nedbor;
        if (type === 'regn') sv('line', { x1: x + 2, y1: 46, x2: x - 3, y2: 58, stroke: 'var(--vi-regn)', 'stroke-width': 3.5, 'stroke-linecap': 'round' }, g);
        else { [0, 60, 120].forEach(function (v) { var a = v * Math.PI / 180; sv('line', { x1: x - Math.cos(a) * 7, y1: 53 - Math.sin(a) * 7, x2: x + Math.cos(a) * 7, y2: 53 + Math.sin(a) * 7, stroke: 'var(--vi-sno)', 'stroke-width': 3, 'stroke-linecap': 'round' }, g); }); }
      });
    }
    if (torden) sv('path', { d: 'M34 38l-8 12h6l-4 10 11-14h-6l4-8z', fill: 'var(--vi-sol)' }, g);
    if (vind >= 10) { ['M6 14h30a5 5 0 1 0-5-5', 'M6 22h40a5 5 0 1 1-5 5'].forEach(function (d) { sv('path', { d: d, fill: 'none', stroke: 'var(--vi-vind)', 'stroke-width': 3, 'stroke-linecap': 'round' }, g); }); }
    if (!b) sv('text', { x: 32, y: 40, 'text-anchor': 'middle', 'font-size': 22, fill: 'var(--mute)' }, g).textContent = '?';
    return g;
  }
  function komma(v, d) { return v == null ? '–' : Number(v).toFixed(d == null ? 1 : d).replace('.', ','); }
  function visVaerFlis() {
    var v = (serie && serie.vaer) || [], x = v[v.length - 1], ik = $('v-vaer-ikon');
    ik.textContent = ''; window.vaerScene.sett(x);
    if (!x) { settTekst('v-vaer', '–'); settTekst('v-vaer-u', status && status.deler === false ? 'Været vises når du velger stedet ditt, eller slår på deling under Innstillinger.' : 'Været kommer etter første sending'); visStripe(v); if (window.vaktMittVaer) window.vaktMittVaer(status, { tekst: vaerTekst, ikon: vaerIkon, komma: komma }); return; }
    ik.appendChild(vaerIkon(x.sym, x.vind));
    settTekst('v-vaer', x.temp != null ? komma(x.temp) + ' °C' : '–');
    settTekst('v-vaer-u', [vaerTekst(x.sym), x.nedbor > 0 ? komma(x.nedbor) + ' mm' : '', x.vind != null ? Math.round(x.vind) + ' m/s vind' : '', nerd && x.kp != null ? 'Kp ' + komma(x.kp) : ''].filter(Boolean).join(', ') + '. Fra Meteorologisk institutt.');
    visStripe(v);
    if (window.vaktMittVaer) window.vaktMittVaer(status, { tekst: vaerTekst, ikon: vaerIkon, komma: komma });
  }
  // Én rute per tredje time de siste 48 timene.
  function visStripe(v) {
    var boks = $('vaerstripe'); boks.textContent = '';
    if (!v.length) { boks.hidden = true; return; }
    boks.hidden = false;
    var per = {}; v.forEach(function (x) { per[x.t] = x; });
    var naa = Math.floor(Date.now() / 3600000) * 3600, t0 = naa - 45 * 3600;
    for (var t = t0; t <= naa; t += 3 * 3600) {
      var x = per[t] || per[t + 3600] || per[t + 7200], d = document.createElement('div'); d.className = 'vt';
      var kl = document.createElement('span'); kl.textContent = new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit' }); d.appendChild(kl);
      if (x) {
        d.appendChild(vaerIkon(x.sym, x.vind));
        var tb = document.createElement('b'); tb.textContent = x.temp != null ? Math.round(x.temp) + '°' : '–'; d.appendChild(tb);
        var nb = 0; for (var k = 0; k < 3; k++) { var y = per[t + k * 3600]; if (y && y.nedbor) nb += y.nedbor; }
        var ns = document.createElement('span'); ns.className = 'nb'; ns.textContent = nb > 0 ? komma(nb) + ' mm' : ''; d.appendChild(ns);
        d.title = vaerTekst(x.sym) + (x.vind != null ? ', ' + Math.round(x.vind) + ' m/s' : '');
      } else { var tom = document.createElement('b'); tom.textContent = '–'; d.appendChild(tom); }
      boks.appendChild(d);
    }
  }
  // Dom i klartekst for «Linja nå».
  var G = window.vaktGrense;
  function karakterPing(p) { return p > 0 ? [G.ping(p)] : null; }
  var NETTORD = { fiber: 'Fiberlinja', mobil: 'Mobillinja', kabel: 'Kabellinja' };
  function visDom(s) {
    var n = s.naa || {}, st = s.status || {}, fl = $('f-scene'), L = window.vaktLinje(s, serie && (serie.siste || serie.punkter)); // punkter følger perioden i grafen, siste er alltid minutter
    var bf0 = $('v-brafor'); if (bf0) bf0.hidden = true; // vises bare når linja er målt
    var sek = n.Tid ? Math.max(0, Math.round(Date.now() / 1000 - n.Tid)) : null;
    settTekst('v-sist', sek == null ? '' : 'Siste måling for ' + sek + ' sek siden' + (st.fart_kjorer ? ', hastighetstest pågår' : '') + (nerd ? ' · metode ' + (st.ping_metode || '?') : ''));
    settTekst('v-status', L.ord.replace(/^Linja/, annetNett(s) ? NETTORD[st.nett || s.nett] || 'Linja' : 'Starlink-linja'));
    if (L.slag === 'pause') { fl.className = 'helt'; settTekst('v-status-u', 'Målingene står stille. Trykk «Start alle målinger» for å sette dem i gang igjen.'); return; }
    if (L.slag === 'utennett') { fl.className = 'helt middels'; settTekst('v-status-u', 'Denne maskinen har ingen nettverksforbindelse. Sjekk Wi-Fi eller kabel. Det regnes ikke som brudd på linja.'); return; }
    if (L.slag === 'starter') { fl.className = 'helt'; settTekst('v-status-u', 'Første måling kommer om noen sekunder.'); return; }
    if (L.slag === 'brudd') { fl.className = 'helt bad'; settTekst('v-status-u', 'Ingen svar fra nettet siden ' + tid(n.BruddFra) + '. ' + (annetNett(s) && n.Aarsak !== 'lokal' ? 'Ligger feilen utenfor huset, er det leverandøren som må rette den. Sjekk at boksen deres har strøm, og start den på nytt hvis det varer.' : bruddRaad[n.Aarsak] || 'Sjekk at antennen har strøm og fri sikt mot himmelen.') + (n.Aarsak === 'lokal' || annetNett(s) ? '' : ' Er det bare deg? Se fra mobilen: starlink.iversenonline.no/bare-meg.html')); return; }
    if (L.slag === 'test') { fl.className = 'helt ok'; settTekst('v-status-u', 'Det tar omtrent et halvt minutt. Tallene kommer her mens testen går.'); return; }
    if (L.slag === 'ujevn') { fl.className = 'helt middels'; settTekst('v-status-u', 'Noen pinger kommer ikke fram akkurat nå.'); return; }
    var rf = window.vaktReserve ? window.vaktReserve(s) : 0;
    if (rf) { fl.className = 'helt middels'; settTekst('v-status', 'Reservelinja er i bruk'); settTekst('v-status-u', 'Starlink har vært borte siden kl. ' + tid(rf).replace(':', '.') + '. Nettet ditt går en annen vei så lenge.'); return; }
    // På VPN går pingen gjennom tunnelen. Da skal ikke overskriften si noe om linja. Antennens egen ping gjelder Starlink alene.
    if (s.reserve && s.reserve.vpn) {
      var dp = s.lokal && s.lokal.dish && s.lokal.dish.pop_ping, vp = n.A > 0 ? n.A : n.B > 0 ? n.B : L.ping; fl.className = 'helt';
      settTekst('v-status', 'Du er på VPN');
      settTekst('v-status-u', 'Svaret tar ' + Math.round(vp) + ' ms gjennom VPN-en.' + (dp > 0 ? ' Starlink-linja alene svarer på ' + Math.round(dp) + ' ms.' : '') + ' Tallene holdes utenfor statistikken din.'); return;
    }
    var nivaa = L.niva, p = L.ping, tap = L.tap;
    var pt = (L.kvarter ? 'Pingen siste kvarter er ' : 'Pingen er ') + Math.round(p) + ' ms', fersk = L.fersk, tekst = pt + (fersk === 'godt' ? '. Det er vanlig på Starlink.' : fersk === 'middels' ? '. Linja holder til det meste, men er litt dårligere enn vanlig.' : '. Du kan merke det i samtaler og spill.');
    if (annetNett(s) && fersk === 'godt') tekst = pt + '. Det er bra.';
    var fo = window.vaktForste ? window.vaktForste(s) : null; if (fo && fersk === 'godt' && nivaa === 'godt') { settTekst('v-status', 'Linja ser god ut så langt'); tekst = window.vaktMaalt(fo); }
    if (tap >= 0.5) tekst += ' Siste kvarter forsvant ' + komma(tap) + ' % av pakkene.';
    fl.className = 'helt ' + (nivaa === 'godt' ? 'ok' : nivaa === 'daarlig' ? 'bad' : nivaa);
    settTekst('v-status-u', tekst);
    // «Bra for …»: tre merker under dommen. Lages første gang de trengs.
    var bf = $('v-brafor');
    if (!bf) { bf = document.createElement('p'); bf.id = 'v-brafor'; bf.className = 'brafor'; $('v-status-u').parentNode.insertBefore(bf, $('v-status-u').nextSibling); }
    var merker = window.vaktBraFor(L, s.fart_linja); bf.hidden = false;
    if (!merker.length) { if (bf.children.length !== 1) { bf.textContent = ''; var vent = document.createElement('span'); vent.textContent = 'Sjekker hva linja holder til. Det tar noen minutter'; bf.appendChild(vent); } return; }
    if (bf.children.length !== merker.length) { bf.textContent = ''; merker.forEach(function () { var m = document.createElement('span'); m.appendChild(document.createElement('b')); m.appendChild(document.createTextNode('')); bf.appendChild(m); }); }
    merker.forEach(function (x, i) { var m = bf.children[i]; m.className = 'brafor-' + x.niva; m.title = x.hvorfor + '.'; if (m.firstChild.textContent !== x.navn) m.firstChild.textContent = x.navn; var o = ' ' + x.ord.toLowerCase() + (x.grunn ? ', ' + x.grunn : ''); if (m.lastChild.nodeValue !== o) m.lastChild.nodeValue = o; });
  }
  // ---------- Årsak til brudd, antennen og ruteren ----------
  var aarsakNavn = { hindring: 'Hindring foran antennen', nett: 'Starlink-nettet', antenne: 'Antennen selv', lokal: 'Hjemmenettet', ute: 'Utenfor huset' };
  var bruddRaad = {
    hindring: 'Antennen melder at noe står i veien for sikten mot satellittene, for eksempel trær eller snø.',
    nett: 'Antennen har strøm, men får ikke kontakt med Starlink-nettet. Det går som regel over av seg selv.',
    antenne: 'Antennen er selv ute av drift akkurat nå, for eksempel omstart, oppdatering eller varmevern.',
    lokal: 'Ruteren svarer heller ikke, så feilen ligger i hjemmenettet: Wi-Fi, kabel eller ruter.',
    ute: 'Ruteren svarer, så hjemmenettet er i orden. Feilen ligger hos antennen eller lenger ute.'
  };
  // Andre nett enn Starlink har ingen antenne å peke på.
  function bruddHjelp(k) { return k === 'ute' && annetNett(status || {}) ? 'Ruteren svarer, så hjemmenettet er i orden. Feilen ligger hos leverandøren eller lenger ute.' : bruddRaad[k]; }
  var kodeNavn = { OBSTRUCTED: 'sikten er hindret', NO_SATS: 'ingen satellitter i sikte', NO_SCHEDULE: 'ingen tildelt satellitt', NO_DOWNLINK: 'ikke signal ned', NO_PINGS: 'ikke svar fra Starlink-punktet', SKY_SEARCH: 'antennen søker på himmelen',
    BOOTING: 'antennen starter', STOWED: 'antennen er parkert', THERMAL_SHUTDOWN: 'varmevern', ACTUATOR_ACTIVITY: 'antennen flytter seg', CABLE_TEST: 'kabeltest', SLEEPING: 'hvilemodus', INHIBIT_RF: 'sending er slått av', UNKNOWN: 'ukjent årsak' };
  var varselNavn = { motors_stuck: 'Motorene står fast', thermal_shutdown: 'Slått av på grunn av varme', thermal_throttle: 'Bremser på grunn av varme', unexpected_location: 'Antennen er et annet sted enn ventet', mast_not_near_vertical: 'Masten står ikke loddrett',
    slow_ethernet_speeds: 'Kabelen gir lav hastighet', slow_ethernet_speeds_100: 'Kabelen gir bare 100 Mbit/s', install_pending: 'Programvareoppdatering venter', is_heating: 'Snøsmelting er på', power_supply_thermal_throttle: 'Strømforsyningen er varm',
    is_power_save_idle: 'Strømsparing er på', low_motor_current: 'Lav motorstrøm', lower_signal_than_predicted: 'Svakere signal enn ventet', obstruction_map_reset: 'Hindringskartet er nullstilt', dish_water_detected: 'Vann oppdaget i antennen',
    router_water_detected: 'Vann oppdaget i ruteren', upsu_router_port_slow: 'Porten til ruteren på strømforsyningen går sakte', no_ethernet_link: 'Ingen kabelforbindelse' };
  var sperreNavn = { NO_ACTIVE_ACCOUNT: 'Ingen aktivt abonnement', TOO_FAR_FROM_SERVICE_ADDRESS: 'For langt fra adressen i abonnementet', IN_OCEAN: 'Til havs uten riktig abonnement', BLOCKED_COUNTRY: 'Landet er sperret', DATA_OVERAGE_SANDBOX_POLICY: 'Datakvoten er brukt opp',
    CELL_IS_DISABLED: 'Området er stengt', ROAM_RESTRICTED: 'Roaming er begrenset', UNKNOWN_LOCATION: 'Antennen vet ikke hvor den er', ACCOUNT_DISABLED: 'Kontoen er stengt', UNSUPPORTED_VERSION: 'Programvaren er for gammel', MOVING_TOO_FAST_FOR_POLICY: 'Beveger seg for fort for abonnementet',
    BLOCKED_AREA: 'Området er sperret', OUTSIDE_HOME_REGION: 'Utenfor hjemområdet' };
  function aarsakTekst(b) { return b.plan ? 'Planlagt: antennen fikk ny programvare' : b.str === 'hus' ? 'Strømbrudd: strømmen var borte i huset' : b.str ? 'Antennen mistet strømmen' : b.k ? aarsakNavn[b.k] || b.k : 'Ukjent'; }
  // Brukerens egne merknader. Valgene må være de samme som i merknad.go.
  var egenNavn = { trakk: 'Jeg trakk ut', omstart: 'Omstart', strom: 'Strømbrudd', flyttet: 'Flyttet antennen', annet: 'Annet' };
  function egenTekst(b) { return [b.egen ? egenNavn[b.egen] || b.egen : '', b.merk || ''].filter(Boolean).join(': '); }
  function merknadSkjema(boks, b) {
    if (status && status.kan_endre === false) return; // fra mobilen kan man bare lese
    var f = document.createElement('form'), v = document.createElement('select'), t = document.createElement('input'), k = document.createElement('button'), s = document.createElement('span');
    f.className = 'merknad'; v.setAttribute('aria-label', 'Hva skjedde'); t.type = 'text'; t.maxLength = 200; t.placeholder = 'Egen merknad (valgfritt)'; t.setAttribute('aria-label', 'Egen merknad'); t.value = b.merk || '';
    [['', 'Velg hva som skjedde']].concat(Object.keys(egenNavn).map(function (n) { return [n, egenNavn[n]]; })).forEach(function (p) { var o = document.createElement('option'); o.value = p[0]; o.textContent = p[1]; v.appendChild(o); });
    v.value = b.egen || ''; k.type = 'submit'; k.textContent = 'Lagre'; s.setAttribute('role', 'status');
    f.addEventListener('submit', function (e) {
      e.preventDefault(); k.disabled = true;
      post('/api/brudd-merknad', { s: b.s, egen: v.value, merk: t.value }).then(function () { b.egen = v.value; b.merk = t.value.trim(); s.textContent = 'Lagret'; return hentSerie(); })
        .catch(function () { s.textContent = 'Kunne ikke lagre. Prøv igjen.'; }).then(function () { k.disabled = false; });
    });
    [v, t, k, s].forEach(function (x) { f.appendChild(x); });
    boks.insertBefore(f, boks.querySelector('.lukk'));
  }
  function lokalRad(boks, navn, verdi, under, nivaa) {
    var r = document.createElement('div'), a = document.createElement('span'), v = document.createElement('b');
    r.className = 'lokalrad'; a.className = 'etikett'; a.textContent = navn; v.textContent = verdi; if (nivaa) v.className = nivaa;
    var tegn = radTegn(navn, verdi, nivaa); if (tegn) r.appendChild(tegn);
    r.appendChild(a); r.appendChild(v);
    if (under) { var u = document.createElement('small'); u.textContent = under; r.appendChild(u); }
    boks.appendChild(r);
  }
  // Ikonet i hjørnet av hver rute. Tegnes av nytt076.js.
  var RADIKON = [[/^Mesh|[Rr]uter/, 'ruter'], [/^Denne maskinen/, 'pc'], [/^Starlinks nett|^Satellitt/, 'satellitt'], [/^Internett|^Navnetjener|^IPv[46]/, 'globus'], [/^Hindring/, 'sikt'], [/brudd|Pakketap/i, 'tap'], [/ping|^Svartid/i, 'puls'],
    [/^Kabel/, 'kabel'], [/^Fart/, 'maaler'], [/^Oppdatering/, 'oppd'], [/^Varme/, 'varme'], [/^Strøm|^Forbruk|pris/, 'strom'], [/^Varsel/, 'varsel'], [/^Skadevare/, 'skjold'], [/^Oppetid/, 'klokke'], [/^Jitter/, 'bolge'], [/^Trafikk/, 'trafikk'], [/[Aa]ntenne/, 'parabol']];
  function radTegn(navn, verdi, nivaa) {
    var t = window.vaktTegn, e = null; if (!t) return null;
    var pst = /^(\d+) %$/.exec(verdi);
    if (/^Signal/.test(navn) && pst) e = t.ring(+pst[1]);
    else RADIKON.some(function (x) { if (x[0].test(navn)) e = t.ikon(x[1]); return !!e; });
    if (e && nivaa) e.classList.add(nivaa);
    return e;
  }
  function oppetidTekst(s) { var d = Math.floor(s / 86400), t = Math.floor(s % 86400 / 3600); return d > 0 ? d + ' d ' + t + ' t' : t > 0 ? t + ' t ' + Math.floor(s % 3600 / 60) + ' min' : Math.max(1, Math.floor(s / 60)) + ' min'; }
  function visLokal(s) {
    var l = s.lokal || {}, boks = $('lokal'); boks.textContent = '';
    if (!l.paa) { var p = document.createElement('p'); p.className = 'liten'; p.textContent = 'Måling av hjemmenettet er slått av. Du kan slå den på under Innstillinger.'; boks.appendChild(p); return; }
    var kilde = { valgt: 'adressen du har skrevet inn', funnet: 'funnet automatisk', standard: 'Starlink-ruterens vanlige adresse', starlink: 'Starlinks egen adresse (ruteren står i bypass)' }[l.ruter_kilde] || '';
    if (l.vei && l.vei.length) { /* ruteren vises i veien ut, over */ }
    else if (!l.ruter && status && status.kan_endre) lokalRad(boks, 'Ruteren', 'Ikke funnet', 'Skriv inn adressen under Innstillinger', 'middels');
    else if (l.ruter_maate === 'stum') lokalRad(boks, 'Ruteren', 'Svarer ikke på måling', l.ruter + ' · ' + kilde + ' · satt opp til å ikke svare, og det er ikke en feil');
    else if (!l.ruter_tid) lokalRad(boks, 'Ruteren', 'Måler …', l.ruter + ' · ' + kilde);
    else if (l.ruter_ms > 0) lokalRad(boks, 'Ruteren', ms(l.ruter_ms), l.ruter + ' · ' + kilde + (l.ruter_ms > 30 && l.ruter_kilde !== 'starlink' ? ' · tregt svar, sjekk Wi-Fi' : ''), (l.ruter_kilde === 'starlink' ? G.ping : G.ruter)(l.ruter_ms));
    else lokalRad(boks, 'Ruteren', 'Svarer ikke', l.ruter + ' · ' + kilde, 'daarlig');
    settTekst('lokal-tittel', annetNett(s) ? 'Hjemmenettet' : 'Antennen og hjemmenettet'); if ($('f-pop')) $('f-pop').hidden = annetNett(s);
    if (annetNett(s)) return; // antennen finnes bare på Starlink
    var d = l.dish;
    if (!d && l.dish_nekter) { lokalRad(boks, 'Antennen', 'Gir ikke fra seg tall', 'Antennen svarer, men programvaren i den stenger for lesing. Linja måles som før.'); return; }
    else if (!d) { lokalRad(boks, 'Antennen', l.dish_feil ? (l.dish_kjent ? 'Svarer ikke nå' : 'Ikke funnet') : 'Leter …', l.dish_kjent ? 'Antennen har svart før. Programmet prøver igjen hvert halve minutt.' : l.dish_feil ? 'Får ikke kontakt med 192.168.100.1. Vanlig med egen ruter. Resten av målingene virker som før.' : ''); return; }
    if (d.sperre) lokalRad(boks, 'Antennen', 'Sperret', sperreNavn[d.sperre] || d.sperre, 'daarlig');
    else if (d.aarsak) lokalRad(boks, 'Antennen', 'Ikke på nett', (kodeNavn[d.aarsak] || d.aarsak) + (nerd ? ' (' + d.aarsak + ')' : ''), 'daarlig');
    else lokalRad(boks, 'Antennen', 'På nett', (d.oppe ? 'Har stått på i ' + oppetidTekst(d.oppe) : '') + (d.oppstart ? ' · sist startet: ' + d.oppstart : ''), 'godt');
    if (d.klar) {
      var ikkeKlar = [['rf', 'RF'], ['scp', 'SCP'], ['xphy', 'XPHY'], ['aap', 'AAP']].filter(function (x) { return !d.klar[x[0]]; }).map(function (x) { return x[1]; });
      lokalRad(boks, 'Selvsjekk', ikkeKlar.length ? 'Ikke alt er klart' : 'Alt klart', (ikkeKlar.length ? 'Ikke klar: ' + ikkeKlar.join(', ') + (d.aarsak ? '' : ', men antennen har kontakt') : 'Radioen og de andre delene i antennen er klare') + (d.start && d.start.stabil > 0 ? ' · stabil ' + varighet(d.start.stabil) + ' etter sist oppstart' : ''), ikkeKlar.length ? (d.aarsak ? 'middels' : '') : 'godt');
    }
    lokalRad(boks, 'Hindring', komma(d.hindring, d.hindring < 1 ? 2 : 1) + ' %', (d.hindret_naa ? 'Sikten er hindret akkurat nå' : { godt: 'Fri sikt', middels: 'Litt i veien', daarlig: 'Mye i veien, vurder å flytte antennen' }[G.hindring(d.hindring)]) + (d.hindr_sek > 0 && d.hindr_mellom > 0 ? ' · typisk ' + varighet(Math.round(d.hindr_sek)) + ' hver gang, ' + varighet(d.hindr_mellom) + ' mellom' : ''), G.verst(G.hindring(d.hindring), d.hindret_naa ? 'middels' : 'godt'));
    lokalRad(boks, 'Antennens egen ping', ms(d.pop_ping), 'Til Starlink-punktet' + (d.pop_tap > 0 ? ' · ' + komma(d.pop_tap) + ' % tap' : ''), (karakterPing(d.pop_ping) || [''])[0]);
    if (nerd && status && status.ser_bruk !== false) lokalRad(boks, 'Trafikk nå', komma(d.ned) + ' / ' + komma(d.opp), 'Mbit/s ned/opp' + (d.hw ? ' · ' + d.hw : '') + (d.sw ? ' · ' + d.sw : ''));
    visAntenneMer(boks, d, l.hist);
    (d.varsler || []).forEach(function (v) { lokalRad(boks, 'Varsel fra antennen', varselNavn[v] || v, nerd ? v : '', v === 'is_heating' || v === 'install_pending' || v === 'is_power_save_idle' ? '' : 'middels'); });
  }

  // ---------- Navnetjener (DNS) og varsler ----------
  function privatAdr(a) { return /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(a || '') && a !== '192.168.100.1'; }
  function ruterAnker(s) {
    var l = s.lokal || {}, anker = '', navn = '';
    (l.vei || []).some(function (x) { var m = { 'TP-Link Deco': ['deco', 'Deco'], 'Google Nest Wifi': ['google', 'Google Nest Wifi'], 'Asus': ['asus', 'Asus'], 'eero': ['eero', 'eero'] }[x.merke]; if (m) { anker = m[0]; navn = m[1]; } return !!m; });
    if (!anker && !annetNett(s)) { anker = 'starlink'; navn = 'Starlink-ruteren'; }
    return [anker, navn];
  }
  // 0.9.15: det maskinen og kabelen viste under testen. Står bare når det er noe å si.
  function fartMerk(f) {
    var t = '';
    if (f.sb > 4) t += ' Forbindelsen til testserveren falt ut flere ganger, så tallet kan være for lavt.';
    else if (f.sb > 0) t += (f.sb === 1 ? ' Én strøm' : ' ' + f.sb + ' strømmer') + ' falt ut underveis og ble erstattet.';
    if (f.lh) t += ' Kabelen er koblet med halv dupleks (' + f.lf + ' Mbit/s). Det gir ofte treg nedlasting: prøv en annen kabel eller port.';
    else if (f.lf > 0 && f.lf < 1000) t += ' Kabelen er koblet med ' + f.lf + ' Mbit/s' + (f.ned >= f.lf * 0.8 ? ', og det er det meste denne maskinen kan måle. Linja kan være raskere.' : '.');
    else if (f.lt > 0 && f.ned >= f.lt * 0.8) t += ' Denne maskinen kan måle høyst rundt ' + f.lt + ' Mbit/s, så linja kan være raskere.';
    if (f.rf > 0) t += ' Nettverkskortet fikk ' + f.rf + ' feil på vei inn mens testen gikk: prøv en annen kabel eller port.';
    if (f.ks) t += ' Nedlastingen er mye lavere enn opplastingen, og pingen steg ikke. Da er det oftest kabelen, porten eller maskinen som holder igjen, ikke linja.' + (f.rf > 0 || f.lh ? '' : ' Prøv en annen kabel eller port i ruteren.');
    return t;
  }
  function visDNS(s) {
    var d = s.dns, kort = $('dnskort'); if (!kort) return;
    kort.hidden = !d; if (!d) return;
    var boks = $('dns'); boks.textContent = '';
    var cf = d.hvem === 'cloudflare', navn = { cloudflare: 'Cloudflare', google: 'Google', quad9: 'Quad9', annen: 'En annen enn Cloudflare' }[d.hvem] || 'Ukjent';
    lokalRad(boks, 'Navnetjener', cf ? (d.filter ? 'Cloudflare 1.1.1.2' : 'Cloudflare 1.1.1.1') : navn, d.ruter ? 'Maskinen spør ruteren (' + d.tjener + '), som sender videre' : d.tjener ? 'Satt på denne maskinen (' + d.tjener + ')' : '', cf ? 'godt' : '');
    // Testen kjenner bare Cloudflares filter. Andre kan filtrere på sin egen måte, så der sier vi ikke «av».
    var kjent = d.filter || cf || d.hvem === 'google';
    lokalRad(boks, 'Skadevarefilter', d.filter ? 'På' : kjent ? 'Av' : 'Ukjent', d.filter ? 'Kjente skadevare-sider sperres' : kjent ? 'Kjente skadevare-sider sperres ikke' : 'Kan ikke måles for denne navnetjeneren', d.filter ? 'godt' : kjent ? 'middels' : '');
    if (d.ms > 0) lokalRad(boks, 'Svartid', ms(d.ms), [d.cf_ms > 0 ? 'Cloudflare direkte: ' + ms(d.cf_ms) : '', d.go_ms > 0 ? 'Google direkte: ' + ms(d.go_ms) : ''].filter(Boolean).join(' · '), G.dns(d.ms));
    // DNS-helse (0.9.5): er navnetjeneren mye tregere enn de store, åpner sider seg tregt selv om linja er fin.
    var best = Math.min(d.cf_ms > 0 ? d.cf_ms : 1e9, d.go_ms > 0 ? d.go_ms : 1e9);
    if (d.ms > 0 && best < 1e9) {
      var treg = d.ms > best * 2 && d.ms - best > 30;
      lokalRad(boks, 'Vurdering', treg ? 'Oppslagene er trege' : 'Oppslagene er raske', treg ? 'Navnetjeneren din bruker ' + ms(d.ms) + ', den raskeste av de store ' + ms(best) + '. Nettsider begynner å laste senere enn linja tilsier.' : 'Navnetjeneren din svarer omtrent like raskt som Cloudflare og Google.', treg ? 'middels' : 'godt');
    }
    if (d.v6) lokalRad(boks, 'IPv6', d.v6 === 'virker' ? 'Virker' : 'Svarer ikke', 'Oppslag over IPv6 mot Cloudflare');
    var raad, ferdig = cf && d.filter, tregere = d.ms > 0 && d.cf_ms > 0 && d.ms > d.cf_ms * 1.5 && d.ms - d.cf_ms > 15;
    if (ferdig) raad = 'Du bruker Cloudflare med skadevarefilter. Det er det vi anbefaler. Du trenger ikke gjøre noe.';
    else if (cf) raad = 'Du bruker Cloudflare (1.1.1.1). Den er rask og god. Bytter du til 1.1.1.2, sperres også kjente skadevare-sider, uten at det går saktere.';
    else if (d.hvem === 'google' || d.hvem === 'quad9') raad = 'Du bruker ' + navn + '. Det er et greit valg. Vi anbefaler likevel Cloudflare 1.1.1.2, som er rask og sperrer kjente skadevare-sider.' + (tregere ? ' Hos deg svarer Cloudflare raskere akkurat nå.' : '');
    else raad = 'Anbefalt: bytt til Cloudflare 1.1.1.2. Den er rask og sperrer kjente skadevare-sider.' + (tregere ? ' Hos deg svarer den raskere enn navnetjeneren du har nå.' : '') + ' Sett den i ruteren, så gjelder den alle enheter i huset.';
    settTekst('dns-raad', raad);
    $('dns-adr').hidden = $('dns-knapper').hidden = ferdig;
    var r = ruterAnker(s), a = $('dns-lenke');
    a.href = NETTSTED + '/dns.html' + (r[0] ? '#' + r[0] : ''); a.textContent = r[1] ? 'Slik setter du det på ' + r[1] : 'Slik setter du det på ruteren';
  }
  function kr(v) { return v >= 100 ? Math.round(v) + ' kr' : komma(v, v >= 10 ? 0 : 1) + ' kr'; }
  function visStrom(s) {
    var x = s.strom, kort = $('stromkort'); if (!kort) return;
    kort.hidden = !x; if (!x) return;
    var boks = $('strom'); boks.textContent = '';
    var mnd = ['januar', 'februar', 'mars', 'april', 'mai', 'juni', 'juli', 'august', 'september', 'oktober', 'november', 'desember'][+x.mnd.slice(5) - 1] || 'måneden';
    var billigst = x.har_spot ? (x.kr_norge <= x.kr_spot ? 'norge' : 'spot') : '';
    lokalRad(boks, 'Forbruk i ' + mnd, komma(x.kwh_mnd, 1) + ' kWh', 'Anslag · snitt ' + Math.round(x.watt) + ' W', '');
    lokalRad(boks, 'Med Norgespris', kr(x.kr_norge), Math.round(x.kr_norge_kwh * 100) + ' øre/kWh med nettleie', billigst === 'norge' ? 'godt' : '');
    if (x.har_spot) lokalRad(boks, 'Med spotpris', kr(x.kr_spot), Math.round(x.kr_spot_kwh * 100) + ' øre/kWh med nettleie' + (x.kr_stotte >= 0.5 ? ', strømstøtte ' + kr(x.kr_stotte) + ' trukket fra' : ''), billigst === 'spot' ? 'godt' : '');
    var varmer = !!(s.lokal && s.lokal.dish && (s.lokal.dish.varsler || []).indexOf('is_heating') >= 0);
    if (varmer || x.varme_timer > 0) lokalRad(boks, 'Varme på antennen', varmer ? 'På nå' : komma(x.varme_timer, 1) + ' t',
      (x.varme_timer > 0 ? komma(x.varme_timer, 1) + ' timer i ' + mnd : 'Smelter snø eller is') + (x.watt_varme > 0 && x.watt_uten > 0 ? ' · ' + Math.round(x.watt_varme) + ' W mot ' + Math.round(x.watt_uten) + ' W ellers' : ''), varmer ? 'middels' : '');
    var t = 'Antennen ser ut til å bruke ca. ' + komma(x.kwh_mnd, 1) + ' kWh i ' + mnd + '.';
    if (x.har_spot) {
      var d = Math.abs(x.kr_spot - x.kr_norge);
      t += d < 1 ? ' Norgespris og spotpris kommer omtrent likt ut.' : ' Norgespris blir ' + kr(d) + (x.kr_norge < x.kr_spot ? ' billigere' : ' dyrere') + ' enn spotpris denne måneden.';
    } else t += ' Vi har ikke spotprisen for i dag ennå, så bare Norgespris vises.';
    settTekst('strom-tekst', t);
    settTekst('strom-liten', (x.timer >= 1 ? 'Målt ' + komma(x.kwh_hittil, 1) + ' kWh over ' + (x.timer >= 48 ? Math.round(x.timer / 24) + ' døgn' : Math.round(x.timer) + ' timer') + ' så langt i ' + mnd + '.' : 'Bygger på det antennen bruker akkurat nå. Tallet blir sikrere etter noen timer.')
      + (x.spot_dag ? ' Spotprisen er dagens snitt.' : '') + ' Prisområde ' + x.sone + (x.gjettet ? ' (gjettet ut fra postnummeret)' : '') + ', nettleie ' + x.nett + ' øre.');
  }
  function visVarsler(s) {
    var v = s.varsler || {}; if (!$('varsel-naa')) return;
    settTekst('varsel-naa', v.stille_til ? 'Dempet til ' + tid(v.stille_til) + '. Varslene loggføres, men spretter ikke opp.' : v.aktiv ? 'Akkurat nå: ' + v.aktiv.toLowerCase() + '.' : s.varsel && !s.varsel.paa ? 'Varsler ved klokka er slått av. Det som skjer, loggføres her.' : '');
    $('b-stilleav').hidden = !v.stille_til; $('b-stille1').hidden = $('b-stilledag').hidden = !!v.stille_til || !s.kan_endre;
  }
  function stille(min) { post('/api/stille', { min: min }).then(oppdaterStatus).catch(function () { window.vaktToast('Fikk ikke lagret det. Prøv igjen.'); }); }
  $('b-stille1').addEventListener('click', function () { stille(60); });
  $('b-stilledag').addEventListener('click', function () { stille(-1); });
  $('b-stilleav').addEventListener('click', function () { stille(0); });

  // ---------- Mer fra antennen: signal, kabel, strøm, bruddlogg, retning og hindringskart ----------
  function kompass(g) { g = ((g % 360) + 360) % 360; return ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'][Math.round(g / 45) % 8]; }
  function stor(t) { return t ? t.charAt(0).toUpperCase() + t.slice(1) : ''; }
  var himmelTid = 0;
  function visAntenneMer(boks, d, h) {
    if (d.signal > 0 || d.signal_lavt) lokalRad(boks, 'Signal', d.signal > 0 ? Math.round(d.signal) + ' %' : 'Lavt', d.signal_lavt ? 'Lavt over tid. Sjekk sikten og om det ligger snø på antennen' : 'Antennens eget mål på signalet', d.signal_lavt ? 'daarlig' : '');
    if (d.kabel > 0) lokalRad(boks, 'Kabel til ruteren', d.kabel >= 1000 ? komma(d.kabel / 1000, d.kabel % 1000 ? 1 : 0) + ' Gbit/s' : d.kabel + ' Mbit/s', d.kabel < 1000 ? 'Farten kan ikke bli høyere enn dette. Sjekk plugger og kabel' : 'Som den skal', d.kabel < 1000 ? 'middels' : 'godt');
    if (d.strup_ned || d.strup_opp) lokalRad(boks, 'Fartsgrense fra Starlink', 'Ja', (d.strup_ned ? 'Ned: ' + d.strup_ned : '') + (d.strup_ned && d.strup_opp ? ' · ' : '') + (d.strup_opp ? 'Opp: ' + d.strup_opp : ''), 'middels');
    if (d.oppd) lokalRad(boks, 'Oppdatering av antennen', stor(d.oppd) + (d.oppd_pst > 0 && d.oppd_pst < 100 ? ' ' + Math.round(d.oppd_pst) + ' %' : ''), d.oppd === 'venter på omstart' ? (d.oppd_omstart ? 'Planlagt ' + tid(d.oppd_omstart, true) + '. ' : '') + 'Installeres om natta eller på tidspunktet du har valgt. Du kan også starte den selv i Starlink-appen' : 'Antennen henter ny programvare', d.oppd === 'feilet' ? 'middels' : '');
    if (d.batteri) lokalRad(boks, 'Batteri', d.batteri.pst + ' %', d.batteri.lader ? 'Lader' : d.batteri.min ? 'Holder i ca. ' + varighet(d.batteri.min * 60) : 'Lader ikke', !d.batteri.lader && d.batteri.pst <= 20 ? 'daarlig' : '');
    if (h && h.watt > 0) lokalRad(boks, 'Strømforbruk', Math.round(h.watt) + ' W', 'Snitt siste kvarter' + (h.watt_maks > h.watt ? ' · topp ' + Math.round(h.watt_maks) + ' W' : '') + ' · ca. ' + komma(h.watt * 24 / 1000, 1) + ' kWh i døgnet');
    var m = h && h.sml;
    if (m) {
      var u = 'Siden ' + tid(m.fra, true) + ' · programmet målte ' + m.egne;
      if (m.korte) u += ' · ' + m.korte + ' korte hakk under 3 sek';
      if (m.bare_egne) u += ' · ' + m.bare_egne + ' så bare programmet (antennen hadde kontakt, så feilen lå et annet sted)';
      if (m.bare_ant) u += ' · ' + m.bare_ant + ' så bare antennen';
      lokalRad(boks, 'Antennens egen bruddlogg', m.antenne + ' brudd', u, m.antenne || m.egne ? '' : 'godt');
    }
    var mer = $('ant-mer'), inn = $('ant-mer-inn'); if (!mer) return;
    inn.textContent = '';
    if (d.retning) {
      var r = Math.PI / 180, skjev = d.onsket_hoyde > 0 && // ekte vinkel på himmelen, som i nytt079.js
        Math.sin(d.hoyde * r) * Math.sin(d.onsket_hoyde * r) + Math.cos(d.hoyde * r) * Math.cos(d.onsket_hoyde * r) * Math.cos((d.asimut - d.onsket_asimut) * r) <= Math.cos(5 * r);
      lokalRad(inn, 'Antennen peker mot', kompass(d.asimut), komma(d.hoyde, 0) + '° over horisonten' + (nerd ? ' · retning ' + komma((d.asimut + 360) % 360, 0) + '°' + (d.helning ? ' · helning ' + komma(d.helning, 0) + '°' : '') : '') + (skjev ? ' · den vil helst peke mot ' + kompass(d.onsket_asimut) + ', ' + komma(d.onsket_hoyde, 0) + '° opp' : ''), skjev ? 'middels' : '');
    }
    if (d.gps_sat > 0 || d.gps_ok) lokalRad(inn, 'GPS', d.gps_sat ? d.gps_sat + ' satellitter' : 'I orden', d.gps_ok ? 'Antennen vet hvor den står. Programmet leser ikke posisjonen' : 'Antennen har ikke funnet posisjonen sin ennå', d.gps_ok ? '' : 'middels');
    if (d.smelting) lokalRad(inn, 'Snøsmelting', { auto: 'Automatisk', paa: 'Alltid på', av: 'Av' }[d.smelting] || d.smelting, d.smelting === 'av' ? 'Snø på antennen smeltes ikke. Endres i Starlink-appen' : 'Valgt i Starlink-appen');
    if (d.smelting) lokalRad(inn, 'Strømsparing om natta', d.stromspar ? 'På' : 'Av', d.stromspar ? 'Antennen hviler i tidsrommet du har valgt i appen. Da er nettet nede' : 'Valgt i Starlink-appen');
    if (d.hindr_maalt > 0) lokalRad(inn, 'Sikten er målt i', varighet(Math.round(d.hindr_maalt)), d.hindr_maalt < 43200 ? 'Tallet for hindring er usikkert det første halve døgnet' : 'Lenge nok til at tallet for hindring er til å stole på');
    if (nerd && d.luke > 0) lokalRad(inn, 'Ledig sendeluke om', komma(d.luke, 1) + ' s', 'Høyt tall betyr at antennen venter på tur i nettet');
    if (d.sw) lokalRad(inn, 'Programvare i antennen', d.sw, d.oppd ? 'Oppdatering: ' + d.oppd : 'Antennen oppdaterer seg selv');
    if (nerd && d.hw) lokalRad(inn, 'Maskinvare', d.hw, '');
    var harKart = !!(h && h.himmel);
    $('himmel-boks').hidden = !harKart;
    mer.hidden = !inn.childNodes.length && !harKart;
    if (harKart && h.tid !== himmelTid) { himmelTid = h.tid; hent('/api/himmel').then(tegnHimmel).catch(function () { himmelTid = 0; }); }
  }
  function tegnHimmel(k) {
    var c = $('himmel'); if (!c || !k || !k.r || !k.d || k.d.length !== k.r * k.c) return;
    c.width = k.c; c.height = k.r;
    var g = c.getContext('2d'), bilde = g.createImageData(k.c, k.r), maalt = 0, sperret = 0;
    for (var i = 0; i < k.d.length; i++) {
      var v = k.d[i], p = i * 4; if (!v) continue; // 0 = ikke målt: gjennomsiktig
      var fri = (v - 1) / 100; maalt++; if (fri < 0.5) sperret++;
      bilde.data[p] = Math.round(232 - 190 * fri); bilde.data[p + 1] = Math.round(70 + 110 * fri); bilde.data[p + 2] = Math.round(70 + 150 * fri); bilde.data[p + 3] = 255;
    }
    g.putImageData(bilde, 0, 0);
    settTekst('himmel-tekst', maalt ? 'Blått er fri sikt, rødt er hindret. ' + (sperret ? komma(100 * sperret / maalt, 1) + ' % av den målte himmelen er hindret.' : 'Ingen hindringer i det antennen har målt.') + ' Midten er rett opp, og kartet fylles ut etter hvert som satellittene passerer.' : 'Antennen har ikke målt himmelen ennå.');
  }

  // ---------- Sted på kart ----------
  var NETTSTED = 'https://starlink.iversenonline.no', valgtSted = null, stedEndret = false, stedSum = ''; // stedSum: stedet og adressen slik de sist ble vist
  var nyAdresse = null; // adressen som er valgt i veiviseren. Den lagres først når vilkårene er godtatt
  function stedTekst(p) { return p ? 'Valgt rute: ' + komma(p[0], 2) + '° N, ' + komma(p[1], 2) + '° Ø' : 'Ikke valgt'; }
  function visSted() {
    var ad = status && status.mitt && status.mitt.adresse; // adressen ligger bare på denne maskinen
    settTekst('g-sted', stedTekst(valgtSted)); settTekst('i-sted', ad ? 'Stedet ditt: ' + window.vaktStedNavn(ad) : stedTekst(valgtSted));
    $('i-adr').placeholder = ad ? 'Skriv et nytt sted for å bytte' : 'Storgata 1, Horten eller 59.4172, 10.4834'; $('i-kart-fjern').hidden = !valgtSted; visInnstSammendrag(); }
  // Adressesøk: samme register som nettsiden. Bare den avrundede ruta og postnummeret tas vare på.
  // Et sted som er valgt, fra søket eller kartet: p er 'g' i veiviseren og 'i' ellers. Løftet gir false når det ikke ble lagret.
  // Postnummeret følger stedet. Endres det, eller fant ikke Kartverket noe, får brukeren vite det (0.9.12).
  window.vaktPostnrMld = function (r) {
    if (r.postnr_ny) { $('i-postnr').value = r.postnr_ny; window.vaktToast('Postnummeret er endret til ' + r.postnr_ny + '.'); }
    else if (r.postnr_sjekk) window.vaktToast('Fant ikke postnummeret der. Sjekk at ' + r.postnr_sjekk + ' stemmer under Innstillinger.');
  };
  function brukTreff(p, x) {
    if (p === 'g') { $('g-postnr-rad').hidden = !!x.postnr; $('g-sted').classList.add('valgt'); $('g-feil').textContent = ''; }
    valgtSted = [x.lat, x.lon]; stedEndret = true;
    var nr = $(p + '-postnr'), nytt = !nr.value.trim() && !!x.postnr, byttet = !nytt && !!x.postnr && nr.value.trim() !== x.postnr; if (nytt || p === 'g' && x.postnr) nr.value = x.postnr;
    visSted(); if (p === 'i') lagreSted(nytt && x.postnr);
    // Samme sted som i «Hvor står antennen?»: det blir på maskinen og gir været akkurat der.
    var full = { navn: x.navn, gate: x.gate, kommune: x.kommune, lat: x.nlat, lon: x.nlon, postnr: x.postnr };
    if (p === 'g') { nyAdresse = full; settTekst('g-sted', 'Valgt: ' + x.navn + '.' + (byttet ? ' Postnummeret er endret til ' + x.postnr + '.' : !x.postnr && nr.value.trim() ? ' Sjekk at postnummeret stemmer.' : '') ); return Promise.resolve(true); }
    return post('/api/min-adresse', full).then(function (r2) { if (!r2.ok) svar(r2.why || 'Stedet ble ikke lagret.', true); else window.vaktPostnrMld(r2); return oppdaterStatus().then(function () { return !!r2.ok; }); }).catch(function (e) { svar(e.message, true); return false; });
  }
  function sokAdresse(p) {
    var liste = $(p + '-adr-treff');
    var bareNr = $(p + '-adr').value.trim();
    if (p === 'g' && /^[0-9]{4}$/.test(bareNr)) { // bare postnummeret holder: da gjelder været midt i kommunen
      liste.hidden = true; nyAdresse = null; valgtSted = null; kartValg++; $('g-postnr').value = bareNr; $('g-postnr-rad').hidden = true;
      settTekst('g-sted', 'Valgt: postnummer ' + bareNr + '. Været gjelder midt i kommunen.'); $('g-sted').classList.add('valgt'); $('g-feil').textContent = ''; return;
    }
    function melding(t) { liste.textContent = ''; var li = document.createElement('li'); li.textContent = t; liste.appendChild(li); liste.hidden = false; }
    melding('Søker …');
    post('/api/adresse', { sok: $(p + '-adr').value }).then(function (r) {
      if (!r.ok) return melding(r.why || 'Søket virket ikke.');
      if (!r.treff.length) return melding('Fant ingen adresse. Prøv med gate, nummer og poststed, eller bruk kartet.');
      liste.textContent = '';
      r.treff.forEach(function (x) {
        var li = document.createElement('li'), b = document.createElement('button');
        b.type = 'button'; b.textContent = x.navn;
        b.addEventListener('click', function () {
          liste.hidden = true; $(p + '-adr').value = ''; brukTreff(p, x);
        });
        li.appendChild(b); liste.appendChild(li);
      });
    }).catch(function () { melding('Søket virket ikke. Prøv igjen.'); });
  }
  ['g', 'i'].forEach(function (p) {
    $(p + '-adr-sok').addEventListener('click', function () { sokAdresse(p); });
    $(p + '-adr').addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); sokAdresse(p); } });
  });
  var kartKlar = true; // kartsiden har meldt fra at den er oppe
  function aapneKart(boksId) {
    var k = $(boksId); if (!k.hidden) { k.hidden = true; k.textContent = ''; return; }
    var f = document.createElement('iframe');
    f.title = 'Velg omtrent hvor antennen står';
    f.setAttribute('sandbox', 'allow-scripts allow-same-origin');
    f.setAttribute('referrerpolicy', 'no-referrer');
    // Punktet står etter # i adressen. Den delen blir i nettleseren og sendes ikke til nettstedet.
    var ad = status && status.mitt && status.mitt.adresse, p = ad ? [ad.lat, ad.lon, 4] : valgtSted ? [valgtSted[0], valgtSted[1], 2] : null;
    f.src = NETTSTED + '/vakt-kart.html#punkt=1&til=' + encodeURIComponent(location.origin) + (p ? '&lat=' + p[0].toFixed(p[2]) + '&lon=' + p[1].toFixed(p[2]) + (ad ? '&valgt=1' : '') : '');
    kartKlar = false; k.textContent = ''; k.appendChild(f); k.hidden = false;
    setTimeout(function () { if (!kartKlar && f.isConnected) kartSvar('Kartet kom ikke fram. Skriv adressen eller GPS-posisjonen i feltet i stedet.', true); }, 10000);
  }
  window.vaktAapneKart = aapneKart;
  var kartValg = 0; // trykkes det flere ganger, gjelder bare det siste
  function kartSvar(t, feil) { settTekst('minadr-svar', t); if (!(status && status.godtatt)) settTekst('g-sted', t); else if (feil) svar(t, true); }
  window.addEventListener('message', function (e) {
    if (e.origin !== NETTSTED) return; // bare kartet fra nettstedet vårt
    var d = e.data, n = d && d.vaktPunkt, p = d && d.vaktSted;
    if (d && (d.vaktKart || n || p)) kartKlar = true;
    if (Array.isArray(n) && n.length === 2 && typeof n[0] === 'number' && typeof n[1] === 'number') {
      var nr = ++kartValg; kartSvar('Finner stedet …');
      post('/api/adresse', { sok: n[0].toFixed(4) + ', ' + n[1].toFixed(4) }).then(function (r) {
        if (nr !== kartValg) return;
        if (!r.ok || !r.treff.length) { kartSvar(r.why || 'Stedet ble ikke lagret. Prøv igjen.', true); return; }
        var x = r.treff[0], klar = !!(status && status.godtatt);
        return brukTreff(klar ? 'i' : 'g', x).then(function (ok) { if (klar && nr === kartValg) kartSvar(ok ? 'Lagret: ' + x.navn + '. Trykk et annet sted for å endre.' : 'Stedet ble ikke lagret. Prøv igjen.'); });
      }).catch(function (x) { if (nr === kartValg) kartSvar(x.message, true); });
      return;
    }
    if (!Array.isArray(p) || p.length !== 2 || typeof p[0] !== 'number' || typeof p[1] !== 'number' || !(p[0] >= 57 && p[0] <= 81 && p[1] >= 4 && p[1] <= 32)) return;
    valgtSted = [Math.round(p[0] * 100) / 100, Math.round(p[1] * 100) / 100]; stedEndret = true; nyAdresse = null; visSted(); lagreSted();
  });

  function fargeTall(id, nivaa) { var e = $(id); if (e) e.className = nivaa || ''; }
  var nerd = false;
  try { nerd = localStorage.getItem('vakt-nerd') === '1'; } catch (e) {}
  function settNerd(paa) {
    nerd = paa; document.body.classList.toggle('nerd', paa); $('b-nerd').setAttribute('aria-pressed', paa ? 'true' : 'false');
    try { localStorage.setItem('vakt-nerd', paa ? '1' : '0'); } catch (e) {}
    if (status) { visDom(status); visVaerFlis(); visLokal(status); }
  }
  var kartNokkel = '';
  function visKart(p) {
    if (!p || !(p.lat > 57) || !(p.lat < 81)) return;
    var nk = Number(p.lat).toFixed(2) + ',' + Number(p.lon).toFixed(2);
    if (nk === kartNokkel) return; // tegnes på nytt bare når stedet endres
    kartNokkel = nk;
    var f = document.createElement('iframe');
    f.title = 'Starlink-satellittene over kommunen din';
    f.setAttribute('sandbox', 'allow-scripts allow-same-origin');
    f.setAttribute('referrerpolicy', 'no-referrer');
    f.loading = 'lazy';
    f.src = 'https://starlink.iversenonline.no/skjerm.html#lat=' + Number(p.lat).toFixed(2) + '&lon=' + Number(p.lon).toFixed(2) + '&navn=Kommunen&zoom=6&til=' + encodeURIComponent(location.origin);
    var k = $('kart'); k.textContent = ''; k.appendChild(f);
  }

  // ---------- Data ----------
  var bruddSort = 'tid';
  Array.prototype.forEach.call(document.querySelectorAll('#bruddsort button'), function (k) {
    k.addEventListener('click', function () {
      bruddSort = k.getAttribute('data-s');
      Array.prototype.forEach.call(document.querySelectorAll('#bruddsort button'), function (x) { x.classList.toggle('paa', x === k); x.setAttribute('aria-pressed', String(x === k)); });
      if (serie) visBrudd();
    });
  });
  function visEttBrudd(boks, b) { visDetalj(boks, 'Bruddet ' + tid(b.s, true), bruddForklaring(b)); merknadSkjema(boks, b); window.vaktBruddlinje(boks, b); }
  window.vaktVisEttBrudd = visEttBrudd; window.vaktKodeNavn = kodeNavn; // de røde prikkene på forsiden (spol.js)
  function visBrudd() {
    var bb = (serie.alle_brudd || []).slice().reverse(), tb = $('t-brudd'), sum = 0;
    if (bruddSort === 'lengde') bb.sort(function (a, b) { return b.d - a.d; });
    bb.forEach(function (b) { sum += b.d; });
    $('v-brudd-sum').textContent = bb.length ? bb.length + ' brudd, til sammen ' + varighet(sum) + '. Lengste: ' + varighet(Math.max.apply(null, bb.map(function (b) { return b.d; }))) + '.' : 'Ingen brudd på minst 3 sekunder. Flott!';
    tb.textContent = '';
    bb.slice(0, 100).forEach(function (b) {
      var tr = document.createElement('tr'), a = document.createElement('td'), c = document.createElement('td'), k = document.createElement('td');
      a.textContent = tid(b.s, true); c.textContent = varighet(b.d); k.textContent = [aarsakTekst(b), egenTekst(b)].filter(Boolean).join(' · ');
      var w = document.createElement('td'), v = vaerVed(b.s);
      w.textContent = v ? [v.temp != null ? Math.round(v.temp) + '°' : '', vaerTekst(v.sym), v.nedbor > 0 ? komma(v.nedbor) + ' mm' : ''].filter(Boolean).join(' · ') : '–';
      if (b.kd) k.title = kodeNavn[b.kd] ? kodeNavn[b.kd] + ' (' + b.kd + ')' : b.kd;
      tr.appendChild(a); tr.appendChild(c); tr.appendChild(k); tr.appendChild(w); tb.appendChild(tr);
      tr.className = 'trykk'; tr.tabIndex = 0; tr.setAttribute('role', 'button'); tr.title = 'Trykk for å se hva som skjedde';
      var vis = function () { visEttBrudd($('brudd-detalj'), b); };
      tr.addEventListener('click', vis); tr.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); vis(); } });
    });
  }
  function hentSerie() {
    var p = periode; // et sent svar for forrige periode skal ikke overskrive den som er valgt nå
    return hent('/api/serie?p=' + p).then(function (s) { if (p !== periode) return; serie = s; visSerie(); husk('serie', s); });
  }
  document.addEventListener('vakt-hent-serie', function () { hentSerie().catch(function () {}); }); // et merke er satt eller slettet
  function settTekst(id, t) { var e = $(id); if (e && e.textContent !== t) e.textContent = t; } // like tekster settes ikke på nytt: da holder skjermleseren ro
  // Knapper som sletter eller stopper noe: første trykk spør, og det andre innen fem sekunder gjør det.
  window.vaktToTrykk = function (k, spoer, gjor) {
    var tid = 0, vanlig = '';
    k.addEventListener('click', function () {
      if (tid) { clearTimeout(tid); tid = 0; k.textContent = vanlig; gjor(); return; }
      vanlig = k.textContent; k.textContent = spoer; tid = setTimeout(function () { tid = 0; k.textContent = vanlig; }, 5000);
    });
  };
  function visSerie() { tegnAlt(); visBrudd(); visVaerFlis(); visUke(); window.vaktSerien = serie; document.dispatchEvent(new CustomEvent('vakt-serie', { detail: serie })); }
  // Siste tall huskes i nettleseren, så oversikten har noe å vise med en gang den åpnes. Nøkkelen lagres aldri.
  function husk(navn, data) {
    try { var k = JSON.parse(JSON.stringify(data)); delete k.token; delete k.id; delete k.min_ip; delete k.mitt; localStorage.setItem('vakt-' + navn, JSON.stringify(k)); } catch (e) { /* fullt eller sperret: da lar vi det være */ }
  }
  function hentHusket(navn) { try { return JSON.parse(localStorage.getItem('vakt-' + navn)); } catch (e) { return null; } }
  // Annet nett enn Starlink: det brukeren valgte i veiviseren, eller det serveren fant ut fra adressen.
  function annetNett(s) { var st = s.status || {}; return !!((st.nett && st.nett !== 'sl') || (!st.nett && s.nett && s.nett !== 'sl')); }
  function visVerve(s) {
    var kort = $('vervekort'), annet = annetNett(s); kort.hidden = !annet; if (!annet) return;
    var sam = s.sammen, boks = $('verve-tall'); if (!sam || !sam.ok || !sam.norge) return;
    boks.textContent = '';
    var grid = document.createElement('div'); grid.className = 'sam';
    function celle(t, kl) { var d = document.createElement('div'); d.textContent = t; if (kl) d.className = kl; grid.appendChild(d); }
    ['', 'Ping', 'Ned', 'Opp'].forEach(function (t) { celle(t, 'h'); });
    var f7 = s.fart7, e7 = s.egen7;
    celle('Linja di nå', 'meg'); celle(e7 ? ms(e7.ping) : '–', 'meg'); celle(f7 ? mbit(f7.ned) : '–', 'meg'); celle(f7 ? mbit(f7.opp) : '–', 'meg');
    [['kommune', 'Starlink i kommunen'], ['fylke', 'Starlink i fylket'], ['norge', 'Starlink i Norge']].forEach(function (r) {
      var x = sam[r[0]]; if (!x) return;
      celle(r[1] + (x.navn && r[0] !== 'norge' ? ', ' + x.navn : '') + ' (' + x.n + ')'); celle(ms(x.ping)); celle(mbit(x.ned)); celle(mbit(x.opp));
    });
    boks.appendChild(grid);
    var p = document.createElement('p'); p.className = 'liten'; p.textContent = 'Median siste 7 dager fra Linjevakt. Tallet i parentes er antall enheter.'; boks.appendChild(p);
  }
  // Beskjed når målingene ikke er til å stole på: noe har sluttet å svare, eller maskinen sparer strøm (0.9.11).
  function visMaaling(s) {
    var h = (s.helse || [])[0], t = h ? h.raad : s.strom_spar ? 'Maskinen sparer strøm. Da kan ping og hastighet se dårligere ut enn linja er, så hastighetstesten venter.' : '';
    settTekst('maalelinje', t); $('maalelinje').hidden = !t;
    var m = s.maalt7, lite = m && m.av >= 24 && m.timer < m.av / 2;
    settTekst('v-maalt7', lite ? 'Maskinen har målt ' + m.timer + ' av de siste ' + m.av + ' timene, så tallene dine sier mest om når den er på.' : ''); $('v-maalt7').hidden = !lite;
  }
  function visSammen(s, egen) {
    var boks = $('sammen');
    if (!s || !s.ok) return;
    if (annetNett(status)) {
      // Andre nett sammenlignes med samme nettype og med Starlink, aldri blandet.
      boks.textContent = '';
      var g2 = document.createElement('div'); g2.className = 'sam';
      var c2 = function (t, kl) { var d = document.createElement('div'); d.textContent = t; if (kl) d.className = kl; g2.appendChild(d); };
      ['', 'Ping', 'Ned', 'Opp'].forEach(function (t) { c2(t, 'h'); });
      var ff = status.fart7;
      c2('Du', 'meg'); c2(egen ? ms(egen.ping) : '–', 'meg'); c2(ff ? mbit(ff.ned) : '–', 'meg'); c2(ff ? mbit(ff.opp) : '–', 'meg');
      (s.andre || []).forEach(function (x) { c2(x.navn + ' (' + x.n + ')'); c2(ms(x.ping)); c2(mbit(x.ned)); c2(mbit(x.opp)); });
      if (s.norge) { c2('Starlink i Norge (' + s.norge.n + ')'); c2(ms(s.norge.ping)); c2(mbit(s.norge.ned)); c2(mbit(s.norge.opp)); }
      boks.appendChild(g2);
      var p2 = document.createElement('p'); p2.className = 'liten'; p2.textContent = 'Median siste 7 dager. Tallet i parentes er antall enheter. Starlink og andre nett føres hver for seg.'; boks.appendChild(p2);
      return;
    }
    if (!s.norge) return;
    boks.textContent = '';
    var grid = document.createElement('div'); grid.className = 'sam';
    function celle(t, kl) { var d = document.createElement('div'); d.textContent = t; if (kl) d.className = kl; grid.appendChild(d); }
    ['', 'Ping', 'Ned', 'Opp'].forEach(function (t) { celle(t, 'h'); });
    var f7 = status.fart7;
    celle('Du', 'meg'); celle(egen ? ms(egen.ping) : '–', 'meg'); celle(f7 ? mbit(f7.ned) : '–', 'meg'); celle(f7 ? mbit(f7.opp) : '–', 'meg');
    [['kommune', 'Kommunen'], ['fylke', 'Fylket'], ['plan', 'Samme abonnement'], ['norge', 'Norge']].forEach(function (r) {
      var x = s[r[0]]; if (!x) return;
      celle((x.navn || (r[0] === 'kommune' && status.mitt && status.mitt.adresse && status.mitt.adresse.kommune) || r[1]) + ' (' + x.n + ')'); celle(ms(x.ping)); celle(mbit(x.ned)); celle(mbit(x.opp));
    });
    boks.appendChild(grid);
    var p = document.createElement('p'); p.className = 'liten';
    p.textContent = 'Median siste 7 dager. Tallet i parentes er antall enheter. Tall per kommune vises fra tre enheter.';
    boks.appendChild(p);
  }
  function datamengde() {
    var hver = parseInt($('i-fart').value, 10), per = status.siste_fart && status.siste_fart.mb > 0 ? status.siste_fart.mb : 200;
    var tester = hver ? (hver === 8 ? 90 : 30 * 24 / hver) : 0, gb = tester * per / 1000;
    $('i-data').textContent = (hver ? 'Hastighetstestene bruker ca. ' + (gb < 10 ? komma(gb, 1) : Math.round(gb)) + ' GB i måneden (ca. ' + Math.round(per) + ' MB per test). ' : 'Ingen hastighetstester. ') +
      (status.brukt_mb > 0 ? 'Brukt denne måneden: ' + (status.brukt_mb / 1000).toFixed(1).replace('.', ',') + ' GB. ' : '') + 'Pingen bruker under ' + ({ 2: '0,3', 5: '0,15', 10: '0,1', 30: '0,05', 60: '0,05' }[parseInt($('i-ping').value, 10)] || '0,3') + ' GB i måneden.' + (hver && hver <= 3 ? ' Har du Roaming eller en datagrense, bør du velge sjeldnere.' : '');
  }
  var forsteGang = true, stedForrige = 0, venterNr = 0, ruterForeslaatt = false, ruterhjelpSatt = false, tidligereFylt = false, sideVersjon = '', merke = 0, tbSender = false; // tbSender: en tilbakemelding er på vei
  function oppdaterStatus() {
    // Går noe galt i tegningen, er det en feil på siden, ikke et program som har stoppet. Da skal det heller ikke stå det.
    return hent('/api/status').then(function (s) { try { tegnStatus(s); } catch (e) { if (window.console) console.error(e); } }, statusFeil);
  }
  function tegnStatus(s) {
      var lagret = !!s.fraLager; // gamle tall fra forrige gang: vises, men fyller ikke ut skjema og kan ikke endre noe
      // Et åpent vindu beholder koden sin når programmet oppdaterer seg selv. Last siden på nytt, men ikke midt i en melding.
      if (!lagret && s.versjon) {
        if (!sideVersjon) sideVersjon = s.versjon;
        else if (s.versjon !== sideVersjon && !$('tb-tekst').value) location.reload();
      }
      status = s; if (s.token) token = s.token;
      if (!lagret && s.godtatt && Date.now() - husketTid > 30000) { husketTid = Date.now(); husk('status', s); }
      $('laster').hidden = true;
      // Fra en annen maskin må koden tastes først. Før ble veiviseren vist likevel, og lagringen ble avvist til slutt (0.9.2).
      $('velkommen').hidden = s.godtatt || !!(s.trenger_kode && !token); $('oversikt').hidden = !s.godtatt; visRamme(s);
      feilRad = 0;
      var pille = $('statuspille'), n = s.naa || {}, st = s.status || {};
      // Feltet for koden ble aldri vist, for resten av siden får ikke status før oppsettet er ferdig (rettet i 0.9.2).
      // Fra en annen maskin uten nøkkel vises alltid feltet for koden, også når koden er utløpt eller aldri laget.
      if (!s.godtatt) { $('kodekort').hidden = !((s.trenger_kode || !herFra) && !token); if (!herFra && !token) $('velkommen').hidden = true; $('g-nei').hidden = !herFra; }
      document.body.classList.toggle('les-bare', !!s.godtatt && !s.kan_endre && !s.fraLager);
      if (!s.godtatt) { $('g-skrivebord-rad').hidden = !(s.skrivebord && s.skrivebord.kan); $('g-klokke-tekst').hidden = !(s.klokke && s.klokke.kan); if (s.tidligere && !tidligereFylt) $('g-skrivebord').checked = !!(s.skrivebord && s.skrivebord.paa); }
      if (!s.godtatt) { pille.textContent = 'Venter på godkjenning'; pille.className = 'pille warn'; $('g-nyevilkar').hidden = !s.tidligere; if (s.tidligere && !tidligereFylt) { tidligereFylt = true; $('g-postnr').value = s.postnr || ''; $('g-nett').value = s.nett || 'sl'; $('g-plan').value = s.plan || ''; $('g-kit').value = s.kit || ''; $('g-fart').value = String(s.fart_hver || 0); $('g-ping').value = String(s.ping_hver || 10); $('g-deling').checked = s.deler !== false; $('g-auto').checked = !!s.auto_oppdater; $('g-autostart').checked = !!s.autostart; $('g-lokal').checked = s.lokal_paa !== false; $('g-ruter').disabled = !$('g-lokal').checked; valgtSted = s.sted && s.sted.length === 2 ? s.sted : null; visSted(); if (s.postnr) { if (!valgtSted) settTekst('g-sted', 'Valgt: postnummer ' + s.postnr + '.'); $('g-sted').classList.add('valgt'); } vvSynk(); } if (!ruterForeslaatt && s.ruter_forslag) { ruterForeslaatt = true; if (!$('g-ruter').value) $('g-ruter').value = s.ruter || s.ruter_forslag; } if (!ruterhjelpSatt && s.ruter_funnet && s.ruter_forslag) { ruterhjelpSatt = true; settTekst('g-ruterhjelp', 'Programmet fant ruteren din selv, på ' + s.ruter_forslag + '. Du trenger ikke endre noe. Har du mesh (for eksempel Deco), er dette mesh-enheten, og det er riktig. Adressen blir på maskinen din og sendes aldri til oss.'); } return; }
      visDom(s); visLokal(s); visVei(s); visDNS(s); visStrom(s); visVarsler(s); visUke();

      var e7 = s.egen7;
      if (e7) {
        var stab = G.verst(G.jitter(e7.jitter), G.tap(e7.tap));
        settTekst('v-stab', { godt: 'Stabil', middels: 'Litt ujevn', daarlig: 'Ujevn' }[stab]); fargeTall('v-stab', stab);
        settTekst('v-stab-u', 'Jitter ' + komma(e7.jitter) + ' ms · tap ' + komma(e7.tap, 2) + ' %' + (nerd ? ' · median ping ' + ms(e7.ping) : ''));
      }

      var o = s.oppetid || {};
      settTekst('v-o1', o.d1 != null ? window.vaktOppe(o.d1).toFixed(2).replace('.', ',') + ' %' : '–');
      fargeTall('v-o1', o.d1 == null ? '' : G.oppetid(o.d1));
      settTekst('v-o7', (o.d7 != null ? '7 d: ' + window.vaktOppe(o.d7).toFixed(2).replace('.', ',') + ' %' : '') + (o.d30 != null ? ' · 30 d: ' + window.vaktOppe(o.d30).toFixed(2).replace('.', ',') + ' %' : ''));
      var f = s.siste_fart;
      settTekst('v-fart', f ? Math.round(f.ned) + ' / ' + Math.round(f.opp) : '–');
      settTekst('v-fart-u', f ? 'Mbit/s ned/opp, ' + tid(f.t, true) : 'Ingen ennå');
      settTekst('v-fart7', s.fart7 ? Math.round(s.fart7.ned) + ' / ' + Math.round(s.fart7.opp) : '–');
      settTekst('v-fart7-u', s.fart7 ? 'median av ' + s.fart7.n + ' tester' : '');
      visFeilsted(s); visPingDeler(s);
      // Øverst står bare det som trenger oppmerksomhet. Når det sist ble delt, står under Innstillinger, Deling og personvern.
      pille.hidden = !s.pause && !(st.send_feil && s.deler !== false) && !n.Brudd;
      settTekst('i-delt', s.deler !== false && st.sist_sendt ? 'Sist delt kl. ' + tid(st.sist_sendt) + '. ' : '');
      if (s.pause) { pille.textContent = 'Satt på pause'; pille.className = 'pille warn'; }
      else if (st.send_feil && s.deler !== false) { pille.textContent = 'Sending feilet, prøver igjen'; pille.className = 'pille warn'; }
      else if (n.Brudd) { pille.textContent = 'Brudd nå'; pille.className = 'pille bad'; }
      else if (s.deler === false) { pille.textContent = 'Bare lokalt: ingenting sendes'; pille.className = 'pille lokal'; }
      else { pille.textContent = st.sist_sendt ? 'Delt kl. ' + tid(st.sist_sendt) : 'Måler'; pille.className = 'pille ok'; }
      $('b-fart').disabled = !!st.fart_kjorer || !s.kan_endre;
      settTekst('v-oppd', st.oppd_tekst || '');
      if (s.butikk) { ['b-oppdater', 'i-auto-rad', 'g-auto-rad'].forEach(function (id) { $(id).hidden = true; }); $('oppd-butikk').hidden = false; settTekst('slett-fil', 'Programmet avslutter etterpå. Vil du fjerne det helt, avinstallerer du det i Windows.'); }
      $('delmerkort').hidden = !(s.del_mer === 0 && s.kan_endre && s.deler !== false && (s.nett || 'sl') === 'sl');
      if (document.activeElement !== $('i-delmer')) $('i-delmer').checked = s.del_mer === 1;
      $('i-delmer').disabled = s.deler === false || !s.kan_endre;
      $('fwkort').hidden = !(s.del_mer === 1 && s.del_fw === 0 && s.kan_endre && s.deler !== false && (s.nett || 'sl') === 'sl');
      if (document.activeElement !== $('i-delfw')) $('i-delfw').checked = s.del_mer === 1 && s.del_fw === 1;
      $('i-delfw').disabled = s.deler === false || !s.kan_endre || s.del_mer !== 1;
      $('hjemdelkort').hidden = !(s.del_hjem === 0 && !s.hjem_spurt && s.kan_endre && s.deler !== false && $('delmerkort').hidden && $('fwkort').hidden); // ett spørsmål om gangen
      if (document.activeElement !== $('i-delhjem')) $('i-delhjem').checked = s.del_hjem === 1;
      $('i-delhjem').disabled = s.deler === false || !s.kan_endre;
      if (document.activeElement !== $('i-krasj')) $('i-krasj').checked = s.krasj_send === 1 && s.deler !== false;
      $('i-krasj').disabled = s.deler === false || !s.kan_endre;
      var nv = $('nyversjon');
      if (st.ny_nr && s.kan_endre) { // om kortet vises nå eller i morgen, avgjøres i nytt082.js
        venterNr = st.ny_nr;
        settTekst('nv-tittel', 'Ny versjon er klar: ' + st.ny_versjon + ' (du har ' + s.versjon + '). Vi anbefaler å oppdatere');
        settTekst('nv-nytt', st.nytt || 'Ingen beskrivelse.');
      } else nv.hidden = true;
      settTekst('v-info', 'Versjon ' + s.versjon + ' (' + s.os + '). Ping med ' + (st.ping_metode === 'icmp' ? 'den innebygde ping-funksjonen i operativsystemet (ICMP)' : 'TCP-tilkobling (vanlig ping er ikke tillatt på maskinen)') + '.' + (st.send_feil ? ' Siste sending: ' + st.send_feil + '.' : ''));
      settTekst('v-pop', st.pop ? (st.pop.navn || st.pop.kode) : '–');
      settTekst('v-pop-u', st.pop ? 'Punktet linja går ut på nettet fra' + (st.pop.navn ? ' (' + st.pop.kode + ')' : '') : s.deler === false ? 'Vises bare når deling er slått på.' : 'Kommer etter første sending');
      if (s.deler === false) { settTekst('v-ko', 'Av'); settTekst('v-ko-u', 'Deling er slått av. Ingenting sendes'); }
      else {
        settTekst('v-ko', s.ko_timer > 0 ? s.ko_timer + (s.ko_timer === 1 ? ' time' : ' timer') : 'Ingen');
        settTekst('v-ko-u', s.ko_timer > 0 ? 'Lagret her, sendes når nettet virker' : 'Alt er sendt');
      }
      settTekst('i-id', s.id || '–');
      visKart(s.punkt);
      var fd = s.siste_fart;
      settTekst('v-fart-detalj', fd ? 'Siste test: ping i ro ' + ms(fd.ping) + (fd.pned ? ', under nedlasting ' + ms(fd.pned) : '') + (fd.popp ? ', under opplasting ' + ms(fd.popp) : '') + (fd.colo ? '. Cloudflare-datasenter: ' + fd.colo : '') + '. Brukte ' + Math.round(fd.mb) + ' MB.' + (fd.ko === 'kabel' ? ' Målt med kabel.' : fd.ko === 'wifi' ? ' Målt på Wi-Fi' + (fd.wb ? ' (' + fd.wb + ')' : '') + (fd.wf > 0 && fd.wf < 2 * fd.ned ? '. Koblingen til ruteren er ' + fd.wf + ' Mbit/s, så det kan være Wi-Fi som holder igjen.' : '.') : '') + (fd.ub ? ' Mye lavere enn vanlig hos deg, så den testes en gang til.' : '') + fartMerk(fd) : '');
      visSammen(s.sammen, s.egen7); visMaaling(s); visVerve(s); visVaerFlis();
      // Programmet lukker vinduer med nøyaktig tittelen «Linjevakt». Visningen av en annen maskin skal ikke rammes.
      if (!lagret) { var tittel = s.kan_endre ? 'Linjevakt' : 'Linjevakt (hjemmenett)'; if (document.title !== tittel) document.title = tittel; }
      window.vaktStatus = s; // for skript som lastes etter dette
      document.dispatchEvent(new CustomEvent('vakt-status', { detail: { s: s, token: token } }));
      if (lagret) return;
      var stedNr = s.antenne ? s.antenne.id : 0;
      if (forsteGang || stedNr && stedForrige && stedNr !== stedForrige) { // et annet sted har egne valg (0.9.12)
        $('i-postnr').value = s.postnr || ''; $('i-plan').value = s.plan || ''; $('i-kit').value = s.kit || '';
        valgtSted = s.sted && s.sted.length === 2 ? s.sted : null; stedEndret = false; visSted();
      }
      stedForrige = stedNr || stedForrige;
      if (forsteGang) {
        forsteGang = false;
        $('i-fart').value = String(s.fart_hver); $('i-auto').checked = s.auto_oppdater; $('i-deler').checked = s.deler !== false; $('i-lan').checked = s.lan; $('i-lan-bruk').checked = !!s.lan_bruk; $('i-lan-bruk-rad').hidden = !s.lan; $('i-autostart').checked = s.autostart; $('i-skrivebord-rad').hidden = !(s.skrivebord && s.skrivebord.kan); $('i-skrivebord').checked = !!(s.skrivebord && s.skrivebord.paa);
        $('i-ping').value = String(s.ping_hver || 5); $('i-ant-hver').value = String(s.ant_hver || 0); $('i-wifi-hver').value = String(s.wifi_hver || 0); $('i-ruter').value = s.ruter || ''; $('i-tilkobling').value = s.tilkobling || ''; $('i-fart-tak').value = String(s.fart_tak || 0); $('i-lokal').checked = s.lokal_paa != null ? !!s.lokal_paa : !!(s.lokal && s.lokal.paa);
        $('i-behold').value = String(s.behold || 400); beholdNaa = s.behold || 400; $('i-fart-smart').checked = s.fart_smart !== false; $('i-batteri').checked = !s.batteri || s.batteri.paa !== false; $('i-klokke').checked = !!(s.klokke && s.klokke.paa); $('i-klokke-rad').hidden = !(s.klokke && s.klokke.kan); $('i-mini').checked = !s.mini || s.mini.paa !== false; $('i-mini-rad').hidden = !(s.mini && s.mini.kan);
        $('i-strom-sone').value = s.strom_sone || ''; $('i-strom-nett').value = s.strom_nett == null ? 45 : s.strom_nett;
        var vs = s.varsel || {}; $('i-varsel').checked = vs.paa !== false; $('i-varsel-kval').checked = vs.kval !== false; $('i-varsel-ant').checked = vs.ant !== false; $('i-varsel-morgen').checked = vs.morgen !== false; $('i-varsel-vaer').checked = vs.vaer !== false; $('i-varsel-natt').checked = vs.natt === true;
        datamengde();
        if (location.hash.length > 1) setTimeout(function () { var m = document.getElementById(location.hash.slice(1)); if (m) m.scrollIntoView(); }, 600); // trykk på et varsel: gå til kortet
        if (!s.kan_endre) document.getElementById('innstillinger').hidden = true;
      }
      // Stedet eller adressen er byttet eller fjernet, her eller på «Nå». Ikke mens et nytt valg er på vei til programmet.
      var stedNaa = JSON.stringify([s.mitt && s.mitt.adresse, s.sted]);
      if (stedNaa !== stedSum && !stedEndret) { stedSum = stedNaa; valgtSted = s.sted && s.sted.length === 2 ? s.sted : null; visSted(); }
      // Sett fra en annen maskin kan ingenting sendes: si det i stedet for å la sendingen bli avvist.
      $('lesekort').hidden = !!s.kan_endre || !!s.fraLager || !s.godtatt;
      $('skrivekort').hidden = !s.skrivefeil;
      $('tb-lan').hidden = !!s.kan_endre || !!s.fraLager; $('tb-send').disabled = tbSender || !s.kan_endre;
      $('i-pause').textContent = $('b-pause').textContent = s.pause ? 'Start alle målinger' : 'Pause alle målinger';
      $('b-pause').hidden = !s.godtatt || !s.kan_endre; $('b-pause').setAttribute('aria-pressed', s.pause ? 'true' : 'false');
      visInnstSammendrag();
  }
  var husketTid = 0, feilRad = 0;
  function statusFeil(e) {
      var p = $('statuspille'); p.hidden = false; p.textContent = 'Programmet kjører ikke'; p.className = 'pille bad';
      if (window.console) console.error(e);
      // Uten status vises verken veiviser eller oversikt. Si det tydelig i stedet for en tom side.
      if (!status) { $('laster').hidden = false; $('laster-tekst').textContent = 'Får ikke kontakt med Linjevakt. ' + (!herFra ? 'Sjekk at programmet kjører på den andre maskinen, og at «Vis oversikten på hjemmenettet» er slått på der. En oppsettkode gjelder i 30 minutter.' : /Windows/.test(navigator.userAgent) ? 'Start programmet på nytt fra Start-menyen.' : 'Start programmet på nytt.') + ' Hjelper ikke det, skriv til post@iversenonline.no' + (e && e.message ? ' og ta med denne teksten: ' + e.message : '') + '.'; }
      else if (++feilRad >= 2) { // én feil kan være et blaff. To på rad: ikke la gamle tall stå som om de var ferske
        $('f-scene').className = 'helt'; settTekst('v-status', 'Programmet svarer ikke'); settTekst('v-sist', ''); if ($('v-brafor')) $('v-brafor').hidden = true;
        settTekst('v-status-u', 'Tallene under er fra forrige måling. Kommer det ikke tilbake om litt, starter du Linjevakt på nytt.');
      }
  }

  // ---------- Hvor ligger feilen: vurdering, råd fra antennen og tallene bak ----------
  function visFeilsted(s) {
    var d = s.dom, kort = $('domkort'); if (!kort) return;
    kort.hidden = !d || !s.godtatt; if (!d) return;
    settTekst('dom-tekst', d.uten_nett ? 'Maskinen er ikke koblet til noe nett akkurat nå. Det telles ikke som brudd på linja.' : d.tekst);
    var ul = $('dom-liste'), punkter = [];
    if (s.hjem) punkter.push(s.hjem.tittel + ': ' + s.hjem.tekst);
    (d.antenne || []).forEach(function (t) { punkter.push('Antennen: ' + t); });
    if (d.web_nede) punkter.unshift('Linja svarer, men nettsider åpner ikke. ' + (annetNett(s) ? 'Da ligger feilen sjelden i selve linja' : 'Da ligger feilen sjelden i antennen') + ': se etter VPN, brannmur eller filter, og prøv en annen navnetjener.');
    if (d.monster) punkter.push(d.monster);
    if (d.langvarig) punkter.push(d.langvarig);
    ul.textContent = ''; ul.hidden = !punkter.length;
    punkter.forEach(function (t) { var li = document.createElement('li'); li.textContent = t; ul.appendChild(li); });
    var tall = ['Siste time: ' + (d.hakk || 0) + ' hakk og ' + (d.sene || 0) + ' sene svar'];
    if (d.tap_a != null) tall.push('tap mot 1.1.1.1 ' + komma(d.tap_a, 1) + ' %, mot 8.8.8.8 ' + komma(d.tap_b, 1) + ' %');
    if (d.dns_ms) tall.push('navneoppslag ' + Math.round(d.dns_ms) + ' ms');
    if (d.tls_ms) tall.push('kryptert tilkobling til vg.no ' + Math.round(d.tls_ms) + ' ms');
    if (d.cgnat) tall.push('Starlinks første punkt ' + Math.round(d.punkt_ms) + ' ms (du deler IP-adresse med andre kunder)');
    if (d.ipv6) tall.push('IPv6: ' + d.ipv6);
    settTekst('dom-tall', tall.join(' · ') + '.');
  }

  // ---------- Pek på en graf: tidspunktet og tallene akkurat der ----------
  var grafer = {}, tipsEl = null, tipsStrek = null;
  function grafHusk(id, A, t0, t1, finn) { grafer[id] = { A: A, t0: t0, t1: t1, finn: finn }; }
  function datoTid(t) { return new Date(t * 1000).toLocaleString('nb-NO', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }); }
  function naermest(liste, t, maks) { var best = null, d = maks; (liste || []).forEach(function (m) { var dd = Math.abs(m.t - t); if (dd <= d) { d = dd; best = m; } }); return best; }
  function vaerVed(t) { var h = Math.floor(t / 3600) * 3600, funnet = null; ((serie && (serie.vaer30 || serie.vaer)) || []).forEach(function (x) { if (x.t === h) funnet = x; }); return funnet; }
  function vaerLinje(x) { return x ? 'Vær: ' + [vaerTekst(x.sym), x.temp != null ? komma(x.temp) + ' °C' : '', x.nedbor > 0 ? komma(x.nedbor) + ' mm nedbør' : '', x.vind != null ? Math.round(x.vind) + ' m/s vind' : ''].filter(Boolean).join(', ') : ''; }
  window.vaktVaer = function (t) { return vaerLinje(vaerVed(t)).replace('Vær: ', ''); }; // brukes av hendelsene i mer.js
  function bruddI(t0, t1) { return ((serie && serie.alle_brudd) || []).filter(function (b) { return b.s < t1 && b.s + b.d > t0; }); }
  function minuttLinjer(t) {
    var steg = steglengde(), m = naermest(serie.punkter, t - steg / 2, steg * 1.5);
    if (!m) return [datoTid(t), 'Ingen måling her. Programmet eller maskinen var av.'];
    var ut = [datoTid(m.t) + (steg > 60 ? ' (snitt over ' + (steg === 900 ? '15 minutter' : 'én time') + ')' : '')];
    ut.push('1.1.1.1: ' + (m.la >= 90 ? 'svarer ikke' : ms(m.a)) + ' · 8.8.8.8: ' + ms(m.b) + (m.v > 0 ? ' · vg.no: ' + ms(m.v) : ''));
    ut.push('De verste 5 %: ' + ms(m.x) + ' · jitter ' + komma(m.j) + ' ms · tap ' + komma(m.l, 1) + ' %');
    bruddI(m.t, m.t + steg).forEach(function (b) { ut.push('Brudd kl. ' + tid(b.s) + ', ' + varighet(b.d) + ': ' + aarsakTekst(b)); });
    if (m.k || m.s) ut.push((m.k ? m.k + ' hakk' : '') + (m.k && m.s ? ' · ' : '') + (m.s ? m.s + ' sene svar' : ''));
    if (m.rn && m.r > 0) ut.push('Ruteren: ' + ms(m.r) + (m.rl > 0 ? ' · tap ' + komma(m.rl, 1) + ' %' : ''));
    if (m.h > 0) ut.push('Sikten var hindret ' + komma(m.h, 1) + ' % av tiden');
    if (window.vaktLag) ut = ut.concat(window.vaktLag.linjer(serie, m, steg));
    var v = vaerLinje(vaerVed(m.t)); if (v) ut.push(v);
    return ut;
  }
  function fartLinjer(t, G) {
    var f = naermest(serie.fart, t, (G.t1 - G.t0) / 25); if (!f) return null;
    var ut = [datoTid(f.t), 'Ned ' + Math.round(f.ned) + ' Mbit/s · opp ' + Math.round(f.opp) + ' Mbit/s'];
    if (f.ping > 0) ut.push('Ping ' + ms(f.ping) + (f.pned > 0 ? ' · under last: ' + ms(f.pned) + ' ned, ' + ms(f.popp) + ' opp' : ''));
    var v = vaerLinje(vaerVed(f.t)); if (v) ut.push(v);
    return ut;
  }
  function vaerLinjer(t) {
    var h = Math.floor(t / 3600) * 3600, x = null; (serie.timer48 || []).forEach(function (y) { if (y.t === h) x = y; });
    var ut = ['Timen fra ' + datoTid(h)];
    ut.push(x && x.a > 0 ? 'Ping (median): ' + ms(x.a) + ' · tap ' + komma(x.l, 1) + ' %' + (x.o > 0 ? ' · uten nett ' + varighet(x.o) : '') : 'Ingen måling denne timen');
    ut.push(vaerLinje(vaerVed(h)) || 'Ikke noe vær lagret for denne timen');
    return ut;
  }
  function grafSkjul() { if (tipsEl) tipsEl.hidden = true; if (tipsStrek) tipsStrek.hidden = true; }
  function grafPek(c, e) {
    var G = grafer[c.id]; if (!G || !serie) return;
    var r = c.getBoundingClientRect(), x = e.clientX - r.left;
    if (x < G.A.v || x > G.A.v + G.A.w) return grafSkjul();
    var linjer = G.finn(G.t0 + (x - G.A.v) / G.A.w * (G.t1 - G.t0), G);
    if (!linjer) return grafSkjul();
    if (!tipsEl) {
      tipsEl = document.createElement('div'); tipsEl.className = 'graftips'; tipsEl.setAttribute('role', 'status'); document.body.appendChild(tipsEl);
      tipsStrek = document.createElement('div'); tipsStrek.className = 'grafstrek'; document.body.appendChild(tipsStrek);
    }
    tipsEl.textContent = '';
    linjer.forEach(function (t, i) { var d = document.createElement(i ? 'div' : 'b'); d.textContent = t; tipsEl.appendChild(d); });
    tipsEl.hidden = false; tipsStrek.hidden = false;
    tipsStrek.style.left = e.clientX + 'px'; tipsStrek.style.top = r.top + 'px'; tipsStrek.style.height = r.height + 'px';
    var bw = tipsEl.offsetWidth, bh = tipsEl.offsetHeight, vx = e.clientX + 14, vy = e.clientY - bh - 12;
    if (vx + bw > window.innerWidth - 8) vx = e.clientX - bw - 14;
    if (vx < 8) vx = 8;
    if (vy < 8) vy = e.clientY + 16;
    tipsEl.style.left = vx + 'px'; tipsEl.style.top = vy + 'px';
  }
  ['c-ping', 'c-jitter', 'c-fart', 'c-vaer'].forEach(function (id) {
    var c = $(id); if (!c) return;
    c.classList.add('pekbar');
    c.addEventListener('pointermove', function (e) { grafPek(c, e); });
    c.addEventListener('pointerdown', function (e) { grafPek(c, e); });
    c.addEventListener('pointerleave', function (e) { if (e.pointerType !== 'touch') grafSkjul(); });
  });
  document.addEventListener('pointerdown', function (e) { if (!e.target.classList || !e.target.classList.contains('pekbar')) grafSkjul(); });
  window.addEventListener('scroll', grafSkjul, { passive: true });

  // ---------- Detaljer om ett tidsrom eller ett brudd ----------
  function visDetalj(boks, tittel, linjer) {
    boks.textContent = ''; boks.hidden = false;
    var h = document.createElement('b'); h.textContent = tittel; boks.appendChild(h);
    linjer.forEach(function (t) { var p = document.createElement('p'); p.textContent = t; boks.appendChild(p); });
    var x = document.createElement('button'); x.type = 'button'; x.className = 'lukk'; x.textContent = 'Lukk'; x.addEventListener('click', function () { boks.hidden = true; }); boks.appendChild(x);
  }
  // De fem hele minuttene før bruddet: kom det brått, eller var linja alt urolig? Trenger tall minutt for minutt.
  function foerBruddet(b) {
    if (steglengde() !== 60 || !serie) return '';
    var mm = (serie.punkter || []).filter(function (p) { return p.t >= b.s - 360 && p.t + 60 <= b.s && p.n > 0; });
    if (mm.length < 3) return '';
    var pp = mm.map(function (p) { return p.a || p.b; }).filter(function (x) { return x > 0; }).sort(function (x, y) { return x - y; });
    var tap = mm.reduce(function (s, p) { return s + (p.l || 0); }, 0) / mm.length;
    if (!pp.length) return 'Linja var borte også i minuttene før.';
    return (tap >= 1 ? 'Linja var urolig i minuttene før: ' : 'Bruddet kom brått. I minuttene før var linja rolig: ') + 'ping ' + ms(pp[Math.floor(pp.length / 2)]) + ' og ' + (tap > 0 ? komma(tap, 1) + ' % pakketap.' : 'ingen pakketap.');
  }
  function bruddForklaring(b) {
    var ut = ['Startet ' + datoTid(b.s) + ' og varte ' + varighet(b.d) + '.'];
    ut.push('Årsak: ' + aarsakTekst(b) + (b.kd && kodeNavn[b.kd] ? ' (antennen meldte: ' + kodeNavn[b.kd] + ')' : '') + '. ' + (b.str === 'hus' ? 'Feilen lå ikke hos Starlink. Går strømmen ofte, kan en liten UPS holde antenne og ruter i gang.' : b.str ? 'Sjekk støpselet, sikringen og strømforsyningen til antennen.' : bruddHjelp(b.k) || 'Programmet fant ikke ut hvor feilen lå. Sto maskinen i dvale, eller var nettverkskabelen ute?'));
    // Setningen om ruteren følger årsaken programmet lagret da bruddet skjedde, så de to aldri sier hver sin ting.
    var m = steglengde() === 60 ? naermest(serie && serie.punkter, b.s - 30, 180) : null;
    if (b.k && b.k !== 'lokal' && b.str !== 'hus' && m && m.rn && m.r > 0) ut.push('Ruteren svarte rundt bruddet (' + ms(m.r) + '), så hjemmenettet var i orden.');
    if (m) {
      if (m.h > 0) ut.push('Antennen meldte at sikten var hindret ' + komma(m.h, 1) + ' % av tiden rundt bruddet.');
      if (m.pd > 0) ut.push('Antennen mistet selv ' + komma(m.pd, 1) + ' % av pingene til Starlink-nettet.');
    }
    var foer = foerBruddet(b); if (foer) ut.push(foer);
    var v = vaerLinje(vaerVed(b.s)); if (v) ut.push(v + '.');
    if (b.logg) ut.push('Årsaken er hentet fra antennens egen bruddlogg.');
    if (b.andre) ut.push('Var det bare deg? ' + (b.andre.brudd === 0 ? 'Trolig: ingen av ' + b.andre.av + ' andre vakter ' + b.andre.hvor + ' hadde brudd i samme time.'
      : b.andre.brudd + ' av ' + b.andre.av + ' andre vakter ' + b.andre.hvor + ' hadde også brudd i samme time.'));
    var egen = egenTekst(b); if (egen) ut.push('Din merknad: ' + egen + '.');
    return ut;
  }
  // Det siste døgnet som en stripe. Hvert felt er et kvarter.
  function visTidslinje() {
    var boks = $('tidslinje'); if (!boks || !serie) return;
    var lengde = 900, antall = 96, naa = Math.floor(Date.now() / 1000 / lengde) * lengde + lengde, t0 = naa - antall * lengde;
    var felt = []; for (var i = 0; i < antall; i++) felt.push({ t: t0 + i * lengde, n: 0, o: 0, l: 0, k: 0, a: [] });
    (serie.dogn || []).forEach(function (m) { // eget døgn i kvarter fra programmet, uavhengig av perioden grafene viser
      var i = Math.floor((m.t - t0) / lengde); if (i < 0 || i >= antall) return;
      var f = felt[i]; f.n++; f.l += m.l || 0; f.k += m.k || 0; if (m.a > 0) f.a.push(m.a);
    });
    felt.forEach(function (f) { bruddI(f.t, f.t + lengde).forEach(function (b) { f.o += Math.min(b.s + b.d, f.t + lengde) - Math.max(b.s, f.t); }); });
    boks.textContent = '';
    felt.forEach(function (f) {
      var tap = f.n ? f.l / f.n : 0, kl = f.o > 0.01 * lengde ? 'bad' : f.o > 0 ? 'warn' : !f.n ? 'tom' : (tap >= 3 || f.k >= 3) ? 'warn' : 'ok'; // over 1 % borte er under de 99 % Starlink oppgir
      var b = document.createElement('button'); b.type = 'button'; b.className = 'tl ' + kl;
      var hva = kl === 'bad' ? 'brudd' : f.o > 0 ? 'kort brudd' : kl === 'tom' ? 'ingen måling' : kl === 'warn' ? 'ujevnt' : 'i orden';
      b.title = tid(f.t) + ': ' + hva; b.setAttribute('aria-label', 'Klokka ' + tid(f.t) + ', ' + hva);
      b.addEventListener('click', function () {
        var linjer = [], bb = bruddI(f.t, f.t + lengde);
        if (!f.n) linjer.push('Ingen måling. Programmet eller maskinen var av, eller målingen sto på pause.');
        else {
          f.a.sort(function (x, y) { return x - y; });
          linjer.push('Ping (median): ' + ms(f.a[Math.floor(f.a.length / 2)] || 0) + ' · pakketap ' + komma(tap, 1) + ' %' + (f.k ? ' · ' + f.k + ' hakk' : '') + '.');
        }
        bb.forEach(function (x) { bruddForklaring(x).forEach(function (t) { linjer.push(t); }); });
        if (f.n && !bb.length) { var v = vaerLinje(vaerVed(f.t)); if (v) linjer.push(v + '.'); }
        visDetalj($('tl-detalj'), tid(f.t) + ' til ' + tid(f.t + lengde) + ': ' + hva, linjer);
      });
      boks.appendChild(b);
    });
    var akse = $('tl-akse'); akse.textContent = '';
    for (var j = 0; j <= 4; j++) { var s = document.createElement('span'); s.textContent = j === 4 ? 'nå' : tid(t0 + j * 6 * 3600); akse.appendChild(s); }
  }
  // ---------- Denne uka mot forrige ----------
  function visUkeMot() {
    var p = $('uke-mot'), u = status && status.uker; if (!p) return;
    if (!u || !u.denne || !u.forrige || u.forrige.min < 1440) { p.hidden = true; return; }
    var d = u.denne, f = u.forrige, biter = [];
    function del(navn, na, foer, enhet, des, hoyBra) {
      var diff = na - foer, liten = Math.abs(diff) < (des ? 0.05 : 1);
      biter.push(navn + ' ' + komma(na, des) + enhet + (liten ? ' (som forrige uke)' : ' (' + (diff > 0 ? 'opp' : 'ned') + ' fra ' + komma(foer, des) + enhet + ', ' + ((diff > 0) === hoyBra ? 'bedre' : 'dårligere') + ')'));
    }
    del('Ping', d.ping, f.ping, ' ms', 0, false); del('pakketap', d.tap, f.tap, ' %', 2, false); del('oppetid', window.vaktOppe(d.oppetid), window.vaktOppe(f.oppetid), ' %', 2, true);
    p.textContent = 'Mot uka før: ' + biter.join(', ') + '. Uten nett: ' + varighet(d.brudd) + ' denne uka, ' + varighet(f.brudd) + ' uka før.';
    p.hidden = false;
  }
  // ---------- Værmelding og hva været gjør med linja ----------
  function visVarsel() {
    var boks = $('varselboks'), stripe = $('varselstripe'), v = (serie && serie.varsel) || []; if (!boks) return;
    var naa = Date.now() / 1000; v = v.filter(function (x) { return x.t > naa - 1800; }).slice(0, 12);
    boks.hidden = !v.length; stripe.textContent = '';
    var regn = 0, snoe = false, vind = 0;
    v.forEach(function (x, i) {
      regn += x.nedbor || 0; vind = Math.max(vind, x.vind || 0); if (/snow|sleet/.test(x.sym || '')) snoe = true;
      if (i % 2) return; // annenhver time, så stripa holder seg smal
      var d = document.createElement('div'); d.className = 'vt';
      var kl = document.createElement('span'); kl.textContent = new Date(x.t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit' }); d.appendChild(kl);
      d.appendChild(vaerIkon(x.sym, x.vind));
      var tb = document.createElement('b'); tb.textContent = x.temp != null ? Math.round(x.temp) + '°' : '–'; d.appendChild(tb);
      var ns = document.createElement('span'); ns.className = 'nb'; ns.textContent = x.nedbor > 0 ? komma(x.nedbor) + ' mm' : ''; d.appendChild(ns);
      d.title = vaerTekst(x.sym) + (x.vind != null ? ', ' + Math.round(x.vind) + ' m/s' : '');
      stripe.appendChild(d);
    });
    // Sammenlign timene med og uten nedbør de siste 48 timene.
    var per = {}, vaat = [], toerr = [], p = $('vaer-virkning');
    ((serie && serie.vaer) || []).forEach(function (x) { per[x.t] = x; });
    ((serie && serie.timer48) || []).forEach(function (x) { var w = per[x.t]; if (!w || !(x.a > 0)) return; (w.nedbor >= 0.5 ? vaat : toerr).push(x); });
    function snitt(l, felt) { var s = 0; l.forEach(function (x) { s += x[felt] || 0; }); return l.length ? s / l.length : 0; }
    var tekst = '';
    if (vaat.length >= 3 && toerr.length >= 3) {
      var pv = snitt(vaat, 'a'), pt = snitt(toerr, 'a'), lv = snitt(vaat, 'l'), lt = snitt(toerr, 'l');
      var merkes = pv > pt * 1.15 + 2 || lv > lt + 0.5;
      tekst = 'Siste 48 timer: i de ' + vaat.length + ' timene med nedbør var pingen ' + ms(pv) + ' og pakketapet ' + komma(lv, 1) + ' %. I de ' + toerr.length + ' timene uten var pingen ' + ms(pt) + ' og tapet ' + komma(lt, 1) + ' %. ' + (merkes ? 'Været ser ut til å påvirke linja di.' : 'Været ser ikke ut til å påvirke linja di.');
    } else if (((serie && serie.vaer) || []).length) tekst = 'Programmet fører været time for time ved siden av målingene. Når det har vært både nedbør og opphold, står det her om været påvirker linja di.';
    if (v.length) tekst += (tekst ? ' ' : '') + (status && annetNett(status) ? (snoe || regn >= 5 || vind >= 15 ? 'Det er meldt uvær de neste timene. Det kan gi strømbrudd og brudd på linja.' : 'Ingen vær i vente som pleier å forstyrre linja.') : snoe ? 'Det er meldt snø eller sludd de neste timene. Snø på antennen kan gi brudd.' : regn >= 5 ? 'Det er meldt mye regn de neste timene (' + komma(regn, 0) + ' mm). Kraftig regn kan dempe signalet.' : vind >= 15 ? 'Det er meldt sterk vind (' + Math.round(vind) + ' m/s). Sjekk at antennen står støtt.' : 'Ingen vær i vente som pleier å forstyrre linja.');
    p.textContent = tekst; p.hidden = !tekst;
  }
  // ---------- Hva pingen består av: hjemme, opp til satellitten, og videre ut ----------
  function visPingDeler(s) {
    var boks = $('pingdeler'); if (!boks) return;
    var l = s.lokal || {}, n = s.naa || {}, ut = n.A > 0 ? n.A : n.B, ledd = (l.vei || []).filter(function (x) { return x.sett && x.ms > 0; });
    var ruter = 0, punkt = 0;
    ledd.forEach(function (x) { if (/^Starlinks nett/.test(x.navn)) punkt = x.ms; else if (x.navn !== 'Starlink-antennen') ruter = Math.max(ruter, x.ms); });
    if (!l.paa || !(ut > 0) || !ruter || n.Brudd) { boks.hidden = true; return; }
    var deler = [['hjemme', 'Hjemme hos deg', Math.min(ruter, ut)]];
    if (punkt > ruter && punkt < ut && !document.body.classList.contains('ikke-sl')) { deler.push(['rom', 'Opp til satellitten og ned til bakken', punkt - ruter]); deler.push(['ute', 'Videre ut på internett', ut - punkt]); }
    else deler.push(['ute', 'Resten av veien', Math.max(0, ut - ruter)]);
    var linje = $('pd-linje'), tekst = $('pd-tekst'); linje.textContent = ''; tekst.textContent = '';
    deler.forEach(function (d) {
      var i = document.createElement('i'); i.className = 'pd ' + d[0]; i.style.flexGrow = String(Math.max(0.04, d[2] / ut)); linje.appendChild(i);
      var t = document.createElement('span'), m = document.createElement('i'); m.className = 'pd ' + d[0]; t.appendChild(m); t.appendChild(document.createTextNode(d[1] + ': ' + ms(d[2]) + ' (' + Math.round(100 * d[2] / ut) + ' %)')); tekst.appendChild(t);
    });
    boks.hidden = false;
  }
  // ---------- Innstillinger: hver gruppe viser kort hva som er valgt, også når den er lukket ----------
  function valgTekst(id) { var e = $(id), o = e.options[e.selectedIndex]; return o ? o.textContent.replace(' (standard)', '') : ''; }
  function visInnstSammendrag() {
    if (!$('is-linje')) return;
    var pn = $('i-postnr').value.trim();
    settTekst('is-linje', [pn ? 'Postnummer ' + pn : 'Postnummer ikke oppgitt', $('i-plan').value ? valgTekst('i-plan') : '', $('i-kit').value ? valgTekst('i-kit') : '', valgtSted ? 'sted valgt' : '', $('i-strom-sone').value].filter(Boolean).join(' · '));
    settTekst('is-maaling', ['Ping ' + valgTekst('i-ping').toLowerCase(), 'hastighetstest: ' + valgTekst('i-fart').toLowerCase(), $('i-lokal').checked ? 'hjemmenettet måles' : 'hjemmenettet måles ikke', status && status.pause ? 'på pause nå' : ''].filter(Boolean).join(' · '));
    settTekst('is-deling', $('i-deler').checked ? 'Sammendrag uten navn sendes' : 'Bare lokalt: ingenting sendes');
    $('del-slag').hidden = !$('i-deler').checked; $('varsel-slag').hidden = !$('i-varsel').checked; // valg som ikke gjelder nå, vises ikke
    settTekst('is-varsler', !$('i-varsel').checked ? 'Av' : ['Brudd', $('i-varsel-kval').checked ? 'pakketap, ping og jitter' : '', $('i-varsel-ant').checked ? 'antennen' : '', $('i-varsel-morgen').checked ? 'morgenoppsummering' : '', $('i-varsel-vaer').checked ? 'vær' : '', $('i-varsel-natt').checked ? 'stille om natta' : ''].filter(Boolean).join(' · '));
    settTekst('is-program', [status && status.butikk ? 'Oppdateres av Microsoft Store' : $('i-auto').checked ? 'Oppdateres automatisk' : 'Du godkjenner oppdateringer selv', $('i-autostart').checked ? 'starter med maskinen' : 'starter ikke med maskinen', $('i-lan').checked ? 'vises på hjemmenettet' : ''].filter(Boolean).join(' · '));
  }
  $('innstillinger').addEventListener('change', visInnstSammendrag);
  $('innstillinger').addEventListener('input', visInnstSammendrag);

  // ---------- Se hva som ble sendt sist ----------
  $('i-sendt').addEventListener('click', function () {
    var pre = $('sendt-tekst'); if (!pre.hidden) { pre.hidden = true; return; }
    hent('/api/sendt').then(function (d) {
      pre.textContent = !d.deler ? 'Deling er slått av. Ingenting sendes fra denne maskinen.' : d.tekst ? 'Sendt ' + datoTid(d.t) + ' til ' + d.mottak + ':\n\n' + d.tekst : 'Ingenting er sendt siden programmet startet. Første sending kommer etter ett minutt.';
      pre.hidden = false;
    }).catch(function () { pre.textContent = 'Fikk ikke hentet siste sending.'; pre.hidden = false; });
  });

  // ---------- Hendelser ----------
  // ---------- Sidemeny, hjelp og tilbakemelding ----------
  function visRamme(s) {
    var inne = !!s.godtatt;
    $('sidemeny').hidden = !inne; $('hjelpdel').hidden = !inne;
    document.body.classList.toggle('med-meny', inne);
    settTekst('side-ver', 'Versjon ' + (s.versjon || ''));
    var dl = $('om-fakta'); if (!inne || !dl) return;
    var st = s.status || {}, nettNavn = { sl: 'Starlink', fiber: 'Fiber', mobil: 'Mobilt bredbånd eller 5G', kabel: 'Kabel eller DSL', annet: 'Annet nett' };
    var rader = [['Versjon', (s.versjon || '') + ' (' + (s.os || '') + ')'], ['Nett', nettNavn[st.nett || s.nett || 'sl'] || 'Starlink'], ['Ping-metode', st.ping_metode === 'icmp' ? 'Vanlig ping (innebygd i systemet)' : st.ping_metode === 'tcp' ? 'Tid til en nettforbindelse (ping er ikke tillatt her)' : '–'],
      ['Sist sendt', st.sist_sendt ? tid(st.sist_sendt, true) : 'Ikke ennå'], ['Deling', s.deler === false ? 'Av: bare lokalt' : 'Sammendrag uten navn sendes'], ['Oppdateringer', s.butikk ? 'Microsoft Store' : s.auto_oppdater ? 'Automatisk' : 'Du godkjenner selv'], ['Starter med maskinen', s.autostart ? 'Ja' : 'Nei']];
    if (s.sha256) rader.push(['Kontrollsum (SHA-256)', s.sha256]);
    dl.textContent = '';
    rader.forEach(function (r) { var dt = document.createElement('dt'), dd = document.createElement('dd'); dt.textContent = r[0]; dd.textContent = r[1]; dl.appendChild(dt); dl.appendChild(dd); });
  }
  $('tb-send').addEventListener('click', function () {
    var tekst = $('tb-tekst').value.trim(), st = $('tb-status');
    if (tekst.length < 5) { st.textContent = 'Skriv litt mer før du sender.'; $('tb-tekst').focus(); return; }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/.test($('tb-epost').value.trim())) { st.textContent = 'Skriv inn e-postadressen din, så vi kan svare deg.'; $('tb-epost').focus(); return; }
    tbSender = true; $('tb-send').disabled = true; st.textContent = 'Sender …';
    post('/api/tilbakemelding', { melding: tekst, epost: $('tb-epost').value.trim(), diagnose: $('tb-diag').checked && !$('tb-diag-tekst').hidden })
      .then(function (r) { tbSender = false; $('tb-send').disabled = false; if (!r.ok) { st.textContent = r.why || 'Det gikk ikke. Prøv igjen senere.'; return; } $('tb-tekst').value = ''; st.textContent = 'Takk! Meldingen er sendt.'; })
      .catch(function () { tbSender = false; $('tb-send').disabled = false; st.textContent = 'Det gikk ikke. Prøv igjen senere, eller skriv til post@iversenonline.no.'; });
  });
  // ---------- Veien ut: ledd for ledd fra maskinen til internett ----------
  function visVei(s) {
    var l = s.lokal || {}, boks = $('vei'), raad = $('vei-raad'), n = s.naa || {};
    boks.textContent = ''; raad.textContent = '';
    boks.style.setProperty('--takt', -(performance.now() % 2600) + 'ms'); // lyset i linja fortsetter der det var når leddene tegnes på nytt
    var ledd = (l.vei || []).filter(function (x, i) { return i === 0 || x.sett; });
    boks.hidden = raad.hidden = $('vei-dom').hidden = !l.paa || !ledd.length;
    if (boks.hidden) return;
    var rodt = false, vpn = !!(s.reserve && s.reserve.vpn);
    function steg(navn, verdi, under, nivaa) {
      var r = document.createElement('div'), m = document.createElement('div'), a = document.createElement('span'), v = document.createElement('b');
      if (nivaa === 'daarlig') rodt = true;
      r.className = 'ledd ' + (nivaa || ''); m.className = 'ledd-navn'; a.textContent = navn; v.textContent = verdi;
      m.appendChild(a);
      if (under) { var u = document.createElement('small'); u.textContent = under; m.appendChild(u); }
      var ik = document.createElement('i'), tegn = radTegn(navn, '', ''); if (tegn) ik.appendChild(tegn);
      r.appendChild(ik); r.appendChild(m); r.appendChild(v);
      boks.appendChild(r);
    }
    function tips(t, klasse, lenke, lenketekst) {
      var li = document.createElement('li'); li.textContent = t; if (klasse) li.className = klasse;
      if (klasse === 'fare') { var o = document.createElement('strong'); o.textContent = 'Dobbel ruting'; li.insertBefore(o, li.firstChild); }
      if (lenke) { var a = document.createElement('a'); a.href = lenke; a.target = '_blank'; a.rel = 'noopener'; a.textContent = lenketekst; li.appendChild(document.createTextNode(' ')); li.appendChild(a); }
      raad.appendChild(li);
    }
    var w = l.wifi, traadlost = w && (w.baand || s.tilkobling === 'wifi'); // valgt selv under Innstillinger: Wi-Fi uten signal
    if (w && !w.signal) steg('Denne maskinen', traadlost ? 'Wi-Fi' : 'Ukjent', traadlost ? [w.baand, w.kanal ? 'kanal ' + w.kanal : '', 'signalet er ikke oppgitt'].filter(Boolean).join(' · ') : w.nektet ? 'Koblet til Wi-Fi, men Windows viser ikke signalet før posisjon er slått på (Innstillinger, Personvern, Posisjon)' : 'Fant ikke ut om det er Wi-Fi eller kabel');
    else if (w) steg('Denne maskinen', 'Wi-Fi ' + w.signal + ' %', [w.gen ? 'Wi-Fi ' + w.gen : '', w.baand, w.kanal ? 'kanal ' + w.kanal : '', w.fart ? w.fart + ' Mbit/s' : ''].filter(Boolean).join(' · '), G.wifi(w.signal));
    else steg('Denne maskinen', 'Kabel', 'ikke trådløst');
    var forsteDod = null, rutere = 0, deco = false;
    ledd.forEach(function (x) {
      // Første ruter, og vanlige hjemmeadresser bak den. 10.x og 172.x lenger ute er ofte leverandørens eget nett eller en VPN.
      var xms = x === ledd[0] && l.ruter_ms > 0 ? l.ruter_ms : x.ms; // ruteren har sin egen måling, i takt med pingene ut
      if (privatAdr(x.adr) && (!rutere || /^192\.168\./.test(x.adr))) rutere++;
      if (x.merke === 'TP-Link Deco') deco = true;
      var rom = /^Starlinks nett/.test(x.navn), under = x.adr + (x.merke ? ' · ser ut som ' + x.merke : '') + (x.n >= 5 && (nerd || x.tap >= 1) ? ' · tap ' + komma(x.tap, x.tap && x.tap < 10 ? 1 : 0) + ' %' : '') + (x.n >= 5 && x.tap < 100 && (nerd || x.jitter >= 15) ? ' · jitter ' + komma(x.jitter) + ' ms' : '');
      if (l.ruter_maate === 'stum' && x === ledd[0]) steg(x.navn, 'I bruk', under + ' · svarer ikke på måling, men nettet går gjennom den');
      else if (!x.tid) steg(x.navn, 'Måler …', under);
      else if (xms > 0) steg(x.navn, ms(xms), under, rom ? G.ping(xms) : G.ruter(xms));
      else if (rom && !n.Brudd) steg(x.navn, 'Svarer ikke', under + ' · vanlig hos Starlink, ikke en feil'); // utenfor huset, og nettet virker: ingen feil hos deg
      else { steg(x.navn, 'Svarer ikke', under, 'daarlig'); if (!forsteDod) forsteDod = x; }
    });
    var ut = n.A > 0 ? n.A : n.B;
    steg('Internett', n.Brudd ? 'Brudd' : ut > 0 ? ms(ut) : '–', n.Brudd ? 'ingen svar utenfra' : 'ping til 1.1.1.1', n.Brudd ? 'daarlig' : ut > 0 ? 'godt' : '');
    window.vaktDobbel = rutere >= 2; // til «Ukens ene råd»
    var dom = $('vei-dom');
    settTekst('vei-dom', n.Brudd ? 'Brudd akkurat nå' : forsteDod ? forsteDod.navn + ' svarer ikke på ping' : vpn ? 'Du er på VPN. Tallene gjelder veien gjennom VPN-en, ikke hjemmenettet alene' : rutere >= 2 ? 'Nettet virker, men oppsettet bør rettes' : rodt ? 'Alt svarer, men noe svarer tregt' : 'Alt svarer som det skal');
    dom.className = 'rute-dom ' + (n.Brudd ? 'daarlig' : forsteDod || rutere >= 2 || rodt || vpn ? 'middels' : 'godt');
    if (n.Brudd) tips(forsteDod ? 'Første ledd som ikke svarer nå: ' + forsteDod.navn + ' (' + forsteDod.adr + '). Feilen ligger der, eller i kabelen eller Wi-Fi-et rett før.' : 'Alle ledd hjemme hos deg svarer. Feilen ligger utenfor huset.');
    else if (forsteDod) tips(forsteDod.navn + ' (' + forsteDod.adr + ') svarer ikke på ping akkurat nå, men nettet virker. Noen enheter svarer ikke alltid.');
    if (w && w.signal && w.signal < 50) tips('Wi-Fi-signalet til denne maskinen er svakt (' + w.signal + ' %). Flytt maskinen nærmere, eller bruk kabel. Svakt Wi-Fi gir ujevn ping selv om linja er god.');
    if (w && w.baand === '2,4 GHz') tips('Maskinen bruker 2,4 GHz. 5 GHz er raskere og roligere på kort avstand.');
    if (rutere >= 2) {
      tips(annetNett(s) ? 'To rutere står etter hverandre og ruter begge to. Det gir trøbbel for spill, samtaler og fjerntilgang. Sett boksen fra leverandøren i bromodus, så bare din egen ruter styrer nettet. Sett så Cloudflare DNS på din egen ruter.'
        : 'To rutere står etter hverandre og ruter begge to. Det gir trøbbel for spill, samtaler og fjerntilgang. Sett Starlink-ruteren i omkobling (bypass) i Starlink-appen (da slås Wi-Fi-et i Starlink-ruteren av), og sett Cloudflare DNS på din egen ruter.', 'fare', NETTSTED + '/dns.html#bypass', 'Slik gjør du det');
    }
    if (deco) tips('Programmet logger seg ikke inn på Deco, og ber aldri om passordet. Signalet mellom Deco-enhetene ser du i Deco-appen.');
  }
  // ---------- Uka di: de siste 7 dagene oppsummert, og som bilde til deling ----------
  function ukeTall() {
    var s = status, e = s.egen7, o = s.oppetid || {}, f = s.fart7, fra = Date.now() / 1000 - 7 * 86400;
    var bb = (serie && serie.alle_brudd || []).filter(function (b) { return b.s >= fra; }), sum = 0, lengst = 0;
    var lengstNaar = 0, sisteNaar = 0;
    bb.forEach(function (b) { sum += b.d; if (b.d > lengst) { lengst = b.d; lengstNaar = b.s; } if (b.s > sisteNaar) sisteNaar = b.s; });
    return [
      ['Oppetid', o.d7 != null ? window.vaktOppe(o.d7).toFixed(2).replace('.', ',') + ' %' : '–'],
      ['Ping (median)', e ? ms(e.ping) : '–'],
      ['Jitter', e ? komma(e.jitter) + ' ms' : '–'],
      ['Brudd', bb.length ? bb.length + ' (' + varighet(sum) + ')' : 'Ingen', sisteNaar ? (bb.length > 1 ? 'Siste: ' : '') + tid(sisteNaar, true) : ''],
      ['Lengste brudd', lengst ? varighet(lengst) : '–', lengstNaar ? tid(lengstNaar, true) : ''],
      ['Fart ned / opp', f ? Math.round(f.ned) + ' / ' + Math.round(f.opp) + ' Mbit/s' : '–']
    ];
  }
  function visUke() {
    var boks = $('uke-tall'); if (!boks || !status || !status.godtatt) return;
    boks.textContent = '';
    ukeTall().forEach(function (r) { lokalRad(boks, r[0], r[1], r[2]); });
    visUkeMot();
  }

  // ---------- Veiviseren ved første start: ett steg om gangen, Neste og Tilbake ----------
  var vvSteg = 1, VV_ANTALL = 3;
  // Valgene er knapper. Nedtrekkslistene ligger skjult under og holder verdien, så resten av koden er som før (0.9.12).
  function vvSynk() {
    Array.prototype.forEach.call(document.querySelectorAll('.vv-valg input'), function (r) { r.checked = $(r.name.slice(3)).value === r.value; });
    Array.prototype.forEach.call(document.querySelectorAll('#velkommen .bare-sl'), function (x) { x.hidden = !erSl(); });
  }
  Array.prototype.forEach.call(document.querySelectorAll('.vv-valg'), function (boks) {
    var id = boks.getAttribute('data-for'), valg = $(id);
    Array.prototype.forEach.call(valg.options, function (o) {
      if (o.value === '-') return;
      var l = document.createElement('label'), r = document.createElement('input'), t = document.createElement('span');
      r.type = 'radio'; r.name = 'vv-' + id; r.value = o.value; t.textContent = o.textContent; l.appendChild(r); l.appendChild(t); boks.appendChild(l);
      r.addEventListener('change', function () { valg.value = r.value; valg.dispatchEvent(new Event('change')); vvSynk(); $('g-feil').textContent = ''; });
    });
  });
  vvSynk();
  function erSl() { return $('g-nett').value === 'sl'; }
  function vvVis(n) {
    vvSteg = Math.max(1, Math.min(VV_ANTALL, n));
    Array.prototype.forEach.call(document.querySelectorAll('.vv-steg'), function (x) { x.hidden = x.getAttribute('data-steg') !== String(vvSteg); });
    vvSynk();
    Array.prototype.forEach.call(document.querySelectorAll('.vv-spor li'), function (x, i) { x.className = i + 1 < vvSteg ? 'ferdig' : i + 1 === vvSteg ? 'naa' : ''; if (i + 1 === vvSteg) x.setAttribute('aria-current', 'step'); else x.removeAttribute('aria-current'); });
    $('vv-tilbake').hidden = vvSteg === 1; $('vv-neste').hidden = vvSteg === VV_ANTALL; $('g-ja').hidden = vvSteg !== VV_ANTALL;
    $('g-feil').textContent = '';
    if (vvSteg === VV_ANTALL) vvOppsummer();
    $('g-nyevilkar').classList.toggle('annet-steg', vvSteg > 1);
    var h = document.querySelector('.vv-steg:not([hidden]) h1'); if (h) { h.setAttribute('tabindex', '-1'); h.focus(); }
    window.scrollTo(0, 0);
  }
  function vvFeil(n) {
    if (n === 1 && $('g-nett').value === '-') return 'Velg hva slags nett du har.';
    if (n === 1 && erSl() && $('g-plan').value === '-') return 'Velg abonnement. Er du usikker, velger du «Vet ikke».';
    if (n === 1 && erSl() && $('g-kit').value === '-') return 'Velg antenne. Er du usikker, velger du «Vet ikke».';
    if (n === 2) {
      var pn = $('g-postnr').value.trim();
      if (!pn && !nyAdresse && !valgtSted) return 'Velg stedet ditt: søk etter adressen, trykk på kartet, eller skriv bare postnummeret.';
      if (!/^[0-9]{4}$/.test(pn)) { $('g-postnr-rad').hidden = false; return 'Skriv postnummeret med fire sifre.'; }
    }
    if (n === 3 && !$('g-ansvar').checked) return 'Kryss av for at du bruker programmet på eget ansvar.';
    if (n === VV_ANTALL && $('g-lokal').checked && $('g-ruter').value.trim() && !/^(10\.\d{1,3}|192\.168|172\.(1[6-9]|2\d|3[01]))\.\d{1,3}\.\d{1,3}$/.test($('g-ruter').value.trim())) return 'Ruterens adresse må se slik ut: 192.168.1.1. Er du usikker, ta bort krysset for hjemmenettet.';
    return '';
  }
  function vvOppsummer() {
    var ul = $('vv-oppsum'); ul.textContent = '';
    var valgt = function (id) { var s = $(id); return s.options[s.selectedIndex] ? s.options[s.selectedIndex].textContent : ''; };
    var rader = [['Nett', valgt('g-nett') + (erSl() ? ', ' + valgt('g-plan').toLowerCase().replace('bolig', 'Bolig').replace('max', 'Max').replace('lite', 'Lite') + ', ' + valgt('g-kit').toLowerCase() : ''), 1], ['Sted', (nyAdresse ? window.vaktStedNavn(nyAdresse) + ', ' : '') + $('g-postnr').value.trim(), 2]];
    if (erSl()) rader[0][1] = 'Starlink, ' + ($('g-plan').value ? valgt('g-plan') : 'ukjent abonnement') + ($('g-kit').value ? ', ' + valgt('g-kit') : '');
    rader.forEach(function (r) {
      var li = document.createElement('li'), s = document.createElement('span'), b = document.createElement('b'), k = document.createElement('button');
      b.textContent = r[0]; s.textContent = r[1]; k.type = 'button'; k.textContent = 'Endre'; k.setAttribute('aria-label', 'Endre ' + r[0].toLowerCase());
      k.addEventListener('click', function () { vvVis(r[2]); }); li.appendChild(b); li.appendChild(s); li.appendChild(k); ul.appendChild(li);
    });
  }
  $('vv-neste').addEventListener('click', function () {
    // Har brukeren skrevet noe uten å trykke Søk, søkes det nå i stedet for å gå videre uten stedet.
    if (vvSteg === 2 && $('g-adr').value.trim() && !nyAdresse) { $('g-adr-sok').click(); if (!$('g-postnr').value.trim()) return; }
    var f = vvFeil(vvSteg); if (f) { $('g-feil').textContent = f; return; } vvVis(vvSteg + 1); });
  $('vv-tilbake').addEventListener('click', function () { vvVis(vvSteg - 1); });
  // Antennen som følger med abonnementet, velges for deg. Har du valgt antenne selv, også tidligere, blir valget ditt stående.
  var kitAuto = '-';
  $('g-plan').addEventListener('change', function () { if ($('g-kit').value !== kitAuto) return; kitAuto = { 100: 'Mini', 200: 'Standard', max: 'Standard' }[$('g-plan').value] || '-'; $('g-kit').value = kitAuto; vvSynk(); });
  $('g-nett').addEventListener('change', function () {
    settTekst('g-ruterhjelp', erSl() ? 'Starlink-ruteren har adressen 192.168.1.1. Har du egen ruter eller mesh, skriver du adressen til den (ofte 192.168.0.1, 192.168.68.1 eller 10.0.0.1). Adressen blir på maskinen din og sendes aldri til oss.' : 'Adressen står ofte på et merke under ruteren (vanlig er 192.168.0.1, 192.168.1.1 eller 10.0.0.1). Adressen blir på maskinen din og sendes aldri til oss.');
    ruterhjelpSatt = false;
  });
  $('g-ja').addEventListener('click', function () {
    $('g-feil').textContent = '';
    // Alle stegene kontrolleres en gang til, så ingenting starter uten at valgene er gjort.
    for (var i = 1; i <= VV_ANTALL; i++) { var f = vvFeil(i); if (f) { if (i !== vvSteg) vvVis(i); if (/^Ruterens/.test(f)) $('vv-maaling').open = true; $('g-feil').textContent = f; return; } }
    var maalLokalt = $('g-lokal').checked, ruter = $('g-ruter').value.trim(), sl = erSl();
    // Uten et valgt sted sendes ikke feltet. En tom liste ville slettet stedet og adressen som er lagret fra før.
    post('/api/godta', { ansvar: $('g-ansvar').checked, deling: $('g-deling').checked, krasj_send: $('g-krasj').checked && $('g-deling').checked, deler: $('g-deling').checked, nett: $('g-nett').value, postnr: ($('g-postnr').value.trim() || null), plan: sl ? $('g-plan').value : '', kit: sl ? $('g-kit').value : '', auto_oppdater: $('g-auto').checked, autostart: $('g-autostart').checked, skrivebord: !$('g-skrivebord-rad').hidden && $('g-skrivebord').checked, fart_hver: parseInt($('g-fart').value, 10), ping_hver: parseInt($('g-ping').value, 10), lokal: maalLokalt, ruter: maalLokalt ? ruter : '', sted: valgtSted || undefined })
      .then(function (r) { if (!r.ok) { if (/ruter/i.test(r.why || '')) { vvVis(VV_ANTALL); $('vv-maaling').open = true; } $('g-feil').textContent = r.why; return; } forsteGang = true; var ad = nyAdresse; nyAdresse = null; (ad ? post('/api/min-adresse', ad).then(function (r2) { if (!r2.ok) throw new Error(); }).catch(function () { window.vaktToast('Stedet ble ikke lagret. Velg det på nytt under Innstillinger.'); }) : Promise.resolve()).then(oppdaterStatus).then(hentSerie); })
      .catch(function (e) { $('g-feil').textContent = e.message; });
  });
  $('i-diagnose').addEventListener('click', function () {
    fetch('/api/diagnose').then(function (r) { return r.json(); }).then(function (d) {
      var t = d.tekst || '';
      function ferdig(ok) { settTekst('diag-ok', ok ? 'Kopiert. Lim inn der du trenger den.' : 'Kunne ikke kopiere. Marker teksten og kopier selv.'); }
      if (navigator.clipboard && navigator.clipboard.writeText) { navigator.clipboard.writeText(t).then(function () { ferdig(true); }, function () { ferdig(false); }); return; }
      var ta = document.createElement('textarea'); ta.value = t; document.body.appendChild(ta); ta.select();
      var ok = false; try { ok = document.execCommand('copy'); } catch (e) { ok = false; } document.body.removeChild(ta); ferdig(ok);
    }).catch(function () { settTekst('diag-ok', 'Fikk ikke laget diagnosen.'); });
  });
  function feilet(e) { svar(e.message, true); if (window.vaktToast) window.vaktToast(e.message); }
  function byttPause() { post('/api/pause', { pause: !(status && status.pause) }).then(oppdaterStatus).catch(feilet); }
  $('i-pause').addEventListener('click', byttPause); $('b-pause').addEventListener('click', byttPause);
  $('g-lokal').addEventListener('change', function () { $('g-ruter').disabled = !$('g-lokal').checked; });
  $('g-nei').addEventListener('click', function () {
    post('/api/avslutt').then(function () { document.body.textContent = 'Linjevakt er avsluttet. Ingenting er målt eller sendt. ' + (status && status.butikk ? 'Du kan avinstallere det i Windows.' : 'Du kan slette programfila.'); }).catch(function (e) { $('g-feil').textContent = e.message; });
  });
  document.addEventListener('vakt-graf', function (e) {
    var alder = Date.now() / 1000 - e.detail, p = alder < 23 * 3600 ? '24t' : alder < 6.8 * 86400 ? '7d' : '30d';
    merke = e.detail;
    history.replaceState(null, '', '#k-ping'); window.dispatchEvent(new HashChangeEvent('hashchange'));
    $('periode').querySelector('[data-p="' + p + '"]').click();
  });
  document.addEventListener('vakt-nokkel', function (e) { token = e.detail; oppdaterStatus(); });
  $('periode').addEventListener('click', function (e) {
    var b = e.target.closest('button'); if (!b) return;
    periode = b.getAttribute('data-p');
    Array.prototype.forEach.call(this.querySelectorAll('button'), function (x) { x.classList.toggle('paa', x === b); x.setAttribute('aria-pressed', String(x === b)); });
    hentSerie().catch(function () { window.vaktToast('Fikk ikke hentet perioden. Prøv igjen.'); });
  });
  $('i-fart').addEventListener('change', datamengde);
  $('i-ping').addEventListener('change', datamengde);
  $('g-kart').addEventListener('click', function () { aapneKart('g-kartboks'); });
  $('i-kart').addEventListener('click', function () { aapneKart('i-kartboks'); });
  $('i-kart-fjern').addEventListener('click', function () { valgtSted = null; stedEndret = true; visSted(); lagreSted(); post('/api/min-adresse', { fjern: true }).then(oppdaterStatus).catch(function () {}); });
  var beholdNaa = 400;
  // Hvert valg lagres med en gang det endres. Går det ikke, sier vi hvorfor, og bryteren går tilbake.
  function svar(t, feil) {
    var e = $('i-feil'); e.textContent = t; e.classList.toggle('feil', !!feil); clearTimeout(svar.tid);
    if (t && !feil) svar.tid = setTimeout(function () { e.textContent = ''; }, 3000);
  }
  function lagre(data) {
    return post('/api/innstillinger', data).then(function (r) {
      if (!r.ok) throw new Error(r.why || 'Klarte ikke å lagre valget.');
      svar(r.omstart ? 'Lagret. Start programmet på nytt, så gjelder det.' : 'Lagret');
    });
  }
  function lagreSted(postnr) { var d = { sted: valgtSted || [] }; if (postnr) { d.postnr = postnr; d.deler = $('i-deler').checked; } if (status && status.godtatt && stedEndret) lagre(d).then(function () { stedEndret = false; }).catch(function (e) { stedEndret = false; stedSum = ''; svar(e.message, true); }); } // gikk det ikke, vises det som er lagret, ved neste status
  function tallFra(e) { return parseInt(e.value, 10); }
  var LAGRES = {
    'i-plan': 'plan', 'i-kit': 'kit', 'i-strom-sone': 'strom_sone', 'i-tilkobling': 'tilkobling',
    'i-ant-hver': ['ant_hver', tallFra], 'i-wifi-hver': ['wifi_hver', tallFra], 'i-fart': ['fart_hver', tallFra], 'i-ping': ['ping_hver', tallFra], 'i-fart-tak': ['fart_tak', tallFra], 'i-behold': ['behold', tallFra],
    'i-ruter': ['ruter', function (e) { return e.value.trim(); }], 'i-postnr': ['postnr', function (e) { return e.value.trim(); }],
    'i-strom-nett': ['strom_nett', function (e) { var v = tallFra(e); if (isNaN(v)) { v = 45; e.value = 45; } return Math.max(0, Math.min(300, v)); }], // tomt felt betyr standarden, ikke gratis nettleie
    'i-deler': 'deler', 'i-krasj': 'krasj_send', 'i-auto': 'auto_oppdater', 'i-lan': 'lan', 'i-lan-bruk': 'lan_bruk', 'i-lokal': 'lokal', 'i-fart-smart': 'fart_smart', 'i-batteri': 'batteri', 'i-klokke': 'klokke', 'i-mini': 'mini',
    'i-varsel': 'varsel', 'i-varsel-kval': 'varsel_kval', 'i-varsel-ant': 'varsel_ant', 'i-varsel-morgen': 'varsel_morgen', 'i-varsel-vaer': 'varsel_vaer', 'i-varsel-natt': 'varsel_natt'
  };
  $('i-lan').addEventListener('change', function () { $('i-lan-bruk-rad').hidden = !this.checked; });
  Object.keys(LAGRES).forEach(function (id) {
    var e = $(id), hva = LAGRES[id], bryter = e.type === 'checkbox';
    e.addEventListener('change', function () {
      var data = {}; data[typeof hva === 'string' ? hva : hva[0]] = bryter ? e.checked : typeof hva === 'string' ? e.value : hva[1](e);
      if (id === 'i-behold' && data.behold < beholdNaa && !confirm('Målinger som er eldre enn du har valgt, blir slettet for godt. Vil du fortsette?')) { e.value = String(beholdNaa); return; }
      if (id === 'i-postnr') data.deler = $('i-deler').checked; // uten deling kan feltet stå tomt
      lagre(data).then(function () { if (id === 'i-behold') beholdNaa = data.behold; }).catch(function (x) { if (bryter) e.checked = !e.checked; svar(x.message, true); visInnstSammendrag(); });
    });
  });
  $('i-prov').addEventListener('click', function () {
    var k = this; k.disabled = true; setTimeout(function () { k.disabled = false; }, 10000);
    post('/api/varsel-prov').then(function (r) { settTekst('i-prov-svar', r.ok ? 'Sendt. Ser du det ikke, kan varsler eller «Ikke forstyrr» være slått av på maskinen.' : r.why); }).catch(function (e) { settTekst('i-prov-svar', e.message); });
  });
  function delMer(ja, feil) {
    return post('/api/innstillinger', { del_mer: ja }).then(function (r) {
      if (!r.ok) throw new Error(r.why);
      if (status) status.del_mer = ja ? 1 : 2;
      $('i-delmer').checked = ja; $('delmerkort').hidden = true; if (feil === 'i-feil') svar('Lagret');
    }).catch(function (e) { $('i-delmer').checked = !!status && status.del_mer === 1; $(feil).textContent = e.message; });
  }
  function delFW(ja, feil) {
    return post('/api/innstillinger', { del_fw: ja }).then(function (r) {
      if (r && r.ok === false) throw new Error(r.why || 'Klarte ikke å lagre valget.');
      if (status) status.del_fw = ja ? 1 : 2;
      $('i-delfw').checked = ja; $('fwkort').hidden = true; if (feil === 'i-feil') svar('Lagret');
    }).catch(function (e) { $('i-delfw').checked = !!status && status.del_fw === 1; $(feil).textContent = e.message; });
  }
  function delHjem(ja, feil) {
    return post('/api/innstillinger', { del_hjem: ja }).then(function (r) {
      if (r && r.ok === false) throw new Error(r.why || 'Klarte ikke å lagre valget.');
      if (status) status.del_hjem = ja ? 1 : 2;
      $('i-delhjem').checked = ja; $('hjemdelkort').hidden = true; if (feil === 'i-feil') svar('Lagret'); return true;
    }).catch(function (e) { $('i-delhjem').checked = !!status && status.del_hjem === 1; $(feil).textContent = e.message; return false; });
  }
  window.vaktDelHjem = function () { return delHjem(true, 'hjemdel-feil'); };
  $('b-hjemdel-ja').addEventListener('click', function () { delHjem(true, 'hjemdel-feil'); });
  $('b-hjemdel-nei').addEventListener('click', function () { delHjem(false, 'hjemdel-feil'); });
  $('i-delhjem').addEventListener('change', function () { delHjem(this.checked, 'i-feil'); });
  // Kortet nevner også programvareversjonen, så svaret gjelder begge.
  $('b-delmer-ja').addEventListener('click', function () { delMer(true, 'delmer-feil').then(function () { if (status && status.del_mer === 1) delFW(true, 'delmer-feil'); }); });
  $('b-delmer-nei').addEventListener('click', function () { delMer(false, 'delmer-feil'); });
  $('b-fw-ja').addEventListener('click', function () { delFW(true, 'fw-feil'); });
  $('b-fw-nei').addEventListener('click', function () { delFW(false, 'fw-feil'); });
  $('i-delfw').addEventListener('change', function () { delFW(this.checked, 'i-feil'); });
  $('i-delmer').addEventListener('change', function () { delMer(this.checked, 'i-feil'); });
  $('i-skrivebord').addEventListener('change', function () {
    var paa = this.checked, boks = this;
    post('/api/skrivebord', { paa: paa }).then(function (r) { if (!r.ok) { boks.checked = !paa; svar(r.why, true); } else svar(paa ? 'Snarveien ligger på skrivebordet' : 'Snarveien er fjernet'); }).catch(function (e) { boks.checked = !paa; svar(e.message, true); });
  });
  $('i-autostart').addEventListener('change', function () {
    var paa = this.checked, boks = this;
    post('/api/autostart', { paa: paa }).then(function (r) { if (!r.ok) { boks.checked = !paa; svar(r.why, true); } else svar('Lagret'); }).catch(function (e) { boks.checked = !paa; svar(e.message, true); });
  });
  $('b-fart').addEventListener('click', function () {
    window.vaktFart();
  });
  $('b-oppdater').addEventListener('click', function () { post('/api/oppdater').then(function () { settTekst('v-oppd', 'Ser etter oppdatering …'); }).catch(feilet); });
  $('b-installer').addEventListener('click', function () {
    var k = this; k.disabled = true; settTekst('nv-svar', 'Installerer …');
    post('/api/installer', { nr: venterNr }).then(function (r) {
      k.disabled = false;
      settTekst('nv-svar', r.ok ? 'Installerer … Siden kobler seg til igjen når programmet har startet på nytt.' : r.why);
    }).catch(function (e) { k.disabled = false; settTekst('nv-svar', e.message); });
  });

  window.vaktToTrykk($('b-avslutt'), 'Trykk en gang til for å avslutte', function () { post('/api/avslutt').then(function () { document.body.textContent = 'Linjevakt er avsluttet.'; }).catch(feilet); });
  $('b-slett').addEventListener('click', function () {
    if (!window.confirm('Slette alle målinger og innstillinger, både på denne maskinen og hos oss? Det kan ikke angres. Programmet avsluttes.')) return;
    var knapp = this; knapp.disabled = true;
    post('/api/slett').then(function (r) {
      if (!r.ok) { knapp.disabled = false; $('i-feil').textContent = r.why; return; }
      try { localStorage.clear(); } catch (e) { /* ikke noe å gjøre */ }
      document.body.textContent = 'Alt er slettet hos starlink.iversenonline.no og på denne maskinen. Programmet er avsluttet, og du kan ' + (status && status.butikk ? 'avinstallere det i Windows.' : 'slette programfila.');
    }).catch(function (e) { knapp.disabled = false; $('i-feil').textContent = e.message; });
  });
  $('b-bilde').addEventListener('click', function () {
    try {
      var c = $('c-ping'), ut = document.createElement('canvas'), dpr = window.devicePixelRatio || 1;
      bildeBredde = 1000; tegnPing(); bildeBredde = 0; // grafen ligger under Statistikk og er skjult herfra. Den tegnes på nytt når fanen åpnes
      ut.width = c.width; ut.height = c.height + 40 * dpr;
      var g = ut.getContext('2d'); g.fillStyle = farge.bg; g.fillRect(0, 0, ut.width, ut.height); g.drawImage(c, 0, 0);
      g.scale(dpr, dpr); g.fillStyle = farge.tekst; g.font = '14px system-ui,sans-serif';
      g.fillText('Linjevakt · ping ' + periode + ' · starlink.iversenonline.no', 12, c.height / dpr + 26);
      var a = document.createElement('a'); a.href = ut.toDataURL('image/png'); a.download = 'starlink-vakt-ping.png'; a.click();
    } catch (e) { bildeBredde = 0; if (window.console) console.error(e); if (window.vaktToast) window.vaktToast('Fikk ikke laget bildet. Prøv igjen.'); }
  });
  var rt; window.addEventListener('resize', function () { clearTimeout(rt); rt = setTimeout(tegnAlt, 150); });

  $('b-nerd').addEventListener('click', function () { settNerd(!nerd); });
  settNerd(nerd);
  (function () { // forrige tall først, ferske straks etter
    var s = hentHusket('status'), se = hentHusket('serie');
    if (!s || !s.godtatt) return;
    try {
      s.fraLager = true; s.kan_endre = false; s.token = ''; if (se) serie = se;
      tegnStatus(s); if (se) visSerie();
      $('statuspille').hidden = false; $('statuspille').textContent = 'Henter ferske tall …'; $('statuspille').className = 'pille';
    } catch (e) { status = null; serie = null; }
  })();
  oppdaterStatus().then(function () { if (status && status.godtatt) hentSerie(); });
  // Et skjult vindu henter ikke status. Den hentes straks vinduet vises igjen.
  setInterval(function () { if (!document.hidden) oppdaterStatus(); }, 2000);
  document.addEventListener('visibilitychange', function () { if (!document.hidden) oppdaterStatus(); });
  setInterval(function () { if (status && status.godtatt && !document.hidden) hentSerie(); }, 60000);
})();
