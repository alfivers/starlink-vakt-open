// Starlink-vakt: oppsettkode, nedlasting etter feilet oppdatering, bobilmodus, dvaleråd, vintersjekk og prisbeskjed.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function husket(n, std) { try { var v = JSON.parse(localStorage.getItem('vakt-' + n)); return v == null ? std : v; } catch (e) { return std; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) {} }
  function til(id) { history.replaceState(null, '', '#' + id); window.dispatchEvent(new HashChangeEvent('hashchange')); }
  var s = null;

  // ---------- Oppsett fra en annen maskin ----------
  $('b-kode').addEventListener('click', function () {
    var ut = $('kode-feil'); ut.textContent = '';
    fetch('/api/oppsettkode', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ kode: $('i-kode').value.trim() }) })
      .then(function (r) { if (!r.ok) throw new Error('Feil kode, eller koden er utløpt. Lag en ny på maskinen der programmet kjører, med «~/starlink-vakt/starlink-vakt -kode».'); return r.json(); })
      .then(function (r) {
        if (!r.ok) { ut.textContent = r.why; return; }
        document.dispatchEvent(new CustomEvent('vakt-nokkel', { detail: r.token }));
        $('kodekort').hidden = true; ut.textContent = '';
        husk('kode-ok', true);
      }).catch(function (e) { ut.textContent = e.message; });
  });

  // ---------- Bobil, båt og hytte ----------
  // Uten GPS kan programmet ikke vite at du har flyttet. Det nærmeste er at antennen nettopp har vært uten strøm.
  $('i-bobil').checked = !!husket('bobil', false);
  $('i-bobil').addEventListener('change', function () { husk('bobil', this.checked); visFlyttet(); });
  function oppstart() {
    var d = s && s.lokal && s.lokal.dish;
    return d && d.oppe ? Math.round(Date.now() / 1000 - d.oppe) : 0;
  }
  function visFlyttet() {
    var t = oppstart();
    $('flyttkort').hidden = !(s && s.godtatt && s.kan_endre && husket('bobil', false) && !(s.antenne && s.antenne.spoer) && t && s.lokal.dish.oppe < 6 * 3600 && Math.abs(t - husket('flytt-sett', 0)) > 900);
  }
  function settFlyttet() { husk('flytt-sett', oppstart()); $('flyttkort').hidden = true; }
  $('b-flytt-ja').addEventListener('click', function () { settFlyttet(); til('innstillinger'); var g = $('i-postnr') && $('i-postnr').closest('details'); if (g) g.open = true; var a = $('i-adr'); if (a) a.focus(); });
  $('b-flytt-nei').addEventListener('click', settFlyttet);

  // ---------- Flere antenner: hjemme og på hytta ----------
  var stedVist = null, ANTTEKST = $('antenne-tekst').textContent;
  function visAntenne() {
    var a = s && s.kan_endre && s.antenne, boks = $('antenne-valg');
    $('antennekort').hidden = !(a && a.spoer); $('stedrad').hidden = !a;
    if (!a) return;
    var steder = a.igjen ? [{ id: a.id, navn: a.navn }].concat(a.andre) : a.andre, n = JSON.stringify([a.igjen, steder]); // en knapp for hvert sted vi kjenner fra før
    if (boks.getAttribute('data-n') !== n) {
      boks.setAttribute('data-n', n);
      Array.prototype.slice.call(boks.querySelectorAll('[data-sted]')).forEach(function (b) { b.remove(); });
      $('antenne-tittel').textContent = a.igjen ? 'Hvor er du nå?' : 'Er du et nytt sted?';
      $('antenne-tekst').textContent = a.igjen ? 'Velg stedet denne antennen hører til. Er det et nytt sted, får det sin egen adresse, sitt eget vær og sin egen statistikk. Ingenting endres før du har svart.' : ANTTEKST;
      $('b-antenne-byttet').hidden = !!a.igjen; // da er stedene selv svaret
      if (steder.concat([{ navn: a.navn }]).some(function (x) { return x.navn === $('i-antenne-navn').value; })) $('i-antenne-navn').value = '';
      steder.forEach(function (x) {
        var b = document.createElement('button'); b.type = 'button'; b.setAttribute('data-sted', x.id); b.textContent = 'Jeg er her: ' + x.navn;
        b.addEventListener('click', function () { antenneSvar({ valg: 'sted', id: x.id }, $('antenne-feil')); }); boks.appendChild(b);
      });
    }
    if (stedVist !== a.navn) { stedVist = a.navn; $('i-sted-navn').value = a.navn; }
    $('sted-hjelp').textContent = a.andre.length ? 'Andre steder: ' + a.andre.map(function (x) { return x.navn; }).join(', ') + '. Programmet bytter selv når det ser antennen der.' : 'Har du Starlink flere steder, spør programmet når det ser en ny antenne.';
    $('b-sted-angre').hidden = !a.flere || a.spoer;
  }
  function antenneSvar(data, ut) {
    var k = document.querySelectorAll('#antennekort button, #stedrad button'); Array.prototype.forEach.call(k, function (b) { b.disabled = true; }); ut.textContent = '';
    send('/api/antenne', data).then(function (r) {
      if (!r.ok) { ut.textContent = r.why; return; }
      $('antennekort').hidden = true;
      if (r.velg_sted) visAdrKort(true); // et nytt sted trenger en adresse, ellers blir været feil
      else if (data.valg === 'angre') { til('oversikt'); }
      else if (data.valg === 'navn') ut.textContent = 'Lagret.';
    }).catch(function (e) { ut.textContent = e.message; }).then(function () { Array.prototype.forEach.call(k, function (b) { b.disabled = false; }); });
  }
  $('b-antenne-nytt').addEventListener('click', function () { antenneSvar({ valg: 'nytt', navn: $('i-antenne-navn').value }, $('antenne-feil')); });
  $('b-antenne-byttet').addEventListener('click', function () { antenneSvar({ valg: 'byttet' }, $('antenne-feil')); });
  $('b-sted-navn').addEventListener('click', function () { antenneSvar({ valg: 'navn', navn: $('i-sted-navn').value }, $('sted-hjelp')); });
  $('b-sted-angre').addEventListener('click', function () { antenneSvar({ valg: 'angre' }, $('sted-hjelp')); });

  // ---------- Vintersjekk ----------
  function visVinter() {
    var d = new Date(), aar = d.getFullYear() - (d.getMonth() < 2 ? 1 : 0); // vinteren 2026 går fra september til februar
    $('vinterkort').hidden = !(s && s.godtatt && (d.getMonth() >= 8 || d.getMonth() < 2) && husket('vinter', 0) !== aar);
    $('vinterkort').setAttribute('data-aar', aar);
  }
  $('b-vinter').addEventListener('click', function () { husk('vinter', +$('vinterkort').getAttribute('data-aar')); $('vinterkort').hidden = true; });

  // ---------- Dvale om natten ----------
  function visDvale() {
    var p = $('dvale-tekst'), st = s && s.strom;
    if (!st || !(st.watt > 0) || !(st.har_spot || st.kr_norge_kwh > 0)) { p.hidden = true; return; }
    var timer = parseInt($('i-dvale').value, 10), kwh = st.watt * timer * 30 / 1000, pris = st.har_spot ? Math.max(0, st.kr_spot_kwh) : st.kr_norge_kwh;
    p.hidden = false;
    p.textContent = 'Sover antennen ' + timer + ' timer hver natt, sparer du omtrent ' + Math.round(kwh) + ' kWh, rundt ' + Math.round(kwh * pris) + ' kr i måneden. Anslaget bruker målt snittforbruk (' + Math.round(st.watt) + ' W). Forbruket om natten og i dvale kan avvike. Nettet er borte mens den sover, og programmet teller det som brudd. Dvale stilles inn i Starlink-appen.';
  }
  $('i-dvale').addEventListener('change', visDvale);

  // ---------- Beskjed om priser og kampanjer ----------
  function visPris() {
    var p = s && s.pris_nytt, ny = p && husket('pris', '') !== p.dato && !(p.til && new Date().toLocaleDateString('sv-SE') > p.til);
    $('priskort').hidden = !(s && s.godtatt && ny);
    if (ny) $('pris-tekst').textContent = p.tekst;
  }
  $('b-pris').addEventListener('click', function () { if (s && s.pris_nytt) husk('pris', s.pris_nytt.dato); $('priskort').hidden = true; });

  // ---------- Din adresse og været der ----------
  var token = '';
  function send(sti, data) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data) }).then(function (r) { if (!r.ok) throw new Error(window.vaktAvvist ? window.vaktAvvist(r.status) : 'Avvist (' + r.status + ')'); return r.json(); }); }
  var RETN = ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'];
  function visAdrKort(vis) {
    var hadde = !vis && $('adrkort').contains(document.activeElement);
    $('adrkort').hidden = !vis; $('minadr-treff').textContent = $('minadr-feil').textContent = '';
    if (vis === $('minadr-kart').hidden) window.vaktAapneKart('minadr-kart'); // kartet åpnes og lukkes sammen med kortet
    if (vis) { $('minadr-svar').textContent = 'Zoom inn og trykk på kartet der ' + ((s && s.nett || 'sl') === 'sl' ? 'antennen står.' : 'du er.'); $('adrkort').scrollIntoView({ block: 'center' }); $('minadr-svar').focus({ preventScroll: true }); }
    else if (hadde) $('b-adr').focus({ preventScroll: true }); // tastaturet mister ikke plassen sin
  }
  $('b-adr').addEventListener('click', function () { visAdrKort(true); });
  $('b-minadr-lukk').addEventListener('click', function () { visAdrKort(false); });
  $('b-adrmas').addEventListener('click', function () { $('adrmas').hidden = true; visAdrKort(true); });
  $('b-adrmas-nei').addEventListener('click', function () { husk('adrmas', Date.now()); $('adrmas').hidden = true; });
  $('b-minadr-fjern').addEventListener('click', function () { send('/api/min-adresse', { fjern: true }).then(function (r) { if (!r.ok) { $('minadr-feil').textContent = r.why || 'Stedet ble ikke fjernet. Prøv igjen.'; return; } $('i-minadr').value = ''; visAdrKort(false); }).catch(function (e) { $('minadr-feil').textContent = e.message; }); });
  function sok() {
    var ul = $('minadr-treff'), feil = $('minadr-feil'); ul.textContent = ''; feil.textContent = '';
    send('/api/adresse', { sok: $('i-minadr').value }).then(function (r) {
      if (!r.ok) { feil.textContent = r.why; return; }
      if (!r.treff.length) { feil.textContent = 'Fant ingen adresse. Prøv med gate, nummer og poststed, eller trykk på kartet.'; return; }
      r.treff.forEach(function (t) {
        var li = document.createElement('li'), b = document.createElement('button'); b.type = 'button'; b.textContent = t.navn + (t.gate && t.kommune ? ' (' + t.kommune + ')' : '');
        b.addEventListener('click', function () {
          send('/api/min-adresse', { navn: t.navn, gate: t.gate, kommune: t.kommune, lat: t.nlat, lon: t.nlon, postnr: t.postnr }).then(function (r2) {
            if (!r2.ok) { feil.textContent = r2.why; return; }
            ul.textContent = ''; visAdrKort(false); window.vaktPostnrMld(r2);
          }).catch(function (e) { feil.textContent = e.message; });
        });
        li.appendChild(b); ul.appendChild(li);
      });
    }).catch(function (e) { feil.textContent = e.message; });
  }
  $('b-minadr-sok').addEventListener('click', sok);
  $('i-minadr').addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); sok(); } });

  // Kalles av app.js hver gang værflisa tegnes. Med adresse vises tallene for akkurat det stedet.
  window.vaktMittVaer = function (st, h) {
    var m = st.mitt, a = m && m.adresse, x = m && m.timer && m.timer[0];
    $('b-adr').hidden = !st.kan_endre; $('b-adr').textContent = a ? 'Endre stedet' : 'Velg stedet ditt';
    $('b-minadr-fjern').hidden = !a;
    // Med adresse står stedet i overskriftene (bare på denne maskinen). Uten adresse spør vi om den, høyst hver 14. dag.
    $('v-linja-sted').textContent = a && a.gate ? 'Linja, målt nå i ' + a.gate : a && a.kommune ? 'Linja, målt nå i ' + a.kommune : 'Linja nå';
    $('del-linja').textContent = a && a.gate ? 'Linja akkurat nå i ' + a.gate : 'Linja akkurat nå';
    $('adrmas').hidden = !!a || !st.kan_endre || !st.godtatt || !$('adrkort').hidden || Date.now() - husket('adrmas', 0) < 14 * 86400000;
    $('v-vaer-sted').hidden = !a; $('v-vaer-mer').hidden = !x; $('timevaer').hidden = !x;
    // Fra en annen maskin på hjemmenettet kommer værtallene uten adressen (0.9.5): da vises været, ikke stedet.
    if (!a && !x) return;
    if (a) $('v-vaer-sted').textContent = window.vaktStedNavn(a) + (x ? '' : ' · ' + (m.feil || 'henter været …'));
    if (!x) return;
    window.vaerScene.sett(x);
    var ik = $('v-vaer-ikon'); ik.textContent = ''; if (x.sym) ik.appendChild(h.ikon(x.sym, x.vind));
    $('v-vaer').textContent = x.temp != null ? h.komma(x.temp) + ' °C' : '–';
    $('v-vaer-u').textContent = [x.sym ? h.tekst(x.sym) : '', x.nedbor != null ? h.komma(x.nedbor) + ' mm neste time' : ''].filter(Boolean).join(' · ') + '. Fra Meteorologisk institutt.';
    $('v-vaer-mer').textContent = [x.vind != null ? 'Vind ' + h.komma(x.vind) + ' m/s' + (x.retning != null ? ' fra ' + RETN[Math.round(x.retning / 45) % 8] : '') : '', x.kast != null ? 'kast ' + h.komma(x.kast) + ' m/s' : '', x.fukt != null ? 'fukt ' + Math.round(x.fukt) + ' %' : ''].filter(Boolean).join(' · ');
    var boks = $('timevaer'); boks.textContent = '';
    m.timer.slice(0, 12).forEach(function (t) {
      var d = document.createElement('div'); d.className = 'vt';
      var kl = document.createElement('span'); kl.textContent = new Date(t.t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit' });
      var tmp = document.createElement('b'); tmp.textContent = t.temp != null ? Math.round(t.temp) + '°' : '–';
      var mm = document.createElement('span'); mm.textContent = t.nedbor > 0 ? h.komma(t.nedbor) + ' mm' : '–';
      var v = document.createElement('span'); v.textContent = t.vind != null ? Math.round(t.vind) + ' m/s' : '';
      d.appendChild(kl); if (t.sym) d.appendChild(h.ikon(t.sym, t.vind)); d.appendChild(tmp); d.appendChild(mm); d.appendChild(v); boks.appendChild(d);
    });
  };

  // ---------- Været og antennen samlet: vises bare når det skjer noe ----------
  var serie = null;
  function tall(v, d) { return Number(v).toFixed(d == null ? 1 : d).replace('.', ','); }
  function slag(x) { var y = (x && x.sym) || ''; return /snow/.test(y) ? 'sno' : /sleet/.test(y) ? 'sludd' : /rain/.test(y) ? 'regn' : ''; }
  function sterkVind(x) { return !!x && (x.vind >= 10.8 || x.kast >= 17); }
  function klokke(t) { return new Date(t * 1000).toLocaleTimeString('nb-NO', { hour: '2-digit', minute: '2-digit' }); }
  // Tegningene i rutene: ikon, ring for prosent, kompasspil og en liten graf av de siste fem minuttene
  var IKON = {
    pc: 'M5 5h14v10H5zM2 19h20', globus: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M3 12h18M12 3c5 5 5 13 0 18M12 3c-5 5-5 13 0 18', satellitt: 'M10 9.5l4.5 4.5-3 3L7 12.5zM13 7l4-4 4 4-4 4zM3 17l4-4 4 4-4 4zM16 20a5 5 0 0 0 4-4',
    varsel: 'M6 17V11a6 6 0 0 1 12 0v6l2 1H4zM10 21h4', skjold: 'M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6zM9 12l2 2 4-4',
    varme: 'M4 16h16M8 12c-2-2 2-4 0-7M13 12c-2-2 2-4 0-7M18 12c-2-2 2-4 0-7M4 20h16', sno: 'M12 3v18M4 7.5l16 9M20 7.5l-16 9M9.5 4.5L12 7l2.5-2.5M9.5 19.5L12 17l2.5 2.5',
    strom: 'M13 3L5 14h6l-1 7 8-11h-6z', sikt: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6', trafikk: 'M8 4v16M4 16l4 4 4-4M16 20V4M12 8l4-4 4 4',
    parabol: 'M4 5c0 8 7 15 15 15zM11 13l6-6M17 3a4 4 0 0 1 4 4', kabel: 'M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4', temp: 'M10 14V5a2 2 0 0 1 4 0v9a4 4 0 1 1-4 0zM12 9v8',
    natt: 'M20 14A8 8 0 0 1 10 4a8 8 0 1 0 10 10z', oppd: 'M20 11a8 8 0 0 0-14-4L4 9M4 4v5h5M4 13a8 8 0 0 0 14 4l2-2M20 20v-5h-5', maaler: 'M4 18a9 9 0 1 1 16 0M12 15l4-6', klokke: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 7v5l3 2',
    puls: 'M2 12h5l2-6 4 12 3-6h6', bolge: 'M2 12c2-7 4-7 6 0s4 7 6 0 4-7 8 0', tap: 'M3 12h5M16 12h5M10 8l4 8M14 8l-4 8', ruter: 'M4 13h16v6H4zM8 16h.1M8 9a6 6 0 0 1 8 0M5 6a10 10 0 0 1 14 0',
    sted: 'M12 21s7-6 7-12a7 7 0 0 0-14 0c0 6 7 12 7 12zM12 7a2 2 0 1 0 0 4 2 2 0 0 0 0-4', draape: 'M12 3s6 7 6 11a6 6 0 0 1-12 0c0-4 6-11 6-11z', vind: 'M3 9h11a3 3 0 1 0-3-3M3 14h15a3 3 0 1 1-3 3M3 19h7', sol: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5L19 19M19 5l-1.5 1.5M6.5 17.5L5 19'
  };
  function svg(t, a) { var e = document.createElementNS('http://www.w3.org/2000/svg', t); Object.keys(a).forEach(function (k) { e.setAttribute(k, a[k]); }); return e; }
  function merke(kl, boks) { return svg('svg', { 'class': 'nf-merke ' + kl, viewBox: boks || '0 0 24 24', 'aria-hidden': 'true' }); }
  function ikon(n) { var e = merke('nf-ikon'); e.appendChild(svg('path', { d: IKON[n] || IKON.puls })); return e; }
  function ring(v) { var e = merke('nf-ring'); e.appendChild(svg('circle', { cx: 12, cy: 12, r: 9.5 })); e.appendChild(svg('circle', { cx: 12, cy: 12, r: 9.5, 'class': 'fylt', pathLength: 100, 'stroke-dasharray': Math.max(0, Math.min(100, v)) + ' 100', transform: 'rotate(-90 12 12)' })); return e; }
  function pil(gr) { var e = merke('nf-pil'); e.appendChild(svg('circle', { cx: 12, cy: 12, r: 9.5 })); e.appendChild(svg('path', { d: 'M12 4.5l3.5 13-3.5-2.5-3.5 2.5z', transform: 'rotate(' + Math.round(gr) + ' 12 12)' })); return e; }
  window.vaktTegn = { ikon: ikon, ring: ring };
  function minigraf(t) {
    var e = svg('svg', { 'class': 'nf-graf', viewBox: '0 0 100 30', preserveAspectRatio: 'none', 'aria-hidden': 'true' }), les = window.vaktSerie || function () { return []; };
    var a = les(t.graf, 300), b = t.graf2 ? les(t.graf2, 300) : [], hoy = Math.max.apply(null, a.concat(b, [1])), lav = t.graf2 || t.graf === 'jit' ? 0 : Math.min.apply(null, a.concat([hoy])) * 0.85;
    function linje(v) { return v.map(function (y, i) { return (i / (v.length - 1) * 100).toFixed(1) + ' ' + (28 - (y - lav) / (hoy - lav || 1) * 25).toFixed(1); }).join('L'); }
    if (a.length > 5) { e.appendChild(svg('path', { 'class': 'flate', d: 'M' + linje(a) + 'L100 30L0 30z' })); e.appendChild(svg('path', { d: 'M' + linje(a) })); }
    if (b.length > 5) e.appendChild(svg('path', { 'class': 'opp', d: 'M' + linje(b) }));
    return e;
  }
  function visVaerNaa() {
    if (!s) return;
    var kort = $('vaernaakort');
    if (s.fraLager) { kort.hidden = true; return; } // gamle tall er ikke «akkurat nå»
    if (kort.classList.contains('annen-fane')) return; // kortet ligger på en annen fane: ikke bygg det på nytt hvert annet sekund
    var na = Date.now() / 1000, egen = s.mitt && s.mitt.timer && s.mitt.timer.length ? s.mitt.timer : null, x = null, frem = [];
    if (egen) { x = egen[0]; frem = egen.slice(1); }
    else if (serie) {
      var v = serie.vaer || [], siste = v[v.length - 1];
      if (siste && siste.t > na - 7200) x = siste; // eldre vær er ikke «nå»
      frem = (serie.varsel || []).filter(function (t) { return t.t > na; }).slice(0, 12);
    }
    var d = s.lokal && s.lokal.dish, h = (s.lokal && s.lokal.hist) || {}, varsler = (d && d.varsler) || [], varmer = varsler.indexOf('is_heating') >= 0;
    var st = s.strom || {}, naa = s.naa || {}, punkter = (serie && (serie.siste || serie.punkter)) || [], p = punkter[punkter.length - 1];
    if (p && p.t < na - 300) p = null;
    var grupper = [], g;
    function gruppe(navn, merke) { g = { navn: navn, merke: merke, fliser: [] }; grupper.push(g); }
    function flis(navn, verdi, under, nivaa, tegn) { if (verdi != null && verdi !== '') g.fliser.push({ navn: navn, verdi: verdi, under: under || '', nivaa: nivaa || '', tegn: tegn || {} }); }
    function varighet(sek) { return sek >= 172800 ? Math.floor(sek / 86400) + ' døgn' : sek >= 3600 ? Math.floor(sek / 3600) + ' t' : Math.floor(sek / 60) + ' min'; }
    var RN = ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'];
    function kompass(gr) { return RN[Math.round((((gr % 360) + 360) % 360) / 45) % 8]; }

    if (d) {
      gruppe('Antennen', 'målt');
      var innst = { auto: 'Innstilling: automatisk', paa: 'Innstilling: alltid på', av: 'Slått av i Starlink-appen' }[d.smelting] || '';
      flis('Snøsmelting', varmer ? 'Varmer nå' : 'Av nå', innst, !varmer && d.smelting === 'av' ? 'middels' : '', { ikon: varmer ? 'varme' : 'sno' });
      if (h.watt > 0) flis('Strøm', Math.round(h.watt) + ' W', 'Siste kvarter' + (h.watt_maks > h.watt ? ', topp ' + Math.round(h.watt_maks) + ' W' : '') + (st.watt_uten > 0 ? ' · uten varme ca. ' + Math.round(st.watt_uten) + ' W' : ''), '', { ikon: 'strom', graf: 'watt' });
      flis('Sikt', d.hindret_naa ? 'Noe i veien' : 'Fri nå', d.hindring != null ? 'Hindret ' + tall(d.hindring, 2) + ' % av tiden' : '', d.hindret_naa ? 'middels' : '', { ikon: 'sikt' });
      if (d.signal > 0) flis('Signal', Math.round(d.signal) + ' %', d.signal_lavt ? 'Lavt over tid' : 'Antennens eget mål', d.signal_lavt ? 'daarlig' : '', { ring: d.signal });
      if (s.ser_bruk !== false) flis('Trafikk', tall(d.ned || 0) + ' / ' + tall(d.opp || 0), 'Mbit/s ned / opp akkurat nå', '', { ikon: 'trafikk', graf: 'ned', graf2: 'opp' });
      if (d.pop_ping > 0) flis('Til Starlink-punktet', Math.round(d.pop_ping) + ' ms', 'Antennens egen ping' + (d.pop_tap > 0 ? ' · ' + tall(d.pop_tap) + ' % tap' : ''), '', { ikon: 'parabol', graf: 'pop' });
      if (d.retning) flis('Peker mot', kompass(d.asimut), Math.round((d.asimut + 360) % 360) + '° · ' + Math.round(d.hoyde) + '° over horisonten' + (d.helning ? ' · helning ' + Math.round(d.helning) + '°' : ''), '', { pil: d.asimut });
      if (d.kabel > 0) flis('Kabel', d.kabel >= 1000 ? tall(d.kabel / 1000, d.kabel % 1000 ? 1 : 0) + ' Gbit/s' : d.kabel + ' Mbit/s', 'Antennen til ruteren', d.kabel < 1000 ? 'middels' : '', { ikon: 'kabel' });
      var varm = varsler.some(function (v) { return /thermal/.test(v); });
      flis('Temperatur i antennen', varm ? 'For varm' : 'Normal', '', varm ? 'daarlig' : '', { ikon: 'temp' });
      if (d.smelting) flis('Strømsparing om natta', d.stromspar ? 'På' : 'Av', 'Valgt i Starlink-appen', '', { ikon: 'natt' });
      flis('Oppdatering', d.oppd ? d.oppd : 'Ingen venter', d.oppd_omstart ? 'Omstart kl. ' + klokke(d.oppd_omstart) : '', '', { ikon: 'oppd' });
      if (d.strup_ned || d.strup_opp) flis('Fartsgrense', 'Ja', d.strup_ned || d.strup_opp, 'middels', { ikon: 'maaler' });
      if (d.oppe > 0) flis('Oppetid', varighet(d.oppe), d.sw ? 'Programvare ' + d.sw : '', '', { ikon: 'klokke' });
    }

    gruppe('Linja', 'målt');
    if (naa.A > 0) flis('Ping', Math.round(naa.A) + ' ms', 'Siste måling mot 1.1.1.1', '', { ikon: 'puls', graf: 'a' });
    if (p) { flis('Jitter', tall(p.j || 0) + ' ms', 'Siste minutt', '', { ikon: 'bolge', graf: 'jit' }); flis('Pakketap', tall(p.l || 0) + ' %', 'Siste minutt', '', { ikon: 'tap' }); if (p.rn && p.r > 0) flis('Ruteren', tall(p.r) + ' ms', 'Svartid hjemme', '', { ikon: 'ruter' }); }
    var pop = s.status && s.status.pop;
    if (pop) flis('Ut på nettet i', pop.navn || pop.kode, '', '', { ikon: 'sted' });

    if (x) {
      gruppe(egen ? 'Været hos deg' : 'Været på stedet ditt', 'varsel');
      if (x.temp != null) flis('Temperatur', tall(x.temp) + ' °C', '', '', { ikon: 'temp' });
      if (x.nedbor != null) flis('Nedbør', tall(x.nedbor) + ' mm', { sno: 'Snø', sludd: 'Sludd', regn: 'Regn', '': 'Neste time' }[slag(x)], '', { ikon: slag(x) === 'sno' ? 'sno' : 'draape' });
      if (x.vind != null) flis('Vind', tall(x.vind) + ' m/s', (x.retning != null ? 'Fra ' + kompass(x.retning) : '') + (x.kast != null ? ' · kast ' + tall(x.kast) + ' m/s' : ''), Math.max(x.vind, x.kast || 0) >= 27 ? 'daarlig' : sterkVind(x) ? 'middels' : '', { ikon: 'vind' });
      if (x.fukt != null) flis('Luftfuktighet', Math.round(x.fukt) + ' %', '', '', { ring: x.fukt });
      var sv = serie && serie.vaer && serie.vaer[serie.vaer.length - 1];
      if (sv && sv.kp != null) flis('Kp', tall(sv.kp), sv.kp >= 5 ? 'Geomagnetisk storm' : 'Romværet er rolig', sv.kp >= 5 ? 'middels' : '', { ikon: 'sol' });
      var n = slag(x), snoSenere = n !== 'sno' && n !== 'sludd' && frem.filter(function (t) { return slag(t) === 'sno' || slag(t) === 'sludd'; })[0];
      var vindSenere = !sterkVind(x) && frem.filter(sterkVind)[0];
      if (snoSenere) flis('Senere', slag(snoSenere) === 'sno' ? 'Snø' : 'Sludd', 'Fra ca. kl. ' + klokke(snoSenere.t), '', { ikon: 'sno' });
      if (vindSenere) flis('Senere', 'Mer vind', tall(vindSenere.vind) + ' m/s fra ca. kl. ' + klokke(vindSenere.t), '', { ikon: 'vind' });
    }

    var tittel = 'Akkurat nå', nb = slag(x);
    if (naa.Brudd) tittel += ': linja er nede';
    else if (nb === 'sno') tittel += ': det snør' + (sterkVind(x) ? ' og blåser mye' : '');
    else if (nb === 'sludd') tittel += ': det sludder';
    else if (varmer) tittel += ': antennen smelter snø';
    else if (sterkVind(x)) tittel += ': mye vind';

    // Fra 0.9.4 ligger antennen og linja i hver sin del på forsiden. Bare været står igjen i dette kortet.
    var boks = $('vaernaa-boks'), egne = { Antennen: $('antnaa-boks'), Linja: $('linjanaa-boks') }; boks.textContent = ''; egne.Antennen.textContent = ''; egne.Linja.textContent = '';
    grupper.forEach(function (gr) {
      if (!gr.fliser.length) return;
      var o = document.createElement('h3'), m = document.createElement('small'), rute = document.createElement('div');
      o.textContent = gr.navn + ' '; m.textContent = gr.merke; o.appendChild(m); rute.className = 'naarute';
      gr.fliser.sort(function (q, w) { return (w.tegn.graf ? 1 : 0) - (q.tegn.graf ? 1 : 0); }); // de med graf først
      gr.fliser.forEach(function (f) {
        var c = document.createElement('div'), a = document.createElement('span'), b = document.createElement('b'), u = document.createElement('small');
        c.className = 'naaflis ' + f.nivaa + (f.tegn.graf ? ' stor' : ''); a.textContent = f.navn; b.textContent = f.verdi; u.textContent = f.under;
        var tegning = f.tegn.ring != null ? ring(f.tegn.ring) : f.tegn.pil != null ? pil(f.tegn.pil) : ikon(f.tegn.ikon);
        c.appendChild(tegning); c.appendChild(a); c.appendChild(b); c.appendChild(u); if (f.tegn.graf) c.appendChild(minigraf(f.tegn)); rute.appendChild(c);
      });
      if (egne[gr.navn]) egne[gr.navn].appendChild(rute); else { boks.appendChild(o); boks.appendChild(rute); }
    });
    kort.hidden = !boks.childNodes.length;
    $('antnaakort').hidden = !egne.Antennen.childNodes.length; $('linjanaakort').hidden = !egne.Linja.childNodes.length;
    $('vaernaa-tittel').textContent = tittel;
    var annet = ((s.status && s.status.nett) || s.nett || 'sl') !== 'sl' && !d; // fiber og annet nett har ingen antenne å savne
    $('vaernaa-kilde').textContent = 'Været er varsel fra Meteorologisk institutt.' + (d || annet ? '' : ' Antennen svarer ikke, så tallene derfra mangler.');
  }
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; visVaerNaa(); });

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token;
    $('kodekort').hidden = !(s.trenger_kode && !e.detail.token);
    var feil = !!(s.status && s.status.oppd_feil && !s.status.oppd_server); // feil i fila fra serveren: da skal ingen lastes ned for hånd
    $('oppd-last').hidden = !feil; $('nv-last').hidden = !feil;
    visFlyttet(); visAntenne(); visVinter(); visDvale(); visPris(); visVaerNaa();
  });
})();
