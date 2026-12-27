// Starlink-vakt: snøregnskap, kabelhelse, stormlogg og programvarevakt.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tall(n, d) { return Number(n || 0).toLocaleString('nb-NO', { maximumFractionDigits: d == null ? 1 : d }); }
  function dato(t, kl) { return new Date(t * 1000).toLocaleString('nb-NO', kl ? { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' } : { day: 'numeric', month: 'short', year: 'numeric' }); }
  function varighet(s) { return s >= 5400 ? tall(s / 3600) + ' timer' : s >= 60 ? Math.round(s / 60) + ' min' : s + ' sek'; }
  function brudd(l) { return l.brudd ? l.brudd + ' brudd, ' + varighet(l.ute) + ' uten nett' : 'ingen brudd'; }
  function rad(ul, tittel, verdi, under, klasse) {
    var li = el('li', klasse); li.appendChild(el('b', '', tittel)); li.appendChild(el('span', '', verdi)); if (under) li.appendChild(el('small', '', under)); ul.appendChild(li);
  }

  function visSno(r) {
    $('snoregnkort').hidden = !(r && r.timer > 0); if ($('snoregnkort').hidden) return;
    var fra = new Date(r.fra + 'T12:00:00').toLocaleDateString('nb-NO', { day: 'numeric', month: 'long' });
    $('snoregn-dom').textContent = 'Siden ' + fra + ' har antennen varmet i ' + tall(r.timer) + ' timer, fordelt på ' + r.dager + (r.dager === 1 ? ' dag' : ' dager') + '. Det har kostet omtrent ' + tall(r.kwh) + ' kWh ekstra, rundt ' + tall(r.kr_norge, r.kr_norge < 10 ? 1 : 0) + ' kr med Norgespris' + (r.kr_spot > 0 ? ' eller ' + tall(r.kr_spot, r.kr_spot < 10 ? 1 : 0) + ' kr med spotpris' : '') + '.';
    var ul = $('snoregn-rader'); ul.textContent = '';
    (r.mnd || []).forEach(function (m) { rad(ul, new Date(m.m + '-15T12:00:00').toLocaleDateString('nb-NO', { month: 'long', year: 'numeric' }), tall(m.timer) + ' t · ' + tall(m.kwh) + ' kWh · ' + tall(m.kr, m.kr < 10 ? 1 : 0) + ' kr'); });
    $('snoregn-hjelp').textContent = r.hjelp || '';
    var v = r.varmt, k = r.kaldt;
    $('snoregn-tall').textContent = v && k && v.min >= 60 && k.min >= 60 ? 'Snøvær med varme: ' + tall(v.tap) + ' % tap, ' + brudd(v) + '. Snøvær uten varme: ' + tall(k.tap) + ' % tap, ' + brudd(k) + '. Siste 30 dager.' : '';
  }

  function visKabel(k) {
    var d = k.dager || []; $('kabelkort').hidden = !d.length; if (!d.length) return;
    $('kabel-dom').textContent = k.dom || 'Ingen måling den siste uka.';
    $('kabel-dom').className = k.nivaa === 'bad' ? 'daarlig' : k.nivaa || '';
    // Har farten stått stille hele tiden, sier setningen alt. Grafen kommer først når noe har skjedd.
    $('kabel-graf').hidden = $('kabel-liten').hidden = d.slice(-30).every(function (x) { return !x.skift && x.min === d[d.length - 1].maks && x.maks === x.min; });
    var maks = Math.max.apply(null, d.map(function (x) { return x.maks; })), g = $('kabel-graf'); g.textContent = '';
    d.slice(-30).forEach(function (x, n) {
      var b = el('div'), i = el('i', 'meg'); b.title = x.d + ': ' + (x.min === x.maks ? x.maks : x.min + '–' + x.maks) + ' Mbit/s' + (x.skift ? ', skiftet ' + x.skift + (x.skift === 1 ? ' gang' : ' ganger') : '');
      i.style.height = Math.max(3, Math.round(100 * x.min / maks)) + '%'; b.appendChild(i);
      b.appendChild(el('small', '', n % 5 === 0 ? x.d.slice(8) + '.' : '')); g.appendChild(b);
    });
    g.setAttribute('aria-label', 'Laveste fart på kabelen, dag for dag. ' + (k.dom || ''));
  }

  var ORD = { bedre: 'Bedre', verre: 'Dårligere', likt: 'Omtrent likt' };
  function visSw(sw) {
    $('swkort').hidden = !sw.length; if (!sw.length) return;
    var ul = $('sw-rader'); ul.textContent = '';
    sw.slice().reverse().slice(0, 8).forEach(function (p, n) {
      var under = !p.fra ? 'Den sto i antennen da programmet begynte å følge med.' : p.dom || 'Regnes ut.';
      if (p.nivaa) under += ' Ping ' + tall(p['for'].ping, 0) + ' → ' + tall(p.etter.ping, 0) + ' ms, tap ' + tall(p['for'].tap) + ' → ' + tall(p.etter.tap) + ' %. Før: ' + brudd(p['for']) + '. Etter: ' + brudd(p.etter) + '.';
      if (p.fra && !p.ferdig && p.nivaa) under += ' Foreløpig: uka etter er ikke over.';
      rad(ul, p.sw, (p.fra ? dato(p.fra) : '') + (p.nivaa ? (p.fra ? ' · ' : '') + ORD[p.nivaa] : n === 0 && !p.fra ? 'Nå' : ''), under);
    });
  }

  // Uværene samlet etter slag (0.9.12). Bare de med nok målt tid både under og døgnet før er med.
  var SLAG = [['Snø', /sno|snow/i], ['Vind', /vind|wind|gale|polarLow/i], ['Kraftig regn', /regn/]];
  function visTaaler(ss) {
    var ul = $('taaler-rader'), n = 0; ul.textContent = '';
    SLAG.forEach(function (g) {
      var l = ss.filter(function (x) { return g[1].test(x.hendelse) && x.slutt * 1000 < Date.now() && x.tall && x['for'] && x.tall.min >= 30 && x['for'].min >= 360; }); if (!l.length) return; n++;
      function snitt(f) { return l.reduce(function (a, x) { return a + f(x); }, 0) / l.length; }
      var tu = snitt(function (x) { return x.tall.tap; }), tf = snitt(function (x) { return x['for'].tap; }), pu = snitt(function (x) { return x.tall.ping; }), pf = snitt(function (x) { return x['for'].ping; });
      var mye = tu > tf + 1 || pu > pf * 1.4 + 5, litt = tu > tf + 0.3 || pu > pf * 1.15 + 2;
      rad(ul, g[0], mye ? 'Merkes godt' : litt ? 'Merkes litt' : 'Merkes ikke', (l.length === 1 ? 'Én gang' : l.length + ' ganger') + '. Ping ' + tall(pu, 0) + ' ms mot ' + tall(pf, 0) + ' ms døgnet før. Tap ' + tall(tu) + ' % mot ' + tall(tf) + ' %.', mye ? 'uvaer' : '');
    });
    $('taalerkort').hidden = !n;
  }

  function visStorm(ss, av) {
    visTaaler(ss);
    var ul = $('storm-rader'); ul.textContent = '';
    $('storm-tom').textContent = ss.length ? '' : av ? 'Værvarsler er slått av under Innstillinger. Da henter ikke programmet farevarsler, og stormloggen står stille.' : 'Ikke noe kraftig vær der du bor siden loggen startet. Det neste uværet kommer hit.';
    ss.slice().reverse().slice(0, 20).forEach(function (x) {
      var l = x.tall, f = x['for'], pagaar = x.slutt * 1000 > Date.now();
      var u = dato(x.start, true) + ' – ' + dato(x.slutt, true) + '.';
      if (l && l.min) u += ' Tap ' + tall(l.tap) + ' %' + (f && f.min >= 360 ? ' (døgnet før: ' + tall(f.tap) + ' %)' : '') + ', ping ' + tall(l.ping, 0) + ' ms.';
      if (x.vind > 0) u += ' Vind opp til ' + tall(x.vind, 0) + ' m/s i middel.';
      if (x.nedbor > 0) u += ' Nedbør ' + tall(x.nedbor) + ' mm.';
      rad(ul, x.navn + (x.niva > 1 ? ' (' + ['', 'gult', 'oransje', 'rødt'][x.niva - 1] + ' nivå)' : ''), (pagaar ? 'Pågår · ' : '') + (l && l.min ? brudd(l) : 'ikke målt'), u, l && l.brudd ? 'uvaer' : '');
    });
  }

  var sist = 0;
  function hentInnsikt() {
    sist = Date.now();
    fetch('/api/innsikt', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (d) {
      visSno(d.sno); visKabel(d.kabel || {}); visSw(d.sw || []); visStorm(d.storm || [], d.storm_av);
      document.dispatchEvent(new CustomEvent('vakt-innsikt', { detail: d }));
    }).catch(function () {});
  }
  document.addEventListener('vakt-status', function (e) {
    var s = e.detail.s; $('stormkort').hidden = !s.godtatt;
    if (s.godtatt && Date.now() - sist > 5 * 60000) hentInnsikt();
  });
})();
