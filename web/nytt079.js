// Starlink-vakt 0.7.9: GPS-satellitter, finjustering av retningen og mønstre.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tall(n, d) { return Number(n || 0).toLocaleString('nb-NO', { maximumFractionDigits: d == null ? 1 : d }); }
  function dato(t) { return new Date(t * 1000).toLocaleDateString('nb-NO', { day: 'numeric', month: 'short' }); }
  function to(n) { return String(n).padStart(2, '0'); }
  function rad(ul, tittel, verdi, under) {
    var li = el('li'); li.appendChild(el('b', '', tittel)); li.appendChild(el('span', '', verdi)); if (under) li.appendChild(el('small', '', under)); ul.appendChild(li); return li;
  }
  var gps = {}, valgt = 'timer', dish = null;

  // ---------- Retning ----------
  function vinkel(a1, h1, a2, h2) { // den ekte vinkelen på himmelen, som i nytt079.go
    var r = Math.PI / 180, c = Math.sin(h1 * r) * Math.sin(h2 * r) + Math.cos(h1 * r) * Math.cos(h2 * r) * Math.cos((a1 - a2) * r);
    return Math.acos(Math.max(-1, Math.min(1, c))) / r;
  }
  function visRetning(d) {
    var kjent = !!(d && d.retning && d.onsket_hoyde > 0);
    $('f-retn').hidden = !kjent;
    if (!d || !d.retning) return;
    $('just-asimut').textContent = Math.round((d.asimut + 360) % 360) + '°'; $('just-hoyde').textContent = Math.round(d.hoyde) + '°';
    $('just-asimut-u').textContent = $('just-hoyde-u').textContent = $('just-raad').textContent = '';
    if (!kjent) { $('just-dom').textContent = 'Antennen oppgir ikke hvor den helst vil peke.'; return; }
    var v = vinkel(d.asimut, d.hoyde, d.onsket_asimut, d.onsket_hoyde), grader = Math.round(v), steg = [];
    var da = ((d.onsket_asimut - d.asimut + 540) % 360) - 180, dh = d.onsket_hoyde - d.hoyde;
    if (Math.abs(da) * Math.cos(d.onsket_hoyde * Math.PI / 180) >= 1) steg.push('drei den ' + Math.round(Math.abs(da)) + '° ' + (da > 0 ? 'med' : 'mot') + ' klokka, sett ovenfra');
    if (Math.abs(dh) >= 1) steg.push('vipp den ' + Math.round(Math.abs(dh)) + '° ' + (dh > 0 ? 'opp, så den ligger flatere' : 'ned, så den står brattere'));
    $('just-asimut-u').textContent = 'Ønsket: ' + Math.round((d.onsket_asimut + 360) % 360) + '°';
    $('just-hoyde-u').textContent = 'Ønsket: ' + Math.round(d.onsket_hoyde) + '°';
    var ideell = v < 2 || !steg.length;
    $('just-dom').textContent = ideell ? 'Antennen peker så godt som ideelt.' : grader + '° fra ideelt. ' + (v < 5 ? 'Det er bra, men kan finjusteres.' : 'Det bør justeres.');
    $('just-raad').textContent = ideell ? 'Her er det ingenting å hente.' : 'For å komme nærmere: ' + steg.join(', og ') + '.';
    $('v-retn').textContent = ideell ? 'Ideell' : grader + '° unna';
    $('v-retn-u').textContent = ideell ? 'Ingenting å hente' : v < 5 ? 'Bra, men kan finjusteres' : 'Bør justeres';
  }
  function visJusteringer(rr) {
    var ul = $('just-logg'), ekte = rr.filter(function (x) { return x.fra > 0; }); ul.textContent = '';
    $('just-logg-boks').hidden = !ekte.length;
    ekte.slice(-5).reverse().forEach(function (x) {
      var f = x['for'], e = x.etter, under = x.dom || 'Regnes ut.';
      if (x.nivaa) under += ' Ping ' + tall(f.ping, 0) + ' → ' + tall(e.ping, 0) + ' ms, tap ' + tall(f.tap) + ' → ' + tall(e.tap) + ' %.';
      if (x.nivaa && !x.ferdig) under += ' Foreløpig: uka etter er ikke over.';
      rad(ul, 'Justert ' + dato(x.fra), { bedre: 'Bedre', verre: 'Dårligere', likt: 'Omtrent likt' }[x.nivaa] || 'Måler', (x.sw ? 'Ny retning: ' + x.sw + '. ' : '') + under);
    });
  }

  // ---------- GPS ----------
  function tegnGps() {
    var l = gps[valgt] || [], g = $('gps-graf'), dag = valgt === 'dager'; g.textContent = ''; g.hidden = !l.length;
    var maks = Math.max.apply(null, l.map(function (x) { return x.maks; }).concat([1]));
    l.forEach(function (x, n) {
      var b = el('div'), i = el('i', 'meg'), t = new Date(x.t * 1000);
      b.title = (dag ? dato(x.t) : 'Kl. ' + to(t.getHours())) + ': snitt ' + tall(x.snitt) + ', fra ' + x.min + ' til ' + x.maks;
      i.style.height = Math.max(2, Math.round(100 * x.snitt / maks)) + '%'; b.appendChild(i);
      b.appendChild(el('small', '', n % (dag ? 5 : 4) ? '' : dag ? t.getDate() + '.' : to(t.getHours()))); g.appendChild(b);
    });
    var tekst = l.length < 2 ? 'Grafen fylles etter hvert som programmet måler.' : 'Snitt for hver ' + (dag ? 'dag, siste 30 dager' : 'time, siste døgn') + '. Lagres hvert minutt.';
    $('gps-liten').textContent = tekst; g.setAttribute('aria-label', 'GPS-satellitter. ' + tekst);
  }
  function visGps(d) {
    var har = !!(d && d.gps_sat > 0), s = gps.dogn;
    $('gpskort').hidden = !har && !s; // bare under Nettet mitt: GPS er ikke Starlink-satellittene, så tallet hører ikke hjemme på hovedsiden
    $('gps-naa').textContent = har ? d.gps_sat : '–';
    $('gps-naa-u').textContent = har ? (d.gps_ok ? 'Posisjonen er funnet' : 'Posisjonen er ikke funnet ennå') : 'Ikke lest nå';

    $('gps-snitt').textContent = s ? tall(s.snitt, 0) : '–'; $('gps-ytter').textContent = s ? s.min + '–' + s.maks : '–';
  }
  var knapper = Array.prototype.slice.call($('gpsvalg').children);
  knapper.forEach(function (k) {
    k.addEventListener('click', function () {
      valgt = k.getAttribute('data-v');
      knapper.forEach(function (x) { x.classList.toggle('paa', x === k); x.setAttribute('aria-pressed', x === k); });
      tegnGps();
    });
  });

  // ---------- Mønstre ----------
  function visMonstre(m) {
    var tomt = !m || !m.dager; $('monsterkort').hidden = tomt; if (tomt) return;
    var l = m.liste || [], ul = $('monster-rader'), g = $('monster-graf'); ul.textContent = ''; g.textContent = '';
    $('monster-dom').textContent = l.length ? (l.length === 1 ? 'Programmet har funnet ett mønster.' : 'Programmet har funnet ' + l.length + ' mønstre.')
      : 'Ingen tydelige mønstre. Det som har skjedd, ser tilfeldig ut.';
    var e = m.tidlig; // de første dagene: det som kan sies etter tre timer
    if (e && !l.length) {
      var m1 = e.min, igjen = 180 - m1;
      $('monster-dom').textContent = igjen > 0 ? 'Første svar kommer om ' + (igjen >= 60 ? Math.floor(igjen / 60) + ' t ' : '') + igjen % 60 + ' min med målinger.'
        : 'Så langt: ' + e.tekst + (e.liste.length ? '' : ' Ingenting gjentar seg.');
    }
    if (e) l = l.concat(e.liste);
    l.forEach(function (x) {
      var li = rad(ul, x.tittel, '', x.tekst + (x.raad ? ' ' + x.raad : ''));
      if (x.kort && $(x.kort)) { var a = el('a', '', 'Se mer'); a.href = '#' + x.kort; a.setAttribute('aria-label', 'Se mer om: ' + x.tittel); li.children[1].appendChild(a); }
    });
    var t = m.timer || [], maks = Math.max.apply(null, t.concat([1]));
    $('monster-graf-t').hidden = g.hidden = !m.brudd;
    t.forEach(function (n, h) {
      var b = el('div'), i = el('i', 'meg'); b.title = 'Kl. ' + to(h) + ': ' + n + (n === 1 ? ' gang' : ' ganger');
      i.style.height = (n ? Math.max(4, Math.round(100 * n / maks)) : 0) + '%'; b.appendChild(i);
      b.appendChild(el('small', '', h % 6 ? '' : to(h))); g.appendChild(b);
    });
    g.setAttribute('aria-label', 'Hvor mange ganger brudd har startet i hver time av døgnet');
    $('monster-liten').textContent = 'Bygger på ' + m.dager + (m.dager === 1 ? ' dag' : ' dager') + '. Linja har falt ut ' + m.brudd + (m.brudd === 1 ? ' gang' : ' ganger') + '. Brudd som kommer tett, telles som ett, og brudd i hjemmenettet er ikke med her.' + (e && e.annen ? ' Trafikken går ikke ut via Starlink nå, så dette gjelder linja du bruker.' : '') + (e ? ' Mønstre for ukedag, vær og kveld kommer når det er målt i flere dager.' : '');
  }

  document.addEventListener('vakt-status', function (e) {
    var s = e.detail.s; dish = s.lokal && s.lokal.dish; visRetning(dish); visGps(dish);
  });
  document.addEventListener('vakt-innsikt', function (e) {
    var d = e.detail; gps = d.gps || {}; visJusteringer(d.retn || []); visMonstre(d.monstre); tegnGps(); visGps(dish);
  });
})();
