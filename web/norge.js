// «Norge Rundt» (0.8.6): samletall fra alle som deler målinger, og hvor denne linja ligger blant dem. Alt settes med textContent.
(function () {
  'use strict';
  var rot = document.getElementById('norge-inn'); if (!rot) return;
  var NS = 'http://www.w3.org/2000/svg';
  function el(tag, tekst, kl) { var e = document.createElement(tag); if (tekst != null) e.textContent = tekst; if (kl) e.className = kl; return e; }
  function sv(tag, attr) { var e = document.createElementNS(NS, tag); for (var k in attr) e.setAttribute(k, attr[k]); return e; }
  function tall(v, d) { return v == null ? '–' : Number(v).toLocaleString('nb-NO', { minimumFractionDigits: d || 0, maximumFractionDigits: d || 0 }); }
  function enh(n) { return n + (n === 1 ? ' enhet' : ' enheter'); }
  function kort(tittel, ingress) { var k = el('section', null, 'nr-del'); k.appendChild(el('h3', tittel)); if (ingress) k.appendChild(el('p', ingress, 'liten')); rot.appendChild(k); return k; }
  // Liggende søyler: én rad per gruppe med tallet til høyre. Rader med for lite data vises dempet, uten søyle og uten tall.
  function soyler(k, rader, verdi, tekst, nok, navn) {
    var gode = rader.filter(nok), maks = Math.max.apply(null, gode.map(verdi).concat([0.0001]));
    var liste = el('div', null, 'nr-soyler');
    rader.forEach(function (r) {
      var bra = nok(r), rad = el('div', null, 'nr-rad' + (bra ? '' : ' nr-tynn')), n = el('div', null, 'nr-navn');
      n.appendChild(el('b', navn ? navn(r) : r.navn));
      var spor = el('div', null, 'nr-spor'), fyll = el('i');
      fyll.style.width = (bra ? Math.max(1.5, 100 * verdi(r) / maks) : 0) + '%'; spor.appendChild(fyll);
      rad.appendChild(n); rad.appendChild(spor); rad.appendChild(el('span', bra ? tekst(r) : 'for lite data', 'nr-tall'));
      liste.appendChild(rad);
      });
    k.appendChild(liste);
  }
  function svar(k, tekst) { k.appendChild(el('p', tekst, 'nr-svar')); }
  function smaa(s) { return s.charAt(0).toLowerCase() + s.slice(1); }
  function sek(v) { return v < 0.5 ? 'under 1 sek' : tall(v, 0) + ' sek'; }
  function sum(rader, felt) { return rader.reduce(function (s, r) { return s + (r[felt] || 0); }, 0); }
  // Sammenligner den verste pålitelige raden med den første (rolig vær) og sier det i én setning.
  function verst(rader, nok) {
    var gode = rader.filter(nok), b = gode[0], v = gode.slice(1).sort(function (x, y) { return y.brudd - x.brudd; })[0];
    return b && v && v.brudd >= 2 * b.brudd && v.brudd - b.brudd >= 2 ? { rolig: b, verst: v } : null;
  }
  var VIND = { v0: 'Stille (under 3 m/s)', v3: 'Lett vind (3–6 m/s)', v6: 'Frisk vind (6–10 m/s)', v10: 'Sterk vind (10–15 m/s)', v15: 'Storm (over 15 m/s)' };
  function tabell(k, hoder, rader) {
    var t = el('table'), hd = el('tr');
    hoder.forEach(function (h) { hd.appendChild(el('th', h)); }); t.appendChild(hd);
    rader.forEach(function (r) { var tr = el('tr'); r.forEach(function (c) { tr.appendChild(el('td', c)); }); t.appendChild(tr); });
    var w = el('div', null, 'nr-tabell'); w.appendChild(t); k.appendChild(w);
  }
  // Stående søyler (døgn og ukedager). Skalaen starter litt under laveste verdi, og det sies i teksten under.
  function stolper(k, punkter, enhet) {
    var v = punkter.filter(function (p) { return p.v != null; }); if (v.length < 2) return false;
    var lav = Math.min.apply(null, v.map(function (p) { return p.v; })), hoy = Math.max.apply(null, v.map(function (p) { return p.v; }));
    var bunn = Math.max(0, lav - (hoy - lav) * 0.6 - 1), W = 720, H = 190, b = (W - 20) / punkter.length;
    var s = sv('svg', { viewBox: '0 0 ' + W + ' ' + H, class: 'nr-svg', role: 'img', 'aria-label': 'Laveste verdi ' + tall(lav, 1) + ' ' + enhet + ', høyeste ' + tall(hoy, 1) + ' ' + enhet });
    punkter.forEach(function (p, i) {
      var x = 10 + i * b;
      if (p.v != null) {
        var h = Math.max(3, 140 * (p.v - bunn) / (hoy - bunn || 1));
        var r = sv('rect', { x: x + b * 0.14, y: 160 - h, width: b * 0.72, height: h, rx: 3, class: p.v === hoy ? 'nr-topp' : (p.v === lav ? 'nr-bunn' : 'nr-stolpe') });
        var t = sv('title', {}); t.textContent = p.navn + ': ' + tall(p.v, 1) + ' ' + enhet; r.appendChild(t); s.appendChild(r);
        if (p.v === hoy || p.v === lav) { var tx = sv('text', { x: x + b / 2, y: 154 - h, class: 'nr-verdi' }); tx.textContent = tall(p.v, 0); s.appendChild(tx); }
      }
      if (p.kort) { var m = sv('text', { x: x + b / 2, y: 180, class: 'nr-akse' }); m.textContent = p.kort; s.appendChild(m); }
      });
    k.appendChild(s);
    k.appendChild(el('p', 'Lavest: ' + v.filter(function (p) { return p.v === lav; })[0].navn + ' (' + tall(lav, 1) + ' ' + enhet + '). Høyest: ' + v.filter(function (p) { return p.v === hoy; })[0].navn + ' (' + tall(hoy, 1) + ' ' + enhet + '). Forskjellen er ' + tall(hoy - lav, 0) + ' ms' + (hoy - lav < 15 ? ', som du knapt merker' : '') + '. Søylene starter ikke på null, så den ser større ut enn den er.', 'liten'));
    return true;
  }
  var VAER = { tort: 'oppholdsvær', vind: 'sterk vind', regn: 'regn', sno: 'snø' }, DEL = { nord: 'Nord-Norge', midt: 'Midt-Norge', sor: 'Sør-Norge' };

  function plass(k, navn, p, enhet, des, lavt) {
    var rad = el('div', null, 'nr-plass'), venstre = el('div');
    venstre.appendChild(el('b', navn)); venstre.appendChild(el('small', 'Du: ' + tall(p.min, des) + ' ' + enhet + ' · midtverdi blant ' + p.antall + ': ' + tall(p.midt, des) + ' ' + enhet));
    var spor = el('div', null, 'nr-skala'), prikk = el('i'); prikk.style.left = Math.min(98, Math.max(2, p.bedre)) + '%'; spor.appendChild(prikk);
    rad.appendChild(venstre); rad.appendChild(spor); rad.appendChild(el('span', 'Bedre enn ' + Math.round(p.bedre / 10) + ' av 10', 'nr-tall'));
    k.appendChild(rad);
  }
  var hentet = 0;
  function last() {
    if (Date.now() - hentet < 10 * 60000) return;
    hentet = Date.now();
    fetch('/api/norge').then(function (r) { return r.json(); }).then(function (s) {
      var d = s && s.norge;
      rot.textContent = '';
      if (!s || !s.ok || !d || !d.enheter) { hentet = 0; rot.appendChild(el('p', 'Fikk ikke hentet tallene nå. Prøv igjen om litt.', 'liten')); return; }
      rot.appendChild(el('p', 'Tall fra ' + enh(d.enheter) + ' som deler målingene sine, siste ' + d.dager + ' dager. Bare samletall: ingen kan se linja til en enkelt bruker. Få enheter gir usikre tall, så se på hvor mange hver rad bygger på.', 'liten'));
      var k;
      if (s.min && (s.min.ping || s.min.oppetid || s.min.ned)) {
        k = kort('Plasseringen din', 'Linja di de siste 30 dagene mot de andre. Prikken står lengst til høyre når du er best.');
        if (s.min.ping) plass(k, 'Ping', s.min.ping, 'ms', 1);
        if (s.min.ned) plass(k, 'Nedlasting (samme abonnement)', s.min.ned, 'Mbit/s', 0);
        if (s.min.oppetid) plass(k, 'Oppetid', s.min.oppetid, '%', 3);
      } else if (s.starlink === false) {
        kort('Plasseringen din', 'Sammenligningen gjelder Starlink. Du har valgt et annet nett, så tallene under viser hvordan det står til med Starlink i Norge.');
      } else {
        kort('Plasseringen din', 'Kommer når programmet har målt linja di i minst et døgn, og minst fem andre deler målingene sine.');
      }
      if (d.vind && d.vind.length > 1) {
        k = kort('Gir vind flere brudd?');
      var nokV = function (r) { return r.timer >= 20 && r.n >= 3; }, fV = verst(d.vind, nokV), navnV = function (r) { return VIND[r.kode] || r.navn; };
      svar(k, fV ? 'Ja. I ' + navnV(fV.verst).toLowerCase() + ' er nettet borte ' + sek(fV.verst.brudd) + ' i timen, mot ' + sek(fV.rolig.brudd) + ' når det er stille.' : 'Ikke som vi kan se ennå. Bruddene er omtrent like mange uansett vind.');
        soyler(k, d.vind, function (r) { return r.brudd; }, function (r) { return sek(r.brudd) + ' i timen'; }, nokV, navnV);
        k.appendChild(el('p', 'Tallet er hvor mange sekunder nettet er borte i løpet av en time. Bygger på ' + sum(d.vind, 'timer') + ' timer med målinger.', 'liten'));
      }
      if (d.sno && d.sno.length > 1) {
        k = kort('Gir regn og snø flere brudd?');
      var nokS = function (r) { return r.timer >= 20 && r.n >= 3; }, fS = verst(d.sno, nokS);
      svar(k, fS ? 'Ja. Ved ' + smaa(fS.verst.navn) + ' er nettet borte ' + sek(fS.verst.brudd) + ' i timen, mot ' + sek(fS.rolig.brudd) + ' uten nedbør.' : 'Ikke som vi kan se ennå. Bruddene er omtrent like mange med og uten nedbør.');
        soyler(k, d.sno, function (r) { return r.brudd; }, function (r) { return sek(r.brudd) + ' i timen'; }, nokS);
        k.appendChild(el('p', 'Tallet er hvor mange sekunder nettet er borte i løpet av en time. Bygger på ' + sum(d.sno, 'timer') + ' timer med målinger. Snø trenger flere målinger før vi kan si noe sikkert.', 'liten'));
      }
      if (d.sky && d.sky.length > 1) {
        k = kort('Blir nettet tregere når det er skyet?');
      var nokK = function (r) { return r.tester >= 5 && r.n >= 3; }, godeK = d.sky.filter(nokK), lavK = godeK.slice().sort(function (x, y) { return x.andel - y.andel; })[0];
      svar(k, !lavK ? 'For få fartstester til å si noe ennå.' : lavK.andel >= 90 ? 'Nei. Farten er den samme i klarvær, skyer og regn.' : 'Litt. I ' + smaa(lavK.navn) + ' er farten ' + tall(lavK.andel, 0) + ' % av det vanlige.');
        soyler(k, d.sky, function (r) { return r.andel; }, function (r) { return tall(r.andel, 0) + ' % av vanlig fart'; }, nokK);
        k.appendChild(el('p', '100 % betyr samme fart som ellers. Bygger på ' + sum(d.sky, 'tester') + ' fartstester.', 'liten'));
      }
      if (d.dogn && d.dogn.length === 24) {
        k = kort('Når på døgnet svarer nettet raskest?', 'Ping (svartid) for hver time i døgnet. Lavere er bedre.');
        if (!stolper(k, d.dogn.map(function (x) { return { v: x.ping, navn: 'kl. ' + String(x.t).padStart(2, '0'), kort: x.t % 3 === 0 ? String(x.t).padStart(2, '0') : '' }; }), 'ms')) k.remove();
      }
      if (d.uke && d.uke.length === 7) {
        k = kort('Er nettet tregere i helga?', 'Ping (svartid) per ukedag. Lavere er bedre. Dager uten målinger ennå står tomme.');
        if (!stolper(k, d.uke.map(function (x) { return { v: x.ping, navn: x.dag.toLowerCase(), kort: x.dag.slice(0, 3) }; }), 'ms')) k.remove();
      }
      if (d.kalender && d.kalender.length) {
        k = kort('Hvilke døgn var urolige?', 'Hver rute er ett døgn. Grønt betyr at ingen mistet nettet i mer enn et minutt. Rødt betyr at mange gjorde det.');
        var ruter = el('div', null, 'nr-kal');
        d.kalender.forEach(function (x) {
          var andel = x.av ? x.ute / x.av : 0, r = el('span', String(Number(x.d.slice(8))), 'nr-dag nr-d' + (x.ute === 0 ? 0 : andel < 0.15 ? 1 : andel < 0.35 ? 2 : 3));
          r.title = x.d.slice(8) + '.' + x.d.slice(5, 7) + '.: ' + x.ute + ' av ' + x.av + ' hadde brudd';
          ruter.appendChild(r);
        });
        k.appendChild(ruter);
        var forkl = el('p', null, 'liten nr-forkl');
        [['nr-d0', 'ingen'], ['nr-d1', 'under 15 %'], ['nr-d2', '15–35 %'], ['nr-d3', 'over 35 %']].forEach(function (f) { var s = el('span', null, 'nr-dag ' + f[0]); forkl.appendChild(s); forkl.appendChild(document.createTextNode(' ' + f[1] + '  ')); });
        k.appendChild(forkl);
      }
      if (d.last && d.last.length) {
        k = kort('Hakker det når noen laster ned?', 'Ping når linja er i ro, og mens den brukes for fullt. Stor økning gir hakking i videomøter og spill mens andre laster ned.');
        tabell(k, ['Abonnement', 'Enheter', 'I ro', 'Under last', 'Økning'], d.last.map(function (r) { return [r.navn, String(r.n), tall(r.ping, 1) + ' ms', tall(r.under, 1) + ' ms', (r.okning > 0 ? '+' : '') + tall(r.okning, 1) + ' ms']; }));
      }
      if (d.sett && d.sett.length) {
        k = kort('Er Mini like god som Standard?', 'Samme abonnement, ulik antenne. Sammenlign bare rader med samme abonnement.');
        tabell(k, ['Abonnement', 'Antenne', 'Enheter', 'Ping', 'Ned', 'Pakketap', 'Oppetid'], d.sett.map(function (r) { return [r.navn, r.kit, String(r.n), tall(r.ping, 1) + ' ms', tall(r.ned, 0) + ' Mbit/s', tall(r.tap, 2) + ' %', tall(r.oppetid, 3) + ' %']; }));
      }
      if (d.storm && d.storm.length) {
        k = kort('Når falt flest ut samtidig?', 'Timene der flest mistet nettet på en gang.');
        tabell(k, ['Når', 'Uten nett', 'Vær', 'Flest i'], d.storm.map(function (r) {
          var t = new Date(r.t * 1000);
          return [t.toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }) + ' kl. ' + t.toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }), r.ute + ' av ' + r.av, VAER[r.vaer] || 'ukjent', DEL[r.del] || '–'];
        }));
      }
      if (d.fastvare && d.fastvare.length) {
        k = kort('Antennens programvare', 'Hvilken utgave antennene kjører, og tallene for hver. Vises når du og andre har sagt ja til å dele antennedata.');
        tabell(k, ['Utgave', 'Enheter', 'Ping', 'Pakketap', 'Oppetid'], d.fastvare.map(function (r) { return [r.fw, String(r.n), tall(r.ping, 1) + ' ms', tall(r.tap, 2) + ' %', tall(r.oppetid, 3) + ' %']; }));
      }
      }).catch(function () { hentet = 0; rot.textContent = ''; rot.appendChild(el('p', 'Fikk ikke hentet tallene nå. Prøv igjen om litt.', 'liten')); });
  }
  document.addEventListener('click', function (e) { if (e.target.closest && e.target.closest('[data-fane="norge"]')) last(); });
  if (location.hash === '#norgekort') last();
})();
