// Starlink-vakt 0.8.2: påminnelse om oppdatering, bilde av uka til deling, og visning for andre nett enn Starlink.
(function () {
  'use strict';
  var $ = function (id) { return document.getElementById(id); };
  var s = null, token = '';
  function husket(n) { try { return JSON.parse(localStorage.getItem('vakt-' + n)); } catch (e) { return null; } }
  function husk(n, v) { try { localStorage.setItem('vakt-' + n, JSON.stringify(v)); } catch (e) { /* sperret: da spør vi oftere */ } }
  function tekst(id, t) { var e = $(id); if (e.textContent !== t) e.textContent = t; }
  function post(sti, data) {
    return fetch(sti, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Vakt': token }, body: JSON.stringify(data || {}) })
      .then(function (r) { if (!r.ok) throw new Error(window.vaktAvvist ? window.vaktAvvist(r.status) : 'Avvist (' + r.status + ')'); return r.json(); });
  }
  function annet() { var st = s.status || {}, n = st.nett || s.nett; return !!n && n !== 'sl'; }

  // ---------- Ny versjon: vennlig, men gir seg ikke ----------
  var DOGN = 86400000, aapnet = location.hash === '#nyversjon', arbeider = false;
  function visNy() {
    var st = s.status || {}, nr = s.kan_endre ? st.ny_nr : 0, kort = $('nyversjon'), knapp = $('b-oppd-klar');
    if (!nr) { kort.hidden = knapp.hidden = true; return; }
    var h = husket('nyversjon') || {};
    if (h.nr !== nr) { h = { nr: nr, forst: Date.now(), til: 0 }; husk('nyversjon', h); }
    var utsatt = !aapnet && !arbeider && Date.now() < h.til && h.til - Date.now() <= DOGN;
    kort.hidden = utsatt; knapp.hidden = !utsatt;
    var dager = Math.floor((Date.now() - h.forst) / DOGN);
    tekst('nv-hvorfor', dager < 2 ? 'Oppdateringene er viktige: de retter feil og holder programmet trygt. Det tar under ett minutt.'
      : dager < 7 ? 'Denne har ventet på deg i ' + dager + ' dager. Den retter feil og holder programmet trygt, og tar under ett minutt.'
      : 'Nå har den ventet i ' + dager + ' dager. Ett minutt, så er det gjort. Vi slutter å mase med en gang.');
    $('b-auto-paa').hidden = !!s.auto_oppdater;
    if (aapnet && !arbeider) { arbeider = true; setTimeout(function () { kort.scrollIntoView(); }, 300); }
  }
  $('b-ikke-naa').addEventListener('click', function () {
    var h = husket('nyversjon') || {}; h.til = Date.now() + DOGN; husk('nyversjon', h); aapnet = arbeider = false; visNy();
  });
  $('b-oppd-klar').addEventListener('click', function () { aapnet = true; visNy(); });
  window.addEventListener('hashchange', function () { if (location.hash === '#nyversjon' && s) { aapnet = true; visNy(); } });
  $('b-installer').addEventListener('click', function () { arbeider = true; });
  $('b-auto-paa').addEventListener('click', function () {
    var k = this; k.disabled = true; arbeider = true;
    post('/api/innstillinger', { auto_oppdater: true }).then(function (r) {
      k.disabled = false;
      if (r.ok === false) { tekst('nv-svar', r.why || 'Det gikk ikke. Prøv igjen, eller last ned på nytt fra nettsiden.'); return; }
      $('i-auto').checked = true; s.auto_oppdater = true; k.hidden = true;
      tekst('nv-svar', 'Takk! Nye versjoner kommer av seg selv fra nå av. Denne kan du ta med en gang.');
    }).catch(function (e) { k.disabled = false; tekst('nv-svar', e.message); });
  });

  // ---------- Bilde av uka ----------
  var PLAN = { 100: 'Bolig 100', 200: 'Bolig 200', max: 'Bolig Max', lite: 'Bolig Lite', roam: 'Roaming' };
  var NETT = { fiber: 'Fiber', mobil: '4G/5G', kabel: 'Kabel eller DSL' };
  var FARGE = { bla: '#38bdf8', hoy: '#ffb74d', rod: '#ef5350', tom: '#22305a', tekst: '#e8edf9', dus: '#a9b7d6' };
  var lerret = $('del-bilde'), hist = null;
  function komma(v, d) { return Number(v).toFixed(d || 0).replace('.', ','); }
  function flertall(n, en, flere) { return n + ' ' + (n === 1 ? en : flere); }
  function varighet(sek) {
    if (sek < 60) return flertall(Math.round(sek), 'sekund', 'sekunder');
    if (sek < 5400) return flertall(Math.round(sek / 60), 'minutt', 'minutter');
    return komma(sek / 3600, 1) + ' timer';
  }
  function kommune() {
    var a = s.mitt && s.mitt.adresse, m = s.sammen || {};
    return (a && a.kommune) || m.min_kommune || (m.kommune && m.kommune.navn) || '';
  }
  function dato(t, mnd) { return new Date(t * 1000).toLocaleDateString('nb-NO', mnd ? { day: 'numeric', month: 'long' } : { day: 'numeric' }); }
  function periode(fra, til) {
    return new Date(fra * 1000).getMonth() === new Date(til * 1000).getMonth() ? dato(fra).replace(/\.?$/, '.') + '–' + dato(til, true) : dato(fra, true) + ' – ' + dato(til, true);
  }
  // Halvtimene fra historikken slås sammen til klokketimer. Ping er snittet, brudd er summen.
  function timer(h) {
    var ut = [], start = h.til - 168 * 3600;
    for (var i = 0; i < 168; i++) ut.push({ sum: 0, n: 0, ute: 0 });
    (h.punkter || []).forEach(function (p) {
      var x = ut[Math.floor((p.t - start) / 3600)]; if (!x || !p.min) return;
      if (p.ping > 0) { x.sum += p.ping; x.n++; } x.ute += p.ute || 0;
    });
    return ut.map(function (x) { return { ping: x.n ? x.sum / x.n : 0, ute: x.ute }; });
  }
  function tegn() {
    if (!hist || !s) return;
    var u = hist.sum, x = lerret.getContext('2d'), F = ' "Segoe UI", system-ui, sans-serif';
    function skriv(t, px, py, font, farge, just, maks) { x.font = font + F; x.fillStyle = farge; x.textAlign = just || 'left'; if (maks) x.fillText(t, px, py, maks); else x.fillText(t, px, py); }
    lerret.width = 1200; lerret.height = 630;
    var g = x.createLinearGradient(0, 0, 1200, 630); g.addColorStop(0, '#101b3a'); g.addColorStop(1, '#070b18');
    x.fillStyle = g; x.fillRect(0, 0, 1200, 630);
    var hvem = annet() ? NETT[(s.status || {}).nett || s.nett] || 'Internettlinja mi' : 'Starlink' + (PLAN[s.plan] ? ' ' + PLAN[s.plan] : '');
    var sted = $('del-kommune').checked ? kommune() : '';
    skriv(hvem + (sted ? ' · ' + sted : ''), 60, 82, '600 36px', FARGE.tekst, 'left', 760);
    skriv(periode(hist.til - 7 * 86400, hist.til), 1140, 82, '26px', FARGE.dus, 'right');
    // Oppetiden rundes alltid ned, så det aldri står 100 % når linja har vært nede.
    var opp = u.oppetid >= 100 ? '100' : komma(Math.floor(u.oppetid * 100) / 100, 2);
    skriv(opp + ' %', 56, 212, '700 112px', FARGE.tekst);
    var b = x.measureText(opp + ' %').width + 92;
    skriv('oppetid', b, 172, '600 32px', FARGE.tekst);
    skriv((u.ute > 0 ? 'Nede i ' + varighet(u.ute) : 'Ikke nede ett sekund') + (u.dekning >= 95 ? ' på hele uka' : ' av tiden som er målt'), b, 212, '26px', FARGE.dus, 'left', 1140 - b);
    [['Ping', komma(u.ping), 'ms'], ['Verste 5 %', komma(u.p95), 'ms'], ['Jitter', komma(u.jitter, u.jitter < 10 ? 1 : 0), 'ms'],
      ['Ned', u.ned > 0 ? komma(u.ned) : '–', u.ned > 0 ? 'Mbit/s' : ''], ['Opp', u.opp > 0 ? komma(u.opp) : '–', u.opp > 0 ? 'Mbit/s' : ''], ['Brudd', u.brudd ? String(u.brudd) : 'Ingen', '']].forEach(function (r, i) {
      var px = 60 + i * 184;
      skriv(r[0], px, 286, '24px', FARGE.dus); skriv(r[1], px, 336, '700 44px', FARGE.tekst);
      var w = x.measureText(r[1]).width; skriv(r[2], px + w + 8, 336, '22px', FARGE.dus);
    });
    var tt = timer(hist), topp = 415, bunn = 520, maks = Math.max((u.p95 || 0) * 1.25, u.ping * 1.7, 30), grense = Math.max(u.ping * 1.5, u.ping + 20), start = hist.til - 168 * 3600;
    skriv('Ping time for time', 60, 392, '600 22px', FARGE.tekst);
    var px = 1140; // forklaringen til fargene, fra høyre
    [['brudd', FARGE.rod], ['høy ping', FARGE.hoy], ['vanlig', FARGE.bla]].forEach(function (r) {
      skriv(r[0], px, 392, '20px', FARGE.dus, 'right'); px -= x.measureText(r[0]).width + 22; x.fillStyle = r[1]; x.fillRect(px, 379, 14, 14); px -= 22;
    });
    var bredde = 1080 / 168;
    tt.forEach(function (t, i) {
      var h = t.ping ? Math.max(8, Math.min(1, t.ping / maks) * (bunn - topp)) : t.ute ? bunn - topp : 4;
      x.fillStyle = t.ute >= 3 ? FARGE.rod : !t.ping ? FARGE.tom : t.ping > grense ? FARGE.hoy : FARGE.bla;
      x.fillRect(60 + i * bredde, bunn - h, bredde - 1.6, h);
    });
    for (var i = 0; i < 168; i++) {
      var d = new Date((start + i * 3600) * 1000);
      if (d.getHours() === 12) skriv(d.toLocaleDateString('nb-NO', { weekday: 'short' }).replace('.', ''), Math.min(1120, Math.max(80, 60 + (i + 0.5) * bredde)), 548, '20px', FARGE.dus, 'center');
    }
    skriv('starlink.iversenonline.no', 60, 600, '600 26px', FARGE.bla);
    skriv('Målt med Starlink-vakt', 1140, 600, '22px', FARGE.dus, 'right');
    lerret.setAttribute('aria-label', 'Bilde av uka: ' + hvem + (sted ? ' i ' + sted : '') + ', oppetid ' + opp + ' %, ping ' + komma(u.ping) + ' ms, ' + (u.brudd ? u.brudd : 'ingen') + ' brudd');
  }
  function hentUka() {
    return fetch('/api/historikk?p=7d&n=0', { cache: 'no-store' }).then(function (r) { if (!r.ok) throw 0; return r.json(); }).then(function (h) {
      var nok = h && h.sum && h.sum.min >= 60 && h.sum.ping > 0;
      hist = nok ? h : null; $('del-inn').hidden = !nok; tekst('del-svar', nok ? '' : 'Bildet kommer når programmet har målt i en time.');
      $('del-kommune-rad').hidden = !kommune(); tegn();
    }).catch(function () { tekst('del-svar', 'Fikk ikke hentet tallene. Prøv igjen.'); });
  }
  $('b-del-uka').addEventListener('click', function () {
    var paa = $('del-boks').hidden; $('del-boks').hidden = !paa; this.setAttribute('aria-expanded', String(paa)); if (paa) hentUka();
  });
  $('del-kommune').addEventListener('change', function () { husk('del-kommune', this.checked); tegn(); });
  if (husket('del-kommune') === false) $('del-kommune').checked = false;
  function blob() { return new Promise(function (ok, feil) { lerret.toBlob(function (b) { if (b) ok(b); else feil(new Error('tomt bilde')); }, 'image/png'); }); }
  function kopier() {
    if (!navigator.clipboard || !window.ClipboardItem) return Promise.reject(new Error('støttes ikke'));
    return navigator.clipboard.write([new ClipboardItem({ 'image/png': blob() })]);
  }
  function lagre() {
    return blob().then(function (b) {
      var a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = 'uka-mi-starlink-vakt.png';
      document.body.appendChild(a); a.click(); a.remove(); setTimeout(function () { URL.revokeObjectURL(a.href); }, 5000);
    });
  }
  var LIM = /Mac/.test(navigator.userAgent) ? 'Cmd+V' : 'Ctrl+V';
  $('b-del-kopier').addEventListener('click', function () {
    kopier().then(function () { tekst('del-svar', 'Bildet er kopiert. Lim det inn med ' + LIM + '.'); }, function () { tekst('del-svar', 'Nettleseren slapp oss ikke til. Bruk «Lagre bilde» i stedet.'); });
  });
  $('b-del-lagre').addEventListener('click', function () { lagre().then(function () { tekst('del-svar', 'Bildet ligger i Nedlastinger.'); }, function () { tekst('del-svar', 'Fikk ikke laget bildet.'); }); });
  // Facebook tar ikke imot bilder fra en knapp. Bildet kopieres, Facebook åpnes, og brukeren limer inn og publiserer selv.
  $('b-del-fb').addEventListener('click', function () {
    function aapne() { var a = document.createElement('a'); a.href = 'https://www.facebook.com/'; a.target = '_blank'; a.rel = 'noopener'; document.body.appendChild(a); a.click(); a.remove(); }
    kopier().then(function () { tekst('del-svar', 'Bildet er kopiert. Start et nytt innlegg på Facebook og lim inn med ' + LIM + '. Ingenting publiseres før du gjør det selv.'); aapne(); },
      function () { return lagre().then(function () { tekst('del-svar', 'Bildet ligger i Nedlastinger. Legg det ved et nytt innlegg på Facebook.'); aapne(); }); });
  });

  document.addEventListener('vakt-status', function (e) {
    s = e.detail.s; token = e.detail.token || token;
    visNy();
    // Kort som bare handler om antennen, skjules på andre nett. Svarer en antenne likevel (reservelinje), blir de stående.
    document.body.classList.toggle('ikke-sl', annet() && !(s.lokal && s.lokal.dish));
  });
})();
