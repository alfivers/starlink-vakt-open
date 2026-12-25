// Starlink-vakt 0.8.7: spol tilbake på forsiden, og minuttene rundt et brudd på én tidslinje.
// Begge deler leser /api/spol. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, SVG = 'http://www.w3.org/2000/svg';
  var s = null, serie = null, data = null, dataTid = 0, henter = null, spiller = 0, MIN = 1440;
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function k(x, d) { return Number(x).toFixed(d == null ? 1 : d).replace('.', ','); }
  function kl(t) { return new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  function varighet(x) { return x < 60 ? x + ' sek' : x < 3600 ? Math.floor(x / 60) + ' min' + (x % 60 ? ' ' + x % 60 + ' sek' : '') : Math.floor(x / 3600) + ' t ' + Math.floor(x % 3600 / 60) + ' min'; }
  function median(v) { v = v.filter(function (x) { return x > 0; }).sort(function (a, b) { return a - b; }); return v.length ? v[v.length >> 1] : 0; }
  var AARSAK = { hindring: 'noe i veien for antennen', nett: 'Starlink-nettet', antenne: 'antennen selv', lokal: 'hjemmenettet', ute: 'utenfor huset' };
  function vaerVed(l, t) { var b = null; (l || []).forEach(function (v) { if (v.t <= t && t - v.t < 2 * 3600 && (!b || v.t > b.t)) b = v; }); return b; }
  function vaerOrd(v) {
    if (!v) return ''; var y = v.sym || '';
    return [v.temp != null ? Math.round(v.temp) + '°' : '', /thunder/.test(y) ? 'torden' : /sleet/.test(y) ? 'sludd' : /snow/.test(y) ? 'snø' : /rain/.test(y) ? 'regn' : /fog/.test(y) ? 'tåke' : /partly/.test(y) ? 'delvis skyet' : /cloudy/.test(y) ? 'skyet' : y ? 'klart' : '', v.vind != null ? Math.round(v.vind) + ' m/s vind' : ''].filter(Boolean).join(', ');
  }
  function hent(fra, til) { return fetch('/api/spol?fra=' + Math.floor(fra) + '&til=' + Math.ceil(til), { cache: 'no-store' }).then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); }); }

  // ---------- Været på forsiden: under spoling eies det herfra ----------
  var ekteSett = window.vaerScene.sett, sistVaer = null;
  window.vaerScene.sett = function (x) { sistVaer = x; if (!window.vaktSpol) { ekteSett(x); window.himmelScene.vaer(x); } };
  function snoNaa() {
    if (window.vaktSpol || !serie) return;
    var smelter = !!(s && s.lokal && s.lokal.dish && (s.lokal.dish.varsler || []).indexOf('is_heating') >= 0);
    window.himmelScene.sno(window.himmelScene.snoMengde(serie.vaer, Date.now() / 1000) * (smelter ? 0.35 : 1));
  }

  // ---------- Spol tilbake ----------
  var skyv = $('spol-tid'), start = 0;
  function klargjor() {
    if (data && Date.now() - dataTid < 120000) return Promise.resolve();
    if (henter) return henter;
    var til = Date.now() / 1000;
    henter = hent(til - 86400, til).then(function (d) {
      d.ved = {}; d.varmt = {}; d.punkter.forEach(function (p) { d.ved[Math.floor(p.t / 60)] = p; if (p.vs) d.varmt[Math.floor(p.t / 3600)] = true; });
      data = d; dataTid = Date.now(); start = Math.floor(d.til / 60) * 60 - MIN * 60; henter = null;
    }, function (f) { henter = null; throw f; });
    return henter;
  }
  function trafikkVed(t) { var x = null; data.trafikk.forEach(function (q) { if (q.t <= t && t < q.t + 3600) x = q; }); return x; }
  function vis() {
    var v = +skyv.value; if (v >= MIN) { avslutt(); return; }
    if (!data) return;
    var t = start + v * 60, p = data.ved[Math.floor(t / 60)], tr = trafikkVed(t), sek = tr ? tr.s || 3600 : 0, vaer = vaerVed(data.vaer, t), brudd = null;
    data.brudd.forEach(function (b) { if (b.s < t + 60 && b.s + b.d > t) brudd = b; });
    var tall = { a: p ? p.a || 0 : -1, rut: p && p.rn ? p.r || 0 : -1, pop: p && p.dn && p.pp > 0 ? p.pp : -1, ptap: p && p.dn ? p.pd || 0 : -1, tap: p ? p.l || 0 : -1, ned: tr ? tr.ned * 8 / 1e6 / sek : -1, opp: tr ? tr.opp * 8 / 1e6 / sek : -1 };
    window.vaktSpol = { t: t, brudd: brudd, verdi: function (f) { return tall[f] == null ? -1 : tall[f]; } };
    $('f-scene').setAttribute('data-spol', ''); $('spol-hode').hidden = false; $('spol-naa').hidden = false;
    var dag = new Date(t * 1000).toDateString() === new Date().toDateString() ? 'I dag' : 'I går';
    $('spol-kl').textContent = dag + ' kl. ' + kl(t); skyv.setAttribute('aria-valuetext', $('spol-kl').textContent);
    $('spol-dom').textContent = !p ? 'Ikke målt' : brudd ? 'Nettet var borte' : 'Nettet var oppe';
    $('spol-mer').textContent = [brudd ? 'I ' + varighet(brudd.d) + (AARSAK[brudd.k] ? ', trolig ' + AARSAK[brudd.k] : '') : p && p.a > 0 ? 'Ping ' + Math.round(p.a) + ' ms' : '', vaerOrd(vaer), p && p.vs ? 'antennen smeltet snø' : ''].filter(Boolean).join(' · ');
    window.himmelScene.tid = t; window.himmelScene.vaer(vaer); window.himmelScene.sno(window.himmelScene.snoMengde(data.vaer, t, data.varmt));
    ekteSett(vaer ? { sym: vaer.sym, vind: vaer.vind } : null);
    if (window.vaktLevende) window.vaktLevende(); document.dispatchEvent(new Event('vakt-spol'));
  }
  function stopp() { clearInterval(spiller); spiller = 0; $('spol-spill').textContent = 'Spill av døgnet'; }
  function avslutt() {
    stopp(); skyv.value = MIN; skyv.setAttribute('aria-valuetext', 'Nå'); if (!window.vaktSpol) return;
    window.vaktSpol = null; window.himmelScene.tid = 0; $('f-scene').removeAttribute('data-spol'); $('spol-hode').hidden = true; $('spol-naa').hidden = true;
    window.vaerScene.sett(sistVaer); snoNaa(); if (window.vaktLevende) window.vaktLevende(); document.dispatchEvent(new Event('vakt-spol'));
  }
  function feil() { stopp(); avslutt(); if (window.vaktToast) window.vaktToast('Fikk ikke hentet det siste døgnet. Prøv igjen.'); }
  skyv.max = MIN; skyv.value = MIN;
  skyv.addEventListener('input', function () { stopp(); klargjor().then(vis).catch(feil); });
  $('spol-naa').addEventListener('click', avslutt);
  $('spol-spill').addEventListener('click', function () {
    if (spiller) { stopp(); return; }
    klargjor().then(function () {
      if (+skyv.value >= MIN) skyv.value = 0;
      $('spol-spill').textContent = 'Stopp';
      spiller = setInterval(function () { if (document.hidden) return; skyv.value = Math.min(MIN, +skyv.value + 4); vis(); }, 110); vis();
    }).catch(feil);
  });
  // Merkene på linja: bruddene det siste døgnet. Et trykk viser hva som skjedde (0.9.1).
  var valgt = 0, alle = [];
  function merker() {
    var b = $('spol-merker'); if (!serie) { b.textContent = ''; return; }
    var til = Date.now() / 1000, fokus = b.contains(document.activeElement) ? document.activeElement.getAttribute('data-s') : null; b.textContent = '';
    alle = (serie.alle_brudd || []).filter(function (x) { return x.s >= til - 86400; });
    alle.forEach(function (x) {
      var m = el('button'), i = el('i'); m.type = 'button'; m.setAttribute('data-s', x.s); m.setAttribute('aria-pressed', String(x.s === valgt));
      m.title = 'Brudd kl. ' + kl(x.s) + ', ' + varighet(x.d) + (AARSAK[x.k] ? ', trolig ' + AARSAK[x.k] : '') + '. Trykk for å se hva som skjedde.'; m.setAttribute('aria-label', m.title);
      m.style.left = 100 * (1 - (til - x.s) / 86400) + '%'; m.style.width = Math.max(0.35, 100 * x.d / 86400) + '%';
      m.addEventListener('click', function () { visEtt(x.s); }); m.appendChild(i); b.appendChild(m);
      if (fokus === String(x.s)) m.focus({ preventScroll: true });
    });
  }
  function visEtt(s0) {
    var nr = -1; alle.forEach(function (x, i) { if (x.s === s0) nr = i; }); if (nr < 0) return;
    valgt = s0; $('spol-brudd').hidden = false; window.vaktVisEttBrudd($('spol-detalj'), alle[nr]);
    $('spol-nr').textContent = 'Brudd ' + (nr + 1) + ' av ' + alle.length + ' det siste døgnet';
    $('spol-forrige').disabled = nr === 0; $('spol-neste').disabled = nr === alle.length - 1;
    $('spol-detalj').querySelector('.lukk').addEventListener('click', function () { var m = $('spol-merker').querySelector('[data-s="' + valgt + '"]'); valgt = 0; $('spol-brudd').hidden = true; merk(); if (m) m.focus({ preventScroll: true }); });
    merk();
  }
  function merk() { Array.prototype.forEach.call($('spol-merker').children, function (m) { m.setAttribute('aria-pressed', String(m.getAttribute('data-s') === String(valgt))); }); }
  function bla(d) { var nr = -1; alle.forEach(function (x, i) { if (x.s === valgt) nr = i; }); if (alle[nr + d]) visEtt(alle[nr + d].s); }
  $('spol-forrige').addEventListener('click', function () { bla(-1); });
  $('spol-neste').addEventListener('click', function () { bla(1); });

  // ---------- Bruddvisning: minuttene før, under og etter ----------
  function svg(n, a, tx) { var e = document.createElementNS(SVG, n); Object.keys(a || {}).forEach(function (x) { e.setAttribute(x, a[x]); }); if (tx != null) e.textContent = tx; return e; }
  window.vaktBruddlinje = function (boks, b) {
    var plass = el('div', 'bruddlinje'); plass.appendChild(el('p', 'liten', 'Henter minuttene rundt bruddet …'));
    boks.insertBefore(plass, boks.querySelector('form') || boks.querySelector('.lukk'));
    var pad = Math.max(900, Math.min(3600, b.d)), fra = b.s - pad, til = Math.min(Date.now() / 1000, b.s + b.d + pad);
    if (til - fra > 25 * 3600) { plass.firstChild.textContent = 'Bruddet var så langt at det ikke får plass på tidslinja.'; return; }
    hent(fra, til).then(function (d) { tegnBrudd(plass, b, d, Math.floor(fra), Math.ceil(til)); }).catch(function () { plass.textContent = ''; plass.appendChild(el('p', 'liten', 'Minuttene rundt dette bruddet er ikke lagret lenger.')); });
  };
  function tegnBrudd(plass, b, d, fra, til) {
    plass.textContent = '';
    if (!d.punkter.length) { plass.appendChild(el('p', 'liten', 'Programmet målte ikke rundt dette bruddet, eller minuttene er slettet.')); return; }
    var W = Math.max(280, plass.clientWidth || 600), V = 78, X = function (t) { return V + (t - fra) / (til - fra) * (W - V - 8); }, H = 214;
    var g = svg('svg', { viewBox: '0 0 ' + W + ' ' + H, width: W, height: H, role: 'img', 'aria-label': 'Tidslinje fra ' + kl(fra) + ' til ' + kl(til) + '. Bruddet varte fra ' + kl(b.s) + ' til ' + kl(b.s + b.d) + '.' });
    var mx = Math.max.apply(null, d.punkter.map(function (p) { return Math.max(p.a || 0, p.pp || 0); }).concat([40])) * 1.1;
    d.brudd.forEach(function (x) { var a = X(Math.max(fra, x.s)), z = X(Math.min(til, x.s + x.d)); g.appendChild(svg('rect', { x: a, y: 8, width: Math.max(2, z - a), height: 170, 'class': x.s === b.s ? 'bl-dette' : 'bl-annet' })); });
    function rad(navn, y) { g.appendChild(svg('text', { x: 0, y: y, 'class': 'bl-navn' }, navn)); }
    function linje(felt, topp, hoyde, klasse, ok) {
      var bit = '', forrige = 0; d.punkter.forEach(function (p) { if (!ok(p) || !(p[felt] > 0)) { forrige = 0; return; } bit += (p.t - forrige > 90 ? 'M' : 'L') + X(p.t + 30).toFixed(1) + ' ' + (topp + hoyde - p[felt] / mx * hoyde).toFixed(1); forrige = p.t; });
      if (bit) g.appendChild(svg('path', { d: bit, 'class': klasse }));
    }
    rad('Ping', 40); linje('a', 12, 56, 'bl-ping', function () { return true; });
    rad('Antennen', 96); linje('pp', 74, 40, 'bl-ant', function (p) { return p.dn; });
    rad('Pakketap', 142); d.punkter.forEach(function (p) { if (!(p.l > 0)) return; var h = Math.max(1.5, p.l / 100 * 30); g.appendChild(svg('rect', { x: X(p.t), y: 150 - h, width: Math.max(1.5, X(p.t + 60) - X(p.t) - 1), height: h, 'class': 'bl-tap' })); });
    rad('Hendelser', 170);
    d.antenne.forEach(function (x) { var c = svg('circle', { cx: X(x.s), cy: 166, r: 4, 'class': x.sw ? 'bl-bytte' : 'bl-ant-brudd' }); c.appendChild(svg('title', {}, 'Antennen: utfall på ' + k(x.d) + ' sek kl. ' + kl(x.s) + (x.sw ? ', byttet satellitt' : ''))); g.appendChild(c); });
    (d.hendelser || []).forEach(function (x) { var c = svg('path', { d: 'M' + X(x.t) + ' 158l5 8l-5 8l-5 -8z', 'class': 'bl-hend' }); c.appendChild(svg('title', {}, kl(x.t) + ' ' + x.tittel)); g.appendChild(c); });
    var steg = [60, 120, 300, 600, 900, 1800, 3600, 7200, 14400].filter(function (q) { return (til - fra) / q <= (W - V) / 62; })[0] || 21600;
    for (var t = Math.ceil(fra / steg) * steg; t < til; t += steg) { g.appendChild(svg('line', { x1: X(t), x2: X(t), y1: 8, y2: 180, 'class': 'bl-rute' })); g.appendChild(svg('text', { x: X(t), y: 196, 'class': 'bl-kl', 'text-anchor': 'middle' }, kl(t))); }
    plass.appendChild(g);
    var fo = d.punkter.filter(function (p) { return p.t + 60 <= b.s; }), un = d.punkter.filter(function (p) { return p.t + 60 > b.s && p.t < b.s + b.d; }), et = d.punkter.filter(function (p) { return p.t >= b.s + b.d; });
    var tb = el('div', 'bl-tre');
    [['Før', fo, b.s - 60], ['Under', un, b.s], ['Etter', et, b.s + b.d]].forEach(function (r) {
      var c = el('div'), tap = r[1].length ? r[1].reduce(function (a, p) { return a + (p.l || 0); }, 0) / r[1].length : -1, m = median(r[1].map(function (p) { return p.a; })), a = median(r[1].map(function (p) { return p.dn ? p.pp : 0; }));
      c.appendChild(el('b', '', r[0])); c.appendChild(el('span', '', !r[1].length ? 'Ikke målt' : (m ? 'Ping ' + Math.round(m) + ' ms' : 'Ingen svar') + ', ' + k(tap) + ' % tap'));
      if (a) c.appendChild(el('span', '', 'Antennen: ' + Math.round(a) + ' ms til Starlink-punktet'));
      var v = vaerOrd(vaerVed(d.vaer, r[2])); if (v) c.appendChild(el('span', '', v)); tb.appendChild(c);
    });
    plass.appendChild(tb);
    // Det antennen selv skrev i loggen sin mens nettet var borte. Klokka kan avvike litt, så et minutt på hver side er med.
    var egne = d.antenne.filter(function (x) { return x.s < b.s + b.d + 60 && x.s + x.d > b.s - 60; }), navn = window.vaktKodeNavn || {};
    if (egne.length) {
      plass.appendChild(el('p', '', 'Dette sier antennens egen logg:')); var ul = el('ul', 'bl-logg');
      egne.slice(0, 8).forEach(function (x) { ul.appendChild(el('li', '', 'Kl. ' + kl(x.s) + ': ' + (navn[x.kd] || 'utfall uten oppgitt årsak') + ', ' + k(x.d) + ' sek' + (x.sw ? ', mens den byttet satellitt' : ''))); });
      if (egne.length > 8) ul.appendChild(el('li', '', 'og ' + (egne.length - 8) + ' til')); plass.appendChild(ul);
    } else if (s && s.lokal && s.lokal.dish) plass.appendChild(el('p', 'liten', 'Antennens egen logg viser ingen utfall akkurat da.'));
    var bytter = d.antenne.filter(function (x) { return x.sw; }).length;
    if (d.antenne.length) plass.appendChild(el('p', 'liten', 'Antennen førte ' + d.antenne.length + (d.antenne.length === 1 ? ' utfall' : ' utfall') + ' i tidsrommet (prikkene).' + (bytter ? ' ' + bytter + ' av dem kom mens den byttet satellitt (gul prikk).' : '')));
    var land = null; d.land.forEach(function (x) { if (!land || Math.abs(x.t - b.s) < Math.abs(land.t - b.s)) land = x; });
    if (land && Math.abs(land.t - b.s) < 3600) {
      var med = land.f.filter(function (f) { return f.brudd > 0; });
      plass.appendChild(el('p', 'liten', med.length ? 'Andre fylker med brudd i samme time: ' + med.map(function (f) { return f.navn + ' (' + f.brudd + ' av ' + f.av + ')'; }).join(', ') + '.' : land.f.length === 1 ? 'Det ene fylket vi har nok målinger fra, hadde ikke brudd i samme time.' : 'Ingen av de ' + land.f.length + ' fylkene vi har nok målinger fra, hadde brudd i samme time.'));
    }
    (d.hendelser || []).slice(0, 6).forEach(function (x) { plass.appendChild(el('p', 'liten', kl(x.t) + '  ' + x.tittel)); });
  }

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; var p = s.mitt && s.mitt.adresse ? [s.mitt.adresse.lat, s.mitt.adresse.lon] : s.sted && s.sted.length === 2 ? s.sted : s.punkt ? [s.punkt.lat, s.punkt.lon] : null;
    window.himmelScene.sted(p); snoNaa();
  });
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; merker(); snoNaa(); });
})();
