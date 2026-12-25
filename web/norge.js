// «Norge Rundt» (ny i 0.9.1): Norge akkurat nå øverst, og resten i fem temaer. Bare samletall fra alle som deler målinger,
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
  // Stående søyler. Skalaen starter litt under laveste verdi, og det sies i teksten under.
  function stolper(k, punkter, enhet) {
    var v = punkter.filter(function (p) { return p.v != null; }); if (v.length < 2) return;
    var lav = Math.min.apply(null, v.map(function (p) { return p.v; })), hoy = Math.max.apply(null, v.map(function (p) { return p.v; }));
    var bunn = Math.max(0, lav - (hoy - lav) * 0.6 - 1), W = 720, b = W / punkter.length;
    var s = sv('svg', { viewBox: '0 0 ' + W + ' 190', class: 'nr-svg', role: 'img', 'aria-label': 'Laveste ' + tall(lav, 1) + ' ' + enhet + ', høyeste ' + tall(hoy, 1) + ' ' + enhet });
    punkter.forEach(function (p, i) {
      var x = i * b;
      if (p.v != null) {
        var h = Math.max(4, 140 * (p.v - bunn) / (hoy - bunn || 1)), r = sv('rect', { x: x + b * 0.14, y: 162 - h, width: b * 0.72, height: h, rx: Math.min(6, b * 0.2), class: p.v === hoy ? 'nr-topp' : p.v === lav ? 'nr-bunn' : 'nr-stolpe' });
        var t = sv('title', {}); t.textContent = p.navn + ': ' + tall(p.v, 1) + ' ' + enhet; r.appendChild(t); s.appendChild(r);
        if (p.v === hoy || p.v === lav) { var tx = sv('text', { x: x + b / 2, y: 155 - h, class: 'nr-verdi' }); tx.textContent = tall(p.v); s.appendChild(tx); }
      }
      if (p.kort) { var m = sv('text', { x: x + b / 2, y: 182, class: 'nr-akse' }); m.textContent = p.kort; s.appendChild(m); }
    });
    k.appendChild(s);
    return { lav: v.filter(function (p) { return p.v === lav; })[0], hoy: v.filter(function (p) { return p.v === hoy; })[0] };
  }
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
    topp.appendChild(el('b', navn)); topp.appendChild(el('span', 'Bedre enn ' + Math.round(p.bedre / 10) + ' av 10', 'nr-tall'));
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
        r.fylker.forEach(function (x) { var li = el('li'); li.appendChild(el('i', null, x.brudd === 0 ? 'ok' : x.brudd / x.av >= 0.3 ? 'bad' : 'warn')); li.appendChild(el('b', x.navn)); li.appendChild(el('span', (x.brudd ? x.brudd + ' av ' + x.av + ' med brudd' : 'Ingen brudd, ' + linjer(x.av)) + (VAER[x.vaer] ? ' · ' + VAER[x.vaer].toLowerCase() : ''))); u.appendChild(li); });
        k.appendChild(u); fot(k, 'Et fylke vises når minst én linje måler der. Tallet sier hvor mange det bygger på.');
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
      var k, x;
      if (d.dogn && d.dogn.length === 24) {
        k = kort(g, 'Når svarer nettet raskest?', '', true); x = stolper(k, d.dogn.map(function (p) { var h = String(p.t).padStart(2, '0'); return { v: p.ping, navn: 'kl. ' + h, kort: p.t % 3 === 0 ? h : '' }; }), 'ms');
        if (!x) k.remove(); else { k.insertBefore(el('p', 'Raskest ' + x.lav.navn + ', tregest ' + x.hoy.navn, 'nr-svar'), k.children[1]); fot(k, 'Ping i ms, lavere er bedre. Forskjellen er ' + tall(x.hoy.v - x.lav.v) + ' ms' + (x.hoy.v - x.lav.v < 15 ? ', som du knapt merker' : '') + '. Søylene starter ikke på null.'); }
      }
      if (d.uke && d.uke.length === 7) {
        k = kort(g, 'Hvilken ukedag er best?'); x = stolper(k, d.uke.map(function (p) { return { v: p.ping, navn: p.dag.toLowerCase(), kort: p.dag.slice(0, 3) }; }), 'ms');
        if (!x) k.remove(); else { k.insertBefore(el('p', x.lav.navn.charAt(0).toUpperCase() + x.lav.navn.slice(1), 'nr-svar'), k.children[1]); fot(k, 'Ping i ms, lavere er bedre. Dager uten målinger står tomme.'); }
      }
      if (d.kalender && d.kalender.length) {
        var rolig = d.kalender.filter(function (y) { return y.ute === 0; }).length;
        k = kort(g, 'Rolige og urolige døgn', rolig + ' av ' + d.kalender.length + ' døgn uten brudd hos noen'); var ruter = el('div', null, 'nr-kal');
        d.kalender.forEach(function (y) { var a = y.av ? y.ute / y.av : 0, r = el('span', String(Number(y.d.slice(8))), 'nr-dag nr-d' + (y.ute === 0 ? 0 : a < 0.15 ? 1 : a < 0.35 ? 2 : 3)); r.title = y.d.slice(8) + '.' + y.d.slice(5, 7) + '.: ' + y.ute + ' av ' + y.av + ' hadde brudd'; ruter.appendChild(r); });
        k.appendChild(ruter);
        var f = el('ul', null, 'nr-forkl nr-rad2'); [['nr-d0', 'ingen'], ['nr-d1', 'under 15 %'], ['nr-d2', '15–35 %'], ['nr-d3', 'over 35 %']].forEach(function (y) { var li = el('li'); li.appendChild(el('i', null, y[0])); li.appendChild(el('span', y[1])); f.appendChild(li); }); k.appendChild(f);
        fot(k, 'Hvor mange som var uten nett i 15 sekunder eller mer.');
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
        if (sporr) { var b = el('button', 'Ja, del mine', 'pri'); b.type = 'button'; b.addEventListener('click', function () { b.disabled = true; document.getElementById('b-hjemdel-ja').click(); b.textContent = 'Takk! Kommer med i neste runde'; }); k.appendChild(b); }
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
    var g = el('div', null, 'nr-rutenett'); TEMA[tema][1](g, d, s);
    if (!g.children.length) kort(g, TEMA[tema][0], 'Ingen målinger her ennå'); rot.appendChild(g);
    rot.appendChild(el('p', 'Fra ' + linjer(d.enheter) + ' som deler målingene sine, siste ' + d.dager + ' dager. Ingen navn eller adresser vises. Der få deler, bygger tallet på få linjer.', 'nr-fot'));
  }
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
