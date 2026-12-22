// Starlink-vakt 0.9.0: Wi-Fi-strekene, Wi-Fi-boksen under «Nettet mitt» og oppdateringsknappen ved versjonsnummeret.
// Alt leses fra statusen programmet alt lager. Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); }, s = null, token = '';
  function el(t, kl, tx) { var e = document.createElement(t); if (kl) e.className = kl; if (tx != null) e.textContent = tx; return e; }
  function nivaa(p) { return window.vaktGrense && window.vaktGrense.wifi ? window.vaktGrense.wifi(p) : p >= 60 ? 'godt' : p >= 40 ? 'middels' : 'daarlig'; }

  // Fire streker: én for hver påbegynte fjerdedel av signalet
  window.vaktStreker = function (p) {
    var x = el('span', 'streker ' + nivaa(p)); x.setAttribute('aria-hidden', 'true');
    for (var i = 0; i < 4; i++) x.appendChild(el('u', p > i * 25 ? 'paa' : ''));
    return x;
  };

  // ---------- Wi-Fi under «Nettet mitt» ----------
  function raad(w, f) {
    var ut = [];
    if (w.signal < 40) ut.push('Signalet er svakt. Flytt deg nærmere ruteren, eller sett et meshpunkt halvveis.');
    if (w.baand === '2,4 GHz') ut.push('Du er på 2,4 GHz. Det rekker langt, men er tregere og deles med naboene. I samme rom som ruteren er 5 GHz som regel raskere.');
    else if (w.baand && w.signal < 60) ut.push(w.baand + ' er raskt, men rekker kortere enn 2,4 GHz.');
    if (w.fart && f && f.ned > 0 && w.fart * 0.6 < f.ned) ut.push('I praksis får du gjerne rundt 60 % av koblingsfarten, altså omtrent ' + Math.round(w.fart * 0.6) + ' Mbit/s. Linja har gitt ' + Math.round(f.ned) + ' på det siste, så Wi-Fi kan være det som bremser.');
    return ut.join(' ');
  }
  var sum = '';
  function visWifi() {
    var l = s.lokal || {}, w = l.wifi, b = $('wifi-boks'); b.hidden = !(w && w.signal) || l.paa === false; if (b.hidden) return;
    var r = [['Bånd', w.baand || 'Ikke oppgitt'], ['Kanal', w.kanal ? String(w.kanal) : 'Ikke oppgitt'], ['Type', w.gen ? 'Wi-Fi ' + w.gen : 'Ikke oppgitt'], ['Koblingsfart ned', w.fart ? w.fart + ' Mbit/s' : 'Ikke oppgitt']];
    if (w.fart_ut) r.push(['Koblingsfart opp', w.fart_ut + ' Mbit/s']);
    if (l.ruter_ms > 0) r.push(['Svartid til ruteren', l.ruter_ms.toFixed(1).replace('.', ',') + ' ms']);
    var t = raad(w, s.fart7), ny = JSON.stringify([w.signal, r, t]); if (ny === sum) return; sum = ny;
    $('wifi-tegn').textContent = ''; $('wifi-tegn').appendChild(window.vaktStreker(w.signal));
    $('wifi-signal').textContent = 'Wi-Fi ' + w.signal + ' %'; $('wifi-dom').textContent = { godt: 'Godt signal', middels: 'Brukbart signal', daarlig: 'Svakt signal' }[nivaa(w.signal)] || '';
    var d = $('wifi-rader'); d.textContent = ''; r.forEach(function (x) { var q = el('div'); q.appendChild(el('dt', '', x[0])); q.appendChild(el('dd', '', x[1])); d.appendChild(q); });
    $('wifi-raad').textContent = t;
  }

  // ---------- Oppdatering ved versjonsnummeret ----------
  // Ett trykk ser etter. Finnes det en ny versjon, står den på knappen, og neste trykk installerer den. Er automatisk
  // oppdatering på, installeres den med en gang.
  var trykket = 0, foer = '';
  function visOppd() {
    var st = s.status || {}, k = $('b-side-oppd'), t = $('side-oppd'), nr = st.ny_nr, tekst = st.oppd_tekst || '';
    k.hidden = !s.kan_endre;
    var leter = trykket && Date.now() - trykket < 25000 && (tekst === foer && Date.now() - trykket < 4000 || tekst === 'Ser etter oppdatering …');
    k.disabled = !!leter; k.textContent = leter ? 'Ser etter …' : nr ? 'Oppdater til ' + st.ny_versjon : 'Se etter oppdatering'; k.className = 'side-oppd' + (nr && !leter ? ' pri' : '');
    t.hidden = !trykket || !!leter || !tekst; t.textContent = t.hidden ? '' : tekst;
  }
  $('b-side-oppd').addEventListener('click', function () {
    var st = (s && s.status) || {}, nr = st.ny_nr; trykket = Date.now(); foer = st.oppd_tekst || ''; this.disabled = true;
    fetch(nr ? '/api/installer' : '/api/oppdater', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(nr ? { nr: nr } : {}) })
      .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
      .then(function (r) { if (r && r.ok === false) throw new Error(r.why || ''); })
      .catch(function (e) { trykket = 0; $('b-side-oppd').disabled = false; $('side-oppd').hidden = false; $('side-oppd').textContent = 'Fikk ikke gjort det nå. Prøv igjen.' + (e.message && !/^\d+$/.test(e.message) ? ' ' + e.message : ''); });
  });

  document.addEventListener('vakt-status', function (e) { s = e.detail.s; token = e.detail.token || token; visWifi(); visOppd(); });
})();
