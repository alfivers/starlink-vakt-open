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
      .then(function (r) { if (!r.ok) throw new Error('Koden virker ikke lenger. Lag en ny på Pi-en.'); return r.json(); })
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
    $('flyttkort').hidden = !(s && s.godtatt && s.kan_endre && husket('bobil', false) && t && s.lokal.dish.oppe < 6 * 3600 && Math.abs(t - husket('flytt-sett', 0)) > 900);
  }
  function settFlyttet() { husk('flytt-sett', oppstart()); $('flyttkort').hidden = true; }
  $('b-flytt-ja').addEventListener('click', function () { settFlyttet(); til('innstillinger'); var g = $('i-postnr') && $('i-postnr').closest('details'); if (g) g.open = true; var a = $('i-adr'); if (a) a.focus(); });
  $('b-flytt-nei').addEventListener('click', settFlyttet);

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
    if (!st || !(st.watt > 0) || !(st.kr_spot_kwh > 0 || st.kr_norge_kwh > 0)) { p.hidden = true; return; }
    var timer = parseInt($('i-dvale').value, 10), kwh = st.watt * timer * 30 / 1000, pris = st.kr_spot_kwh > 0 ? st.kr_spot_kwh : st.kr_norge_kwh;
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
  function send(sti, data) { return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data) }).then(function (r) { if (!r.ok) throw new Error('Avvist (' + r.status + ')'); return r.json(); }); }
  var RETN = ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'];
  function visAdrKort(vis) { $('adrkort').hidden = !vis; if (vis) { $('adrkort').scrollIntoView({ block: 'center' }); $('i-minadr').focus(); } }
  $('b-adr').addEventListener('click', function () { visAdrKort(true); });
  $('b-minadr-lukk').addEventListener('click', function () { visAdrKort(false); });
  $('b-minadr-fjern').addEventListener('click', function () { send('/api/min-adresse', { fjern: true }).then(function () { $('i-minadr').value = ''; visAdrKort(false); }).catch(function (e) { $('minadr-feil').textContent = e.message; }); });
  function sok() {
    var ul = $('minadr-treff'), feil = $('minadr-feil'); ul.textContent = ''; feil.textContent = '';
    send('/api/adresse', { sok: $('i-minadr').value }).then(function (r) {
      if (!r.ok) { feil.textContent = r.why; return; }
      if (!r.treff.length) { feil.textContent = 'Fant ingen adresse. Prøv med gate, nummer og poststed.'; return; }
      r.treff.forEach(function (t) {
        var li = document.createElement('li'), b = document.createElement('button'); b.type = 'button'; b.textContent = t.navn + (t.kommune ? ' (' + t.kommune + ')' : '');
        b.addEventListener('click', function () {
          send('/api/min-adresse', { navn: t.navn, gate: t.gate, kommune: t.kommune, lat: t.nlat, lon: t.nlon, postnr: t.postnr }).then(function (r2) {
            if (!r2.ok) { feil.textContent = r2.why; return; }
            ul.textContent = ''; visAdrKort(false);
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
    $('b-adr').hidden = !st.kan_endre; $('b-adr').textContent = a ? 'Endre adresse' : 'Legg inn adressen din';
    $('b-minadr-fjern').hidden = !a;
    $('v-linja-sted').textContent = a && a.kommune ? 'Linja nå i ' + a.kommune : 'Linja nå';
    $('v-vaer-sted').hidden = !a; $('v-vaer-mer').hidden = !x; $('timevaer').hidden = !x;
    if (!a) return;
    $('v-vaer-sted').textContent = a.gate + ', ' + a.kommune + (x ? '' : ' · ' + (m.feil || 'henter været …'));
    if (!x) return;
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
  function visVaerNaa() {
    if (!s) return;
    var kort = $('vaernaakort');
    if (s.fraLager) { kort.hidden = true; return; } // gamle tall er ikke «akkurat nå»
    var na = Date.now() / 1000, egen = s.mitt && s.mitt.timer && s.mitt.timer.length ? s.mitt.timer : null, x = null, frem = [];
    if (egen) { x = egen[0]; frem = egen.slice(1); }
    else if (serie) {
      var v = serie.vaer || [], siste = v[v.length - 1];
      if (siste && siste.t > na - 7200) x = siste; // eldre vær er ikke «nå»
      frem = (serie.varsel || []).filter(function (t) { return t.t > na; }).slice(0, 12);
    }
    var d = s.lokal && s.lokal.dish, h = (s.lokal && s.lokal.hist) || {}, varsler = (d && d.varsler) || [], varmer = varsler.indexOf('is_heating') >= 0;
    var st = s.strom || {}, naa = s.naa || {}, punkter = (serie && serie.punkter) || [], p = punkter[punkter.length - 1];
    if (p && p.t < na - 300) p = null;
    var grupper = [], g;
    function gruppe(navn, merke) { g = { navn: navn, merke: merke, fliser: [] }; grupper.push(g); }
    function flis(navn, verdi, under, nivaa) { if (verdi != null && verdi !== '') g.fliser.push({ navn: navn, verdi: verdi, under: under || '', nivaa: nivaa || '' }); }
    function varighet(sek) { return sek >= 172800 ? Math.floor(sek / 86400) + ' døgn' : sek >= 3600 ? Math.floor(sek / 3600) + ' t' : Math.floor(sek / 60) + ' min'; }
    var RN = ['nord', 'nordøst', 'øst', 'sørøst', 'sør', 'sørvest', 'vest', 'nordvest'];
    function kompass(gr) { return RN[Math.round((((gr % 360) + 360) % 360) / 45) % 8]; }

    if (d) {
      gruppe('Antennen', 'målt');
      var innst = { auto: 'Innstilling: automatisk', paa: 'Innstilling: alltid på', av: 'Slått av i Starlink-appen' }[d.smelting] || '';
      flis('Snøsmelting', varmer ? 'Varmer nå' : 'Av nå', innst, varmer ? 'middels' : d.smelting === 'av' ? 'daarlig' : '');
      if (h.watt > 0) flis('Strøm', Math.round(h.watt) + ' W', 'Siste kvarter' + (h.watt_maks > h.watt ? ', topp ' + Math.round(h.watt_maks) + ' W' : '') + (st.watt_uten > 0 ? ' · uten varme ca. ' + Math.round(st.watt_uten) + ' W' : ''));
      flis('Sikt', d.hindret_naa ? 'Noe i veien' : 'Fri nå', d.hindring != null ? 'Hindret ' + tall(d.hindring, 2) + ' % av tiden' : '', d.hindret_naa ? 'daarlig' : '');
      if (d.signal > 0) flis('Signal', Math.round(d.signal) + ' %', d.signal_lavt ? 'Lavt over tid' : 'Antennens eget mål', d.signal_lavt ? 'daarlig' : '');
      flis('Trafikk', tall(d.ned || 0) + ' / ' + tall(d.opp || 0), 'Mbit/s ned / opp akkurat nå');
      if (d.pop_ping > 0) flis('Til Starlink-punktet', Math.round(d.pop_ping) + ' ms', 'Antennens egen ping' + (d.pop_tap > 0 ? ' · ' + tall(d.pop_tap) + ' % tap' : ''));
      if (d.retning) flis('Peker mot', kompass(d.asimut), Math.round((d.asimut + 360) % 360) + '° · ' + Math.round(d.hoyde) + '° over horisonten' + (d.helning ? ' · helning ' + Math.round(d.helning) + '°' : ''));
      if (d.gps_sat > 0) flis('GPS', d.gps_sat + ' satellitter', d.gps_ok ? 'Posisjonen er funnet' : 'Ikke funnet ennå');
      if (d.kabel > 0) flis('Kabel', d.kabel >= 1000 ? tall(d.kabel / 1000, 0) + ' Gbit/s' : d.kabel + ' Mbit/s', 'Antennen til ruteren', d.kabel < 1000 ? 'middels' : '');
      var varm = varsler.some(function (v) { return /thermal/.test(v); });
      flis('Temperatur i antennen', varm ? 'For varm' : 'Normal', '', varm ? 'daarlig' : '');
      if (d.smelting) flis('Strømsparing om natta', d.stromspar ? 'På' : 'Av', 'Valgt i Starlink-appen');
      flis('Oppdatering', d.oppd ? d.oppd : 'Ingen venter', d.oppd_omstart ? 'Omstart kl. ' + klokke(d.oppd_omstart) : '');
      if (d.strup_ned || d.strup_opp) flis('Fartsgrense', 'Ja', d.strup_ned || d.strup_opp, 'middels');
      if (d.oppe > 0) flis('Oppetid', varighet(d.oppe), d.sw ? 'Programvare ' + d.sw : '');
    }

    gruppe('Linja', 'målt');
    if (naa.A > 0) flis('Ping', Math.round(naa.A) + ' ms', 'Siste måling mot 1.1.1.1');
    if (p) { flis('Jitter', tall(p.j || 0) + ' ms', 'Siste minutt'); flis('Pakketap', tall(p.l || 0) + ' %', 'Siste minutt', p.l >= 1 ? 'middels' : ''); if (p.rn && p.r > 0) flis('Ruteren', tall(p.r) + ' ms', 'Svartid hjemme'); }
    var pop = s.status && s.status.pop;
    if (pop) flis('Ut på nettet i', pop.navn || pop.kode, '');

    if (x) {
      gruppe(egen ? 'Været hos deg' : 'Været på stedet ditt', 'varsel');
      if (x.temp != null) flis('Temperatur', tall(x.temp) + ' °C', '');
      if (x.nedbor != null) flis('Nedbør', tall(x.nedbor) + ' mm', { sno: 'Snø', sludd: 'Sludd', regn: 'Regn', '': 'Neste time' }[slag(x)]);
      if (x.vind != null) flis('Vind', tall(x.vind) + ' m/s', (x.retning != null ? 'Fra ' + kompass(x.retning) : '') + (x.kast != null ? ' · kast ' + tall(x.kast) + ' m/s' : ''), Math.max(x.vind, x.kast || 0) >= 27 ? 'daarlig' : sterkVind(x) ? 'middels' : '');
      if (x.fukt != null) flis('Luftfuktighet', Math.round(x.fukt) + ' %', '');
      var sv = serie && serie.vaer && serie.vaer[serie.vaer.length - 1];
      if (sv && sv.kp != null) flis('Kp', tall(sv.kp), sv.kp >= 5 ? 'Geomagnetisk storm' : 'Romværet er rolig', sv.kp >= 5 ? 'middels' : '');
      var n = slag(x), snoSenere = n !== 'sno' && n !== 'sludd' && frem.filter(function (t) { return slag(t) === 'sno' || slag(t) === 'sludd'; })[0];
      var vindSenere = !sterkVind(x) && frem.filter(sterkVind)[0];
      if (snoSenere) flis('Senere', slag(snoSenere) === 'sno' ? 'Snø' : 'Sludd', 'Fra ca. kl. ' + klokke(snoSenere.t));
      if (vindSenere) flis('Senere', 'Mer vind', tall(vindSenere.vind) + ' m/s fra ca. kl. ' + klokke(vindSenere.t));
    }

    var tittel = 'Akkurat nå', nb = slag(x);
    if (naa.Brudd) tittel += ': linja er nede';
    else if (nb === 'sno') tittel += ': det snør' + (sterkVind(x) ? ' og blåser mye' : '');
    else if (nb === 'sludd') tittel += ': det sludder';
    else if (varmer) tittel += ': antennen smelter snø';
    else if (sterkVind(x)) tittel += ': mye vind';

    var boks = $('vaernaa-boks'); boks.textContent = '';
    grupper.forEach(function (gr) {
      if (!gr.fliser.length) return;
      var o = document.createElement('h3'), m = document.createElement('small'), rute = document.createElement('div');
      o.textContent = gr.navn + ' '; m.textContent = gr.merke; o.appendChild(m); rute.className = 'naarute';
      gr.fliser.forEach(function (f) {
        var c = document.createElement('div'), a = document.createElement('span'), b = document.createElement('b'), u = document.createElement('small');
        c.className = 'naaflis ' + f.nivaa; a.textContent = f.navn; b.textContent = f.verdi; u.textContent = f.under;
        c.appendChild(a); c.appendChild(b); c.appendChild(u); rute.appendChild(c);
      });
      boks.appendChild(o); boks.appendChild(rute);
    });
    kort.hidden = !boks.childNodes.length;
    $('vaernaa-tittel').textContent = tittel;
    $('vaernaa-kilde').textContent = '«Målt» kommer fra antennen og pingen din. «Varsel» er fra Meteorologisk institutt.' + (d ? '' : ' Antennen svarer ikke, så tallene derfra mangler.');
  }
  document.addEventListener('vakt-serie', function (e) { serie = e.detail; visVaerNaa(); });

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token;
    $('kodekort').hidden = !(s.trenger_kode && !e.detail.token);
    var feil = !!(s.status && s.status.oppd_feil);
    $('oppd-last').hidden = !feil; $('nv-last').hidden = !feil;
    visFlyttet(); visVinter(); visDvale(); visPris(); visVaerNaa();
  });
})();
