// «Norge Rundt» (ny i 0.9.1): Norge akkurat nå øverst, og resten i seks temaer. Bare samletall fra alle som deler målinger,
// og alltid med hvor mange de bygger på. Alt settes med textContent.
(function () {
  'use strict';
  var rot = document.getElementById('norge-inn'); if (!rot) return;
  var NS = 'http://www.w3.org/2000/svg', data = null, tema = 'na', hentet = 0;
  function el(tag, tekst, kl) { var e = document.createElement(tag); if (tekst != null) e.textContent = tekst; if (kl) e.className = kl; return e; }
  function sv(tag, attr) { var e = document.createElementNS(NS, tag); for (var k in attr) e.setAttribute(k, attr[k]); return e; }
  function tall(v, d) { return v == null ? '–' : Number(v).toLocaleString('nb-NO', { minimumFractionDigits: d || 0, maximumFractionDigits: d || 0 }); }
  function flere(n, en, fl) { return tall(n) + ' ' + (n === 1 ? en : fl); }
  function linjer(n) { return flere(n, 'linje', 'linjer'); }
  function smaa(s) { return s.charAt(0).toLowerCase() + s.slice(1); }
  function oppe(v) { return v == null ? null : window.vaktOppe(v); } // oppetid rundes ned
  function sum(rader, felt) { return rader.reduce(function (s, r) { return s + (r[felt] || 0); }, 0); }
  // Et kort: spørsmålet lite, svaret stort, bildet under, og hva det bygger på nederst.
  function kort(inn, tittel, svar, bred) {
    var k = el('section', null, 'nr-kort' + (bred ? ' nr-bred' : ''));
    k.appendChild(el('h3', tittel)); if (svar) k.appendChild(el('p', svar, 'nr-svar'));
    inn.appendChild(k); return k;
  }
  function fot(k, tekst) { k.appendChild(el('p', tekst, 'nr-fot')); }
  function soyler(k, rader) { // {navn, under, v, tekst, usikker, kl}
    var maks = Math.max.apply(null, rader.map(function (r) { return r.v || 0; }).concat([0.0001])), liste = el('div', null, 'nr-soyler');
    rader.forEach(function (r) {
      var rad = el('div', null, 'nr-rad' + (r.usikker ? ' nr-tynn' : '')), n = el('div', null, 'nr-navn'), spor = el('div', null, 'nr-spor'), fyll = el('i', null, r.kl);
      n.appendChild(el('b', r.navn)); if (r.under || r.usikker) n.appendChild(el('small', (r.under || '') + (r.usikker ? (r.under ? ' · ' : '') + 'få målinger ennå' : '')));
      fyll.style.width = Math.max(1.5, 100 * (r.v || 0) / maks) + '%'; spor.appendChild(fyll);
      rad.appendChild(n); rad.appendChild(el('span', r.tekst, 'nr-tall')); rad.appendChild(spor); liste.appendChild(rad);
    });
    k.appendChild(liste);
  }
  // Min linje mot snittet i Norge. Punktene er {v: Norge, m: min linje, navn, kort}. Begge tegnes på samme måte, så de kan leses mot hverandre.
  function ytter(l, felt) {
    l = l.filter(function (p) { return p[felt] != null; }); if (l.length < 2) return null;
    var t = l.map(function (p) { return p[felt]; }), lav = Math.min.apply(null, t), hoy = Math.max.apply(null, t), av = function (x) { return l.filter(function (p) { return p[felt] === x; }); };
    return { lav: av(lav), hoy: av(hoy), n: l.length };
  }
  function navnene(l) { return l.length > 3 ? 'flere like' : l.map(function (p, i) { return (i ? i === l.length - 1 ? ' og ' : ', ' : '') + (i ? p.navn.replace('kl. ', '') : p.navn); }).join(''); }
  function forskjell(l) { var f = l.filter(function (p) { return p.v != null && p.m != null; }); return f.length >= l.length / 2 ? f.reduce(function (n, p) { return n + p.m - p.v; }, 0) / f.length : null; }
  function graf(k, punkter, tegnInn, hva) {
    var W = Math.min(1300, Math.max(300, k.clientWidth - 44)), H = 230, v = punkter.reduce(function (l, p) { return l.concat(p.v != null ? [p.v] : [], p.m != null ? [p.m] : []); }, []);
    if (v.length < 2) return false;
    var harMin = punkter.some(function (p) { return p.m != null; }), s = sv('svg', { viewBox: '0 0 ' + W + ' ' + H, class: 'nr-svg', role: 'img', 'aria-label': hva + '. ' + punkter.map(les).join('. ') });
    tegnInn(s, W, H, v);
    var u = el('ul', null, 'nr-forkl nr-rad2'); [['nr-imin', harMin ? 'Min linje' : 'Min linje (kommer når programmet har målt litt)']].concat([['nr-inorge', 'Snitt Starlink i Norge']]).forEach(function (y) { var li = el('li'); li.appendChild(el('i', null, y[0])); li.appendChild(el('span', y[1])); u.appendChild(li); });
    var svar = el('li', '', 'nr-les'); u.appendChild(svar); k.appendChild(u); k.appendChild(s);
    var strek = s.querySelector('.nr-pek'), b = Number(s.getAttribute('data-b')), x0 = Number(s.getAttribute('data-x'));
    s.addEventListener('pointermove', function (e) {
      var r = s.getBoundingClientRect(), i = Math.max(0, Math.min(punkter.length - 1, Math.floor(((e.clientX - r.left) * W / r.width - x0) / b)));
      svar.textContent = les(punkter[i]); if (strek) { strek.setAttribute('x', x0 + i * b); strek.style.opacity = 1; }
    });
    s.addEventListener('pointerleave', function () { svar.textContent = ''; if (strek) strek.style.opacity = 0; });
    return true;
  }
  function les(p) { return p.navn.charAt(0).toUpperCase() + p.navn.slice(1) + ': ' + (p.m != null ? 'du ' + tall(p.m) + ' ms' : '') + (p.m != null && p.v != null ? ', ' : '') + (p.v != null ? 'Norge ' + tall(p.v) + ' ms' : '') + (p.m == null && p.v == null ? 'ikke målt' : ''); }
  function tekst(s, x, y, t, kl) { var e = sv('text', { x: x, y: y, class: kl }); e.textContent = t; s.appendChild(e); }
  function peker(s, b, x0, hoyde) { s.setAttribute('data-b', b); s.setAttribute('data-x', x0); s.appendChild(sv('rect', { x: x0, y: 0, width: b, height: hoyde, rx: 6, class: 'nr-pek' })); }
  // Døgnet som to linjer. Feltet mellom dem er grønt der du er raskest og gult der snittet er raskest.
  function toLinjer(k, punkter) {
    return graf(k, punkter, function (s, W, H, v) {
      var steg = 5, lav = Math.floor((Math.min.apply(null, v) - 1) / steg) * steg, hoy = Math.ceil((Math.max.apply(null, v) + 1) / steg) * steg;
      while ((hoy - lav) / steg > 5) { steg *= 2; lav = Math.floor(lav / steg) * steg; hoy = Math.ceil(hoy / steg) * steg; }
      lav = Math.max(0, lav);
      var x0 = 34, b = (W - x0) / punkter.length, bunn = H - 28, X = function (i) { return x0 + (i + 0.5) * b; }, Y = function (t) { return bunn - (bunn - 22) * (t - lav) / (hoy - lav); };
      peker(s, b, x0, bunn);
      for (var t = lav; t <= hoy; t += steg) { s.appendChild(sv('line', { x1: x0, x2: W, y1: Y(t), y2: Y(t), class: 'nr-nett' })); tekst(s, x0 - 8, Y(t) + 4, tall(t), 'nr-akse nr-hoyre'); }
      punkter.forEach(function (p, i) {
        if (p.kort && (W > 480 || i % 6 === 0)) tekst(s, X(i), H - 8, p.kort, 'nr-akse');
        var q = punkter[i + 1]; if (!q || p.v == null || p.m == null || q.v == null || q.m == null) return;
        var a = p.m - p.v, c = q.m - q.v, felt = function (pkt, d) { s.appendChild(sv('polygon', { points: pkt.map(function (z) { return z[0].toFixed(1) + ',' + z[1].toFixed(1); }).join(' '), class: d < 0 ? 'nr-foran' : 'nr-bak' })); };
        if (a * c < 0) {
          var f = a / (a - c), kx = X(i) + f * b, ky = Y(p.m + f * (q.m - p.m));
          felt([[X(i), Y(p.m)], [kx, ky], [X(i), Y(p.v)]], a); felt([[X(i + 1), Y(q.m)], [kx, ky], [X(i + 1), Y(q.v)]], c);
        } else felt([[X(i), Y(p.m)], [X(i + 1), Y(q.m)], [X(i + 1), Y(q.v)], [X(i), Y(p.v)]], a + c);
      });
      [['v', 'nr-lnorge'], ['m', 'nr-lmin']].forEach(function (l) {
        var d = '', med = false; punkter.forEach(function (p, i) { var o = p[l[0]]; if (o != null) d += (med ? 'L' : 'M') + X(i).toFixed(1) + ' ' + Y(o).toFixed(1); med = o != null; });
        if (d) s.appendChild(sv('path', { d: d, class: l[1] }));
        // Et klokkeslett uten nabo gir ingen strek. Da vises det som en prikk.
        punkter.forEach(function (p, i) { var o = p[l[0]], f = punkter[i - 1], n = punkter[i + 1]; if (o != null && !(f && f[l[0]] != null) && !(n && n[l[0]] != null)) s.appendChild(sv('circle', { cx: X(i), cy: Y(o), r: 4.5, class: l[0] === 'm' ? 'nr-pmin' : 'nr-pnorge' })); });
      });
      var y = ytter(punkter, 'm'), felt = y ? 'm' : 'v'; y = y || ytter(punkter, 'v');
      if (y) [[y.lav[0], 20], [y.hoy[0], -11]].forEach(function (z) {
        var i = punkter.indexOf(z[0]), h = Y(z[0][felt]); s.appendChild(sv('circle', { cx: X(i), cy: h, r: 4.5, class: felt === 'm' ? 'nr-pmin' : 'nr-pnorge' })); tekst(s, X(i), Math.min(bunn - 3, h + z[1]), tall(z[0][felt]), 'nr-verdi');
      });
    }, 'Ping gjennom døgnet');
  }
  // Ukedagene som to søyler side om side. De starter på null, og tallet står på hver.
  function toSoyler(k, punkter) {
    return graf(k, punkter, function (s, W, H, v) {
      var maks = Math.max.apply(null, v), b = W / punkter.length, bunn = H - 28, harMin = punkter.some(function (p) { return p.m != null; }), br = Math.min(30, b * (harMin ? 0.36 : 0.56));
      peker(s, b, 0, bunn);
      punkter.forEach(function (p, i) {
        var midt = (i + 0.5) * b; tekst(s, midt, H - 8, p.kort, 'nr-akse');
        (harMin ? [[p.m, 'nr-smin', -br - 1.5], [p.v, 'nr-snorge', 1.5]] : [[p.v, 'nr-snorge', -br / 2]]).forEach(function (z) {
          if (z[0] == null) return;
          var h = Math.max(4, (bunn - 24) * z[0] / maks); s.appendChild(sv('rect', { x: midt + z[2], y: bunn - h, width: br, height: h, rx: 4, class: z[1] }));
          tekst(s, midt + z[2] + br / 2, bunn - h - 6, tall(z[0]), z[1] === 'nr-smin' ? 'nr-verdi' : 'nr-akse');
        });
      });
    }, 'Ping per ukedag');
  }
  // Dine egne tall per time og ukedag, siste 30 dager. De leses fra programmet på maskinen din og sendes ikke noe sted.
  var egen = null, egenHentet = 0;
  function hentEgen() {
    if (Date.now() - egenHentet < 10 * 60000) return;
    egenHentet = Date.now();
    fetch('/api/historikk?p=30d&n=0').then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (h) {
      egen = h; if (tema !== 'tid' || !data) return;
      var fokus = document.activeElement && document.activeElement.closest('#norge-inn .nr-valg'); tegn();
      if (fokus) rot.querySelector('.nr-valg [aria-pressed="true"]').focus({ preventScroll: true });
    }).catch(function () { egenHentet = 0; });
  }
  function egenPing(liste, t, krav) { var p = egen && (egen[liste] || []).filter(function (x) { return x.t === t; })[0]; return p && p.min >= krav && p.ping > 0 ? p.ping : null; }
  // Delt linje: andelene ved siden av hverandre, med navn og tall under.
  function delt(k, deler) {
    var tot = sum(deler, 'v') || 1, l = el('div', null, 'nr-delt'), u = el('ul', null, 'nr-forkl');
    deler.forEach(function (d) {
      if (d.v > 0) { var i = el('i', null, d.kl); i.style.flexGrow = String(d.v / tot); i.title = d.navn + ': ' + d.tekst; l.appendChild(i); }
      var li = el('li'); li.appendChild(el('i', null, d.kl)); li.appendChild(el('span', d.navn)); li.appendChild(el('b', d.tekst)); u.appendChild(li);
    });
    k.appendChild(l); k.appendChild(u);
  }
  var VIND = { v0: 'Stille', v3: 'Lett vind', v6: 'Frisk vind', v10: 'Sterk vind', v15: 'Storm' }, VINDMS = { v0: 'under 3 m/s', v3: '3–6 m/s', v6: '6–10 m/s', v10: '10–15 m/s', v15: 'over 15 m/s' };
  var VAER = { tort: 'Opphold', vind: 'Sterk vind', regn: 'Regn', sno: 'Snø' }, DEL = { nord: 'Nord-Norge', midt: 'Midt-Norge', sor: 'Sør-Norge' };
  // Serveren avgjør om det er belegg for å si at været gir flere brudd (0.9.9). Her vises bare svaret.
  function belegg(d, l) { var s = d.sikker && d.sikker[l], v = s && d[l].filter(function (r) { return r.kode === s; })[0]; return v ? { rolig: d[l][0], verst: v } : null; }
  function andelB(r) { return 100 * (r.bt || 0) / Math.max(1, r.timer); }
  function delB(r) { var a = andelB(r); return r.bt && a < 1 ? 'under 1 %' : tall(a) + ' %'; }
  // Farten i flisene øverst: samme abonnement som ditt, ellers det flest har. Aldri et snitt på tvers av abonnementer.
  function fartFor(d) {
    var p = window.vaktStatus && window.vaktStatus.plan, l = (d.opp || []).filter(function (x) { return x.ned > 0; });
    return l.filter(function (x) { return p && x.plan === p; })[0] || l.slice().sort(function (x, y) { return y.n - x.n; })[0] || null;
  }
  function radar() { var s = window.vaktStatus && window.vaktStatus.sammen; return s && s.radar && s.radar.norge ? s.radar : null; }

  function helt(s, d) {
    var h = el('section', null, 'nr-helt'), r = radar(), t = d.tall || {}, naa = el('div', null, 'nr-naa');
    var ute = r ? r.norge.brudd : 0, stat = el('p', null, 'nr-puls' + (r && ute > 0 ? (ute / r.norge.av >= 0.3 ? ' bad' : ' warn') : ''));
    stat.appendChild(el('i')); stat.appendChild(document.createTextNode(r ? 'Siste time' : 'Siste ' + d.dager + ' dager')); naa.appendChild(stat);
    naa.appendChild(el('p', !r ? 'Starlink i Norge' : ute === 0 ? 'Starlink virker over hele landet' : ute / r.norge.av >= 0.3 ? 'Mange har brudd nå' : flere(ute, 'linje har hatt brudd', 'linjer har hatt brudd'), 'nr-stor'));
    naa.appendChild(el('p', r ? flere(r.norge.av, 'linje målte', 'linjer målte') + ' den siste timen. ' + (ute === 0 ? 'Ingen av dem hadde brudd på 15 sekunder eller mer.' : tall(r.norge.av - ute) + ' av dem var uten brudd.') : linjer(d.enheter) + ' deler målingene sine.', 'nr-under'));
    h.appendChild(naa);
    var g = el('div', null, 'nr-fire'), m = s.min || {}, ab = fartFor(d), av = ab ? ', ' + ab.navn : '';
    [['Ping', t.ping, 'ms', 0, m.ping], ['Ned' + av, ab ? ab.ned : t.ned, 'Mbit/s', 0, ab && ab.plan !== (window.vaktStatus || {}).plan ? null : m.ned], ['Opp' + av, ab ? ab.opp : t.opp, 'Mbit/s', 0], ['Oppetid', oppe(t.oppetid), '%', 2, m.oppetid]].forEach(function (x) {
      var f = el('div', null, 'nr-flis'), v = el('b', tall(x[1], x[3])); v.appendChild(el('small', ' ' + x[2]));
      f.appendChild(el('span', x[0])); f.appendChild(v); f.appendChild(el('span', x[4] ? 'Du: ' + tall(x[0] === 'Oppetid' ? oppe(x[4].min) : x[4].min, x[3]) + ' ' + x[2] : /^(Ned|Opp)/.test(x[0]) && ab ? 'Fra ' + linjer(ab.n) : 'Vanlig i Norge', 'nr-du')); g.appendChild(f);
    });
    h.appendChild(g); return h;
  }
  function plass(k, navn, p, enhet, des) {
    var rad = el('div', null, 'nr-plass'), topp = el('div', null, 'nr-ptopp'), spor = el('div', null, 'nr-skala'), prikk = el('i');
    topp.appendChild(el('b', navn)); topp.appendChild(el('span', window.vaktBedreEnn(p.bedre), 'nr-tall'));
    prikk.style.left = Math.min(97, Math.max(3, p.bedre)) + '%'; spor.appendChild(prikk);
    rad.appendChild(topp); rad.appendChild(spor);
    rad.appendChild(el('small', 'Du ' + tall(p.min, des) + ' ' + enhet + ' · vanlig ' + tall(p.midt, des) + ' ' + enhet + ' blant ' + linjer(p.antall)));
    k.appendChild(rad);
  }

  var FARGE = { n: 'f1', h: 'f2', a: 'f3', l: 'f4', u: 'f5', x: 'f6' };
  var TEMA = {
    na: ['Oversikt', function (g, d, s) {
      var k, m = s.min || {};
      if (m.ping || m.oppetid || m.ned) {
        k = kort(g, 'Du mot Norge');
        if (m.ping) plass(k, 'Ping', m.ping, 'ms', 0);
        if (m.ned) plass(k, 'Nedlasting, samme abonnement', m.ned, 'Mbit/s', 0);
        if (m.oppetid) plass(k, 'Oppetid', { bedre: m.oppetid.bedre, min: oppe(m.oppetid.min), midt: oppe(m.oppetid.midt), antall: m.oppetid.antall }, '%', 2);
        fot(k, 'Linja di de siste 30 dagene. Lengst til høyre er best.');
      } else kort(g, 'Du mot Norge', s.starlink === false ? 'Sammenligningen her gjelder Starlink. På forsiden ser du linja di mot andre med samme slags nett.' : 'Kommer når linja di er målt litt lenger');
      if (d.aarsak) {
        var a = d.aarsak.rader, f = a[0];
        k = kort(g, 'Hva tar ned nettet?', f.kode === 'l' ? 'Den største delen er hjemme, ikke hos Starlink' : 'Mest: ' + smaa(f.navn));
        delt(k, a.map(function (r) { return { navn: r.navn, v: r.sek, tekst: r.andel < 1 ? 'under 1 %' : tall(r.andel) + ' %', kl: FARGE[r.kode] }; }));
        fot(k, 'Andel av tiden uten nett. Fra ' + linjer(d.aarsak.n) + ' som har hatt brudd, ' + tall(d.aarsak.sek / 60) + ' minutter til sammen.');
      }
      var r = radar();
      if (r && r.fylker && r.fylker.length) {
        k = kort(g, 'Fylkene den siste timen'); var u = el('ul', null, 'nr-fylker');
        r.fylker.forEach(function (x) { var li = el('li'); li.appendChild(el('i', null, { godt: 'ok', middels: 'warn', daarlig: 'bad' }[window.vaktGrense.omraade(x.brudd, x.av)] || '')); li.appendChild(el('b', x.navn)); li.appendChild(el('span', (x.brudd ? x.brudd + ' av ' + x.av + ' med brudd' : 'Ingen brudd, ' + linjer(x.av)) + (VAER[x.vaer] ? ' · ' + VAER[x.vaer].toLowerCase() : ''))); u.appendChild(li); });
        k.appendChild(u); fot(k, 'Bare linjer på Starlink er med. Et fylke vises når minst én av dem måler der, og tallet sier hvor mange det bygger på.');
      }
      if (d.punkt && d.punkt.length) {
        k = kort(g, 'Hvor går trafikken ut på internett?', d.punkt.length === 1 ? 'Alle går ut i ' + d.punkt[0].navn : 'De fleste går ut i ' + d.punkt[0].navn);
        soyler(k, d.punkt.map(function (x) { return { navn: x.navn, v: x.n, tekst: linjer(x.n), under: 'ping ' + tall(x.ping) + ' ms' }; }));
        fot(k, 'Starlink velger bakkestasjon selv. Den avgjør mye av pingen din.');
      }
    }],
    vaer: ['Vær', function (g, d) {
      var k, nok = function (r) { return r.timer >= 20 && r.n >= 3; }, f;
      if (d.vind && d.vind.length) {
        f = belegg(d, 'vind');
        k = kort(g, 'Gir vind flere brudd?', f ? 'Ja. Brudd i ' + delB(f.verst) + ' av timene ved ' + VIND[f.verst.kode].toLowerCase() + ', mot ' + delB(f.rolig) + ' når det er stille' : 'Det kan vi ikke si ennå');
        soyler(k, d.vind.map(function (r) { return { navn: VIND[r.kode] || r.navn, under: VINDMS[r.kode], v: andelB(r), tekst: delB(r), usikker: !nok(r) }; }));
        fot(k, 'Andel av timene som hadde brudd på 15 sekunder eller mer. ' + tall(sum(d.vind, 'timer')) + ' timer med målinger.');
      }
      if (d.sno && d.sno.length) {
        f = belegg(d, 'sno');
        k = kort(g, 'Gir regn og snø flere brudd?', f ? 'Ja. Brudd i ' + delB(f.verst) + ' av timene ved ' + smaa(f.verst.navn) + ', mot ' + delB(f.rolig) + ' ellers' : 'Det kan vi ikke si ennå');
        soyler(k, d.sno.map(function (r) { return { navn: r.navn, v: andelB(r), tekst: delB(r), usikker: !nok(r) }; }));
        fot(k, 'Andel av timene som hadde brudd på 15 sekunder eller mer. ' + tall(sum(d.sno, 'timer')) + ' timer med målinger.');
      }
      if (d.sky && d.sky.length) {
        var nk = function (r) { return r.tester >= 5 && r.n >= 3; }, lav = d.sky.filter(nk).sort(function (x, y) { return x.andel - y.andel; })[0];
        k = kort(g, 'Blir nettet tregere i dårlig vær?', !lav ? 'For få hastighetstester til å si noe ennå' : lav.andel >= 90 ? 'Nei. Farten er den samme' : 'Litt. ' + tall(lav.andel) + ' % av vanlig fart: ' + smaa(lav.navn));
        soyler(k, d.sky.map(function (r) { return { navn: r.navn, v: r.andel, tekst: tall(r.andel) + ' %', usikker: !nk(r) }; }));
        fot(k, '100 % er samme fart som ellers. ' + tall(sum(d.sky, 'tester')) + ' hastighetstester.');
      }
      if (d.storm && d.storm.length) {
        k = kort(g, 'Når falt flest ut samtidig?'); var u = el('ul', null, 'nr-fylker');
        d.storm.slice(0, 6).forEach(function (r) { var t = new Date(r.t * 1000), li = el('li'); li.appendChild(el('i', null, r.ute / r.av >= 0.5 ? 'bad' : 'warn')); li.appendChild(el('b', t.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' kl. ' + t.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }))); li.appendChild(el('span', r.ute + ' av ' + r.av + (VAER[r.vaer] ? ' · ' + VAER[r.vaer].toLowerCase() : '') + (DEL[r.del] ? ' · flest i ' + DEL[r.del] : ''))); u.appendChild(li); });
        k.appendChild(u);
      }
    }],
    tid: ['Døgn og uke', function (g, d) {
      var k, x; hentEgen();
      if (d.dogn && d.dogn.length === 24) {
        x = d.dogn.map(function (p) { var h = String(p.t).padStart(2, '0'); return { v: p.ping, m: egenPing('timer', p.t, 5), navn: 'kl. ' + h, kort: p.t % 3 === 0 ? h : '' }; });
        var df = forskjell(x), mi = ytter(x, 'm'), no = ytter(x, 'v'), ms = df == null ? 0 : Math.round(Math.abs(df));
        k = kort(g, 'Når svarer nettet raskest?', df == null ? (no ? 'Raskest ' + navnene(no.lav) + ' i Norge' : '') : ms === 0 ? 'Nettet ditt svarer like raskt som snittet' : 'Nettet ditt svarer ' + tall(ms) + ' ms ' + (df < 0 ? 'raskere' : 'tregere') + ' enn snittet', true);
        var egne = x.filter(function (p) { return p.m != null; }).length;
        if (!toLinjer(k, x)) k.remove(); else fot(k, (egne < 24 ? 'Linja di fylles ut etter hvert: ' + egne + ' av 24 klokkeslett er målt. ' : '') + (df != null && mi ? 'Hos deg: raskest ' + navnene(mi.lav) + ', tregest ' + navnene(mi.hoy) + '. ' : '') + (no ? 'I Norge: raskest ' + navnene(no.lav) + ', tregest ' + navnene(no.hoy) + '. ' : '') + 'Ping i ms, lavere er bedre.' + (ms > 0 && ms < 15 ? ' Under 15 ms forskjell merker du knapt.' : ''));
      }
      if (d.uke && d.uke.length === 7) {
        x = d.uke.map(function (p, i) { return { v: p.ping, m: egenPing('ukedager', i, 30), navn: p.dag.toLowerCase(), kort: p.dag.slice(0, 3) }; });
        var mu = x.filter(function (p) { return p.m != null; }).length > 3 ? ytter(x, 'm') : null, nu = ytter(x, 'v'), stor = function (t) { return t.charAt(0).toUpperCase() + t.slice(1); };
        k = kort(g, 'Hvilken ukedag er best?', mu ? stor(navnene(mu.lav)) + ' hos deg' : nu ? stor(navnene(nu.lav)) : '');
        if (!toSoyler(k, x)) k.remove(); else fot(k, (mu && nu ? 'I Norge: ' + navnene(nu.lav) + '. ' : '') + 'Ping i ms, lavere er bedre. Dager uten målinger står tomme.');
      }
      if (d.kalender && d.kalender.length) {
        var rolig = d.kalender.filter(function (y) { return y.ute === 0; }).length;
        k = kort(g, 'Rolige og urolige døgn', rolig + ' av ' + d.kalender.length + ' døgn uten brudd hos noen'); var ruter = el('div', null, 'nr-kal');
        d.kalender.forEach(function (y) { var a = y.av ? y.ute / y.av : 0, r = el('span', String(Number(y.d.slice(8))), 'nr-dag nr-d' + (y.ute === 0 ? 0 : a < 0.15 ? 1 : a < 0.35 ? 2 : 3)); r.title = y.d.slice(8) + '.' + y.d.slice(5, 7) + '.: ' + y.ute + ' av ' + y.av + ' hadde brudd'; ruter.appendChild(r); });
        k.appendChild(ruter);
        var f = el('ul', null, 'nr-forkl nr-rad2'); [['nr-d0', 'ingen'], ['nr-d1', 'under 15 %'], ['nr-d2', '15–35 %'], ['nr-d3', 'over 35 %']].forEach(function (y) { var li = el('li'); li.appendChild(el('i', null, y[0])); li.appendChild(el('span', y[1])); f.appendChild(li); }); k.appendChild(f);
        fot(k, 'Andel linjer med brudd på 15 sekunder eller mer. Oppdatering av antennen og feil hjemme er ikke med.');
      }
    }],
    utstyr: ['Fart og utstyr', function (g, d) {
      var k;
      if (d.opp && d.opp.length) {
        k = kort(g, 'Hva får folk i fart?');
        soyler(k, d.opp.map(function (r) { return { navn: r.navn, under: linjer(r.n) + ' · opp ' + tall(r.opp) + ' Mbit/s', v: r.ned, tekst: tall(r.ned) + ' Mbit/s', usikker: r.n < 3 }; }));
        fot(k, 'Det vanlige i hastighetstestene' + (d.tall ? ', ' + tall(d.tall.tester) + ' tester' : '') + '.');
      }
      if (d.sikt) {
        var fri = Math.round(100 * d.sikt.fri / d.sikt.n);
        k = kort(g, 'Hvor mange har fri sikt?', fri + ' % ser himmelen helt fritt');
        delt(k, [{ navn: 'Fri sikt', v: d.sikt.fri, tekst: linjer(d.sikt.fri), kl: 'f3' }, { navn: 'Litt i veien', v: d.sikt.litt, tekst: linjer(d.sikt.litt), kl: 'f2' }, { navn: 'Mer enn 1 % hindret', v: d.sikt.mye, tekst: linjer(d.sikt.mye), kl: 'f7' }]);
        fot(k, 'Lest fra ' + flere(d.sikt.n, 'antenne', 'antenner') + '.');
      }
      if (d.last && d.last.length) {
        var v = d.last.slice().sort(function (x, y) { return y.okning - x.okning; })[0];
        k = kort(g, 'Hakker det når noen laster ned?', v.okning < 20 ? 'Nei, pingen holder seg lav' : 'Litt mer på ' + v.navn);
        soyler(k, d.last.map(function (r) { return { navn: r.navn, under: linjer(r.n) + ' · ' + tall(r.ping) + ' ms i ro', v: r.under, tekst: tall(r.under) + ' ms', usikker: r.n < 3 }; }));
        fot(k, 'Ping mens linja brukes for fullt.');
      }
      if (d.sett && d.sett.length) {
        k = kort(g, 'Mini eller Standard?');
        soyler(k, d.sett.map(function (r) { return { navn: r.navn + ' · ' + r.kit, under: linjer(r.n) + ' · ping ' + tall(r.ping) + ' ms', v: r.ned, tekst: tall(r.ned) + ' Mbit/s', usikker: r.n < 3 }; }));
        fot(k, 'Sammenlign bare rader med samme abonnement.');
      }
      if (d.fastvare && d.fastvare.length) {
        k = kort(g, 'Programvaren i antennene');
        soyler(k, d.fastvare.map(function (r) { return { navn: r.fw, under: 'ping ' + tall(r.ping) + ' ms · oppetid ' + tall(oppe(r.oppetid), 2) + ' %', v: r.n, tekst: linjer(r.n) }; }));
        fot(k, 'Fra dem som har sagt ja til å dele den.');
      }
    }],
    lev: ['Leverandører', function (g, d, s) {
      var l = d.leverandorer || [], st = window.vaktStatus || {}, din = st.leverandor || (s.starlink ? 'Starlink' : ''), k;
      if (din === 'Starlink') din = { '100': 'Starlink Bolig 100', '200': 'Starlink Bolig 200', max: 'Starlink Bolig Max' }[st.plan] || ''; // Starlink står med ett tall per abonnement
      if (!l.length) { k = kort(g, 'Hvordan er de andre?', 'Tallene er ikke klare ennå'); return; }
      function vis(tittel, felt, enhet, lav, fotTekst) {
        var r = l.filter(function (x) { return x[felt] != null; }).sort(function (a, b) { return lav ? a[felt] - b[felt] : b[felt] - a[felt]; });
        if (!r.length) return;
        var min = r.filter(function (x) { return x.navn === din; })[0];
        k = kort(g, tittel, min ? min.navn + ' ligger på ' + tall(min[felt]) + ' ' + enhet : r[0].navn + ' ligger øverst, med ' + tall(r[0][felt]) + ' ' + enhet);
        soyler(k, r.map(function (x) { return { navn: x.navn, under: flere(x.n, 'bruker', 'brukere') + (x === min ? ', din linje' : ''), v: x[felt], tekst: tall(x[felt]) + ' ' + enhet, usikker: x.n < 5, kl: x === min ? '' : 'andre' }; }));
        fot(k, fotTekst);
      }
      vis('Hastighet ned', 'ned', 'Mbit/s', false, 'Typisk bruker (median). Starlink er delt på abonnement. Hos de andre følger farten det folk har valgt, og sier ikke hva leverandøren kan levere.');
      vis('Hastighet opp', 'opp', 'Mbit/s', false, 'Fra hastighetstesten på starlink.iversenonline.no det siste året, én test per bruker per dag.');
      vis('Ping', 'ping', 'ms', true, 'Lavest er best. Målt fra nettleseren, så Wi-Fi hjemme er med i tallet.');
      vis('Jitter', 'jitter', 'ms', true, 'Hvor mye svartiden hopper. Lavest er best.');
    }],
    hjem: ['Wi-Fi og verden', function (g, d, s) {
      var k, h = d.hjem, st = window.vaktStatus || {}, sporr = st.del_hjem !== 1 && st.kan_endre && st.deler !== false;
      if (h) {
        k = kort(g, 'Kabel eller Wi-Fi?', Math.round(100 * h.wifi / h.n) + ' % er på Wi-Fi');
        delt(k, [{ navn: 'Wi-Fi', v: h.wifi, tekst: linjer(h.wifi), kl: 'f1' }, { navn: 'Kabel', v: h.kabel, tekst: linjer(h.kabel), kl: 'f3' }]);
        fot(k, 'Fra ' + linjer(h.n) + ' som har sagt ja til å dele det.');
        if (h.baand.length) {
          k = kort(g, 'Hvor rask er Wi-Fi-koblingen?', h.maalt ? h.svak + ' av ' + h.maalt + ' har under 100 Mbit/s' : '');
          soyler(k, h.baand.map(function (r) { return { navn: r.baand + ' GHz', under: linjer(r.n) + (r.signal != null ? ' · signal ' + tall(r.signal) + ' %' : ''), v: r.fart, tekst: r.fart != null ? tall(r.fart) + ' Mbit/s' : 'ikke oppgitt', usikker: r.n < 3 }; }));
          fot(k, 'Mellom maskinen og ruteren. I praksis får du rundt 60 % av den.');
        }
      }
      if (d.jorda && d.jorda.length) {
        k = kort(g, 'Hvor langt er det til resten av verden?', d.jorda[0].navn + ' er nærmest, med ' + tall(d.jorda[0].ms) + ' ms');
        soyler(k, d.jorda.map(function (r) { return { navn: r.navn, under: linjer(r.n), v: r.ms, tekst: tall(r.ms) + ' ms', kl: r.ms < 60 ? 'ok' : r.ms < 180 ? 'warn' : 'bad' }; }));
        fot(k, 'Ping fra Starlink i Norge til datasentre rundt om i verden.');
        if (window.vaktJordaNorge) window.vaktJordaNorge(k, d.jorda); // legger til dine egne tall, se jorda.js
      }
      if (sporr || !h && !(d.jorda || []).length) {
        k = kort(g, h ? 'Bli med på disse tallene' : 'Dette er helt nytt', h ? '' : 'Tallene kommer når de første har sagt ja');
        k.appendChild(el('p', 'Kabel eller Wi-Fi, bånd, avrundet signal og fart, og siste «Ping jorda rundt». Aldri navnet på nettet eller enhetene dine.', 'nr-under'));
        if (sporr) { var b = el('button', 'Ja, del mine', 'pri'); b.type = 'button'; b.addEventListener('click', function () { b.disabled = true; window.vaktDelHjem().then(function (ok) { b.disabled = ok; b.textContent = ok ? 'Takk! Kommer med i neste runde' : 'Ble ikke lagret. Prøv igjen'; }); }); k.appendChild(b); }
      }
    }]
  };

  function tegn() {
    var s = data, d = s.norge; rot.textContent = '';
    rot.appendChild(helt(s, d));
    var f = el('div', null, 'nr-valg'); f.setAttribute('role', 'group'); f.setAttribute('aria-label', 'Tema');
    Object.keys(TEMA).forEach(function (t) {
      var b = el('button', TEMA[t][0]); b.type = 'button'; b.setAttribute('aria-pressed', String(t === tema));
      b.addEventListener('click', function () { tema = t; tegn(); var ny = rot.querySelector('.nr-valg [aria-pressed="true"]'); if (ny) ny.focus({ preventScroll: true }); }); f.appendChild(b);
    });
    rot.appendChild(f);
    var g = el('div', null, 'nr-rutenett'); rot.appendChild(g); TEMA[tema][1](g, d, s); // inn på siden først: grafene måler bredden sin
    if (!g.children.length) kort(g, TEMA[tema][0], 'Ingen målinger her ennå');
    rot.appendChild(el('p', 'Fra ' + linjer(d.enheter) + ' som deler målingene sine, siste ' + d.dager + ' dager. Ingen navn eller adresser vises. Der få deler, bygger tallet på få linjer.', 'nr-fot'));
  }
  var bredde = 0, vent;
  window.addEventListener('resize', function () { clearTimeout(vent); vent = setTimeout(function () { if (data && tema === 'tid' && rot.clientWidth && Math.abs(rot.clientWidth - bredde) > 40) { bredde = rot.clientWidth; tegn(); } }, 250); });
  function feil() { hentet = 0; if (data) return; rot.textContent = ''; rot.appendChild(el('p', 'Fikk ikke hentet tallene nå. Prøv igjen om litt.', 'liten')); }
  function last() {
    if (Date.now() - hentet < 10 * 60000) return;
    hentet = Date.now();
    fetch('/api/norge').then(function (r) { return r.json(); }).then(function (s) {
      if (!s || !s.ok || !s.norge || !s.norge.enheter) return feil();
      data = s; tegn();
    }).catch(feil);
  }
  document.addEventListener('click', function (e) { if (e.target.closest && e.target.closest('[data-fane="norge"], a[href="#norgekort"]')) last(); });
  window.addEventListener('hashchange', function () { if (location.hash === '#norgekort') last(); });
  // «Siste time» øverst kommer med statusen. Er siden tegnet før den, tegnes den på nytt én gang.
  var medRadar = false;
  document.addEventListener('vakt-status', function () { if (!medRadar && data && radar()) { medRadar = true; tegn(); } });
  if (location.hash === '#norgekort') last();
})();
