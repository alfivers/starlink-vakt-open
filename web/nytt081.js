// Starlink-vakt 0.8.1: det som er vanlig for deg, topper og merker i pinggrafen, IPv4 mot IPv6, og krasjrapporten.
// Tekst settes alltid med textContent, aldri som HTML.
'use strict';
(function () {
  var $ = function (id) { return document.getElementById(id); };
  function el(navn, klasse, tekst) { var e = document.createElement(navn); if (klasse) e.className = klasse; if (tekst != null) e.textContent = tekst; return e; }
  function tall(n, d) { return Number(n || 0).toLocaleString('nb-NO', { maximumFractionDigits: d == null ? 1 : d }); }
  function dato(t) { return new Date(t * 1000).toLocaleString('nb-NO', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }); }
  function to(n) { return String(n).padStart(2, '0'); }
  function iDag(t) { var d = new Date(t * 1000); return d.getFullYear() + '-' + to(d.getMonth() + 1) + '-' + to(d.getDate()) + 'T' + to(d.getHours()) + ':' + to(d.getMinutes()); }
  var token = '', kanEndre = false, krasjHentet = false, sistMerker = '';
  function post(sti, data) {
    return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data) })
      .then(function (r) { if (!r.ok) throw new Error(window.vaktAvvist ? window.vaktAvvist(r.status) : 'Avvist (' + r.status + ')'); return r.json(); });
  }

  // ---------- Lag i pinggrafen. app.js kaller disse når grafen tegnes ----------
  // i er det tegningen trenger: g (lerretet), A (aksene), s (fra og til), farge, p (punktene), serie og bw (bredden på ett punkt).
  window.vaktLag = {
    bak: function (i) { // under linjene: det vanlige området og tiden på en annen linje
      var n = i.serie.normalt, g = i.g, A = i.A;
      if (i.normalt && n && n.fra) {
        g.save(); g.globalAlpha = 0.13; g.fillStyle = i.farge.ned;
        for (var t = Math.floor(i.s[0] / 3600) * 3600; t < i.s[1]; t += 3600) {
          var h = new Date(t * 1000).getHours(), til = n.til[h];
          if (!(til > 0)) continue;
          var x0 = Math.max(A.x(t), A.v), x1 = Math.min(A.x(t + 3600), A.v + A.w), y0 = A.y(til);
          if (x1 > x0) g.fillRect(x0, y0, x1 - x0, Math.max(2, A.y(n.fra[h]) - y0));
        }
        g.restore();
      }
      g.save(); g.globalAlpha = 0.16; g.fillStyle = i.farge.tekst;
      i.p.forEach(function (m) { if (m.al) g.fillRect(A.x(m.t), A.o, i.bw + 0.5, A.h); });
      g.restore();
    },
    foran: function (i) { // over linjene: de tregeste pingene og merkene
      var g = i.g, A = i.A;
      if (i.topper) {
        g.fillStyle = i.farge.o;
        i.p.forEach(function (m) {
          if (!(m.mx > 0) || m.mx < Math.max(2 * m.a, m.a + 40)) return; // bare det som skiller seg ut
          var x = A.x(m.t) + i.bw / 2, y = A.y(m.mx);
          g.beginPath();
          if (y <= A.o + 1) { g.moveTo(x - 3, A.o + 6); g.lineTo(x + 3, A.o + 6); g.lineTo(x, A.o); } // høyere enn grafen: pil opp
          else g.arc(x, y, 1.8, 0, 2 * Math.PI);
          g.fill();
        });
      }
      var alle = (i.serie.auto_merker || []).map(function (m) { return { t: m.t, tekst: m.tekst }; })
        .concat((i.serie.merker || []).map(function (m) { return { t: m.t, tekst: m.tekst, eget: true }; }))
        .filter(function (m) { return m.t >= i.s[0] && m.t <= i.s[1]; }).sort(function (a, b) { return a.t - b.t; });
      var ledig = [0, 0, 0]; // hvor langt teksten rekker på hver linje, så de ikke skrives oppå hverandre
      alle.forEach(function (m) {
        var x = A.x(m.t), f = m.eget ? i.farge.b : i.farge.tekst;
        g.strokeStyle = f; g.lineWidth = m.eget ? 1.6 : 1; g.setLineDash(m.eget ? [] : [2, 3]);
        g.beginPath(); g.moveTo(x, A.o); g.lineTo(x, A.o + A.h); g.stroke(); g.setLineDash([]);
        var w = g.measureText(m.tekst).width, tx = Math.min(x + 5, A.v + A.w - w), rad = ledig.findIndex(function (l) { return tx > l; });
        if (rad < 0 || tx < A.v) return; // ikke plass: navnet står når du peker på streken
        ledig[rad] = tx + w + 8;
        g.fillStyle = i.farge.bg; g.globalAlpha = 0.8; g.fillRect(tx - 2, A.o + 3 + rad * 16, w + 4, 15); g.globalAlpha = 1;
        g.fillStyle = i.farge.fg; g.textAlign = 'left'; g.fillText(m.tekst, tx, A.o + 15 + rad * 16);
      });
    },
    linjer: function (serie, m, steg) { // tekst når du peker på grafen
      var ut = [], n = serie.normalt, h = new Date(m.t * 1000).getHours();
      if (m.mx > m.x) ut.push('Den tregeste: ' + tall(m.mx, 0) + ' ms');
      if (n && n.til && n.til[h] > 0) ut.push('Vanlig for deg kl. ' + to(h) + ': ' + tall(n.fra[h], 0) + '–' + tall(n.til[h], 0) + ' ms');
      if (m.i4 > 0 || m.i6 > 0) ut.push('IPv4: ' + (m.i4 > 0 ? tall(m.i4, 0) + ' ms' : 'ikke svar') + ' · IPv6: ' + (m.i6 > 0 ? tall(m.i6, 0) + ' ms' : 'ikke svar'));
      if (m.al) ut.push('Trafikken gikk over VPN eller en annen linje. Teller ikke med i statistikken.');
      (serie.merker || []).concat(serie.auto_merker || []).forEach(function (x) { if (x.t >= m.t - steg && x.t < m.t + 2 * steg) ut.push('Merke: ' + x.tekst); });
      return ut;
    }
  };

  // ---------- Merker: hva du har endret, og om det hjalp ----------
  function side(ord, u) {
    return u ? ord + ': ' + tall(u.ping, 0) + ' ms ping, ' + tall(u.tap) + ' % tap, ' + tall(u.brudd, 0) + ' s uten nett per døgn' + (u.ned > 0 ? ', ' + tall(u.ned, 0) + ' Mbit/s ned' : '') : '';
  }
  function visMerker(l) {
    var nokkel = JSON.stringify(l) + kanEndre; if (nokkel === sistMerker) return; sistMerker = nokkel;
    $('merkekort').hidden = !kanEndre; $('merke-tom').hidden = l.length > 0;
    var ul = $('merke-rader'); ul.textContent = '';
    l.slice().reverse().forEach(function (m) {
      var li = el('li'); li.appendChild(el('b', '', m.tekst)); li.appendChild(el('span', '', dato(m.t)));
      li.appendChild(el('small', 'merke-dom', (m.dom || '') + (m.for && m.etter && !m.ferdig ? ' Uka er ikke over, så tallene kan endre seg.' : '')));
      if (m.for && m.etter) { li.appendChild(el('small', '', side('Før', m.for))); li.appendChild(el('small', '', side('Etter', m.etter))); }
      var k = el('button', 'liten-knapp', 'Slett'); k.type = 'button'; k.setAttribute('aria-label', 'Slett merket ' + m.tekst);
      k.addEventListener('click', function () { k.disabled = true; send({ t: m.t, slett: true }); });
      li.appendChild(k); ul.appendChild(li);
    });
  }
  function send(data) {
    $('merke-feil').textContent = '';
    return post('/api/merke', data).then(function (r) {
      if (!r.ok) { $('merke-feil').textContent = r.why; return false; }
      visMerker(r.merker || []); document.dispatchEvent(new CustomEvent('vakt-hent-serie')); return true;
    }).catch(function (e) { $('merke-feil').textContent = e.message; sistMerker = ''; return false; });
  }
  var tidRort = false; // brukeren har selv endret «Når?»
  function naaTid() { tidRort = false; $('merke-tid').value = iDag(Date.now() / 1000); }
  $('merke-tid').addEventListener('input', function () { tidRort = true; });
  $('merke-skjema').addEventListener('focusin', function () { if (!tidRort) naaTid(); }); // siden kan ha stått åpen lenge
  $('merke-skjema').addEventListener('submit', function (e) {
    e.preventDefault();
    var v = $('merke-tid').value, t = v ? Math.floor(new Date(v).getTime() / 1000) : 0;
    send({ t: t, tekst: $('merke-tekst').value }).then(function (ok) { if (ok) { $('merke-tekst').value = ''; naaTid(); } });
  });
  naaTid();
  document.addEventListener('vakt-serie', function (e) { visMerker(e.detail.merker || []); });

  // ---------- IPv4 mot IPv6 ----------
  function visVeier(v) {
    $('veierkort').hidden = !v; if (!v) return;
    $('veier-dom').textContent = v.dom;
    var ul = $('veier-rader'); ul.textContent = '';
    [['IPv4', v.v4, v.tap4], ['IPv6', v.v6, v.tap6]].forEach(function (x) {
      var li = el('li'); li.appendChild(el('b', '', x[0])); li.appendChild(el('span', '', x[1] > 0 ? tall(x[1], 0) + ' ms' : 'ikke svar'));
      li.appendChild(el('small', '', x[2] > 0 ? tall(x[2]) + ' % av forsøkene fikk ikke svar' : 'Alle forsøkene fikk svar')); ul.appendChild(li);
    });
    $('veier-n').textContent = 'Målt i ' + tall(v.n, 0) + (v.n === 1 ? ' minutt' : ' minutter') + ' de siste sju dagene. Brudd på hele linja er ikke med.';
  }

  // ---------- Krasjrapport ----------
  // Valgt nett stemmer ikke med adressen ut mot internett. Programmet spør, og bytter aldri selv.
  var NETTVALG = { fiber: 'fiber', mobil: 'mobilt bredbånd', kabel: 'kabel eller DSL', annet: 'et annet nett' }, valgtNett = '';
  function visNett(s) {
    valgtNett = s.nett || '';
    $('nettkort').hidden = !s.nett_spurt || !s.kan_endre || !NETTVALG[valgtNett];
    $('nettkort-tekst').textContent = 'Linja gikk ut på internett via Starlink, men du har valgt ' + (NETTVALG[valgtNett] || 'noe annet') + '. Med Starlink valgt leser programmet også antennen, og du sammenlignes med andre på Starlink. Var du bare innom et annet nett, beholder du valget.';
  }
  function nettSvar(v) {
    var k = [$('b-nett-sl'), $('b-nett-behold')]; k.forEach(function (b) { b.disabled = true; }); $('nettkort-feil').textContent = '';
    post('/api/innstillinger', { nett: v }).then(function (r) { if (r && r.ok === false) throw 0; if (v === 'sl') location.reload(); else $('nettkort').hidden = true; })
      .catch(function () { $('nettkort-feil').textContent = 'Fikk ikke lagret det. Prøv igjen.'; })
      .then(function () { k.forEach(function (b) { b.disabled = false; }); });
  }
  $('b-nett-sl').addEventListener('click', function () { nettSvar('sl'); });
  $('b-nett-behold').addEventListener('click', function () { nettSvar(valgtNett); });
  function visKrasj(s) {
    if (!s.krasj || !s.kan_endre || (s.krasj_send === 1 && s.deler !== false)) { $('krasjkort').hidden = true; krasjHentet = false; return; }
    $('b-krasj-alltid').hidden = s.deler === false; // bare lokalt: ingenting sendes av seg selv
    if (krasjHentet) return; krasjHentet = true;
    fetch('/api/krasj', { cache: 'no-store' }).then(function (r) { return r.json(); }).then(function (r) {
      $('krasj-tekst').textContent = r.tekst || ''; $('krasjkort').hidden = !r.tekst;
    }).catch(function () { krasjHentet = false; });
  }
  function krasjSvar(ja) {
    var k = [$('b-krasj-alltid'), $('b-krasj-send'), $('b-krasj-slett')]; k.forEach(function (b) { b.disabled = true; });
    $('krasj-feil').textContent = ja ? 'Sender …' : '';
    post('/api/krasj/svar', { send: ja }).then(function (r) {
      k.forEach(function (b) { b.disabled = false; });
      if (!r.ok) { $('krasj-feil').textContent = r.why; return; }
      $('krasj-feil').textContent = ja ? 'Takk! Rapporten er sendt.' : 'Rapporten er slettet.';
      $('krasj-innhold').hidden = true;
    }).catch(function (e) { k.forEach(function (b) { b.disabled = false; }); $('krasj-feil').textContent = e.message; });
  }
  $('b-krasj-alltid').addEventListener('click', function () { post('/api/innstillinger', { krasj_send: true }).then(function () { krasjSvar(true); }, function () { krasjSvar(true); }); });
  $('b-krasj-send').addEventListener('click', function () { krasjSvar(true); });
  $('b-krasj-slett').addEventListener('click', function () { krasjSvar(false); });

  document.addEventListener('vakt-status', function (e) {
    var s = e.detail.s; token = e.detail.token || token;
    if (kanEndre !== !!s.kan_endre) { kanEndre = !!s.kan_endre; sistMerker = ''; }
    $('merkekort').hidden = !kanEndre;
    visVeier(s.veier); visNett(s); visKrasj(s);
    var st = s.status || {}, r = s.reserve || {}, b = s.batteri || {};
    $('fart-venter').hidden = !st.fart_venter;
    $('fart-venter').textContent = st.fart_venter ? 'Den planlagte hastighetstesten venter: ' + st.fart_venter + '. Trykk «Hastighetstest» hvis du vil teste likevel.' : '';
    $('reservelinje').hidden = !r.paa && !r.vpn || !!(window.vaktReserve && window.vaktReserve(s)); // er Starlink nede, sier toppen det allerede
    $('reservelinje').textContent = r.vpn && !r.paa ? 'Du er på VPN. Tallene gjelder veien gjennom VPN-en, ikke linja di alene, og holdes utenfor statistikken.' : r.paa && r.vpn ? 'Du er på VPN' + (r.fra ? ', siden ' + dato(r.fra) : '') + '. Tallene gjelder veien gjennom VPN-en, ikke Starlink direkte, og holdes utenfor Starlink-statistikken.' : r.paa ? 'Trafikken går ikke ut via Starlink nå' + (r.fra ? ', siden ' + dato(r.fra) : '') + '. Det kan være reservelinja i ruteren eller mobildeling. Målingene holdes utenfor Starlink-statistikken.' : '';
    $('i-batteri-naa').textContent = b.sparer ? 'Maskinen går på batteri nå, så programmet pinger hvert 30. sekund.' : '';
  });
})();
