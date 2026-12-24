// Starlink-vakt 0.8.6: antennens selvsjekk. Viser hva antennen selv melder om delene sine, og forklarer det.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function varighet(sek) { return sek >= 172800 ? Math.floor(sek / 86400) + ' døgn' : sek >= 3600 ? Math.floor(sek / 3600) + ' t ' + Math.floor(sek % 3600 / 60) + ' min' : sek >= 60 ? Math.floor(sek / 60) + ' min' + (sek % 60 ? ' ' + sek % 60 + ' sek' : '') : sek + ' sek'; }
  var DELER = [['rf', 'Radio (RF)', 'Senderen og mottakeren mot satellittene'],
    ['scp', 'SCP', 'Intern del i antennen'], ['xphy', 'XPHY', 'Intern del i antennen'], ['aap', 'AAP', 'Intern del i antennen']];
  var STEG = [['rf', 'Radioen klar'], ['gps', 'GPS funnet'], ['nett', 'Inne på Starlink-nettet'], ['svar', 'Første svar'], ['stabil', 'Stabil forbindelse']];
  var LAND = { NO: 'Norge', SE: 'Sverige', DK: 'Danmark', FI: 'Finland' };

  function visSelvsjekk(d) {
    var har = !!(d && (d.klar || d.start || d.api || d.land));
    $('selvkort').hidden = !har; $('f-selv').hidden = !(har && d.klar); if (!har) return;
    var ul = $('selv-deler'), nei = []; ul.textContent = '';
    if (d.klar) DELER.forEach(function (x) {
      var ok = !!d.klar[x[0]], li = el('li', ok ? '' : 'ikke'); if (!ok) nei.push(x[1]);
      li.appendChild(el('i', '', ok ? '✓' : '–')); li.appendChild(el('b', '', x[1])); li.appendChild(el('span', '', (ok ? 'Klar' : 'Ikke klar') + ' · ' + x[2])); ul.appendChild(li);
    });
    $('selv-dom').textContent = !d.klar ? 'Antennen melder ikke hvilke deler som er klare.' : !nei.length ? 'Alle fire deler er klare.'
      : d.aarsak ? 'Ikke klar ennå: ' + nei.join(', ') + '.' : 'Antennen melder ikke klar for ' + nei.join(', ') + ', men den har kontakt med Starlink.';
    $('v-selv').textContent = nei.length ? 'Ikke alt er klart' : 'Alt klart'; $('v-selv').className = !nei.length ? 'godt' : d.aarsak ? 'middels' : '';
    $('v-selv-u').textContent = nei.length ? 'Ikke klar: ' + nei.join(', ') : d.oppe > 0 ? 'Har stått på i ' + varighet(d.oppe) : 'Radio og andre deler virker';
    $('selv-raad').textContent = !nei.length ? '' : d.oppe < 900 ? 'Antennen startet nylig. Gi den et kvarter.' : d.aarsak ? 'Varer det over en halv time, start antennen på nytt i Starlink-appen. Hjelper ikke det, kontakt Starlink.' : 'Du trenger ikke gjøre noe så lenge nettet virker.';

    var st = $('selv-start'), t = d.start || {}, steg = STEG.filter(function (x) { return t[x[0]] > 0; }).sort(function (a, b) { return t[a[0]] - t[b[0]]; });
    $('selv-startboks').hidden = !steg.length; st.textContent = '';
    steg.forEach(function (x) { var li = el('li'); li.appendChild(el('b', '', x[1])); li.appendChild(el('span', '', 'etter ' + varighet(t[x[0]]))); st.appendChild(li); });

    var om = $('selv-om'); om.textContent = '';
    [['Modell', d.hw], ['Programvare', d.sw], ['API-versjon', d.api], ['Land', d.land && (LAND[d.land] ? LAND[d.land] + ' (' + d.land + ')' : d.land)], ['Oppetid', d.oppe > 0 && varighet(d.oppe)],
      ['Oppdaterer seg', d.oppd_kl > 0 && 'Etter kl. ' + (d.oppd_kl < 10 ? '0' : '') + d.oppd_kl + ', slik antennen oppgir det'], ['Venter med oppdatering', d.oppd_vent && 'Ja, i tre dager'],
      ['Startet i alt', d.starter > 0 && d.starter + (d.starter === 1 ? ' gang' : ' ganger')], ['Signal', d.signal > 0 && Math.round(d.signal) + ' %'],
      ['Temperatur', (d.varsler || []).some(function (v) { return /thermal/.test(v); }) ? 'For varm' : 'Normal'],
      ['Plassering (GPS)', d.gps_ok ? 'Funnet' + (d.gps_sat ? ', ' + d.gps_sat + ' satellitter' : '') : 'Ikke funnet']
    ].forEach(function (x) { if (!x[1]) return; var li = el('li'); li.appendChild(el('b', '', x[0])); li.appendChild(el('span', '', String(x[1]))); om.appendChild(li); });
  }
  document.addEventListener('vakt-status', function (e) { var s = e.detail.s, st = s.status || {}, nett = st.nett || s.nett || 'sl'; visSelvsjekk(s.lokal && nett === 'sl' ? s.lokal.dish : null); });
})();
